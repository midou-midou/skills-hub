package skills

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"skills-hub/internal/platform"
)

// Target is one install destination, always the skills directory of an agent
// directory.
type Target struct {
	ID        string
	Agent     string
	Scope     Scope
	ProjectID string
	Path      string
	ReadOnly  bool
}

// Targets lists deduplicated install destinations.
func (s *Service) Targets() []Target {
	config := s.Config()
	var targets []Target
	seen := map[string]bool{}
	for _, dir := range config.Directories {
		actual := dir.Path
		if resolved, err := platform.Resolve(actual); err == nil {
			actual = resolved
		}
		key := filepath.Clean(actual)
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		targets = append(targets, Target{
			ID:        dir.ID,
			Agent:     dir.Agent,
			Scope:     dir.Scope,
			ProjectID: dir.ProjectID,
			Path:      actual,
			ReadOnly:  dir.ReadOnly,
		})
	}
	sort.Slice(targets, func(i, j int) bool {
		if targets[i].Agent != targets[j].Agent {
			return targets[i].Agent < targets[j].Agent
		}
		return targets[i].Path < targets[j].Path
	})
	return targets
}

// Target finds a destination by directory ID.
func (s *Service) Target(id string) (Target, bool) {
	for _, target := range s.Targets() {
		if target.ID == id {
			return target, true
		}
	}
	return Target{}, false
}

// LinkPath is where a skill appears in a target.
func (t Target) LinkPath(skillName string) string {
	return filepath.Join(t.Path, skillName)
}

// InstallPreview is one skill-to-target pair before execution.
type InstallPreview struct {
	SkillID      string
	SkillName    string
	TargetID     string
	Agent        string
	Scope        Scope
	LinkPath     string
	State        string
	StateText    string
	Managed      bool
	NeedsConfirm bool
	ReadOnly     bool
}

// InstallOptions selects skills and targets. Existing external paths are protected.
type InstallOptions struct {
	SkillIDs  []string
	TargetIDs []string
	Replace   bool
}

// PreviewInstall reports the final path and current state of every pair.
func (s *Service) PreviewInstall(skillIDs, targetIDs []string) []InstallPreview {
	skills := s.selectedSkills(skillIDs)
	targets := s.selectedTargets(targetIDs)
	var previews []InstallPreview
	for _, skill := range skills {
		for _, target := range targets {
			preview := InstallPreview{
				SkillID:   skill.ID,
				SkillName: skill.Name,
				TargetID:  target.ID,
				Agent:     target.Agent,
				Scope:     target.Scope,
				LinkPath:  target.LinkPath(skill.Name),
				ReadOnly:  target.ReadOnly,
			}
			skillDir := s.SkillDir(skill)
			info, err := platform.InspectLink(preview.LinkPath)
			if err != nil {
				preview.State = string(platform.LinkOther)
				preview.StateText = err.Error()
				previews = append(previews, preview)
				continue
			}
			preview.Managed = s.ownsTarget(skill, target, info, skillDir)
			switch {
			case info.State == platform.LinkHealthy && preview.Managed:
				preview.State = InstallHealthy
				preview.StateText = "已安装"
			case info.State == platform.LinkHealthy:
				preview.State = InstallConflict
				preview.StateText = "冲突：目标链接归属未确认"
				preview.NeedsConfirm = true
			case info.State == platform.LinkMissing:
				preview.State = InstallMissing
				preview.StateText = "未安装"
			case info.State == platform.LinkBroken:
				preview.State = InstallBroken
				preview.StateText = "断链"
				preview.NeedsConfirm = !preview.Managed
			case info.State == platform.LinkDirectory:
				preview.State = InstallConflict
				preview.StateText = "冲突：已有普通目录"
				preview.NeedsConfirm = true
			case info.State == platform.LinkFile:
				preview.State = InstallConflict
				preview.StateText = "冲突：已有文件"
				preview.NeedsConfirm = true
			default:
				preview.State = string(info.State)
				preview.StateText = "无法识别的目标"
				preview.NeedsConfirm = true
			}
			if target.ReadOnly {
				preview.StateText += "（只读）"
			}
			previews = append(previews, preview)
		}
	}
	return previews
}

