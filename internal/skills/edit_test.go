package skills

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateSkillWritesFrontmatter(t *testing.T) {
	svc := newTestService(t)
	skill, err := svc.CreateSkill("beta", "a new skill", "Body text\n")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	content, digest, err := svc.ReadSkillText(skill.ID, SkillFileName)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(content, "name: beta") || !strings.Contains(content, "Body text") {
		t.Fatalf("unexpected SKILL.md: %q", content)
	}
	if digest == "" {
		t.Fatalf("expected a digest")
	}
	if _, err := svc.CreateSkill("beta", "", ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflict for duplicate name, got %v", err)
	}
}

func TestSaveSkillTextDetectsExternalChange(t *testing.T) {
	svc := newTestService(t)
	skill, err := svc.CreateSkill("beta", "", "Body\n")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	_, opened, err := svc.ReadSkillText(skill.ID, SkillFileName)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if err := os.WriteFile(filepath.Join(svc.SkillDir(skill), SkillFileName), []byte("external"), 0644); err != nil {
		t.Fatalf("external edit: %v", err)
	}
	if _, err := svc.SaveSkillText(skill.ID, SkillFileName, "mine", opened); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected version conflict, got %v", err)
	}
	_, current, err := svc.ReadSkillText(skill.ID, SkillFileName)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if _, err := svc.SaveSkillText(skill.ID, SkillFileName, "mine", current); err != nil {
		t.Fatalf("save after refresh: %v", err)
	}
}

func TestAttachmentsAddAndRemove(t *testing.T) {
	svc := newTestService(t)
	skill, err := svc.CreateSkill("beta", "", "")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	source := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(source, []byte("hello"), 0644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	name, err := svc.AddAttachment(skill.ID, source, false)
	if err != nil || name != "notes.txt" {
		t.Fatalf("add attachment: %q %v", name, err)
	}
	if _, err := svc.AddAttachment(skill.ID, source, false); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflict for duplicate attachment, got %v", err)
	}
	files, err := svc.SkillFiles(skill.ID)
	if err != nil {
		t.Fatalf("list files: %v", err)
	}
	found := false
	for _, file := range files {
		if file.Path == "notes.txt" {
			found = true
		}
	}
	if !found {
		t.Fatalf("attachment not listed: %+v", files)
	}
	if err := svc.RemoveAttachment(skill.ID, "notes.txt"); err != nil {
		t.Fatalf("remove attachment: %v", err)
	}
	if _, err := os.Stat(filepath.Join(svc.SkillDir(skill), "notes.txt")); !os.IsNotExist(err) {
		t.Fatalf("attachment still exists")
	}
	if err := svc.RemoveAttachment(skill.ID, SkillFileName); err == nil {
		t.Fatalf("SKILL.md must not be removable")
	}
}

func TestRenameKeepsIDAndRebindsLinks(t *testing.T) {
	svc := newTestService(t)
	skill, err := svc.CreateSkill("beta", "", "")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	target := addTarget(t, svc, "agent-a")
	if results := svc.Install(InstallOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}}); results[0].Status != StatusOK {
		t.Fatalf("install failed: %s", results[0].Status)
	}
	results := svc.Rename(skill.ID, "gamma", false)
	if results[0].Status != StatusOK {
		t.Fatalf("rename failed: %s %s", results[0].Status, results[0].Message)
	}
	if _, ok := svc.Skill(skill.ID); !ok {
		t.Fatalf("renamed skill lost its ID")
	}
	renamed, _ := svc.Skill(skill.ID)
	if renamed.Name != "gamma" {
		t.Fatalf("name not updated: %s", renamed.Name)
	}
	requireLink(t, filepath.Join(target.Path, "gamma"), svc.SkillDir(renamed))
	requireNoLink(t, filepath.Join(target.Path, "beta"))
	records := svc.Installations(skill.ID)
	if len(records) != 1 || records[0].LinkPath != filepath.Join(target.Path, "gamma") {
		t.Fatalf("installation record not rebound: %+v", records)
	}
}

func TestDeleteRemovesManagedLinksFirst(t *testing.T) {
	svc := newTestService(t)
	skill, err := svc.CreateSkill("beta", "", "")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	target := addTarget(t, svc, "agent-a")
	if results := svc.Install(InstallOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}}); results[0].Status != StatusOK {
		t.Fatalf("install failed: %s", results[0].Status)
	}
	dir := svc.SkillDir(skill)
	results := svc.Delete(skill.ID)
	for _, result := range results {
		if !result.Status.Success() {
			t.Fatalf("delete step failed: %s %s", result.Status, result.Message)
		}
	}
	requireNoLink(t, filepath.Join(target.Path, "beta"))
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("source directory still exists")
	}
	if len(svc.Installations(skill.ID)) != 0 {
		t.Fatalf("installation records remain")
	}
	if _, ok := svc.Skill(skill.ID); ok {
		t.Fatalf("skill record remains")
	}
}
