package skills

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"skills-hub/internal/platform"
)

// CheckResult is the content state of one skill before syncing.
type CheckResult struct {
	SkillID   string
	SkillName string
	Status    Status
	State     string
	Changed   bool
	Versioned bool
	Revision  uint64
	MD5       string
	SyncedAt  *time.Time
	Targets   []Result
	Message   string
}

// Check compares every selected skill's current content to its version record
// and reports managed link health. It never writes content versions.
func (s *Service) Check(skillIDs, targetIDs []string) []CheckResult {
	skills := s.selectedSkills(skillIDs)
	var results []CheckResult
	for _, skill := range skills {
		result := CheckResult{SkillID: skill.ID, SkillName: skill.Name}
		dir := s.SkillDir(skill)
		snapshot, err := DigestDir(dir)
		if err != nil {
			result.Status = StatusSourceUnavailable
			result.State = SyncNeedsRecovery
			result.Message = err.Error()
			results = append(results, result)
			continue
		}
		result.MD5 = snapshot.MD5
		version, ok := s.Version(skill.ID)
		result.Versioned = ok
		switch {
		case !ok:
			result.State = SyncUnsynced
			result.Changed = true
			result.Message = "尚未记录内容版本"
		case version.MD5 != snapshot.MD5:
			result.State = SyncPending
			result.Changed = true
			result.Revision = version.Revision
			result.Message = "内容已变化，待同步"
		default:
			result.State = SyncSynced
			result.Revision = version.Revision
			result.SyncedAt = version.SyncedAt
			result.Message = "内容与记录一致"
		}
		result.Status = StatusOK
		if result.Changed {
			result.Status = StatusRetry
		}
		result.Targets = s.checkSkillLinks(skill, targetIDs)
		results = append(results, result)
	}
	return results
}

// CheckLinks verifies managed links and persists their observed state.
func (s *Service) CheckLinks(skillIDs, targetIDs []string) []Result {
	var results []Result
	for _, skill := range s.selectedSkills(skillIDs) {
		results = append(results, s.checkSkillLinks(skill, targetIDs)...)
	}
	return results
}

func (s *Service) checkSkillLinks(skill Skill, targetIDs []string) []Result {
	store, err := s.Store()
	if err != nil {
		return nil
	}
	wanted := map[string]bool{}
	for _, id := range targetIDs {
		wanted[id] = true
	}
	skillDir := s.SkillDir(skill)
	var results []Result
	type update struct {
		skillID, targetID, state, last string
	}
	var updates []update
	for _, record := range store.Snapshot().Installations {
		if record.SkillID != skill.ID {
			continue
		}
		if len(wanted) > 0 && !wanted[record.TargetID] {
			continue
		}
		info, err := platform.InspectLink(record.LinkPath)
		result := Result{
			Action: "check", SkillID: skill.ID, SkillName: skill.Name,
			TargetID: record.TargetID, TargetPath: record.LinkPath, Path: record.LinkPath,
		}
		switch {
		case err != nil:
			result.Status = StatusFailed
			result.Message = err.Error()
		case info.State == platform.LinkHealthy && platform.SamePath(info.Resolved, record.ExpectedTarget):
			result.Status = StatusUnchanged
			result.Message = "链接正常"
			updates = append(updates, update{skill.ID, record.TargetID, InstallHealthy, "verified"})
		case info.State == platform.LinkMissing:
			result.Status = StatusBrokenLink
			result.Message = "受管链接缺失"
			result.Recovery = "重试安装以重建链接"
			updates = append(updates, update{skill.ID, record.TargetID, InstallMissing, "missing"})
		case info.State == platform.LinkBroken:
			result.Status = StatusBrokenLink
			result.Message = "受管链接已断开"
			result.Recovery = "重试安装以重建链接"
			updates = append(updates, update{skill.ID, record.TargetID, InstallBroken, "broken"})
		default:
			result.Status = StatusConflict
			result.Message = "目标已不是受管链接：" + string(info.State)
			result.Recovery = "检查目标后重新安装"
			updates = append(updates, update{skill.ID, record.TargetID, InstallConflict, string(info.State)})
		}
		if result.Status == StatusUnchanged && !platform.SamePath(record.ExpectedTarget, skillDir) {
			result.Status = StatusConflict
			result.Message = "链接指向旧位置"
			result.Recovery = "重新安装以更新链接"
		}
		results = append(results, result)
	}
	if len(updates) > 0 {
		_ = store.Update(func(st *State) error {
			for i := range st.Installations {
				for _, item := range updates {
					if st.Installations[i].SkillID == item.skillID && st.Installations[i].TargetID == item.targetID {
						st.Installations[i].State = item.state
						st.Installations[i].LastResult = item.last
						st.Installations[i].UpdatedAt = time.Now().UTC()
					}
				}
			}
			return nil
		})
	}
	return results
}

