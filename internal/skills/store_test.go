package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreEnforcesSingleWriter(t *testing.T) {
	t.Setenv("SKILLS_HUB_CONFIG_DIR", t.TempDir())
	root := t.TempDir()
	first, err := OpenStore(root)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer first.Close()
	if _, err := OpenStore(root); err == nil {
		t.Fatalf("second writer should be refused")
	}
}

func TestStorePreservesCorruptState(t *testing.T) {
	t.Setenv("SKILLS_HUB_CONFIG_DIR", t.TempDir())
	root := t.TempDir()
	metadata := filepath.Join(root, MetadataDirName)
	if err := os.MkdirAll(metadata, 0700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	corrupt := filepath.Join(metadata, StateFileName)
	if err := os.WriteFile(corrupt, []byte("{not json"), 0600); err != nil {
		t.Fatalf("write corrupt: %v", err)
	}
	store, err := OpenStore(root)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	if !store.Recovered || store.CorruptBackup == "" {
		t.Fatalf("expected recovery information")
	}
	if _, err := os.Stat(store.CorruptBackup); err != nil {
		t.Fatalf("corrupt file was not preserved: %v", err)
	}
	if len(store.Snapshot().Skills) != 0 {
		t.Fatalf("recovered store should start empty")
	}
}

func TestValidateStateRejectsEscapingPaths(t *testing.T) {
	root := t.TempDir()
	state := State{FormatVersion: FormatVersion, Skills: []Skill{{
		ID: "skill-1", Name: "alpha", RelativePath: "../outside",
	}}}
	if err := ValidateState(root, &state); err == nil {
		t.Fatalf("expected path escape to be rejected")
	}
	state.Skills[0].RelativePath = "alpha"
	if err := ValidateState(root, &state); err != nil {
		t.Fatalf("expected valid state: %v", err)
	}
}
