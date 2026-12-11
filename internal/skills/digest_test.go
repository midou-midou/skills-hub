package skills

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDigestDetectsContentAndPathChanges(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "alpha", "first", map[string]string{"notes.txt": "one", "assets/data.bin": "binary"})

	base, err := DigestDir(dir)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if len(base.Files) != 3 {
		t.Fatalf("expected 3 files, got %d", len(base.Files))
	}

	// A different enumeration order or a timestamp change must not matter.
	later := time.Now().Add(2 * time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "notes.txt"), later, later); err != nil {
		t.Fatalf("touch: %v", err)
	}
	same, err := DigestDir(dir)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if same.MD5 != base.MD5 {
		t.Fatalf("timestamp-only change altered the digest")
	}

	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("two"), 0644); err != nil {
		t.Fatalf("edit: %v", err)
	}
	changed, err := DigestDir(dir)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if changed.MD5 == base.MD5 {
		t.Fatalf("content change was not detected")
	}

	if err := os.Rename(filepath.Join(dir, "notes.txt"), filepath.Join(dir, "renamed.txt")); err != nil {
		t.Fatalf("rename: %v", err)
	}
	renamed, err := DigestDir(dir)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if renamed.MD5 == changed.MD5 {
		t.Fatalf("rename was not detected")
	}

	if err := os.Remove(filepath.Join(dir, "renamed.txt")); err != nil {
		t.Fatalf("remove: %v", err)
	}
	removed, err := DigestDir(dir)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if removed.MD5 == renamed.MD5 {
		t.Fatalf("deletion was not detected")
	}
}

func TestDigestKeepsCaseAndRejectsLinks(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "alpha", "", map[string]string{"Readme.txt": "x"})
	first, err := DigestDir(dir)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if err := os.Rename(filepath.Join(dir, "Readme.txt"), filepath.Join(dir, "readme.txt")); err != nil {
		t.Fatalf("rename: %v", err)
	}
	second, err := DigestDir(dir)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if first.MD5 == second.MD5 {
		t.Fatalf("case-only rename should change the digest")
	}

	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("x"), 0644); err != nil {
		t.Fatalf("write outside: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "linked.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := DigestDir(dir); err == nil {
		t.Fatalf("digest should reject linked files")
	}
}
