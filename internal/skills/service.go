package skills

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"sync"

	"skills-hub/internal/platform"
)

// Service coordinates configuration, the version file and platform writes.
type Service struct {
	mu         sync.Mutex
	writeMu    sync.Mutex
	config     Config
	store      *Store
	storeErr   error
	auth       platform.Authorizer
	configPath string
	progress   func(done, total int, message string)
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
	if config.SyncRoot != "" {
		store, err := OpenStore(config.SyncRoot)
		if err != nil {
			svc.storeErr = err
		} else {
			svc.store = store
		}
	}
	return svc, nil
}

// Close releases the writer lock.
func (s *Service) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.store == nil {
		return nil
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
		return nil, ErrNoSyncRoot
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

// SetSyncRoot creates the root, opens it and records it. Changing an open root
// must go through Migrate so links and records move together.
func (s *Service) SetSyncRoot(root string) error {
	absolute, err := platform.CleanAbsolute(root)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.store != nil && platform.SamePath(s.store.Root(), absolute) {
		return nil
	}
	if s.store != nil && !platform.SamePath(s.store.Root(), absolute) {
		return errors.New("change the sync root through migration so links are preserved")
	}
	for _, dir := range s.config.Directories {
		left, err := platform.Resolve(absolute)
		if err != nil {
			continue
		}
		right, err := platform.Resolve(dir.Path)
		if err != nil {
			continue
		}
		if platform.Within(left, right) || platform.Within(right, left) || platform.SamePath(left, right) {
			return fmt.Errorf("sync root and target overlap: %s", dir.Path)
		}
	}
	if err := os.MkdirAll(absolute, 0700); err != nil {
		return err
	}
	store, err := OpenStore(absolute)
	if err != nil {
		return err
	}
	next := s.config
	next.SyncRoot = absolute
	if err := SaveConfig(next); err != nil {
		store.Close()
		return err
	}
	if s.store != nil {
		s.store.Close()
	}
	s.store = store
	s.storeErr = nil
	s.config = next
	return nil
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
	if errors.Is(err, platform.ErrAuthorizationDenied) || errors.Is(err, platform.ErrAuthorizationUnavailable) {
		return "修正该路径的权限后重试"
	}
	if errors.Is(err, ErrConflict) {
		return "确认替换后再执行，或选择其他目标"
	}
	return ""
}
