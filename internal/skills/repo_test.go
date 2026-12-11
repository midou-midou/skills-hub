package skills

import (
	"os"
	"path/filepath"
	"testing"

	"skills-hub/internal/platform"
)

func TestSetRepoSourceDiscoversExistingSkillsAndLinksDirectly(t *testing.T) {
	t.Setenv("SKILLS_HUB_CONFIG_DIR", t.TempDir())
	repoDir := t.TempDir()
	writeSkill(t, filepath.Join(repoDir, "alpha"), "alpha", "from existing repo", map[string]string{"notes.txt": "hello"})
	writeSkill(t, filepath.Join(repoDir, "beta"), "beta", "second skill", nil)
	// Hidden directories like .git must be ignored.
	if err := os.MkdirAll(filepath.Join(repoDir, ".git"), 0755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}

	svc, err := Open(&recordingAuthorizer{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer svc.Close()

	if err := svc.SetRepoSource(repoDir); err != nil {
		t.Fatalf("set repo source: %v", err)
	}
	if len(svc.Skills()) != 2 {
		t.Fatalf("expected 2 skills discovered directly from repo source, got %d", len(svc.Skills()))
	}
	alpha, ok := svc.SkillByName("alpha")
	if !ok {
		t.Fatalf("alpha not discovered")
	}
	target := addTarget(t, svc, "claude")
	results := svc.Install(InstallOptions{SkillIDs: []string{alpha.ID}, TargetIDs: []string{target.ID}})
	if len(results) != 1 || results[0].Status != StatusOK {
		t.Fatalf("install failed: %+v", results)
	}
	// Symlink points directly to the repo source directory without any intermediate sync root copy.
	requireLink(t, filepath.Join(target.Path, "alpha"), filepath.Join(repoDir, "alpha"))
}

func TestSetRepoSourceSwitchesDirectlyWithoutMigration(t *testing.T) {
	t.Setenv("SKILLS_HUB_CONFIG_DIR", t.TempDir())
	firstRepo := t.TempDir()
	secondRepo := t.TempDir()
	writeSkill(t, filepath.Join(firstRepo, "alpha"), "alpha", "first", nil)
	writeSkill(t, filepath.Join(secondRepo, "gamma"), "gamma", "second", nil)

	svc, err := Open(&recordingAuthorizer{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer svc.Close()

	if err := svc.SetRepoSource(firstRepo); err != nil {
		t.Fatalf("set first repo: %v", err)
	}
	if _, ok := svc.SkillByName("alpha"); !ok {
		t.Fatalf("expected alpha in first repo")
	}
	if err := svc.SetRepoSource(secondRepo); err != nil {
		t.Fatalf("switch repo source directly: %v", err)
	}
	if !platform.SamePath(svc.Config().RepoSource, secondRepo) {
		t.Fatalf("config not switched to second repo: %s", svc.Config().RepoSource)
	}
	if _, ok := svc.SkillByName("gamma"); !ok {
		t.Fatalf("expected gamma in second repo")
	}
	if _, ok := svc.SkillByName("alpha"); ok {
		t.Fatalf("did not expect alpha from first repo after switching")
	}
}

func TestLoadConfigMigratesLegacySyncRoot(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("SKILLS_HUB_CONFIG_DIR", cfgDir)
	repoDir := t.TempDir()
	legacy := `{"formatVersion":1,"syncRoot":` + strconvQuote(repoDir) + `,"directories":[],"projects":[]}`
	if err := os.WriteFile(filepath.Join(cfgDir, configFileName), []byte(legacy), 0600); err != nil {
		t.Fatalf("write legacy config: %v", err)
	}
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("load legacy config: %v", err)
	}
	if !platform.SamePath(cfg.RepoSource, repoDir) {
		t.Fatalf("expected legacy syncRoot to load as RepoSource, got %q", cfg.RepoSource)
	}
}

func strconvQuote(value string) string {
	data, _ := os.ReadFile(value)
	_ = data
	// JSON-safe path quoting for cross-platform paths.
	out := `"`
	for _, r := range value {
		if r == '\\' || r == '"' {
			out += `\`
		}
		out += string(r)
	}
	return out + `"`
}

func TestRebuildRecreatesRecordsFromDisk(t *testing.T) {
	svc := newTestService(t)
	root := svc.Config().RepoSource
	dir := filepath.Join(root, "manual")
	writeSkill(t, dir, "manual", "from disk", map[string]string{"notes.txt": "x"})
	if _, ok := svc.SkillByName("manual"); ok {
		t.Fatalf("skill should not exist before rebuild")
	}
	results, err := svc.Rebuild(true)
	if err != nil {
		t.Fatalf("rebuild: %v", err)
	}
	if len(results) == 0 || results[0].Status != StatusOK {
		t.Fatalf("unexpected rebuild results: %+v", results)
	}
	skill, ok := svc.SkillByName("manual")
	if !ok {
		t.Fatalf("rebuilt skill missing")
	}
	if version, ok := svc.Version(skill.ID); !ok || version.Revision != 1 {
		t.Fatalf("rebuilt version missing: %+v", version)
	}
	if _, err := svc.Rebuild(false); err == nil {
		t.Fatalf("rebuild without confirmation should be refused")
	}
}

func TestRecoverPendingRestoresBackup(t *testing.T) {
	svc := newTestService(t)
	store, err := svc.Store()
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	root := store.Root()
	target := addTarget(t, svc, "agent-a")
	original := filepath.Join(target.Path, "alpha")
	if err := os.MkdirAll(original, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(original, "keep.txt"), []byte("keep"), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}
	backup := original + ".backup-test"
	if err := os.Rename(original, backup); err != nil {
		t.Fatalf("backup: %v", err)
	}
	skillDir := filepath.Join(root, "alpha")
	writeSkill(t, skillDir, "alpha", "", nil)
	if err := platform.CreateDirLink(original, skillDir); err != nil {
		t.Fatalf("link: %v", err)
	}
	op := Operation{
		ID: "install-test-op", Action: "install", Path: original, SourcePath: skillDir,
		BackupPath: backup, Stage: StageRecordPending,
	}
	if err := store.BeginOperation(op); err != nil {
		t.Fatalf("begin op: %v", err)
	}
	results := svc.RecoverPending()
	if len(results) != 1 || results[0].Status != StatusRetry {
		t.Fatalf("unexpected recovery results: %+v", results)
	}
	if _, err := os.Stat(filepath.Join(original, "keep.txt")); err != nil {
		t.Fatalf("backup not restored: %v", err)
	}
	if len(store.PendingOperations()) != 0 {
		t.Fatalf("operation record not cleared")
	}
}
