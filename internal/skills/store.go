package skills

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"skills-hub/internal/platform"
)

// Store owns the sync root's metadata directory and the single writer lock.
type Store struct {
	mu            sync.Mutex
	root          string
	metadata      string
	lock          *os.File
	State         State
	Recovered     bool
	CorruptBackup string
}

// OpenStore opens the sync root, takes the single instance writer lock and
// loads the version file. A damaged version file is preserved next to the
// metadata and reported through Recovered instead of being overwritten.
func OpenStore(root string) (*Store, error) {
	root, err := platform.CleanAbsolute(root)
	if err != nil {
		return nil, err
	}
	resolved, err := platform.Resolve(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("skills repository source is not a directory: %s", resolved)
	}
	config, err := ConfigDir()
	if err != nil {
		return nil, err
	}
	metadata := filepath.Join(config, "sources", fmt.Sprintf("%x", sha256.Sum256([]byte(resolved))))
	if err := platform.Separate(resolved, metadata); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(metadata, 0700); err != nil {
		return nil, err
	}
	metadataInfo, err := os.Lstat(metadata)
	if err != nil || !metadataInfo.IsDir() || metadataInfo.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("invalid metadata directory")
	}
	lock, err := acquireWriterLock(filepath.Join(metadata, "writer.lock"))
	if err != nil {
		return nil, err
	}
	s := &Store{root: resolved, metadata: metadata, lock: lock, State: State{FormatVersion: FormatVersion, RepoSource: resolved, Profile: SourceProfile{RemoteCheckIntervalMinutes: DefaultRemoteCheckIntervalMinutes}}}
	file := filepath.Join(metadata, StateFileName)
	data, err := os.ReadFile(file)
	legacy := false
	if errors.Is(err, os.ErrNotExist) {
		legacyPath := filepath.Join(resolved, MetadataDirName, StateFileName)
		if pathErr := platform.EnsureWithin(resolved, legacyPath); pathErr == nil {
			data, err = os.ReadFile(legacyPath)
			legacy = err == nil
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &s.State)
		if err == nil && s.State.RepoSource == "" {
			var legacy struct {
				SyncRoot string `json:"syncRoot"`
			}
			if legacyErr := json.Unmarshal(data, &legacy); legacyErr == nil && legacy.SyncRoot != "" {
				s.State.RepoSource = legacy.SyncRoot
			}
		}
	}
	if err == nil {
		err = ValidateState(resolved, &s.State)
	}
	if err != nil {
		s.Recovered = true
		backup := filepath.Join(metadata, fmt.Sprintf("versions.corrupt-%d.json", time.Now().UnixNano()))
		if legacy {
			if publishErr := platform.Publish(backup, data); publishErr == nil {
				s.CorruptBackup = backup
			}
		} else if moveErr := os.Rename(file, backup); moveErr == nil {
			s.CorruptBackup = backup
		}
		s.State = State{FormatVersion: FormatVersion, RepoSource: resolved, Profile: SourceProfile{RemoteCheckIntervalMinutes: DefaultRemoteCheckIntervalMinutes}}
		return s, nil
	}
	if s.State.Profile.RemoteCheckIntervalMinutes == 0 {
		s.State.Profile.RemoteCheckIntervalMinutes = DefaultRemoteCheckIntervalMinutes
	}
	if s.State.RepoSource == "" {
		s.State.RepoSource = resolved
	}
	if legacy {
		if err := s.Save(); err != nil {
			_ = s.Close()
			return nil, err
		}
	}
	return s, nil
}

// Root is the resolved sync root.
func (s *Store) Root() string { return s.root }

// Snapshot returns a copy of the loaded state.
func (s *Store) Snapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneState(s.State)
}

func cloneState(st State) State {
	st.Profile.LastBackgroundResults = append([]Result(nil), st.Profile.LastBackgroundResults...)
	st.Profile.LastSourceResults = append([]Result(nil), st.Profile.LastSourceResults...)
	st.Profile.SelectedSkillIDs = append([]string(nil), st.Profile.SelectedSkillIDs...)
	st.Profile.EligibleTargetIDs = append([]string(nil), st.Profile.EligibleTargetIDs...)
	st.Profile.LastSkillManifest = append([]string(nil), st.Profile.LastSkillManifest...)

	st.Skills = append([]Skill(nil), st.Skills...)
	st.Versions = append([]Version(nil), st.Versions...)
	for i := range st.Versions {
		st.Versions[i].Files = append([]FileDigest(nil), st.Versions[i].Files...)
	}
	st.Installations = append([]Installation(nil), st.Installations...)
	st.Operations = append([]Operation(nil), st.Operations...)
	return st
}

// Update serializes an in-process mutation, validates the result and only then
// publishes it. A validation or publish failure leaves the in-memory state as
// it was.
func (s *Store) Update(fn func(*State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := cloneState(s.State)
	if err := fn(&next); err != nil {
		return err
	}
	next.FormatVersion = FormatVersion
	next.RepoSource = s.root
	if err := ValidateState(s.root, &next); err != nil {
		return fmt.Errorf("refusing to publish invalid state: %w", err)
	}
	if err := s.saveLocked(next); err != nil {
		return err
	}
	s.State = next
	return nil
}

// Save publishes the current state.
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(cloneState(s.State))
}

func (s *Store) saveLocked(st State) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(s.metadata, StateFileName)
	if err := platform.Publish(target, data); err != nil {
		return fmt.Errorf("publish %s: %w", target, err)
	}
	return nil
}