// Install creates links and records for every selected pair.
func (s *Service) Install(opts InstallOptions) []Result {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return []Result{{Action: "install", Status: StatusFailed, Message: err.Error()}}
	}
	skills := s.selectedSkills(opts.SkillIDs)
	targets := s.selectedTargets(opts.TargetIDs)
	var results []Result
	seen := map[string]bool{}
	total := len(skills) * len(targets)
	done := 0
	for _, skill := range skills {
		skillDir := s.SkillDir(skill)
		for _, target := range targets {
			linkPath := target.LinkPath(skill.Name)
			key := strings.ToLower(filepath.Clean(linkPath))
			if seen[key] {
				continue
			}
			seen[key] = true
			results = append(results, s.installOne(store, skill, skillDir, target, linkPath, opts.Replace))
			done++
			s.reportProgress(done, total, skill.Name+" → "+target.Agent)
		}
	}
	return results
}

func (s *Service) installOne(store *Store, skill Skill, skillDir string, target Target, linkPath string, _ bool) Result {
	result := Result{
		Action:     "install",
		SkillID:    skill.ID,
		SkillName:  skill.Name,
		TargetID:   target.ID,
		TargetPath: linkPath,
		Path:       linkPath,
	}
	kind, err := platform.StatKind(skillDir)
	if err != nil || kind != platform.KindDir {
		result.Status = StatusSourceUnavailable
		result.Message = "仓库源中的 Skill 目录不可用"
		result.Recovery = "检查仓库源目录后刷新重试"
		return result
	}
	if err := platform.EnsureWithin(store.Root(), skillDir); err != nil {
		result.Status = StatusFailed
		result.Message = err.Error()
		return result
	}
	if err := platform.Separate(store.Root(), target.Path); err != nil {
		result.Status = StatusConflict
		result.Message = err.Error()
		return result
	}
	if target.ReadOnly {
		result.Status = StatusPermissionDenied
		result.Message = "目标目录标记为只读"
		result.Recovery = "取消只读标记后重试"
		return result
	}
	if kind, err := platform.StatKind(target.Path); err != nil || kind != platform.KindDir {
		if err := os.MkdirAll(target.Path, 0755); err != nil {
			result.Status = statusFor(err)
			result.Message = fmt.Sprintf("创建目标目录失败：%v", err)
			result.Recovery = "先创建该目录或修正权限后重试"
			return result
		}
	}
	info, err := platform.InspectLink(linkPath)
	if err != nil {
		result.Status = StatusFailed
		result.Message = err.Error()
		return result
	}
	managed := s.ownsTarget(skill, target, info, skillDir)
	revision := s.revisionPointer(skill.ID)

	if info.State == platform.LinkHealthy && managed {
		if err := s.commitInstallation(store, Installation{
			SkillID: skill.ID, TargetID: target.ID, Agent: target.Agent, Scope: target.Scope,
			LinkPath: linkPath, ExpectedTarget: skillDir, VerifiedRevision: revision,
			State: InstallHealthy, LastResult: "already linked",
		}); err != nil {
			result.Status = StatusRecordFailure
			result.Message = err.Error()
			return result
		}
		result.Status = StatusUnchanged
		result.Message = "已存在正确链接"
		return result
	}
	needsReplace := info.State != platform.LinkMissing
	needsConfirm := (needsReplace && !managed) || info.State == platform.LinkDirectory || info.State == platform.LinkFile
	if needsConfirm {
		result.Status = StatusConflict
		result.Message = conflictText(info)
		result.Recovery = "保留已有目标，请检查冲突路径后重试"
		return result
	}

	op := Operation{
		ID:         operationID("install"),
		Action:     "install",
		SkillID:    skill.ID,
		TargetID:   target.ID,
		Path:       linkPath,
		SourcePath: skillDir,
		Stage:      StagePrepared,
	}
	originalType := string(info.State)
	backup := ""
	if needsReplace {
		op.OriginalType = originalType
		if err := store.BeginOperation(op); err != nil {
			result.Status = StatusRecordFailure
			result.Message = err.Error()
			return result
		}
		backup, err = s.moveToBackupWithAuth(info.Path)
		if err != nil {
			_ = store.FailOperation(op.ID, err.Error())
			result.Status = statusFor(err)
			result.Message = fmt.Sprintf("备份原目标失败：%v", err)
			result.BackupPath = backup
			return result
		}
		op.BackupPath = backup
		op.Stage = StageBackedUp
		_ = store.SetOperationStage(op.ID, StageBackedUp)
	} else if err := store.BeginOperation(op); err != nil {
		result.Status = StatusRecordFailure
		result.Message = err.Error()
		return result
	}

	if err := s.createLinkWithAuth(linkPath, skillDir, store.Root()); err != nil {
		return s.failInstall(store, result, op, backup, err)
	}
	if ok, _, err := platform.VerifyLink(linkPath, skillDir); err != nil || !ok {
		message := "链接核验失败"
		if err != nil {
			message = err.Error()
		}
		return s.failInstall(store, result, op, backup, errors.New(message))
	}
	if err := store.SetOperationStage(op.ID, StageRecordPending); err != nil {
		return s.failInstall(store, result, op, backup, err)
	}
	last := "linked"
	if backup != "" {
		last = "replaced"
	} else if managed {
		last = "repaired"
	}
	if err := s.commitInstallation(store, Installation{
		SkillID: skill.ID, TargetID: target.ID, Agent: target.Agent, Scope: target.Scope,
		LinkPath: linkPath, ExpectedTarget: skillDir, VerifiedRevision: revision,
		State: InstallHealthy, LastResult: last,
	}); err != nil {
		result.Status = StatusRecordFailure
		result.Message = fmt.Sprintf("安装记录写入失败：%v", err)
		result.BackupPath = backup
		result.Recovery = "重试安装；原目标备份位置已保留"
		if backup != "" {
			if restoreErr := s.restoreAfterFailure(info, linkPath, skillDir, backup); restoreErr != nil {
				result.Status = StatusNeedsRecovery
				result.Message += "；" + restoreErr.Error()
			}
		}
		return result
	}
	_ = store.FinishOperation(op.ID)
	result.BackupPath = backup
	result.Status = StatusOK
	result.Message = last
	if backup != "" {
		result.Message = "已替换目标，原内容备份在 " + backup
	}
	return result
}

