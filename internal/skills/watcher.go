package skills

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// sourceMembershipChanged compares directory membership without opening Skill
// content. Pending additions are checked again until their directory is valid.
func sourceMembershipChanged(store *Store) (bool, error) {
	entries, err := os.ReadDir(store.Root())
	if err != nil {
		return false, err
	}
	var present []string
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), ".") && entry.IsDir() {
			present = append(present, entry.Name())
		}
	}
	indexed := store.Snapshot().Profile.LastSkillManifest
	slices.Sort(present)
	slices.Sort(indexed)
	return !slices.Equal(present, indexed), nil
}

// sourceManifest lists indexed source directories for future comparisons.
func sourceManifest(skills []Skill) []string {
	manifest := make([]string, 0, len(skills))
	for _, skill := range skills {
		manifest = append(manifest, filepath.FromSlash(skill.RelativePath))
	}
	return manifest
}
