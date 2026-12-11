package skills

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"skills-hub/internal/platform"
)

// FileEntry describes one file of a skill for the detail view.
type FileEntry struct {
	Path    string
	Size    int64
	Binary  bool
	ModTime time.Time
}

// CreateSkill creates a new skill directory with a valid SKILL.md.
func (s *Service) CreateSkill(name, description, body string) (Skill, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return Skill{}, err
	}
	if err := ValidateName(name); err != nil {
		return Skill{}, err
	}
	dir := filepath.Join(store.Root(), name)
	kind, err := platform.StatKind(dir)
	if err != nil {
		return Skill{}, err
	}
	if kind != platform.KindMissing {
		return Skill{}, fmt.Errorf("%w: %q already exists", ErrConflict, name)
	}
	if _, exists := s.SkillByName(name); exists {
		return Skill{}, fmt.Errorf("%w: %q already exists", ErrConflict, name)
	}
	if err := os.Mkdir(dir, 0755); err != nil {
		return Skill{}, err
	}
	content := FormatFrontmatter(name, description, body)
	if err := s.writeFile(filepath.Join(dir, SkillFileName), []byte(content), store.Root(), "创建 Skill"); err != nil {
		_ = os.RemoveAll(dir)
		return Skill{}, err
	}
	skill := Skill{
		ID: SkillID(dir), Name: name, Description: description, Source: "created",
		RelativePath: name, CreatedAt: time.Now().UTC(),
	}
	if err := store.Update(func(st *State) error {
		for _, existing := range st.Skills {
			if existing.Name == name || existing.ID == skill.ID {
				return fmt.Errorf("%w: %q already exists", ErrConflict, name)
			}
		}
		st.Skills = append(st.Skills, skill)
		return nil
	}); err != nil {
		_ = os.RemoveAll(dir)
		return Skill{}, err
	}
	return skill, nil
}

// ReadSkillText reads one text file and its current MD5.
func (s *Service) ReadSkillText(skillID, rel string) (string, string, error) {
	skill, ok := s.Skill(skillID)
	if !ok {
		return "", "", fmt.Errorf("%w: skill %s", ErrNotFound, skillID)
	}
	clean, err := RelativePath(rel)
	if err != nil {
		return "", "", err
	}
	dir := s.SkillDir(skill)
	path := filepath.Join(dir, filepath.FromSlash(clean))
	if err := platform.EnsureWithin(dir, path); err != nil {
		return "", "", err
	}
	kind, err := platform.StatKind(path)
	if err != nil {
		return "", "", err
	}
	if kind != platform.KindFile {
		return "", "", fmt.Errorf("%w: %s", ErrNotFound, clean)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	digest, err := FileMD5(path)
	if err != nil {
		return "", "", err
	}
	return string(data), digest, nil
}

// SaveSkillText writes a text file after checking the version the editor
// opened. A changed digest reports ErrVersionConflict rather than overwriting
// an external edit.
func (s *Service) SaveSkillText(skillID, rel, content, expectedMD5 string) (string, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return "", err
	}
	skill, ok := s.Skill(skillID)
	if !ok {
		return "", fmt.Errorf("%w: skill %s", ErrNotFound, skillID)
	}
	clean, err := RelativePath(rel)
	if err != nil {
		return "", err
	}
	dir := s.SkillDir(skill)
	path := filepath.Join(dir, filepath.FromSlash(clean))
	if err := platform.EnsureWritable(dir, path); err != nil {
		return "", err
	}
	kind, err := platform.StatKind(path)
	if err != nil {
		return "", err
	}
	if kind != platform.KindMissing && kind != platform.KindFile {
		return "", fmt.Errorf("%w: %s is not a regular file", ErrConflict, clean)
	}
	if expectedMD5 != "" {
		if kind == platform.KindMissing {
			return "", fmt.Errorf("%w: %s was deleted", ErrVersionConflict, clean)
		}
		current, err := FileMD5(path)
		if err != nil {
			return "", err
		}
		if current != expectedMD5 {
			return "", fmt.Errorf("%w: %s", ErrVersionConflict, clean)
		}
	}
	if err := s.writeFile(path, []byte(content), store.Root(), "编辑 Skill 文件"); err != nil {
		return "", err
	}
	return FileMD5(path)
}

// UpdateSkillMeta rewrites the frontmatter while preserving the body.
func (s *Service) UpdateSkillMeta(skillID, description string) (Skill, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return Skill{}, err
	}
	skill, ok := s.Skill(skillID)
	if !ok {
		return Skill{}, fmt.Errorf("%w: skill %s", ErrNotFound, skillID)
	}
	dir := s.SkillDir(skill)
	path := filepath.Join(dir, SkillFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		return Skill{}, err
	}
	_, _, body := ParseFrontmatter(string(data))
	if err := s.writeFile(path, []byte(FormatFrontmatter(skill.Name, description, body)), store.Root(), "编辑 Skill 说明"); err != nil {
		return Skill{}, err
	}
	err = store.Update(func(st *State) error {
		for i := range st.Skills {
			if st.Skills[i].ID == skillID {
				st.Skills[i].Description = description
				skill = st.Skills[i]
				return nil
			}
		}
		return fmt.Errorf("%w: skill %s", ErrNotFound, skillID)
	})
	return skill, err
}

