package skills

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"skills-hub/internal/platform"
)

// MigrationSkill is one skill's move from the old to the new root.
type MigrationSkill struct {
	SkillID  string
	Name     string
	OldPath  string
	NewPath  string
	Conflict bool
	Message  string
}

// MigrationLink is one managed link affected by a root move.
type MigrationLink struct {
	SkillID     string
	TargetID    string
	LinkPath    string
	OldTarget   string
	NewTarget   string
	State       platform.LinkState
	NeedsRebind bool
	Conflict    bool
	Message     string
}

// MigrationPreview lists everything a root change will touch.
type MigrationPreview struct {
	OldRoot   string
	NewRoot   string
	Skills    []MigrationSkill
	Links     []MigrationLink
	Conflicts []string
}

// PreviewMigration checks the new root and describes affected links without
// changing anything.
func (s *Service) PreviewMigration(newRoot string) (MigrationPreview, error) {
	store, err := s.Store()
	if err != nil {
		return MigrationPreview{}, err
	}
	absolute, err := platform.CleanAbsolute(newRoot)
	if err != nil {
		return MigrationPreview{}, err
	}
	preview := MigrationPreview{OldRoot: store.Root(), NewRoot: absolute}
	if platform.SamePath(preview.OldRoot, absolute) {
		preview.Conflicts = append(preview.Conflicts, "新同步根与当前同步根相同")
		return preview, nil
	}
	if platform.Within(preview.OldRoot, absolute) || platform.Within(absolute, preview.OldRoot) {
		preview.Conflicts = append(preview.Conflicts, "新旧同步根不能互相嵌套")
	}
	config := s.Config()
	for _, dir := range config.Directories {
		if overlaps(absolute, dir.Path) {
			preview.Conflicts = append(preview.Conflicts, "同步根与目标重叠："+dir.Path)
		}
	}
	if info, err := os.Stat(absolute); err == nil {
		if !info.IsDir() {
			preview.Conflicts = append(preview.Conflicts, "新同步根不是目录")
		} else if entries, err := os.ReadDir(absolute); err == nil && len(entries) > 0 {
			preview.Conflicts = append(preview.Conflicts, "新同步根不是空目录，请选择一个空目录")
		}
	}
	state := store.Snapshot()
	for _, skill := range state.Skills {
		oldPath := filepath.Join(store.Root(), filepath.FromSlash(skill.RelativePath))
		newPath := filepath.Join(absolute, filepath.FromSlash(skill.RelativePath))
		item := MigrationSkill{SkillID: skill.ID, Name: skill.Name, OldPath: oldPath, NewPath: newPath}
		if kind, _ := platform.StatKind(oldPath); kind != platform.KindDir {
			item.Conflict = true
			item.Message = "源目录不可用"
		}
		preview.Skills = append(preview.Skills, item)
	}
	for _, record := range state.Installations {
		skill, ok := skillByID(state.Skills, record.SkillID)
		if !ok {
			continue
		}
		oldTarget := filepath.Join(store.Root(), filepath.FromSlash(skill.RelativePath))
		link := MigrationLink{
			SkillID: record.SkillID, TargetID: record.TargetID, LinkPath: record.LinkPath,
			OldTarget: oldTarget, NewTarget: filepath.Join(absolute, filepath.FromSlash(skill.RelativePath)),
			NeedsRebind: true,
		}
		info, err := platform.InspectLink(record.LinkPath)
		if err != nil {
			link.Conflict = true
			link.Message = err.Error()
		} else {
			link.State = info.State
			switch info.State {
			case platform.LinkHealthy:
				if !platform.SamePath(info.Resolved, record.ExpectedTarget) {
					link.Conflict = true
					link.Message = "链接指向其他位置"
				}
			case platform.LinkMissing, platform.LinkBroken:
			default:
				link.Conflict = true
				link.Message = "目标已不是受管链接"
			}
		}
		preview.Links = append(preview.Links, link)
	}
	return preview, nil
}

