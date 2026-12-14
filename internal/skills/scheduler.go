package skills

import (
	"context"
	"errors"
	"slices"
	"time"

	"skills-hub/internal/platform"
)

const LocalSyncInterval = 15 * time.Minute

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
	syncChecks := time.NewTicker(LocalSyncInterval)
	defer syncChecks.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-sourceChecks.C:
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
