package skills

import (
	"context"
	"errors"
	"time"

	"skills-hub/internal/vcs"
)

func (s *Service) SetRemoteCheckInterval(minutes int) error {
	if minutes < 1 || minutes > int((1<<63-1)/time.Minute) {
		return errors.New("远端检查间隔必须是有效的正整数分钟")
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return err
	}
	return store.Update(func(state *State) error {
		state.Profile.RemoteCheckIntervalMinutes = minutes
		return nil
	})
}

func (s *Service) initRepository(store *Store) {
	repo := vcs.Detect(store.Root())
	_ = store.Update(func(state *State) error {
		profile := &state.Profile
		if profile.RepoType != repo.Kind || profile.RepoRoot != repo.Root {
			profile.RemoteStatus = RemoteRepoStatus{}
		}
		profile.RepoType, profile.RepoRoot = repo.Kind, repo.Root
		if repo.Kind == vcs.Plain {
			profile.RemoteStatus.State = RemoteNotApplicable
		}
		return nil
	})
}

// RepoVCSStatus returns the working tree status output for a Git or SVN repository.
func (s *Service) RepoVCSStatus(ctx context.Context) (vcs.Kind, string, error) {
	store, err := s.Store()
	if err != nil {
		return vcs.Plain, "", err
	}
	repo := vcs.Detect(store.Root())
	if repo.Kind == vcs.Plain {
		return vcs.Plain, "", nil
	}
	out, err := repo.Status(ctx)
	return repo.Kind, out, err
}

// CheckRemote performs a read-only check and discards results for a switched source.
func (s *Service) CheckRemote(ctx context.Context) error {
	s.remoteMu.Lock()
	defer s.remoteMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return err
	}
	profile := store.Snapshot().Profile
	if profile.RepoType != vcs.Git && profile.RepoType != vcs.SVN {
		return nil
	}
	repo := vcs.Repository{Kind: profile.RepoType, Root: profile.RepoRoot}
	ctx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	if s.store != store {
		s.mu.Unlock()
		cancel()
		return nil
	}
	s.remoteCancel = cancel
	s.mu.Unlock()
	defer func() {
		cancel()
		s.mu.Lock()
		s.remoteCancel = nil
		s.mu.Unlock()
	}()
	changed, checkErr := repo.Check(ctx)
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	active, err := s.Store()
	if err != nil || active != store || ctx.Err() != nil {
		return ctx.Err()
	}
	err = store.Update(func(state *State) error {
		status := &state.Profile.RemoteStatus
		status.CheckedAt = time.Now().UTC()
		status.State = RemoteUpToDate
		status.ErrorCode, status.Message = "", ""
		if changed {
			status.State = RemoteUpdatesAvailable
		}
		setRemoteError(status, checkErr)
		return nil
	})
	return errors.Join(err, checkErr)
}

// UpdateRemote updates only in response to an explicit user action.
func (s *Service) UpdateRemote(ctx context.Context) ([]Result, error) {
	s.remoteMu.Lock()
	defer s.remoteMu.Unlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return nil, err
	}
	profile := store.Snapshot().Profile
	repo := vcs.Repository{Kind: profile.RepoType, Root: profile.RepoRoot}
	updateErr := repo.Update(ctx)
	err = store.Update(func(state *State) error {
		status := &state.Profile.RemoteStatus
		status.ErrorCode, status.Message = "", ""
		if updateErr == nil {
			status.CheckedAt = time.Now().UTC()
			status.UpdatedAt = status.CheckedAt
			status.State = RemoteUpToDate
		}
		setRemoteError(status, updateErr)
		return nil
	})
	if err != nil || updateErr != nil {
		return nil, errors.Join(err, updateErr)
	}
	return s.refreshRepo()
}

func setRemoteError(status *RemoteRepoStatus, err error) {
	if err == nil {
		return
	}
	status.State, status.Message = RemoteError, err.Error()
	var failure *vcs.Error
	if errors.As(err, &failure) {
		status.ErrorCode = failure.Code
	}
}

func (s *Service) runRemoteChecks(ctx context.Context, notify func()) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			profile := s.Profile()
			if (profile.RepoType == vcs.Git || profile.RepoType == vcs.SVN) &&
				now.Sub(profile.RemoteStatus.CheckedAt) >= time.Duration(profile.RemoteCheckIntervalMinutes)*time.Minute {
				_ = s.CheckRemote(ctx)
				if notify != nil && ctx.Err() == nil {
					notify()
				}
			}
		}
	}
}
