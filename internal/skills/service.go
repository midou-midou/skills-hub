package skills

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"skills-hub/internal/platform"
)

// Service coordinates configuration, the version file and platform writes.
type Service struct {
	remoteCancel context.CancelFunc
	remoteMu     sync.Mutex
	mu           sync.Mutex
	writeMu      sync.Mutex
	config       Config
	store        *Store
	storeErr     error
	auth         platform.Authorizer
	configPath   string
	progress     func(done, total int, message string)
}

// Open loads configuration and, when a sync root is configured, opens it.
// A locked or damaged repository does not prevent the window from opening; its
// error is reported through StoreError.
func Open(auth platform.Authorizer) (*Service, error) {
	config, err := LoadConfig()
	if err != nil {
		return nil, err
	}
	path, err := ConfigPath()
	if err != nil {
		return nil, err
	}
	svc := &Service{config: config, auth: auth, configPath: path}
	if config.RepoSource != "" {
		store, err := OpenStore(config.RepoSource)
		if err != nil {
			svc.storeErr = err
		} else {
			svc.store = store
			if !store.Recovered {
				svc.initRepository(store)
				_, _ = svc.RefreshRepo()
			}
		}
	}
	return svc, nil
}

// Close releases the writer lock.
func (s *Service) Close() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.store == nil {
		return nil
	}
	if s.remoteCancel != nil {
		s.remoteCancel()
	}
	err := s.store.Close()
	s.store = nil
	return err
}

// Config returns a copy of the active configuration.
func (s *Service) Config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	config := s.config
	config.Directories = append([]AgentDirectory(nil), config.Directories...)
	config.Projects = append([]Project(nil), config.Projects...)
	return config
}

// Authorizer returns the authorization hook.
func (s *Service) Authorizer() platform.Authorizer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.auth
}

// SetAuthorizer replaces the authorization hook, as tests do.
func (s *Service) SetAuthorizer(auth platform.Authorizer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.auth = auth
}

// StoreError reports why the configured sync root could not be opened.
func (s *Service) StoreError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.storeErr
}

// Store returns the open repository or a typed error.
func (s *Service) Store() (*Store, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.store == nil {
		if s.storeErr != nil {
			return nil, s.storeErr
		}
		return nil, ErrNoRepoSource
	}
	return s.store, nil
}

// HasStore reports whether a sync root is open.
func (s *Service) HasStore() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store != nil
}

// UpdateConfig mutates a copy, validates and persists it.
func (s *Service) UpdateConfig(fn func(*Config) error) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.updateConfigLocked(fn)
}

func (s *Service) updateConfigLocked(fn func(*Config) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.config
	next.Directories = append([]AgentDirectory(nil), s.config.Directories...)
	next.Projects = append([]Project(nil), s.config.Projects...)
	if err := fn(&next); err != nil {
		return err
	}
	if err := SaveConfig(next); err != nil {
		return err
	}
	s.config = next
	return nil
}

// SetRepoSource opens the given local skills repository directory, saves it as
// the active repository source, and indexes its skills directly without copying
// or migrating into a separate local sync root.
func (s *Service) SetRepoSource(root string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	absolute, err := platform.CleanAbsolute(root)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if s.store != nil && platform.SamePath(s.store.Root(), absolute) {
		s.mu.Unlock()
		_, err := s.refreshRepo()
		return err
	}
	for _, dir := range s.config.Directories {
		if err := platform.Separate(absolute, dir.Path); err != nil {
			s.mu.Unlock()
			return fmt.Errorf("无法核验源路径和目标路径 %s: %w", dir.Path, err)
		}
	}
	if _, err := os.ReadDir(absolute); err != nil {
		s.mu.Unlock()
		return err
	}
	store, err := OpenStore(absolute)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	next := s.config
	next.RepoSource = absolute
	if err := SaveConfig(next); err != nil {
		store.Close()
		s.mu.Unlock()
		return err
	}
	if s.remoteCancel != nil {
		s.remoteCancel()
	}
	if s.store != nil {
		_ = s.store.Close()
	}
	s.store = store
	s.storeErr = nil
	s.config = next
	s.mu.Unlock()
	if !store.Recovered {
		s.initRepository(store)
		_, _ = s.refreshRepo()
	}
	return nil
}

// RefreshRepo scans the configured skills repository directory directly and
// reconciles the skill index and any existing managed links pointing into it.
func (s *Service) RefreshRepo() ([]Result, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.refreshRepo()
}

