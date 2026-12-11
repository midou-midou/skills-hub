package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSyncTracksRevisionsAndTargets(t *testing.T) {
	svc := newTestService(t)
	source := filepath.Join(t.TempDir(), "alpha")
	writeSkill(t, source, "alpha", "", map[string]string{"notes.txt": "one"})
	skill := mustImport(t, svc, source, "")
	target := addTarget(t, svc, "agent-a")
	if results := svc.Install(InstallOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}}); results[0].Status != StatusOK {
		t.Fatalf("install failed: %s", results[0].Status)
	}

	first := svc.Sync(SyncOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}})
	if first[0].Status != StatusOK || first[0].Revision != 1 {
		t.Fatalf("first sync: status=%s revision=%d msg=%s", first[0].Status, first[0].Revision, first[0].Message)
	}
	if first[0].SyncedAt == nil {
		t.Fatalf("first sync should record a complete sync time")
	}

	repeat := svc.Sync(SyncOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}})
	if repeat[0].Revision != 1 {
		t.Fatalf("unchanged sync must keep revision 1, got %d", repeat[0].Revision)
	}
	if repeat[0].Status != StatusUnchanged {
		t.Fatalf("unchanged sync status: %s", repeat[0].Status)
	}

	if err := os.WriteFile(filepath.Join(svc.SkillDir(skill), "notes.txt"), []byte("two"), 0644); err != nil {
		t.Fatalf("edit managed file: %v", err)
	}
	check := svc.Check([]string{skill.ID}, []string{target.ID})
	if !check[0].Changed || check[0].State != SyncPending {
		t.Fatalf("expected pending change, got %s changed=%v", check[0].State, check[0].Changed)
	}
	second := svc.Sync(SyncOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}})
	if second[0].Revision != 2 || second[0].Status != StatusOK {
		t.Fatalf("second sync: status=%s revision=%d", second[0].Status, second[0].Revision)
	}
	version, ok := svc.Version(skill.ID)
	if !ok || version.Revision != 2 {
		t.Fatalf("version record not updated: %+v", version)
	}
}

func TestSyncDoesNotAdvanceTimeWhenTargetFails(t *testing.T) {
	svc := newTestService(t)
	source := filepath.Join(t.TempDir(), "alpha")
	writeSkill(t, source, "alpha", "", map[string]string{"notes.txt": "one"})
	skill := mustImport(t, svc, source, "")
	target := addTarget(t, svc, "agent-a")
	link := filepath.Join(target.Path, "alpha")
	if results := svc.Install(InstallOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}}); results[0].Status != StatusOK {
		t.Fatalf("install failed: %s", results[0].Status)
	}
	first := svc.Sync(SyncOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}})
	if first[0].SyncedAt == nil {
		t.Fatalf("expected sync time")
	}
	syncedAt := *first[0].SyncedAt

	if err := os.Remove(link); err != nil {
		t.Fatalf("remove link: %v", err)
	}
	if err := os.Mkdir(link, 0755); err != nil {
		t.Fatalf("create conflicting dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(svc.SkillDir(skill), "notes.txt"), []byte("two"), 0644); err != nil {
		t.Fatalf("edit: %v", err)
	}
	result := svc.Sync(SyncOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}})
	if result[0].Status != StatusRetry {
		t.Fatalf("expected retry for conflicted target, got %s", result[0].Status)
	}
	version, _ := svc.Version(skill.ID)
	if version.SyncedAt == nil || !version.SyncedAt.Equal(syncedAt) {
		t.Fatalf("complete sync time must not advance on failure")
	}
}

func TestCheckReportsMissingManagedLink(t *testing.T) {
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
	links := svc.CheckLinks([]string{skill.ID}, []string{target.ID})
	if len(links) != 1 || links[0].Status != StatusBrokenLink {
		t.Fatalf("expected broken link result, got %+v", links)
	}
	record := svc.Installations(skill.ID)[0]
	if record.State != InstallMissing {
		t.Fatalf("record state should be missing, got %s", record.State)
	}
}
