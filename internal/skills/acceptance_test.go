package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAcceptanceFourTargetsAndRestart(t *testing.T) {
	svc := newTestService(t)
	source := filepath.Join(t.TempDir(), "alpha")
	writeSkill(t, source, "alpha", "acceptance", map[string]string{"notes.txt": "one"})
	skill := mustImport(t, svc, source, "")
	userOne := addTarget(t, svc, "claude-user")
	userTwo := addTarget(t, svc, "codex-user")
	_ = userOne
	_ = userTwo

	projectRoot := t.TempDir()
	var project Project
	if err := svc.UpdateConfig(func(config *Config) error {
		created, err := config.AddProject("demo", projectRoot)
		project = created
		return err
	}); err != nil {
		t.Fatalf("add project: %v", err)
	}
	var projectDirs []AgentDirectory
	for _, agent := range []string{"claude", "codex"} {
		dir := filepath.Join(projectRoot, "."+agent, "skills")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("mkdir project dir: %v", err)
		}
		directory := AgentDirectory{
			Agent: agent, Scope: ProjectScope, ProjectID: project.ID, Path: dir, Discovery: DiscoveryBuiltin,
		}
		if err := svc.UpdateConfig(func(config *Config) error {
			_, err := config.AddDirectory(directory)
			return err
		}); err != nil {
			t.Fatalf("add project directory: %v", err)
		}
		projectDirs = append(projectDirs, directory)
	}
	targets := svc.Targets()
	if len(targets) != 4 {
		t.Fatalf("expected four targets, got %d", len(targets))
	}
	var ids []string
	for _, target := range targets {
		ids = append(ids, target.ID)
	}
	results := svc.Install(InstallOptions{SkillIDs: []string{skill.ID}, TargetIDs: ids})
	for _, result := range results {
		if result.Status != StatusOK {
			t.Fatalf("install %s: %s %s", result.TargetPath, result.Status, result.Message)
		}
	}
	for _, target := range targets {
		requireLink(t, filepath.Join(target.Path, "alpha"), svc.SkillDir(skill))
	}
	if report := svc.Sync(SyncOptions{SkillIDs: []string{skill.ID}, TargetIDs: ids}); report[0].Status != StatusOK {
		t.Fatalf("sync failed: %s", report[0].Status)
	}
	if err := os.WriteFile(filepath.Join(svc.SkillDir(skill), "notes.txt"), []byte("two"), 0644); err != nil {
		t.Fatalf("edit: %v", err)
	}
	if report := svc.Sync(SyncOptions{SkillIDs: []string{skill.ID}, TargetIDs: ids}); report[0].Status != StatusOK {
		t.Fatalf("second sync failed: %s", report[0].Status)
	}
	for _, target := range targets {
		data, err := os.ReadFile(filepath.Join(target.Path, "alpha", "notes.txt"))
		if err != nil || string(data) != "two" {
			t.Fatalf("target %s did not see new content: %v %q", target.Path, err, data)
		}
	}
	root := svc.Config().SyncRoot
	if err := svc.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	reopened, err := Open(nil)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer reopened.Close()
	if reopened.Config().SyncRoot != root {
		t.Fatalf("sync root not restored")
	}
	if len(reopened.Installations("")) != 4 {
		t.Fatalf("installations not restored: %d", len(reopened.Installations("")))
	}
	version, ok := reopened.Version(skill.ID)
	if !ok || version.Revision != 2 {
		t.Fatalf("version not restored: %+v", version)
	}
	removed := reopened.Uninstall(skill.ID, targets[0].ID)
	if removed.Status != StatusOK {
		t.Fatalf("uninstall: %s %s", removed.Status, removed.Message)
	}
	requireNoLink(t, filepath.Join(targets[0].Path, "alpha"))
	for _, target := range targets[1:] {
		requireLink(t, filepath.Join(target.Path, "alpha"), reopened.SkillDir(skill))
	}
	if len(reopened.Installations("")) != 3 {
		t.Fatalf("other targets should remain: %d", len(reopened.Installations("")))
	}
}

func TestPerformanceFixture(t *testing.T) {
	if testing.Short() {
		t.Skip("performance fixture is skipped in short mode")
	}
	svc := newTestService(t)
	root := svc.Config().SyncRoot
	payload := make([]byte, 100_000)
	for index := 0; index < 100; index++ {
		name := fmt.Sprintf("fixture-%03d", index)
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		content := FormatFrontmatter(name, fmt.Sprintf("Performance fixture %d", index), "Fixture.")
		if err := os.WriteFile(filepath.Join(dir, SkillFileName), []byte(content), 0644); err != nil {
			t.Fatalf("write skill: %v", err)
		}
		for attachment := 0; attachment < 9; attachment++ {
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("asset-%02d.bin", attachment)), payload, 0644); err != nil {
				t.Fatalf("write attachment: %v", err)
			}
		}
	}
	if _, err := svc.Rebuild(true); err != nil {
		t.Fatalf("rebuild: %v", err)
	}
	start := time.Now()
	checks := svc.Check(nil, nil)
	elapsed := time.Since(start)
	if len(checks) != 100 {
		t.Fatalf("expected 100 checks, got %d", len(checks))
	}
	t.Logf("100 skills / 900 attachments / 90MB checked in %s", elapsed)
	if elapsed > 10*time.Second {
		t.Fatalf("full check exceeded 10s: %s", elapsed)
	}
}