// RenderedRevision is the version that would be recorded if content were
// synced now.
func RenderedRevision(version *Version, changed bool) uint64 {
	if version == nil {
		return 1
	}
	if changed {
		return version.Revision + 1
	}
	return version.Revision
}

// applyVersion updates the content version in a state copy.
func applyVersion(st *State, skillID string, snapshot Snapshot) (uint64, bool) {
	changed := true
	for i := range st.Versions {
		if st.Versions[i].SkillID != skillID {
			continue
		}
		if st.Versions[i].MD5 == snapshot.MD5 {
			changed = false
			st.Versions[i].Files = snapshot.Files
			return st.Versions[i].Revision, false
		}
		st.Versions[i].Revision++
		st.Versions[i].MD5 = snapshot.MD5
		st.Versions[i].Files = snapshot.Files
		return st.Versions[i].Revision, true
	}
	st.Versions = append(st.Versions, Version{
		SkillID: skillID, Revision: 1, MD5: snapshot.MD5, Files: snapshot.Files,
	})
	return 1, changed
}

// Rebuild recreates skills and versions from the content on disk. Installation
// ownership is rebuilt only from links that resolve into the sync root, and
// only after the user confirms.
func (s *Service) Rebuild(confirm bool) ([]Result, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if !confirm {
		return nil, ErrRecoveryRequired
	}
	store, err := s.Store()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(store.Root())
	if err != nil {
		return nil, err
	}
	var results []Result
	var skills []Skill
	versions := map[string]Snapshot{}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dir := filepath.Join(store.Root(), entry.Name())
		if err := ValidateSkillDir(dir); err != nil {
			results = append(results, Result{Action: "rebuild", Path: dir, Status: StatusFailed, Message: err.Error()})
			continue
		}
		metaName, description, _, _ := ReadSkillMetadata(dir)
		name := entry.Name()
		if metaName != "" && ValidateName(metaName) == nil {
			name = metaName
		}
		skill := Skill{
			ID: SkillID(dir), Name: name, Description: description, Source: dir,
			RelativePath: entry.Name(), CreatedAt: time.Now().UTC(),
		}
		skills = append(skills, skill)
		snapshot, err := DigestDir(dir)
		if err != nil {
			results = append(results, Result{Action: "rebuild", SkillName: name, Path: dir, Status: StatusFailed, Message: err.Error()})
			continue
		}
		versions[skill.ID] = snapshot
		results = append(results, Result{Action: "rebuild", SkillID: skill.ID, SkillName: name, Path: dir, Status: StatusOK, Message: "已从现存内容重建"})
	}
	var installations []Installation
	for _, target := range s.Targets() {
		found, err := os.ReadDir(target.Path)
		if err != nil {
			continue
		}
		for _, entry := range found {
			linkPath := filepath.Join(target.Path, entry.Name())
			info, err := platform.InspectLink(linkPath)
			if err != nil || info.State != platform.LinkHealthy {
				continue
			}
			if info.Resolved == "" || !platform.Within(store.Root(), info.Resolved) {
				continue
			}
			skill, ok := skillForDir(store.Root(), skills, info.Resolved)
			if !ok {
				continue
			}
			installations = append(installations, Installation{
				SkillID: skill.ID, TargetID: target.ID, Agent: target.Agent, Scope: target.Scope,
				LinkPath: linkPath, ExpectedTarget: info.Resolved, State: InstallHealthy,
				LastResult: "rebuilt", UpdatedAt: time.Now().UTC(),
			})
		}
	}
	err = store.Update(func(st *State) error {
		st.Skills = skills
		st.Versions = nil
		for skillID, snapshot := range versions {
			st.Versions = append(st.Versions, Version{SkillID: skillID, Revision: 1, MD5: snapshot.MD5, Files: snapshot.Files})
		}
		sort.Slice(st.Versions, func(i, j int) bool { return st.Versions[i].SkillID < st.Versions[j].SkillID })
		st.Installations = installations
		st.Operations = nil
		return nil
	})
	if err != nil {
		return results, err
	}
	return results, nil
}