func (s *Service) failInstall(store *Store, result Result, op Operation, backup string, cause error) Result {
	_ = store.FailOperation(op.ID, cause.Error())
	if backup != "" {
		info, _ := platform.InspectLink(op.Path)
		if err := s.restoreAfterFailure(info, op.Path, op.SourcePath, backup); err != nil {
			result.Status = StatusNeedsRecovery
			result.Message = cause.Error() + "；" + err.Error()
			result.BackupPath = backup
			result.Recovery = "手动恢复备份后重试"
			return result
		}
	} else {
		_ = platform.RemoveDirLink(op.Path)
		_ = store.FinishOperation(op.ID)
	}
	result.Status = statusFor(cause)
	result.Message = cause.Error()
	result.BackupPath = backup
	result.Recovery = recoveryFor(cause)
	return result
}

func (s *Service) restoreAfterFailure(info platform.LinkInfo, linkPath, sourcePath, backup string) error {
	if info.State == platform.LinkHealthy || info.State == platform.LinkBroken {
		if err := platform.RemoveDirLink(linkPath); err != nil {
			return fmt.Errorf("%w; restore blocked, backup kept at %s", err, backup)
		}
	}
	if err := restoreBackup(backup, linkPath); err != nil {
		return err
	}
	return nil
}

func (s *Service) moveToBackupWithAuth(path string) (string, error) {
	backup := backupName(path)
	if err := os.Rename(path, backup); err == nil {
		return backup, nil
	} else if !platform.PermissionDenied(err) {
		return "", fmt.Errorf("back up %s: %w", path, err)
	}
	if authErr := s.authorize(platform.Request{
		Action: platform.ActionMove, Path: path, Target: backup, Root: filepath.Dir(path),
		Detail: "替换目标前的备份",
	}); authErr != nil {
		return "", authErr
	}
	if _, err := os.Lstat(backup); err != nil {
		return "", fmt.Errorf("backup was not created: %s", backup)
	}
	return backup, nil
}