func (s *Service) refreshRepo() ([]Result, error) {
	store, err := s.Store()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(store.Root())
	if err != nil {
		return nil, err
	}
	snapshot := store.Snapshot()
	existingByRel := map[string]Skill{}
	for _, item := range snapshot.Skills {
		existingByRel[item.RelativePath] = item
	}
	installedSkills := map[string]bool{}
	for _, inst := range snapshot.Installations {
		installedSkills[inst.SkillID] = true
	}

	var results []Result
	var nextSkills []Skill
	seenRel := map[string]bool{}
	names := map[string]bool{}
	now := time.Now().UTC()

	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || (!entry.IsDir() && entry.Type()&os.ModeSymlink == 0) {
			continue
		}
		dir := filepath.Join(store.Root(), name)
		seenRel[name] = true
		if err := ValidateSkillDir(dir); err != nil {
			results = append(results, Result{Action: "refresh", Path: dir, Status: StatusFailed, Message: err.Error()})
			if prev, ok := existingByRel[name]; ok && installedSkills[prev.ID] {
				nextSkills = append(nextSkills, prev)
			}
			continue
		}
		displayName, description, _, err := ReadSkillMetadata(dir)
		if displayName == "" {
			displayName = name
		}
		if err == nil {
			err = ValidateName(displayName)
		}
		key := strings.ToLower(displayName)
		if err != nil {
			results = append(results, Result{Action: "refresh", Path: dir, Status: StatusFailed, Message: err.Error()})
			seenRel[name] = false
			continue
		}
		if names[key] {
			results = append(results, Result{Action: "refresh", Path: dir, Status: StatusConflict, Message: "源仓库内 Skill 名称重复"})
			seenRel[name] = false
			continue
		}
		names[key] = true
		if prev, ok := existingByRel[name]; ok {
			prev.Name = displayName
			prev.Description = description
			if prev.Source == "" {
				prev.Source = dir
			}
			nextSkills = append(nextSkills, prev)
			continue
		}
		skill := Skill{
			ID:           SkillID(dir),
			Name:         displayName,
			Description:  description,
			Source:       dir,
			RelativePath: name,
			CreatedAt:    now,
		}
		nextSkills = append(nextSkills, skill)
		results = append(results, Result{
			Action: "refresh", SkillID: skill.ID, SkillName: skill.Name,
			Path: dir, Status: StatusOK, Message: "已从仓库源加载",
		})
	}

	var removedIDs []string
	for _, prev := range snapshot.Skills {
		if seenRel[prev.RelativePath] {
			continue
		}
		source := filepath.Join(store.Root(), filepath.FromSlash(prev.RelativePath))
		if _, err := os.Lstat(source); !errors.Is(err, os.ErrNotExist) {
			if installedSkills[prev.ID] {
				nextSkills = append(nextSkills, prev)
			}
			continue
		}
		if _, err := os.ReadDir(store.Root()); err != nil {
			return results, err
		}
		complete := true
		for _, record := range snapshot.Installations {
			if record.SkillID != prev.ID {
				continue
			}
			target := Target{ID: record.TargetID, Path: filepath.Dir(record.LinkPath)}
			result := s.uninstallRecord(store, prev, target, record)
			results = append(results, result)
			complete = complete && result.Status.Success()
		}
		if complete {
			removedIDs = append(removedIDs, prev.ID)
		} else {
			nextSkills = append(nextSkills, prev)
		}
	}

	SortSkills(nextSkills)
	manifest := sourceManifest(nextSkills)
	changed := len(nextSkills) != len(snapshot.Skills) || !slices.Equal(manifest, snapshot.Profile.LastSkillManifest)
	if !changed {
		prevSorted := append([]Skill(nil), snapshot.Skills...)
		SortSkills(prevSorted)
		for i := range nextSkills {
			if nextSkills[i].ID != prevSorted[i].ID ||
				nextSkills[i].Name != prevSorted[i].Name ||
				nextSkills[i].Description != prevSorted[i].Description ||
				nextSkills[i].RelativePath != prevSorted[i].RelativePath {
				changed = true
				break
			}
		}
	}
	if changed {
		if err := store.Update(func(st *State) error {
			st.Skills = nextSkills
			st.Profile.SelectedSkillIDs = slices.DeleteFunc(st.Profile.SelectedSkillIDs, func(id string) bool { return slices.Contains(removedIDs, id) })
			st.Versions = slices.DeleteFunc(st.Versions, func(version Version) bool { return slices.Contains(removedIDs, version.SkillID) })
			st.Profile.LastSkillManifest = manifest
			return nil
		}); err != nil {
			return results, err
		}
	}
	if len(results) == 0 {
		results = append(results, Result{
			Action: "refresh", Path: store.Root(), Status: StatusUnchanged,
			Message: fmt.Sprintf("仓库源已是最新（共 %d 个 Skill）", len(nextSkills)),
		})
	}
	return results, nil
}