// SkillFiles lists the regular files of a skill.
func (s *Service) SkillFiles(skillID string) ([]FileEntry, error) {
	skill, ok := s.Skill(skillID)
	if !ok {
		return nil, fmt.Errorf("%w: skill %s", ErrNotFound, skillID)
	}
	dir := s.SkillDir(skill)
	var files []FileEntry
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		files = append(files, FileEntry{
			Path: filepath.ToSlash(rel), Size: info.Size(), Binary: isBinary(path), ModTime: info.ModTime(),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}

// AddAttachment copies a file into the skill directory.
func (s *Service) AddAttachment(skillID, sourcePath string, replace bool) (string, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return "", err
	}
	skill, ok := s.Skill(skillID)
	if !ok {
		return "", fmt.Errorf("%w: skill %s", ErrNotFound, skillID)
	}
	source, err := platform.CleanAbsolute(sourcePath)
	if err != nil {
		return "", err
	}
	kind, err := platform.StatKind(source)
	if err != nil {
		return "", err
	}
	if kind != platform.KindFile {
		return "", fmt.Errorf("%w: attachment is not a regular file: %s", ErrSourceUnavailable, source)
	}
	name := filepath.Base(source)
	if err := ValidateName(name); err != nil {
		return "", err
	}
	if strings.EqualFold(name, SkillFileName) {
		return "", errors.New("use the editor for SKILL.md")
	}
	dir := s.SkillDir(skill)
	target := filepath.Join(dir, name)
	if err := platform.EnsureWritable(dir, target); err != nil {
		return "", err
	}
	if kind, err := platform.StatKind(target); err != nil {
		return "", err
	} else if kind == platform.KindDir || kind == platform.KindLink {
		return "", fmt.Errorf("%w: %s already exists", ErrConflict, name)
	} else if kind == platform.KindFile && !replace {
		return "", fmt.Errorf("%w: %s already exists", ErrConflict, name)
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return "", err
	}
	if err := s.writeFile(target, data, store.Root(), "添加附属文件"); err != nil {
		return "", err
	}
	return name, nil
}

// RemoveAttachment deletes one regular file inside a skill.
func (s *Service) RemoveAttachment(skillID, rel string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	store, err := s.Store()
	if err != nil {
		return err
	}
	skill, ok := s.Skill(skillID)
	if !ok {
		return fmt.Errorf("%w: skill %s", ErrNotFound, skillID)
	}
	clean, err := RelativePath(rel)
	if err != nil {
		return err
	}
	if strings.EqualFold(clean, SkillFileName) {
		return errors.New("SKILL.md is required and cannot be removed")
	}
	dir := s.SkillDir(skill)
	target := filepath.Join(dir, filepath.FromSlash(clean))
	if err := platform.EnsureWithin(dir, target); err != nil {
		return err
	}
	kind, err := platform.StatKind(target)
	if err != nil {
		return err
	}
	if kind == platform.KindMissing {
		return nil
	}
	if kind != platform.KindFile {
		return fmt.Errorf("refusing to remove a non-file: %s", clean)
	}
	return s.removeFile(target, store.Root(), "删除附属文件")
}

func (s *Service) writeFile(path string, data []byte, root, detail string) error {
	err := platform.Publish(path, data)
	if err == nil {
		return nil
	}
	if !platform.PermissionDenied(err) {
		return err
	}
	stage, err := os.CreateTemp(filepath.Join(root, MetadataDirName), "authorized-write-*")
	if err != nil {
		return err
	}
	stageName := stage.Name()
	defer os.Remove(stageName)
	if _, err := stage.Write(data); err != nil {
		stage.Close()
		return err
	}
	if err := stage.Close(); err != nil {
		return err
	}
	if authErr := s.authorize(platform.Request{
		Action: platform.ActionEdit, Path: path, Target: stageName, Root: root, Detail: detail,
	}); authErr != nil {
		return authErr
	}
	expected := md5.Sum(data)
	actual, err := FileMD5(path)
	if err != nil {
		return err
	}
	if actual != hex.EncodeToString(expected[:]) {
		return fmt.Errorf("authorized write did not produce the expected content: %s", path)
	}
	return nil
}

func (s *Service) removeFile(path, root, detail string) error {
	err := os.Remove(path)
	if err == nil {
		return nil
	}
	if !platform.PermissionDenied(err) {
		return err
	}
	if authErr := s.authorize(platform.Request{
		Action: platform.ActionDelete, Path: path, Root: root, Detail: detail,
	}); authErr != nil {
		return authErr
	}
	if _, statErr := os.Lstat(path); statErr == nil {
		return fmt.Errorf("authorized removal did not delete %s", path)
	}
	return nil
}

func isBinary(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return true
	}
	defer file.Close()
	buffer := make([]byte, 8192)
	n, _ := file.Read(buffer)
	return !utf8.Valid(buffer[:n]) || strings.ContainsRune(string(buffer[:n]), 0)
}
