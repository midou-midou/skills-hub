package skills

import (
	"os"
	"path/filepath"
	"testing"

	"skills-hub/internal/platform"
)

func TestMigrateCopiesContentAndRebindsLinks(t *testing.T) {
	svc := newTestService(t)
	source := filepath.Join(t.TempDir(), "alpha")
	writeSkill(t, source, "alpha", "", map[string]string{"notes.txt": "one"})
	skill := mustImport(t, svc, source, "")
	target := addTarget(t, svc, "agent-a")
	link := filepath.Join(target.Path, "alpha")
	if results := svc.Install(InstallOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}}); results[0].Status != StatusOK {
		t.Fatalf("install failed: %s", results[0].Status)
	}
	if report := svc.Sync(SyncOptions{}); report[0].Status != StatusOK {
		t.Fatalf("sync failed: %s", report[0].Status)
	}
	oldRoot := svc.Config().SyncRoot
	newRoot := t.TempDir()

	preview, err := svc.PreviewMigration(newRoot)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(preview.Conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %v", preview.Conflicts)
	}
	if len(preview.Links) != 1 {
		t.Fatalf("expected one affected link, got %d", len(preview.Links))
	}

	results := svc.Migrate(newRoot)
	for _, result := range results {
		if !result.Status.Success() {
			t.Fatalf("migration step failed: %s %s", result.Status, result.Message)
		}
	}
	if svc.Config().SyncRoot != newRoot {
		t.Fatalf("config not switched: %s", svc.Config().SyncRoot)
	}
	requireLink(t, link, filepath.Join(newRoot, "alpha"))
	if _, err := os.Stat(oldRoot); err != nil {
		t.Fatalf("old root should be preserved: %v", err)
	}
	if version, ok := svc.Version(skill.ID); !ok || version.Revision != 1 {
		t.Fatalf("version not preserved: %+v", version)
	}
	if _, err := os.Stat(filepath.Join(newRoot, "alpha", "notes.txt")); err != nil {
		t.Fatalf("content not copied: %v", err)
	}
}

func TestMigrateRejectsNonEmptyRoot(t *testing.T) {
	svc := newTestService(t)
	skill, err := svc.CreateSkill("alpha", "", "")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	_ = skill
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "occupied.txt"), []byte("x"), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}
	preview, err := svc.PreviewMigration(target)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(preview.Conflicts) == 0 {
		t.Fatalf("expected conflict for non-empty root")
	}
	results := svc.Migrate(target)
	if results[0].Status != StatusConflict {
		t.Fatalf("expected conflict, got %s", results[0].Status)
	}
}

func TestRebuildRecreatesRecordsFromDisk(t *testing.T) {
	svc := newTestService(t)
	root := svc.Config().SyncRoot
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