func (s *Service) createLinkWithAuth(link, targetDir, root string) error {
	err := platform.CreateDirLink(link, targetDir)
	if err == nil {
		return nil
	}
	if !platform.PermissionDenied(err) {
		return err
	}
	if authErr := s.authorize(platform.Request{
		Action: platform.ActionLink, Path: link, Target: targetDir, Root: root,
		Detail: "创建目录链接",
	}); authErr != nil {
		return authErr
	}
	return platform.CreateDirLink(link, targetDir)
}

func (s *Service) removeLinkWithAuth(link, root string) error {
	err := platform.RemoveDirLink(link)
	if err == nil {
		return verifyRemoved(link)
	}
	if !platform.PermissionDenied(err) {
		return err
	}
	if authErr := s.authorize(platform.Request{
		Action: platform.ActionDelete, Path: link, Root: root,
		Detail: "解除受管链接",
	}); authErr != nil {
		return authErr
	}
	return verifyRemoved(link)
}

func verifyRemoved(path string) error {
	info, err := platform.InspectLink(path)
	if err != nil {
		return err
	}
	if info.State != platform.LinkMissing {
		return fmt.Errorf("target still exists after removal: %s", path)
	}
	return nil
}

// Uninstall removes one managed link and its record, verifying ownership first.
func (s *Service) Uninstall(skillID, targetID string) Result {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return Result{Action: "uninstall", Status: StatusFailed, Message: err.Error()}
	}
	skill, ok := s.Skill(skillID)
	if !ok {
		return Result{Action: "uninstall", SkillID: skillID, Status: StatusSourceUnavailable, Message: "Skill 记录不存在"}
	}
	target, ok := s.Target(targetID)
	if !ok {
		return Result{Action: "uninstall", SkillID: skillID, TargetID: targetID, Status: StatusSourceUnavailable, Message: "目标不存在"}
	}
	record, found := s.installation(skillID, targetID)
	if !found {
		return Result{Action: "uninstall", SkillID: skillID, SkillName: skill.Name, TargetID: targetID, Status: StatusConflict, Message: "该目标没有受管安装记录", Recovery: "只解除由本应用创建的链接"}
	}
	return s.uninstallRecord(store, skill, target, record)
}

func (s *Service) uninstallRecord(store *Store, skill Skill, target Target, record Installation) Result {
	skillID, targetID := skill.ID, target.ID
	result := Result{
		Action: "uninstall", SkillID: skillID, SkillName: skill.Name, TargetID: targetID,
		TargetPath: record.LinkPath, Path: record.LinkPath,
	}
	info, err := platform.InspectLink(record.LinkPath)
	if err != nil {
		result.Status = StatusFailed
		result.Message = err.Error()
		return result
	}
	switch info.State {
	case platform.LinkMissing:
		if err := store.Update(func(st *State) error {
			st.Installations = removeInstallation(st.Installations, skillID, targetID)
			return nil
		}); err != nil {
			result.Status = StatusRecordFailure
			result.Message = err.Error()
			return result
		}
		result.Status = StatusUnchanged
		result.Message = "链接已不存在，记录已清理"
		return result
	case platform.LinkHealthy, platform.LinkBroken:
	default:
		result.Status = StatusConflict
		result.Message = "目标已不再是链接，拒绝删除：" + string(info.State)
		result.Recovery = "检查该目标后手动处理"
		return result
	}
	if !platform.SamePath(info.Resolved, record.ExpectedTarget) {
		result.Status = StatusConflict
		result.Message = "链接已指向其他位置，归属核验失败"
		result.Recovery = "确认该链接后手动处理"
		return result
	}
	op := Operation{
		ID: operationID("uninstall"), Action: "uninstall", SkillID: skillID, TargetID: targetID,
		Path: record.LinkPath, SourcePath: record.ExpectedTarget, Stage: StagePrepared,
	}
	if err := store.BeginOperation(op); err != nil {
		result.Status = StatusRecordFailure
		result.Message = err.Error()
		return result
	}
	if err := s.removeLinkWithAuth(record.LinkPath, store.Root()); err != nil {
		_ = store.FailOperation(op.ID, err.Error())
		result.Status = statusFor(err)
		result.Message = err.Error()
		result.Recovery = recoveryFor(err)
		return result
	}
	if err := store.Update(func(st *State) error {
		st.Installations = removeInstallation(st.Installations, skillID, targetID)
		return nil
	}); err != nil {
		_ = store.FailOperation(op.ID, err.Error())
		restoreErr := s.createLinkWithAuth(record.LinkPath, record.ExpectedTarget, store.Root())
		result.Status = StatusRecordFailure
		result.Message = fmt.Sprintf("记录写入失败：%v", err)
		if restoreErr != nil {
			result.Status = StatusNeedsRecovery
			result.Message += "；链接未恢复：" + restoreErr.Error()
			result.Recovery = "重试卸载或手动恢复链接"
		}
		return result
	}
	_ = store.FinishOperation(op.ID)
	result.Status = StatusOK
	result.Message = "已解除受管链接"
	return result
}

