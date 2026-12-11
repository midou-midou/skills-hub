package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureWithinRejectsEscape(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "inside")
	if err := EnsureWithin(root, inside); err != nil {
		t.Fatalf("inside path rejected: %v", err)
	}
	if err := EnsureWithin(root, filepath.Join(root, "..", "outside")); err == nil {
		t.Fatalf("escaping path accepted")
	}
	outside := t.TempDir()
	link := filepath.Join(root, "escape")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := EnsureWithin(root, filepath.Join(link, "file.txt")); err == nil {
		t.Fatalf("link escape accepted")
	}
}

func TestSafeCmdPathRejectsMetacharacters(t *testing.T) {
	if err := SafeCmdPath(filepath.Join(t.TempDir(), "plain path", "子目录")); err != nil {
		t.Fatalf("safe path rejected: %v", err)
	}
	for _, bad := range []string{
		filepath.Join(t.TempDir(), "a&b"),
		filepath.Join(t.TempDir(), "a|b"),
		filepath.Join(t.TempDir(), "a%b"),
	} {
		if err := SafeCmdPath(bad); err == nil {
			t.Fatalf("path with metacharacters accepted: %s", bad)
		}
	}
}

func TestOverlapDetection(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "nested")
	if err := os.MkdirAll(nested, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := Separate(root, nested); err == nil {
		t.Fatalf("nested paths should overlap")
	}
	other := t.TempDir()
	if err := Separate(root, other); err != nil {
		t.Fatalf("separate paths rejected: %v", err)
	}
}
