package skills

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"skills-hub/internal/platform"
)

// ImportSource names one skill directory chosen for import.
type ImportSource struct {
	Dir         string
	Name        string
	Description string
	Label       string
}

// ImportOptions resolves a name conflict: rename, or replace after confirmation.
type ImportOptions struct {
	Name    string
	Replace bool
}

// Import copies a complete skill into the sync root. The copy is staged inside
// the metadata directory and renamed into place, so a failed copy never leaves
// a partial skill behind.
func (s *Service) Import(src ImportSource, opts ImportOptions) (Skill, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return Skill{}, err
	}
	source, err := platform.CleanAbsolute(src.Dir)
	if err != nil {
		return Skill{}, err
	}
	if err := ValidateSkillDir(source); err != nil {
		return Skill{}, fmt.Errorf("%w: %v", ErrSourceUnavailable, err)
	}
	if platform.Within(store.Root(), source) {
		return Skill{}, errors.New("source is inside the sync root; edit the managed skill instead")
	}
	name := opts.Name
	if strings.TrimSpace(name) == "" {
		name = src.Name
	}
	if strings.TrimSpace(name) == "" {
		name = filepath.Base(source)
	}
	if err := ValidateName(name); err != nil {
		return Skill{}, err
	}
	metaName, description, _, err := ReadSkillMetadata(source)
	if err == nil {
		if src.Name == "" {
			src.Name = metaName
		}
		if src.Description == "" {
			src.Description = description
		}
	}
	target := filepath.Join(store.Root(), name)
	if err := platform.EnsureWritable(store.Root(), target); err != nil {
		return Skill{}, err
	}
	if err := s.authorize(platform.Request{
		Action: platform.ActionImport, Path: source, Target: target, Root: store.Root(), Detail: "导入 Skill",
	}); err != nil {
		return Skill{}, err
	}
	existing, hasExisting := s.SkillByName(name)
	kind, err := platform.StatKind(target)
	if err != nil {
		return Skill{}, err
	}
	if hasExisting || kind != platform.KindMissing {
		if !opts.Replace {
			return Skill{}, fmt.Errorf("%w: a skill named %q already exists", ErrConflict, name)
		}
		if kind != platform.KindMissing && kind != platform.KindDir {
			return Skill{}, fmt.Errorf("%w: target is not a plain directory: %s", ErrConflict, target)
		}
	}

	stage, err := os.MkdirTemp(filepath.Join(store.Root(), MetadataDirName), "import-*")
	if err != nil {
		return Skill{}, err
	}
	defer os.RemoveAll(stage)
	if err := copyTree(source, stage); err != nil {
		return Skill{}, err
	}
	if metaName, _, body, err := ReadSkillMetadata(stage); err == nil && metaName != name {
		if err := os.WriteFile(filepath.Join(stage, SkillFileName), []byte(FormatFrontmatter(name, src.Description, body)), 0644); err != nil {
			return Skill{}, err
		}
	}
	if err := ValidateSkillDir(stage); err != nil {
		return Skill{}, fmt.Errorf("incomplete import: %w", err)
	}

	backup := ""
	if kind == platform.KindDir {
		backup, err = moveToBackup(target)
		if err != nil {
			return Skill{}, err
		}
	}
	if err := os.Rename(stage, target); err != nil {
		if backup != "" {
			if restoreErr := restoreBackup(backup, target); restoreErr != nil {
				return Skill{}, fmt.Errorf("%w; %v", err, restoreErr)
			}
		}
		return Skill{}, err
	}

	now := time.Now().UTC()
	skill := Skill{
		ID:           stableID("skill", source, name),
		Name:         name,
		Description:  src.Description,
		Source:       source,
		RelativePath: name,
		CreatedAt:    now,
	}
	if src.Label != "" {
		skill.Source = src.Label + ":" + source
	}
	if hasExisting && existing.ID != "" {
		skill.ID = existing.ID
		skill.CreatedAt = existing.CreatedAt
	}
	for _, candidate := range store.Snapshot().Skills {
		if candidate.ID == skill.ID {
			skill.CreatedAt = candidate.CreatedAt
		}
	}
	err = store.Update(func(st *State) error {
		st.Skills = removeSkillsNamed(st.Skills, name, skill.ID)
		replaced := false
		for i := range st.Skills {
			if st.Skills[i].ID == skill.ID {
				st.Skills[i] = skill
				replaced = true
				break
			}
		}
		if !replaced {
			st.Skills = append(st.Skills, skill)
		}
		return nil
	})
	if err != nil {
		_ = os.RemoveAll(target)
		if backup != "" {
			if restoreErr := restoreBackup(backup, target); restoreErr != nil {
				return Skill{}, fmt.Errorf("record write failed: %w; %v", err, restoreErr)
			}
		}
		return Skill{}, fmt.Errorf("record write failed: %w", err)
	}
	return skill, nil
}

func removeSkillsNamed(items []Skill, name, keepID string) []Skill {
	kept := items[:0]
	for _, item := range items {
		if item.Name == name && item.ID != keepID {
			continue
		}
		kept = append(kept, item)
	}
	return kept
}

// copyTree copies only regular files and directories, refusing links and
// special files so an import never crosses the selected boundary.
func copyTree(source, target string) error {
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		destination := filepath.Join(target, rel)
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to import linked path: %s", path)
		}
		if entry.IsDir() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			return os.MkdirAll(destination, info.Mode().Perm()|0700)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("refusing to import special file: %s", path)
		}
		return copyFile(path, destination, info.Mode().Perm())
	})
}

func copyFile(source, target string, mode os.FileMode) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode|0600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(target)
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		os.Remove(target)
		return err
	}
	return out.Close()
}
