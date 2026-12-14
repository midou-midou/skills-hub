package skills

import (
	"os"
	"path/filepath"
	"slices"
	"time"

	"skills-hub/internal/platform"
)

// Rename changes a skill's directory and display name while keeping its stable
// ID, then rebinds managed links. Failures are reported per target.
func (s *Service) Rename(skillID, newName string, _ bool) []Result {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return []Result{{Action: "rename", SkillID: skillID, Status: StatusFailed, Message: err.Error()}}
	}
	skill, ok := s.Skill(skillID)
	if !ok {
		return []Result{{Action: "rename", SkillID: skillID, Status: StatusSourceUnavailable, Message: "Skill 记录不存在"}}
	}
	if err := ValidateName(newName); err != nil {
		return []Result{{Action: "rename", SkillID: skillID, SkillName: skill.Name, Status: StatusFailed, Message: err.Error()}}
	}
	if newName == skill.Name {
		return []Result{{Action: "rename", SkillID: skillID, SkillName: skill.Name, Status: StatusUnchanged, Message: "名称未变化"}}
	}
	if other, exists := s.SkillByName(newName); exists && other.ID != skill.ID {
		return []Result{{Action: "rename", SkillID: skillID, SkillName: skill.Name, Status: StatusConflict, Message: "已有同名 Skill：" + newName, Recovery: "选择其他名称"}}
	}
	oldDir := s.SkillDir(skill)
	newDir := filepath.Join(store.Root(), newName)
	if err := platform.EnsureWritable(store.Root(), newDir); err != nil {
		return []Result{{Action: "rename", SkillID: skillID, SkillName: skill.Name, Path: newDir, Status: StatusFailed, Message: err.Error()}}
	}
	kind, err := platform.StatKind(newDir)
	if err != nil {
		return []Result{{Action: "rename", SkillID: skillID, SkillName: skill.Name, Path: newDir, Status: StatusFailed, Message: err.Error()}}
	}
	if kind != platform.KindMissing {
		return []Result{{Action: "rename", SkillID: skillID, SkillName: skill.Name, Path: newDir, Status: StatusConflict, Message: "目标名称已被占用", Recovery: "选择其他名称"}}
	}
	if err := os.Rename(oldDir, newDir); err != nil {
		return []Result{{Action: "rename", SkillID: skillID, SkillName: skill.Name, Path: oldDir, Status: statusFor(err), Message: err.Error()}}
	}
	results := []Result{{Action: "rename", SkillID: skillID, SkillName: newName, Path: newDir, Status: StatusOK, Message: "已改名"}}

	marker := filepath.Join(newDir, SkillFileName)
	if data, err := os.ReadFile(marker); err == nil {
		_, _, body := ParseFrontmatter(string(data))
		if err := s.writeFile(marker, []byte(FormatFrontmatter(newName, skill.Description, body)), store.Root(), "更新 Skill 名称"); err != nil {
			results = append(results, Result{Action: "rename", SkillID: skillID, SkillName: newName, Path: marker, Status: statusFor(err), Message: "SKILL.md 名称未更新：" + err.Error()})
		}
	}

	updated := map[string]Installation{}
	for _, record := range s.Installations(skillID) {
		target, exists := s.Target(record.TargetID)
		if !exists {
			results = append(results, Result{
				Action: "rename", SkillID: skillID, SkillName: newName, TargetID: record.TargetID,
				TargetPath: record.LinkPath, Path: record.LinkPath, Status: StatusConflict,
				Message: "目标目录已从配置移除", Recovery: "重新添加目标或卸载该记录",
			})
			continue
		}
		newLink := target.LinkPath(newName)
		result := Result{Action: "rename", SkillID: skillID, SkillName: newName, TargetID: record.TargetID, TargetPath: newLink, Path: newLink}
		info, err := platform.InspectLink(record.LinkPath)
		if err != nil {
			result.Status = StatusFailed
			result.Message = err.Error()
			results = append(results, result)
			continue
		}
		switch info.State {
		case platform.LinkHealthy, platform.LinkBroken:
			if !platform.SamePath(info.Resolved, record.ExpectedTarget) {
				result.Status = StatusConflict
				result.Message = "链接已指向其他位置"
				results = append(results, result)
				continue
			}
		case platform.LinkMissing:
		default:
			result.Status = StatusConflict
			result.Message = "目标已不是受管链接"
			results = append(results, result)
			continue
		}
		if !platform.SamePath(newLink, record.LinkPath) {
			kind, err := platform.StatKind(newLink)
			if err != nil || kind != platform.KindMissing {
				result.Status = StatusConflict
				result.Message = "新目标路径不可用"
				results = append(results, result)
				continue
			}
		}
		if info.State != platform.LinkMissing {
			if err := s.removeLinkWithAuth(record.LinkPath, store.Root()); err != nil {
				result.Status = statusFor(err)
				result.Message = err.Error()
				results = append(results, result)
				continue
			}
		}
		if err := s.createLinkWithAuth(newLink, newDir, store.Root()); err != nil {
			result.Status = statusFor(err)
			result.Message = err.Error()
			result.Recovery = "改名后重试安装"
			results = append(results, result)
			continue
		}
		if ok, _, err := platform.VerifyLink(newLink, newDir); err != nil || !ok {
			result.Status = StatusFailed
			result.Message = "新链接核验失败"
			result.Recovery = "改名后重试安装"
			results = append(results, result)
			continue
		}
		result.Status = StatusOK
		result.Message = "链接已更新"
		results = append(results, result)
		updated[record.TargetID] = Installation{
			SkillID: skillID, TargetID: record.TargetID, Agent: record.Agent, Scope: record.Scope,
			LinkPath: newLink, ExpectedTarget: newDir, VerifiedRevision: record.VerifiedRevision,
			State: InstallHealthy, LastResult: "renamed",
		}
	}

	err = store.Update(func(st *State) error {
		for i := range st.Skills {
			if st.Skills[i].ID == skillID {
				st.Skills[i].Name = newName
				st.Skills[i].RelativePath = newName
				st.Skills[i].Source = newDir
			}
		}
		for i := range st.Installations {
			record := st.Installations[i]
			if record.SkillID != skillID {
				continue
			}
			if replacement, ok := updated[record.TargetID]; ok {
				replacement.UpdatedAt = time.Now().UTC()
				st.Installations[i] = replacement
			}
		}
		return nil
	})
	if err != nil {
		results = append(results, Result{Action: "rename", SkillID: skillID, SkillName: newName, Path: newDir, Status: StatusRecordFailure, Message: err.Error(), Recovery: "检查并重新同步安装目标"})
		return results
	}
	return results
}

