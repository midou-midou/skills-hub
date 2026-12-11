package skills

import (
	"os"
	"path/filepath"
	"testing"

	"skills-hub/internal/platform"
)

func TestInstallIsIdempotentAcrossTargets(t *testing.T) {
	svc := newTestService(t)
	source := filepath.Join(t.TempDir(), "alpha")
	writeSkill(t, source, "alpha", "", map[string]string{"notes.txt": "hello"})
	skill := mustImport(t, svc, source, "")
	first := addTarget(t, svc, "agent-a")
	second := addTarget(t, svc, "agent-b")

	results := svc.Install(InstallOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{first.ID, second.ID}})
	for _, result := range results {
		if result.Status != StatusOK {
			t.Fatalf("install %s: %s %s", result.TargetID, result.Status, result.Message)
		}
	}
	requireLink(t, filepath.Join(first.Path, "alpha"), svc.SkillDir(skill))
	requireLink(t, filepath.Join(second.Path, "alpha"), svc.SkillDir(skill))

	again := svc.Install(InstallOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{first.ID, second.ID}})
	for _, result := range again {
		if result.Status != StatusUnchanged {
			t.Fatalf("repeat install should be idempotent, got %s", result.Status)
		}
	}
	if count := len(svc.Installations(skill.ID)); count != 2 {
		t.Fatalf("expected two installation records, got %d", count)
	}
}

func TestInstallConflictRequiresConfirmationAndKeepsBackup(t *testing.T) {
	svc := newTestService(t)
	source := filepath.Join(t.TempDir(), "alpha")
	writeSkill(t, source, "alpha", "", nil)
	skill := mustImport(t, svc, source, "")
	target := addTarget(t, svc, "agent-a")
	existing := filepath.Join(target.Path, "alpha")
	if err := os.MkdirAll(existing, 0755); err != nil {
		t.Fatalf("mkdir conflict: %v", err)
	}
	marker := filepath.Join(existing, "keep.txt")
	if err := os.WriteFile(marker, []byte("keep"), 0644); err != nil {
		t.Fatalf("write marker: %v", err)
	}

	results := svc.Install(InstallOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}})
	if results[0].Status != StatusConflict {
		t.Fatalf("expected conflict, got %s", results[0].Status)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("conflicting directory was modified before confirmation: %v", err)
	}

	results = svc.Install(InstallOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}, Replace: true})
	if results[0].Status != StatusOK {
		t.Fatalf("replace install failed: %s %s", results[0].Status, results[0].Message)
	}
	requireLink(t, existing, svc.SkillDir(skill))
	if results[0].BackupPath == "" {
		t.Fatalf("expected a backup path")
	}
	if _, err := os.Stat(filepath.Join(results[0].BackupPath, "keep.txt")); err != nil {
		t.Fatalf("original content not preserved in backup: %v", err)
	}

	uninstall := svc.Uninstall(skill.ID, target.ID)
	if uninstall.Status != StatusOK {
		t.Fatalf("uninstall failed: %s %s", uninstall.Status, uninstall.Message)
	}
	requireNoLink(t, existing)
	if len(svc.Installations(skill.ID)) != 0 {
		t.Fatalf("installation record not removed")
	}
}

func TestInstallRepairsManagedBrokenLink(t *testing.T) {
	svc := newTestService(t)
	source := filepath.Join(t.TempDir(), "alpha")
	writeSkill(t, source, "alpha", "", nil)
	skill := mustImport(t, svc, source, "")
	target := addTarget(t, svc, "agent-a")
	link := filepath.Join(target.Path, "alpha")
	if results := svc.Install(InstallOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}}); results[0].Status != StatusOK {
		t.Fatalf("install failed: %s", results[0].Status)
	}
	if err := os.Remove(link); err != nil {
		t.Fatalf("remove link: %v", err)
	}
	results := svc.Install(InstallOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}})
	if results[0].Status != StatusOK {
		t.Fatalf("expected managed repair, got %s %s", results[0].Status, results[0].Message)
	}
	requireLink(t, link, svc.SkillDir(skill))
	if count := len(svc.Installations(skill.ID)); count != 1 {
		t.Fatalf("repair should not duplicate records, got %d", count)
	}
}

func TestInstallHandlesSpacesAndChinese(t *testing.T) {
	svc := newTestService(t)
	source := filepath.Join(t.TempDir(), "alias")
	writeSkill(t, source, "技巧 一", "", map[string]string{"备注 说明.txt": "内容"})
	skill, err := svc.Import(ImportSource{Dir: source}, ImportOptions{Name: "技巧 一"})
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	targetDir := filepath.Join(t.TempDir(), "Agent 目录 中文")
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stored AgentDirectory
	if err := svc.UpdateConfig(func(config *Config) error {
		var err error
		stored, err = config.AddDirectory(AgentDirectory{
			Agent: "claude", Scope: UserScope, Path: targetDir, Discovery: DiscoveryCustom,
		})
		return err
	}); err != nil {
		t.Fatalf("add directory: %v", err)
	}
	results := svc.Install(InstallOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{stored.ID}})
	if results[0].Status != StatusOK {
		t.Fatalf("install with spaces and Chinese failed: %s %s", results[0].Status, results[0].Message)
	}
	link := filepath.Join(targetDir, "技巧 一")
	requireLink(t, link, svc.SkillDir(skill))
	if data, err := os.ReadFile(filepath.Join(link, "备注 说明.txt")); err != nil || string(data) != "内容" {
		t.Fatalf("attachment through link: %v %q", err, data)
	}
}

func TestUninstallRefusesForeignLink(t *testing.T) {
	svc := newTestService(t)
	source := filepath.Join(t.TempDir(), "alpha")
	writeSkill(t, source, "alpha", "", nil)
	skill := mustImport(t, svc, source, "")
	target := addTarget(t, svc, "agent-a")
	link := filepath.Join(target.Path, "alpha")
	if results := svc.Install(InstallOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}}); results[0].Status != StatusOK {
		t.Fatalf("install failed: %s", results[0].Status)
	}
	if err := os.Remove(link); err != nil {
		t.Fatalf("remove link: %v", err)
	}
	other := t.TempDir()
	if err := platform.CreateDirLink(link, other); err != nil {
		t.Fatalf("create foreign link: %v", err)
	}
	result := svc.Uninstall(skill.ID, target.ID)
	if result.Status != StatusConflict {
		t.Fatalf("expected conflict for foreign link, got %s", result.Status)
	}
	requireLink(t, link, other)
	if len(svc.Installations(skill.ID)) != 1 {
		t.Fatalf("record should stay after refused uninstall")
	}
}