// ownsTarget checks the record and the observed link together.
func (s *Service) ownsTarget(skill Skill, target Target, info platform.LinkInfo, skillDir string) bool {
	record, found := s.installation(skill.ID, target.ID)
	if !found {
		return false
	}
	if !platform.SamePath(record.LinkPath, info.Path) {
		return false
	}
	if !platform.SamePath(record.ExpectedTarget, skillDir) {
		return false
	}
	if info.State == platform.LinkHealthy {
		return platform.SamePath(info.Resolved, skillDir)
	}
	return info.State == platform.LinkMissing || (info.State == platform.LinkBroken && platform.SamePath(info.Resolved, skillDir))
}

func (s *Service) installation(skillID, targetID string) (Installation, bool) {
	store, err := s.Store()
	if err != nil {
		return Installation{}, false
	}
	for _, record := range store.Snapshot().Installations {
		if record.SkillID == skillID && record.TargetID == targetID {
			return record, true
		}
	}
	return Installation{}, false
}

func (s *Service) commitInstallation(store *Store, record Installation) error {
	record.UpdatedAt = time.Now().UTC()
	err := store.Update(func(st *State) error {
		updated := false
		for i := range st.Installations {
			if st.Installations[i].SkillID == record.SkillID && st.Installations[i].TargetID == record.TargetID {
				st.Installations[i] = record
				updated = true
				break
			}
		}
		if !updated {
			st.Installations = append(st.Installations, record)
		}
		return nil
	})
	return err
}

func removeInstallation(items []Installation, skillID, targetID string) []Installation {
	kept := items[:0]
	for _, item := range items {
		if item.SkillID == skillID && item.TargetID == targetID {
			continue
		}
		kept = append(kept, item)
	}
	return kept
}

func (s *Service) revisionPointer(skillID string) *uint64 {
	version, ok := s.Version(skillID)
	if !ok {
		return nil
	}
	revision := version.Revision
	return &revision
}

func conflictText(info platform.LinkInfo) string {
	switch info.State {
	case platform.LinkDirectory:
		return "目标位置已有普通目录"
	case platform.LinkFile:
		return "目标位置已有文件"
	case platform.LinkBroken:
		return "目标位置是断链"
	case platform.LinkHealthy:
		return "目标位置是指向其他内容的链接"
	default:
		return "目标位置类型不受支持"
	}
}

func (s *Service) selectedSkills(ids []string) []Skill {
	all := s.Skills()
	if len(ids) == 0 {
		return all
	}
	wanted := map[string]bool{}
	for _, id := range ids {
		wanted[id] = true
	}
	var selected []Skill
	for _, skill := range all {
		if wanted[skill.ID] {
			selected = append(selected, skill)
		}
	}
	return selected
}

func (s *Service) selectedTargets(ids []string) []Target {
	all := s.Targets()
	if len(ids) == 0 {
		return all
	}
	wanted := map[string]bool{}
	for _, id := range ids {
		wanted[id] = true
	}
	var selected []Target
	for _, target := range all {
		if wanted[target.ID] {
			selected = append(selected, target)
		}
	}
	return selected
}

func operationID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}
