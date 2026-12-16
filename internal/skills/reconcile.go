package skills

import (
	"errors"
	"os"
	"path/filepath"
	"slices"

	"skills-hub/internal/platform"
)

// Profile returns the persisted settings for the active source.
func (s *Service) Profile() SourceProfile {
	store, err := s.Store()
	if err != nil {
		return SourceProfile{}
	}
	return store.Snapshot().Profile
}

// SetSyncSelection saves the skills selected for all eligible destinations.
func (s *Service) SetSyncSelection(ids []string) ([]Result, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return nil, err
	}
	if err := store.Update(func(state *State) error {
		state.Profile.SelectionSaved = true
		state.Profile.SelectedSkillIDs = nil
		for _, skill := range state.Skills {
			if slices.Contains(ids, skill.ID) {
				state.Profile.SelectedSkillIDs = append(state.Profile.SelectedSkillIDs, skill.ID)
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return s.reconcileLinks(store)
}

// SyncDefaultEligibility marks all configured directories that are not
// explicitly disabled (SyncDisabled == false) as eligible sync targets.
func (s *Service) SyncDefaultEligibility() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return err
	}
	cfg := s.Config()
	return store.Update(func(state *State) error {
		ids := state.Profile.EligibleTargetIDs
		for _, dir := range cfg.Directories {
			if dir.SyncDisabled {
				ids = slices.DeleteFunc(ids, func(item string) bool { return item == dir.ID })
				continue
			}
			if !slices.Contains(ids, dir.ID) {
				if err := platform.Separate(store.Root(), dir.Path); err == nil {
					ids = append(ids, dir.ID)
				}
			}
		}
		state.Profile.EligibleTargetIDs = ids
		return nil
	})
}

// SetTargetEligibility changes whether a destination participates in sync.
func (s *Service) SetTargetEligibility(id string, eligible bool) ([]Result, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return nil, err
	}
	target, found := s.Target(id)
	if !found {
		return nil, ErrNotFound
	}
	if eligible {
		if err := platform.Separate(store.Root(), target.Path); err != nil {
			return nil, err
		}
	}
	if err := store.Update(func(state *State) error {
		ids := state.Profile.EligibleTargetIDs
		if eligible && !slices.Contains(ids, id) {
			state.Profile.EligibleTargetIDs = append(ids, id)
		}
		if !eligible {
			state.Profile.EligibleTargetIDs = slices.DeleteFunc(ids, func(item string) bool { return item == id })
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return s.reconcileLinks(store)
}

// RegisterSyncDirectory registers and enables a destination for the active source.
// A replacement revokes the previous directory only for that source.
func (s *Service) RegisterSyncDirectory(directory AgentDirectory, previous string) ([]Result, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return nil, err
	}
	if err := platform.Separate(store.Root(), directory.Path); err != nil {
		return nil, err
	}
	var added AgentDirectory
	if err := s.updateConfigLocked(func(cfg *Config) error {
		var err error
		added, err = cfg.AddDirectory(directory)
		return err
	}); err != nil {
		return nil, err
	}
	if err := store.Update(func(state *State) error {
		ids := slices.DeleteFunc(state.Profile.EligibleTargetIDs, func(id string) bool { return id == previous })
		if !slices.Contains(ids, added.ID) {
			ids = append(ids, added.ID)
		}
		state.Profile.EligibleTargetIDs = ids
		return nil
	}); err != nil {
		return nil, err
	}
	return s.reconcileLinks(store)
}

func (s *Service) reconcileLinks(store *Store) ([]Result, error) {
	if _, err := os.ReadDir(store.Root()); err != nil {
		return nil, err
	}
	state := store.Snapshot()
	profile := state.Profile
	if !profile.SelectionSaved {
		return nil, nil
	}
	var results []Result
	for _, record := range state.Installations {
		skill, exists := s.Skill(record.SkillID)
		if !exists {
			continue
		}
		source := filepath.Join(store.Root(), filepath.FromSlash(skill.RelativePath))
		_, err := os.Lstat(source)
		if slices.Contains(profile.SelectedSkillIDs, record.SkillID) &&
			slices.Contains(profile.EligibleTargetIDs, record.TargetID) && !errors.Is(err, os.ErrNotExist) {
			continue
		}
		target, found := s.Target(record.TargetID)
		if !found {
			target = Target{ID: record.TargetID, Path: filepath.Dir(record.LinkPath)}
		}
		results = append(results, s.uninstallRecord(store, skill, target, record))
	}
	for _, skill := range state.Skills {
		if !slices.Contains(profile.SelectedSkillIDs, skill.ID) {
			continue
		}
		source := filepath.Join(store.Root(), filepath.FromSlash(skill.RelativePath))
		if ValidateSkillDir(source) != nil {
			continue
		}
		for _, target := range s.Targets() {
			if !slices.Contains(profile.EligibleTargetIDs, target.ID) {
				continue
			}
			link := target.LinkPath(skill.Name)
			if previous, found := s.installation(skill.ID, target.ID); found && !platform.SamePath(previous.LinkPath, link) {
				result := s.uninstallRecord(store, skill, target, previous)
				results = append(results, result)
				if !result.Status.Success() {
					continue
				}
			}
			if err := platform.Separate(store.Root(), target.Path); err != nil {
				results = append(results, Result{Action: "install", SkillID: skill.ID, TargetID: target.ID, Path: link, Status: StatusConflict, Message: err.Error()})
				continue
			}
			info, err := platform.InspectLink(link)
			if err != nil {
				results = append(results, Result{Action: "install", SkillID: skill.ID, TargetID: target.ID, Path: link, Status: statusFor(err), Message: err.Error()})
				continue
			}
			if info.State != platform.LinkMissing && !s.ownsTarget(skill, target, info, source) {
				results = append(results, Result{Action: "install", SkillID: skill.ID, TargetID: target.ID, Path: link, Status: StatusConflict, Message: conflictText(info)})
				continue
			}
			results = append(results, s.installOne(store, skill, source, target, link, false))
		}
	}
	return results, nil
}

// RetryLinkCleanup only retries a link that no longer belongs in the active profile.
func (s *Service) RetryLinkCleanup(skillID, targetID string) ([]Result, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return nil, err
	}
	skill, ok := s.Skill(skillID)
	if !ok {
		return nil, ErrNotFound
	}
	record, ok := s.installation(skillID, targetID)
	if !ok {
		return nil, nil
	}
	if _, err := os.ReadDir(store.Root()); err != nil {
		return nil, err
	}
	profile := store.Snapshot().Profile
	if contains(profile.SelectedSkillIDs, skillID) && contains(profile.EligibleTargetIDs, targetID) {
		if _, err := os.Lstat(s.SkillDir(skill)); !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	target, ok := s.Target(targetID)
	if !ok {
		target = Target{ID: targetID, Path: filepath.Dir(record.LinkPath)}
	}
	return []Result{s.uninstallRecord(store, skill, target, record)}, nil
}
