package skills

import (
	"os"
	"path/filepath"
	"testing"

	"skills-hub/internal/platform"
)

func TestBackgroundRepairsEligibleLinksAndCleansDeletedSkills(t *testing.T) {
	svc := newTestService(t)
	eligible := addTarget(t, svc, "eligible")
	excluded := addTarget(t, svc, "excluded")
	skill := mustAddRepoSkill(t, svc, "alpha", "selected", nil)
	mustAddRepoSkill(t, svc, "beta", "not selected", nil)

	if _, err := svc.SetTargetEligibility(eligible.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetSyncSelection([]string{skill.ID}); err != nil {
		t.Fatal(err)
	}
	link := eligible.LinkPath(skill.Name)
	requireLink(t, link, svc.SkillDir(skill))
	for _, path := range []string{eligible.LinkPath("beta"), excluded.LinkPath("alpha")} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected link %s: %v", path, err)
		}
	}
	if err := platform.RemoveDirLink(link); err != nil {
		t.Fatal(err)
	}
	svc.runBackgroundCycle(true)
	requireLink(t, link, svc.SkillDir(skill))
	if svc.Profile().LastBackgroundSync.IsZero() {
		t.Fatal("background result was not saved")
	}

	otherLink := excluded.LinkPath(skill.Name)
	if err := platform.CreateDirLink(otherLink, svc.SkillDir(skill)); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(svc.SkillDir(skill)); err != nil {
		t.Fatal(err)
	}
	svc.runBackgroundCycle(false)
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatalf("recorded broken link should be removed: %v", err)
	}
	if _, err := os.Readlink(otherLink); err != nil {
		t.Fatalf("unrecorded link should be preserved: %v", err)
	}
	if _, exists := svc.Skill(skill.ID); exists || len(svc.Profile().SelectedSkillIDs) != 0 {
		t.Fatal("deleted skill should disappear from both the library and selection")
	}
}

func TestSyncSelectionPreservesUnrecordedSameSourceLink(t *testing.T) {
	svc := newTestService(t)
	target := addTarget(t, svc, "agent")
	skill := mustAddRepoSkill(t, svc, "alpha", "selected", nil)
	link := target.LinkPath(skill.Name)
	if err := platform.CreateDirLink(link, svc.SkillDir(skill)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RefreshRepo(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetTargetEligibility(target.ID, true); err != nil {
		t.Fatal(err)
	}
	results, err := svc.SetSyncSelection([]string{skill.ID})
	if err != nil || len(results) != 1 || results[0].Status != StatusConflict {
		t.Fatalf("expected one conflict, got %v, %v", results, err)
	}
	if len(svc.Installations(skill.ID)) != 0 {
		t.Fatal("unrecorded link was adopted")
	}
	if _, err := svc.SetSyncSelection(nil); err != nil {
		t.Fatal(err)
	}
	requireLink(t, filepath.Clean(link), svc.SkillDir(skill))
}