func skillForDir(root string, skills []Skill, dir string) (Skill, bool) {
	for _, skill := range skills {
		if platform.SamePath(filepath.Join(root, filepath.FromSlash(skill.RelativePath)), dir) {
			return skill, true
		}
	}
	return Skill{}, false
}

// RecoverPending completes or rolls back operations interrupted by a crash or
// a failed record write. It never removes a target that is not a link.
func (s *Service) RecoverPending() []Result {
	store, err := s.Store()
	if err != nil {
		return nil
	}
	var results []Result
	for _, op := range store.PendingOperations() {
		result := Result{Action: "recover", SkillID: op.SkillID, TargetID: op.TargetID, Path: op.Path, TargetPath: op.Path}
		switch op.Action {
		case "install":
			record, found := s.installation(op.SkillID, op.TargetID)
			info, _ := platform.InspectLink(op.Path)
			committed := found && info.State == platform.LinkHealthy && platform.SamePath(info.Resolved, record.ExpectedTarget)
			if committed {
				_ = store.FinishOperation(op.ID)
				result.Status = StatusOK
				result.Message = "中断的安装已提交，原目标备份保留"
				result.BackupPath = op.BackupPath
				results = append(results, result)
				continue
			}
			if op.BackupPath != "" {
				if err := s.restoreAfterFailure(info, op.Path, op.SourcePath, op.BackupPath); err != nil {
					result.Status = StatusNeedsRecovery
					result.Message = err.Error()
					result.BackupPath = op.BackupPath
					result.Recovery = "手动恢复备份后重试"
					results = append(results, result)
					continue
				}
			} else if info.State == platform.LinkHealthy || info.State == platform.LinkBroken {
				_ = platform.RemoveDirLink(op.Path)
			}
			_ = store.FinishOperation(op.ID)
			result.Status = StatusRetry
			result.Message = "已恢复中断的安装"
			results = append(results, result)
		case "uninstall":
			record, found := s.installation(op.SkillID, op.TargetID)
			info, _ := platform.InspectLink(op.Path)
			if !found {
				_ = store.FinishOperation(op.ID)
				result.Status = StatusOK
				result.Message = "中断的卸载已完成"
				results = append(results, result)
				continue
			}
			if info.State == platform.LinkMissing {
				if err := s.createLinkWithAuth(op.Path, record.ExpectedTarget, store.Root()); err != nil {
					result.Status = StatusNeedsRecovery
					result.Message = err.Error()
					results = append(results, result)
					continue
				}
			}
			_ = store.FinishOperation(op.ID)
			result.Status = StatusRetry
			result.Message = "已恢复中断的卸载"
			results = append(results, result)
		default:
			result.Status = StatusRetry
			result.Message = "未知操作，保留记录"
			results = append(results, result)
		}
	}
	return results
}

// Recovery reports whether the version file was damaged and where it was kept.
func (s *Service) Recovery() (bool, string) {
	store, err := s.Store()
	if err != nil {
		return false, ""
	}
	return store.Recovered, store.CorruptBackup
}
