package skills

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportCopiesCompleteSkill(t *testing.T) {
	svc := newTestService(t)
	source := filepath.Join(t.TempDir(), "alpha")
	writeSkill(t, source, "alpha", "first skill", map[string]string{
		"notes.txt":       "hello",
		"assets/data.bin": "payload",
	})
	skill := mustImport(t, svc, source, "")
	dir := svc.SkillDir(skill)
	if data, err := os.ReadFile(filepath.Join(dir, "assets", "data.bin")); err != nil || string(data) != "payload" {
		t.Fatalf("attachment missing: %v %q", err, data)
	}
	if skill.Description != "first skill" {
		t.Fatalf("description not read from frontmatter: %q", skill.Description)
	}
	if skill.Source != source {
		t.Fatalf("source not preserved: %q", skill.Source)
	}
}

func TestImportConflictKeepsExisting(t *testing.T) {
	svc := newTestService(t)
	source := filepath.Join(t.TempDir(), "alpha")
	writeSkill(t, source, "alpha", "first", map[string]string{"notes.txt": "one"})
	first := mustImport(t, svc, source, "")

	if err := os.WriteFile(filepath.Join(source, "notes.txt"), []byte("two"), 0644); err != nil {
		t.Fatalf("edit source: %v", err)
	}
	if _, err := svc.Import(ImportSource{Dir: source}, ImportOptions{}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	data, err := os.ReadFile(filepath.Join(svc.SkillDir(first), "notes.txt"))
	if err != nil || string(data) != "one" {
		t.Fatalf("existing content should be preserved: %v %q", err, data)
	}
}

func TestImportReplaceKeepsID(t *testing.T) {
	svc := newTestService(t)
	source := filepath.Join(t.TempDir(), "alpha")
	writeSkill(t, source, "alpha", "first", map[string]string{"notes.txt": "one"})
	first := mustImport(t, svc, source, "")
	if err := os.WriteFile(filepath.Join(source, "notes.txt"), []byte("two"), 0644); err != nil {
		t.Fatalf("edit source: %v", err)
	}
	replaced, err := svc.Import(ImportSource{Dir: source}, ImportOptions{Replace: true})
	if err != nil {
		t.Fatalf("replace import: %v", err)
	}
	if replaced.ID != first.ID {
		t.Fatalf("replacing a skill must preserve its ID: %s != %s", replaced.ID, first.ID)
	}
	data, err := os.ReadFile(filepath.Join(svc.SkillDir(replaced), "notes.txt"))
	if err != nil || string(data) != "two" {
		t.Fatalf("content not replaced: %v %q", err, data)
	}
}

func TestImportRenameKeepsOriginalName(t *testing.T) {
	svc := newTestService(t)
	source := filepath.Join(t.TempDir(), "alpha")
	writeSkill(t, source, "alpha", "first", nil)
	mustImport(t, svc, source, "")
	renamed, err := svc.Import(ImportSource{Dir: source}, ImportOptions{Name: "alpha-copy"})
	if err != nil {
		t.Fatalf("rename import: %v", err)
	}
	if renamed.Name != "alpha-copy" {
		t.Fatalf("unexpected name %q", renamed.Name)
	}
	if _, ok := svc.SkillByName("alpha"); !ok {
		t.Fatalf("original skill should remain")
	}
	if _, err := os.Stat(filepath.Join(svc.SkillDir(renamed), SkillFileName)); err != nil {
		t.Fatalf("renamed skill missing SKILL.md: %v", err)
	}
	content, _, err := svc.ReadSkillText(renamed.ID, SkillFileName)
	if err != nil {
		t.Fatalf("read renamed skill: %v", err)
	}
	if !strings.Contains(content, "name: alpha-copy") {
		t.Fatalf("renamed SKILL.md keeps the old name: %q", content)
	}
}

func TestImportRejectsLinkedContent(t *testing.T) {
	svc := newTestService(t)
	source := filepath.Join(t.TempDir(), "alpha")
	writeSkill(t, source, "alpha", "", nil)
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("x"), 0644); err != nil {
		t.Fatalf("write outside: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(source, "linked.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := svc.Import(ImportSource{Dir: source}, ImportOptions{}); err == nil {
		t.Fatalf("expected import to reject linked content")
	}
	if _, ok := svc.SkillByName("alpha"); ok {
		t.Fatalf("incomplete import must not be recorded")
	}
}
