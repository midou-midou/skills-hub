package skills

import (
	"context"
	"errors"
	"slices"
	"time"

	"skills-hub/internal/platform"
)

const (
	DefaultLocalSyncIntervalMinutes = 15
	LocalSyncInterval               = DefaultLocalSyncIntervalMinutes * time.Minute
)

// LocalSyncIntervalMinutes returns the configured local sync interval in minutes.
func (s *Service) LocalSyncIntervalMinutes() int {
	p := s.Profile()
	if p.LocalSyncIntervalMinutes >= 1 {
		return p.LocalSyncIntervalMinutes
	}
	return DefaultLocalSyncIntervalMinutes
}

// SetLocalSyncInterval persists the periodic local sync check interval in minutes.
func (s *Service) SetLocalSyncInterval(minutes int) error {
	if minutes < 1 || minutes > int((1<<63-1)/time.Minute) {
		return errors.New("本地同步间隔必须是有效的正整数分钟")
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return err
	}
	return store.Update(func(state *State) error {
		state.Profile.LocalSyncIntervalMinutes = minutes
		return nil
	})
}

// RunBackground watches the active source and runs periodic link reconciliation.
func (s *Service) RunBackground(ctx context.Context, notify func()) {
	ctx, cancel := context.WithCancel(ctx)
	remoteDone := make(chan struct{})
	go func() {
		defer close(remoteDone)
		s.runRemoteChecks(ctx, notify)
	}()
	defer func() {
		cancel()
		<-remoteDone
	}()
	sourceChecks := time.NewTicker(2 * time.Second)
	defer sourceChecks.Stop()
	currentInterval := time.Duration(s.LocalSyncIntervalMinutes()) * time.Minute
	syncChecks := time.NewTicker(currentInterval)
	defer syncChecks.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-sourceChecks.C:
			if next := time.Duration(s.LocalSyncIntervalMinutes()) * time.Minute; next != currentInterval {
				currentInterval = next
				syncChecks.Reset(currentInterval)
			}
			if s.runBackgroundCycle(false) && notify != nil {
				notify()
			}
		case <-syncChecks.C:
			if s.runBackgroundCycle(true) && notify != nil {
				notify()
			}
		}
	}
}

func (s *Service) runBackgroundCycle(periodic bool) bool {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil || store.Recovered {
		return false
	}
	before := store.Snapshot()
	if periodic && len(before.Profile.EligibleTargetIDs) == 0 {
		return false
	}
	if !periodic {
		changed, err := sourceMembershipChanged(store)
		if err != nil {
			return recordSourceResults(store, []Result{{Action: "refresh", Path: store.Root(), Status: StatusSourceUnavailable, Message: err.Error()}})
		}
		if !changed {
			return false
		}
	}
	auth := s.Authorizer()
	s.SetAuthorizer(platform.BackgroundAuthorizer{})
	defer s.SetAuthorizer(auth)
	results, err := s.refreshRepo()
	if periodic && err == nil {
		var syncResults []Result
		syncResults, err = s.reconcileLinks(store)
		results = append(results, syncResults...)
	}
	if errors.Is(err, ErrNoRepoSource) {
		return false
	}
	if err != nil {
		results = append(results, Result{Action: "background", Path: store.Root(), Status: statusFor(err), Message: err.Error()})
	}
	if !periodic {
		return recordSourceResults(store, results)
	}
	_ = store.Update(func(state *State) error {
		state.Profile.LastBackgroundSync = time.Now().UTC()
		state.Profile.LastBackgroundResults = results
		return nil
	})
	return true
}

func recordSourceResults(store *Store, results []Result) bool {
	if slices.Equal(store.Snapshot().Profile.LastSourceResults, results) {
		return false
	}
	return store.Update(func(state *State) error {
		state.Profile.LastSourceResults = results
		return nil
	}) == nil
}
