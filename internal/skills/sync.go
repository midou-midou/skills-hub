package skills

import (
	"fmt"
	"time"

	"skills-hub/internal/platform"
)

// SyncOptions selects what to check and sync.
type SyncOptions struct {
	SkillIDs  []string
	TargetIDs []string
	Replace   bool
}

// SyncResult reports one skill's version and per-target outcomes.
type SyncResult struct {
	SkillID   string
	SkillName string
	Status    Status
	State     string
	Changed   bool
	Revision  uint64
	MD5       string
	SyncedAt  *time.Time
	Targets   []Result
	Message   string
}

// Sync verifies content before and after repairing managed links, advances the
// content revision only for confirmed changes and records the full sync time
// only when every selected target succeeded and the record was published.
func (s *Service) Sync(opts SyncOptions) []SyncResult {
	return s.sync(opts, false)
}

// SyncSelection restricts desktop sync to the current source selection.
func (s *Service) SyncSelection(opts SyncOptions) []SyncResult {
	return s.sync(opts, true)
}

func (s *Service) sync(opts SyncOptions, selectionOnly bool) []SyncResult {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return []SyncResult{{Status: StatusFailed, Message: err.Error()}}
	}
	var results []SyncResult
	selected := s.selectedSkills(opts.SkillIDs)
	if selectionOnly {
		profile := store.Snapshot().Profile
		filtered := selected[:0]
		for _, skill := range selected {
			if contains(profile.SelectedSkillIDs, skill.ID) {
				filtered = append(filtered, skill)
			}
		}
		selected = filtered
	}
	for index, skill := range selected {
		results = append(results, s.syncOne(store, skill, opts, selectionOnly))
		s.reportProgress(index+1, len(selected), skill.Name)
	}
	return results
}

func (s *Service) syncOne(store *Store, skill Skill, opts SyncOptions, selectionOnly bool) SyncResult {
	result := SyncResult{SkillID: skill.ID, SkillName: skill.Name, State: SyncPending}
	skillDir := s.SkillDir(skill)
	before, err := DigestDir(skillDir)
	if err != nil {
		result.Status = StatusSourceUnavailable
		result.State = SyncNeedsRecovery
		result.Message = err.Error()
		return result
	}
	version, hasVersion := s.Version(skill.ID)
	result.Changed = !hasVersion || version.MD5 != before.MD5

	allOK := true
	profile := store.Snapshot().Profile
	for _, record := range s.Installations(skill.ID) {
		if profile.SelectionSaved && (!contains(profile.SelectedSkillIDs, skill.ID) || !contains(profile.EligibleTargetIDs, record.TargetID)) {
			continue
		}
		if len(opts.TargetIDs) > 0 && !contains(opts.TargetIDs, record.TargetID) {
			continue
		}
		target, ok := s.Target(record.TargetID)
		if !ok {
			allOK = false
			result.Targets = append(result.Targets, Result{
				Action: "sync", SkillID: skill.ID, SkillName: skill.Name, TargetID: record.TargetID,
				TargetPath: record.LinkPath, Path: record.LinkPath, Status: StatusConflict,
				Message: "目标目录已从配置移除", Recovery: "重新添加目标或卸载该记录",
			})
			continue
		}
		info, err := platform.InspectLink(record.LinkPath)
		if err != nil {
			allOK = false
			result.Targets = append(result.Targets, Result{
				Action: "sync", SkillID: skill.ID, SkillName: skill.Name, TargetID: target.ID,
				TargetPath: record.LinkPath, Path: record.LinkPath, Status: StatusFailed, Message: err.Error(),
			})
			continue
		}
		if info.State == platform.LinkHealthy && platform.SamePath(info.Resolved, skillDir) {
			result.Targets = append(result.Targets, Result{
				Action: "sync", SkillID: skill.ID, SkillName: skill.Name, TargetID: target.ID,
				TargetPath: record.LinkPath, Path: record.LinkPath, Status: StatusUnchanged, Message: "链接已核验",
			})
			continue
		}
		managed := s.ownsTarget(skill, target, info, skillDir)
		if !managed && info.State != platform.LinkMissing {
			allOK = false
			result.Targets = append(result.Targets, Result{
				Action: "sync", SkillID: skill.ID, SkillName: skill.Name, TargetID: target.ID,
				TargetPath: record.LinkPath, Path: record.LinkPath, Status: StatusConflict,
				Message: "链接归属核验失败", Recovery: "重新安装以更新受管链接",
			})
			continue
		}
		install := s.installOne(store, skill, skillDir, target, record.LinkPath, opts.Replace)
		install.Action = "sync"
		result.Targets = append(result.Targets, install)
		if !install.Status.Success() {
			allOK = false
		}
	}

	if selectionOnly {
		for _, target := range s.Targets() {
			if !contains(profile.EligibleTargetIDs, target.ID) ||
				(len(opts.TargetIDs) > 0 && !contains(opts.TargetIDs, target.ID)) {
				continue
			}
			if _, exists := s.installation(skill.ID, target.ID); exists {
				continue
			}
			install := s.installOne(store, skill, skillDir, target, target.LinkPath(skill.Name), false)
			install.Action = "sync"
			result.Targets = append(result.Targets, install)
			allOK = allOK && install.Status.Success()
		}
	}

	after, err := DigestDir(skillDir)
	if err != nil {
		result.Status = StatusSourceUnavailable
		result.State = SyncNeedsRecovery
		result.Message = err.Error()
		return result
	}
	if after.MD5 != before.MD5 {
		result.Status = StatusRetry
		result.State = SyncNeedsRecovery
		result.Message = "同步过程中内容发生变化，请重试"
		result.MD5 = after.MD5
		return result
	}

	now := time.Now().UTC()
	revision := uint64(0)
	changed := result.Changed
	err = store.Update(func(st *State) error {
		var changedNow bool
		revision, changedNow = applyVersion(st, skill.ID, after)
		changed = changedNow
		for i := range st.Versions {
			if st.Versions[i].SkillID != skill.ID {
				continue
			}
			if allOK {
				synced := now
				st.Versions[i].SyncedAt = &synced
			}
			for j := range st.Installations {
				if st.Installations[j].SkillID != skill.ID || st.Installations[j].State != InstallHealthy {
					continue
				}
				if len(opts.TargetIDs) > 0 && !contains(opts.TargetIDs, st.Installations[j].TargetID) {
					continue
				}
				value := revision
				st.Installations[j].VerifiedRevision = &value
			}
			break
		}
		return nil
	})
	if err != nil {
		result.Status = StatusRecordFailure
		result.Message = fmt.Sprintf("版本记录写入失败：%v", err)
		return result
	}
	result.Revision = revision
	result.MD5 = after.MD5
	result.Changed = changed
	if version, ok := s.Version(skill.ID); ok {
		result.SyncedAt = version.SyncedAt
	}
	switch {
	case !allOK:
		result.Status = StatusRetry
		result.State = SyncNeedsRecovery
		result.Message = "部分目标未成功，完整同步时间未推进"
	case changed:
		result.Status = StatusOK
		result.State = SyncSynced
		result.Message = "已同步"
	default:
		result.Status = StatusUnchanged
		result.State = SyncSynced
		result.Message = "内容无变化，链接已核验"
	}
	return result
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