// Skills lists managed skills by name.
func (s *Service) Skills() []Skill {
	store, err := s.Store()
	if err != nil {
		return nil
	}
	items := store.Snapshot().Skills
	SortSkills(items)
	return items
}

// Skill finds a managed skill by ID.
func (s *Service) Skill(id string) (Skill, bool) {
	store, err := s.Store()
	if err != nil {
		return Skill{}, false
	}
	for _, skill := range store.Snapshot().Skills {
		if skill.ID == id {
			return skill, true
		}
	}
	return Skill{}, false
}

// SkillByName finds a managed skill by its directory name.
func (s *Service) SkillByName(name string) (Skill, bool) {
	store, err := s.Store()
	if err != nil {
		return Skill{}, false
	}
	for _, skill := range store.Snapshot().Skills {
		if skill.Name == name {
			return skill, true
		}
	}
	return Skill{}, false
}

// SkillDir is the absolute directory of a managed skill.
func (s *Service) SkillDir(skill Skill) string {
	store, err := s.Store()
	if err != nil {
		return ""
	}
	return joinRoot(store.Root(), skill.RelativePath)
}

// Version returns the recorded content version.
func (s *Service) Version(skillID string) (Version, bool) {
	store, err := s.Store()
	if err != nil {
		return Version{}, false
	}
	for _, version := range store.Snapshot().Versions {
		if version.SkillID == skillID {
			return version, true
		}
	}
	return Version{}, false
}

// Installations lists recorded links, optionally for one skill.
func (s *Service) Installations(skillID string) []Installation {
	store, err := s.Store()
	if err != nil {
		return nil
	}
	var found []Installation
	for _, installation := range store.Snapshot().Installations {
		if skillID == "" || installation.SkillID == skillID {
			found = append(found, installation)
		}
	}
	sort.Slice(found, func(i, j int) bool {
		return found[i].LinkPath < found[j].LinkPath
	})
	return found
}

// StatusForError exposes the unified status mapping to the desktop layer.
func StatusForError(err error) Status {
	return statusFor(err)
}

// SetProgress installs a background progress hook for batch operations.
func (s *Service) SetProgress(fn func(done, total int, message string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.progress = fn
}

// Approve runs one operation through the shared authorization entry. The
// desktop calls it before a scan retry, and the service calls it for import and
// migration so every flow shows the same target and intent.
func (s *Service) Approve(action platform.Action, path, target, detail string) error {
	root := ""
	if store, err := s.Store(); err == nil {
		root = store.Root()
	}
	return s.authorize(platform.Request{Action: action, Path: path, Target: target, Root: root, Detail: detail})
}

func (s *Service) reportProgress(done, total int, message string) {
	s.mu.Lock()
	fn := s.progress
	s.mu.Unlock()
	if fn != nil {
		fn(done, total, message)
	}
}

// authorize asks for approval when an operation needs system rights.
func (s *Service) authorize(req platform.Request) error {
	auth := s.Authorizer()
	if auth == nil {
		return nil
	}
	return auth.Authorize(req)
}

// statusFor maps an error to the unified result status.
func statusFor(err error) Status {
	switch {
	case err == nil:
		return StatusOK
	case errors.Is(err, ErrConflict):
		return StatusConflict
	case errors.Is(err, ErrSourceUnavailable), errors.Is(err, ErrNotFound):
		return StatusSourceUnavailable
	case errors.Is(err, platform.ErrAuthorizationPending):
		return StatusAuthorizationPending
	case errors.Is(err, platform.ErrAuthorizationCancelled):
		return StatusAuthorizationCancel
	case errors.Is(err, platform.ErrAuthorizationDenied), platform.PermissionDenied(err):
		return StatusPermissionDenied
	case errors.Is(err, ErrNotManaged):
		return StatusConflict
	default:
		return StatusFailed
	}
}

func recoveryFor(err error) string {
	if errors.Is(err, platform.ErrAuthorizationPending) {
		return "打开窗口后重试并授权"
	}
	if errors.Is(err, platform.ErrAuthorizationDenied) || errors.Is(err, platform.ErrAuthorizationUnavailable) {
		return "修正该路径的权限后重试"
	}
	if errors.Is(err, ErrConflict) {
		return "确认替换后再执行，或选择其他目标"
	}
	return ""
}