// Close releases the single instance writer lock.
func (s *Store) Close() error {
	if s.lock == nil {
		return nil
	}
	name := s.lock.Name()
	err := s.lock.Close()
	s.lock = nil
	if err != nil {
		return err
	}
	return os.Remove(name)
}

// BeginOperation persists an intent before a target is changed.
func (s *Store) BeginOperation(op Operation) error {
	if op.ID == "" {
		return errors.New("operation requires an ID")
	}
	if op.CreatedAt.IsZero() {
		op.CreatedAt = time.Now().UTC()
	}
	return s.Update(func(st *State) error {
		for _, existing := range st.Operations {
			if existing.ID == op.ID {
				return fmt.Errorf("operation %s already exists", op.ID)
			}
		}
		st.Operations = append(st.Operations, op)
		return nil
	})
}

// SetOperationStage records how far an operation got.
func (s *Store) SetOperationStage(id, stage string) error {
	return s.Update(func(st *State) error {
		for i := range st.Operations {
			if st.Operations[i].ID == id {
				st.Operations[i].Stage = stage
				return nil
			}
		}
		return fmt.Errorf("%w: operation %s", ErrNotFound, id)
	})
}

// FailOperation keeps a failed operation for recovery and records its cause.
func (s *Store) FailOperation(id, message string) error {
	return s.Update(func(st *State) error {
		for i := range st.Operations {
			if st.Operations[i].ID == id {
				st.Operations[i].Error = message
				return nil
			}
		}
		return fmt.Errorf("%w: operation %s", ErrNotFound, id)
	})
}

// FinishOperation removes an operation after its record is committed.
func (s *Store) FinishOperation(id string) error {
	return s.Update(func(st *State) error {
		for i := range st.Operations {
			if st.Operations[i].ID == id {
				st.Operations = append(st.Operations[:i], st.Operations[i+1:]...)
				return nil
			}
		}
		return nil
	})
}

// PendingOperations returns a copy of the recorded intents.
func (s *Store) PendingOperations() []Operation {
	return s.Snapshot().Operations
}

// ValidateState checks the format version, identities and path boundaries of a
// version file before it is trusted or published.
func ValidateState(root string, st *State) error {
	if st.FormatVersion != FormatVersion {
		return fmt.Errorf("unsupported state version %d", st.FormatVersion)
	}
	if st.RepoSource != "" && !platform.SamePath(st.RepoSource, root) {
		return fmt.Errorf("state belongs to another skills repository source: %s", st.RepoSource)
	}
	skillIDs := map[string]bool{}
	for _, skill := range st.Skills {
		if skill.ID == "" {
			return errors.New("skill ID is required")
		}
		if skillIDs[skill.ID] {
			return fmt.Errorf("duplicate skill ID %s", skill.ID)
		}
		skillIDs[skill.ID] = true
		if err := ValidateName(skill.Name); err != nil {
			return err
		}
		if skill.RelativePath == "" || path.IsAbs(filepath.ToSlash(skill.RelativePath)) {
			return fmt.Errorf("invalid skill path %q", skill.RelativePath)
		}
		cleaned := path.Clean(filepath.ToSlash(skill.RelativePath))
		if cleaned == ".." || cleaned == "." || len(cleaned) >= 3 && cleaned[:3] == "../" {
			return fmt.Errorf("skill path escapes the sync root: %q", skill.RelativePath)
		}
		if resolved, err := platform.Resolve(filepath.Join(root, filepath.FromSlash(cleaned))); err == nil {
			if err := platform.EnsureWithin(root, resolved); err != nil {
				return err
			}
		}
	}
	for _, version := range st.Versions {
		if version.SkillID == "" || version.Revision == 0 {
			return fmt.Errorf("invalid version record for %q", version.SkillID)
		}
	}
	for _, installation := range st.Installations {
		if installation.SkillID == "" || installation.TargetID == "" {
			return errors.New("installation requires skill and target IDs")
		}
		if !filepath.IsAbs(installation.LinkPath) || !filepath.IsAbs(installation.ExpectedTarget) {
			return fmt.Errorf("installation paths must be absolute: %s", installation.LinkPath)
		}
	}
	for _, op := range st.Operations {
		if op.ID == "" || !filepath.IsAbs(op.Path) {
			return errors.New("operation requires an ID and absolute path")
		}
	}
	return nil
}

// SortSkills orders skills by display name.
func SortSkills(items []Skill) {
	sort.Slice(items, func(i, j int) bool {
		return items[i].Name < items[j].Name
	})
}

func acquireWriterLock(lockPath string) (*os.File, error) {
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		if data, readErr := os.ReadFile(lockPath); readErr == nil {
			if pid := parseLockPID(string(data)); pid > 0 && !platform.ProcessAlive(pid) {
				if removeErr := os.Remove(lockPath); removeErr == nil || errors.Is(removeErr, os.ErrNotExist) {
					lock, err = os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
				}
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("repository is locked; verify other instances before recovering writer.lock: %w", err)
	}
	fmt.Fprintf(lock, "pid=%d started=%s\n", os.Getpid(), time.Now().Format(time.RFC3339))
	_ = lock.Sync()
	return lock, nil
}

func parseLockPID(content string) int {
	for _, field := range strings.Fields(content) {
		if value, ok := strings.CutPrefix(field, "pid="); ok {
			if pid, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && pid > 0 {
				return pid
			}
		}
	}
	return 0
}