// Migrate copies skills to the new root, rebinds records and recreates links.
// The old root is never deleted, so a failed step leaves the previous content
// available.
func (s *Service) Migrate(newRoot string) []Result {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return []Result{{Action: "migrate", Status: StatusFailed, Message: err.Error()}}
	}
	preview, err := s.PreviewMigration(newRoot)
	if err != nil {
		return []Result{{Action: "migrate", Status: StatusFailed, Message: err.Error()}}
	}
	if len(preview.Conflicts) > 0 {
		return []Result{{
			Action: "migrate", Path: preview.NewRoot, Status: StatusConflict,
			Message: strings.Join(preview.Conflicts, "；"), Recovery: "选择空目录并确认不重叠后重试",
		}}
	}
	if err := s.authorize(platform.Request{
		Action: platform.ActionMigrate, Path: preview.NewRoot, Target: preview.OldRoot,
		Root: preview.OldRoot, Detail: "迁移同步根",
	}); err != nil {
		return []Result{{Action: "migrate", Path: preview.NewRoot, Status: statusFor(err), Message: err.Error()}}
	}
	if err := os.MkdirAll(preview.NewRoot, 0700); err != nil {
		return []Result{{Action: "migrate", Path: preview.NewRoot, Status: statusFor(err), Message: err.Error()}}
	}
	var results []Result
	copied := map[string]string{}
	for _, item := range preview.Skills {
		if item.Conflict {
			results = append(results, Result{Action: "migrate", SkillID: item.SkillID, SkillName: item.Name, Path: item.OldPath, Status: StatusSourceUnavailable, Message: item.Message})
			continue
		}
		if err := copyTree(item.OldPath, item.NewPath); err != nil {
			results = append(results, Result{Action: "migrate", SkillID: item.SkillID, SkillName: item.Name, Path: item.OldPath, Status: StatusFailed, Message: err.Error()})
			continue
		}
		copied[item.SkillID] = item.NewPath
		results = append(results, Result{Action: "migrate", SkillID: item.SkillID, SkillName: item.Name, Path: item.NewPath, Status: StatusOK, Message: "已复制到新同步根"})
	}
	state := store.Snapshot()
	successful := 0
	for _, result := range results {
		if result.Status.Success() {
			successful++
		}
	}
	if successful != len(preview.Skills) {
		results = append(results, Result{Action: "migrate", Path: preview.NewRoot, Status: StatusRetry, Message: "部分 Skill 未复制，配置未切换，旧同步根保持不变"})
		return results
	}

	newStore, err := OpenStore(preview.NewRoot)
	if err != nil {
		results = append(results, Result{Action: "migrate", Path: preview.NewRoot, Status: statusFor(err), Message: err.Error()})
		return results
	}
	now := time.Now().UTC()
	linkResults := make([]Result, 0, len(preview.Links))
	linkStates := map[string]Installation{}
	for _, link := range preview.Links {
		result := Result{Action: "migrate", SkillID: link.SkillID, TargetID: link.TargetID, TargetPath: link.LinkPath, Path: link.LinkPath}
		skill, ok := skillByID(state.Skills, link.SkillID)
		if !ok {
			result.Status = StatusSourceUnavailable
			result.Message = "Skill 记录缺失"
			linkResults = append(linkResults, result)
			continue
		}
		if link.Conflict {
			result.Status = StatusConflict
			result.Message = link.Message
			result.Recovery = "迁移后重新安装该目标"
			linkResults = append(linkResults, result)
			continue
		}
		info, err := platform.InspectLink(link.LinkPath)
		if err == nil && (info.State == platform.LinkHealthy || info.State == platform.LinkBroken) {
			if err := s.removeLinkWithAuth(link.LinkPath, store.Root()); err != nil {
				result.Status = statusFor(err)
				result.Message = err.Error()
				linkResults = append(linkResults, result)
				continue
			}
		}
		if err := s.createLinkWithAuth(link.LinkPath, link.NewTarget, preview.NewRoot); err != nil {
			result.Status = statusFor(err)
			result.Message = err.Error()
			result.Recovery = "迁移后重试安装"
			linkResults = append(linkResults, result)
			continue
		}
		if ok, _, err := platform.VerifyLink(link.LinkPath, link.NewTarget); err != nil || !ok {
			result.Status = StatusFailed
			result.Message = "链接核验失败"
			result.Recovery = "迁移后重试安装"
			linkResults = append(linkResults, result)
			continue
		}
		result.Status = StatusOK
		result.Message = "链接已指向新同步根"
		linkResults = append(linkResults, result)
		linkStates[link.SkillID+"\x00"+link.TargetID] = Installation{
			SkillID: link.SkillID, TargetID: link.TargetID, Agent: skill.Name, Scope: UserScope,
			LinkPath: link.LinkPath, ExpectedTarget: link.NewTarget, State: InstallHealthy,
			LastResult: "migrated", UpdatedAt: now,
		}
	}
	state.Skills = append([]Skill(nil), state.Skills...)
	for i := range state.Skills {
		state.Skills[i].RelativePath = filepath.ToSlash(state.Skills[i].RelativePath)
	}
	var installations []Installation
	for _, record := range state.Installations {
		if replacement, ok := linkStates[record.SkillID+"\x00"+record.TargetID]; ok {
			replacement.Agent = record.Agent
			replacement.Scope = record.Scope
			replacement.VerifiedRevision = record.VerifiedRevision
			installations = append(installations, replacement)
			continue
		}
		installations = append(installations, record)
	}
	err = newStore.Update(func(st *State) error {
		st.Skills = state.Skills
		st.Versions = state.Versions
		st.Installations = installations
		return nil
	})
	if err != nil {
		newStore.Close()
		results = append(results, Result{Action: "migrate", Path: preview.NewRoot, Status: StatusRecordFailure, Message: err.Error()})
		return append(results, linkResults...)
	}
	if err := s.UpdateConfig(func(config *Config) error {
		config.SyncRoot = preview.NewRoot
		return nil
	}); err != nil {
		newStore.Close()
		results = append(results, Result{Action: "migrate", Path: preview.NewRoot, Status: StatusRecordFailure, Message: "配置写入失败：" + err.Error()})
		return append(results, linkResults...)
	}
	s.mu.Lock()
	s.store = newStore
	s.mu.Unlock()
	_ = store.Close()
	results = append(results, Result{Action: "migrate", Path: preview.NewRoot, Status: StatusOK, Message: "同步根已迁移，旧根内容保留"})
	return append(results, linkResults...)
}

func skillByID(skills []Skill, id string) (Skill, bool) {
	for _, skill := range skills {
		if skill.ID == id {
			return skill, true
		}
	}
	return Skill{}, false
}