// Delete removes managed links first, then the skill's records and source.
// A failed link removal keeps the source and its recovery information.
func (s *Service) Delete(skillID string) []Result {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return []Result{{Action: "delete", SkillID: skillID, Status: StatusFailed, Message: err.Error()}}
	}
	skill, ok := s.Skill(skillID)
	if !ok {
		return []Result{{Action: "delete", SkillID: skillID, Status: StatusSourceUnavailable, Message: "Skill 记录不存在"}}
	}
	dir := s.SkillDir(skill)
	op := Operation{ID: operationID("delete"), Action: "delete", SkillID: skillID, Path: dir, Stage: StagePrepared}
	if err := store.BeginOperation(op); err != nil {
		return []Result{{Action: "delete", SkillID: skillID, SkillName: skill.Name, Path: dir, Status: StatusRecordFailure, Message: err.Error()}}
	}
	var results []Result
	linkFailed := false
	for _, record := range s.Installations(skillID) {
		target, exists := s.Target(record.TargetID)
		if !exists {
			linkFailed = true
			results = append(results, Result{
				Action: "delete", SkillID: skillID, SkillName: skill.Name, TargetID: record.TargetID,
				TargetPath: record.LinkPath, Path: record.LinkPath, Status: StatusConflict,
				Message: "目标目录已从配置移除", Recovery: "先恢复目标配置再删除",
			})
			continue
		}
		result := s.uninstallRecord(store, skill, target, record)
		result.Action = "delete"
		results = append(results, result)
		if !result.Status.Success() {
			linkFailed = true
		}
	}
	if linkFailed {
		_ = store.FailOperation(op.ID, "managed links could not all be removed")
		results = append(results, Result{Action: "delete", SkillID: skillID, SkillName: skill.Name, Path: dir, Status: StatusRetry, Message: "受管链接未全部解除，源内容已保留", Recovery: "修正失败目标后重试删除"})
		return results
	}
	if err := store.Update(func(st *State) error {
		kept := st.Skills[:0]
		for _, item := range st.Skills {
			if item.ID != skillID {
				kept = append(kept, item)
			}
		}
		st.Skills = kept
		st.Profile.SelectedSkillIDs = slices.DeleteFunc(st.Profile.SelectedSkillIDs, func(id string) bool { return id == skillID })
		versions := st.Versions[:0]
		for _, version := range st.Versions {
			if version.SkillID != skillID {
				versions = append(versions, version)
			}
		}
		st.Versions = versions
		return nil
	}); err != nil {
		_ = store.FailOperation(op.ID, err.Error())
		results = append(results, Result{Action: "delete", SkillID: skillID, SkillName: skill.Name, Path: dir, Status: StatusRecordFailure, Message: err.Error(), Recovery: "重试删除；源内容已保留"})
		return results
	}
	if err := platform.EnsureWithin(store.Root(), dir); err != nil {
		_ = store.FailOperation(op.ID, err.Error())
		results = append(results, Result{Action: "delete", SkillID: skillID, SkillName: skill.Name, Path: dir, Status: StatusFailed, Message: err.Error()})
		return results
	}
	kind, err := platform.StatKind(dir)
	if err != nil {
		_ = store.FailOperation(op.ID, err.Error())
		results = append(results, Result{Action: "delete", SkillID: skillID, SkillName: skill.Name, Path: dir, Status: StatusFailed, Message: err.Error()})
		return results
	}
	if kind != platform.KindMissing {
		if kind != platform.KindDir {
			_ = store.FailOperation(op.ID, "source is not a plain directory")
			results = append(results, Result{Action: "delete", SkillID: skillID, SkillName: skill.Name, Path: dir, Status: StatusConflict, Message: "源不是普通目录，拒绝删除", Recovery: "手动检查该路径"})
			return results
		}
		if err := os.RemoveAll(dir); err != nil {
			_ = store.FailOperation(op.ID, err.Error())
			results = append(results, Result{Action: "delete", SkillID: skillID, SkillName: skill.Name, Path: dir, Status: statusFor(err), Message: err.Error(), Recovery: "修正权限后重试删除"})
			return results
		}
	}
	_ = store.FinishOperation(op.ID)
	results = append(results, Result{Action: "delete", SkillID: skillID, SkillName: skill.Name, Path: dir, Status: StatusOK, Message: "已删除源内容与记录"})
	return results
}
