package skills

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"skills-hub/internal/platform"
)

// SkillFileName is the required metadata file of a skill.
const SkillFileName = "SKILL.md"

// ValidateName rejects names that cannot be a portable directory name.
func ValidateName(name string) error {
	if name == "" || name == "." || name == ".." || strings.TrimSpace(name) != name || strings.ContainsAny(name, "<>:\"/\\|?*\x00\r\n") || strings.HasSuffix(name, ".") {
		return fmt.Errorf("invalid skill name %q", name)
	}
	if len([]rune(name)) > 100 {
		return fmt.Errorf("skill name is too long: %q", name)
	}
	base := strings.ToUpper(strings.SplitN(name, ".", 2)[0])
	if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || (len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9') {
		return fmt.Errorf("reserved skill name %q", name)
	}
	return nil
}

// RelativePath validates a slash-separated path inside a skill directory.
func RelativePath(rel string) (string, error) {
	if rel == "" {
		return "", errors.New("empty relative path")
	}
	cleaned := filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || filepath.IsAbs(cleaned) || filepath.VolumeName(rel) != "" {
		return "", fmt.Errorf("path escapes the skill directory: %q", rel)
	}
	return cleaned, nil
}

// Validate checks one agent directory.
func (d AgentDirectory) Validate() error {
	if d.ID == "" || d.Agent == "" || !filepath.IsAbs(d.Path) {
		return errors.New("agent directory requires ID, agent and absolute path")
	}
	if _, err := platform.CleanAbsolute(d.Path); err != nil {
		return err
	}
	switch d.Scope {
	case UserScope:
		if d.ProjectID != "" {
			return errors.New("user scope cannot have a project")
		}
	case ProjectScope:
		if d.ProjectID == "" {
			return errors.New("project scope requires a project")
		}
	default:
		return errors.New("unknown directory scope")
	}
	return nil
}

// Validate checks the configuration's versions, paths and boundaries.
func (c Config) Validate() error {
	if c.FormatVersion != FormatVersion {
		return fmt.Errorf("unsupported config version %d", c.FormatVersion)
	}
	if c.RepoSource != "" {
		absolute, err := platform.CleanAbsolute(c.RepoSource)
		if err != nil {
			return err
		}
		for _, dir := range c.Directories {
			if overlaps(absolute, dir.Path) {
				return fmt.Errorf("skills repository source and target overlap: %s", dir.Path)
			}
		}
	}
	projects := map[string]bool{}
	for _, project := range c.Projects {
		if project.ID == "" || project.Name == "" {
			return errors.New("project requires an ID and name")
		}
		if !filepath.IsAbs(project.Path) {
			return fmt.Errorf("project path must be absolute: %s", project.Path)
		}
		if projects[project.ID] {
			return fmt.Errorf("duplicate project ID %s", project.ID)
		}
		projects[project.ID] = true
	}
	ids := map[string]bool{}
	paths := map[string]bool{}
	for _, dir := range c.Directories {
		if err := dir.Validate(); err != nil {
			return err
		}
		if dir.Scope == ProjectScope && !projects[dir.ProjectID] {
			return fmt.Errorf("directory %s refers to an unknown project %s", dir.ID, dir.ProjectID)
		}
		if ids[dir.ID] {
			return fmt.Errorf("duplicate directory ID %s", dir.ID)
		}
		ids[dir.ID] = true
		key := strings.ToLower(filepath.Clean(dir.Path)) + "|" + string(dir.Scope) + "|" + dir.ProjectID
		if paths[key] {
			return fmt.Errorf("duplicate directory path %s", dir.Path)
		}
		paths[key] = true
	}
	return nil
}

func overlaps(a, b string) bool {
	left, right := filepath.Clean(a), filepath.Clean(b)
	if resolved, err := platform.Resolve(a); err == nil {
		left = resolved
	}
	if resolved, err := platform.Resolve(b); err == nil {
		right = resolved
	}
	if strings.EqualFold(left, right) {
		return true
	}
	return platform.Within(left, right) || platform.Within(right, left)
}

// ValidateSkillDir verifies that dir is a complete skill: a plain directory
// holding a readable SKILL.md and nothing but plain files and directories.
func ValidateSkillDir(dir string) error {
	kind, err := platform.StatKind(dir)
	if err != nil {
		return err
	}
	if kind != platform.KindDir {
		return fmt.Errorf("skill source is not a plain directory: %s", dir)
	}
	if err := platform.ValidateTree(dir); err != nil {
		return err
	}
	info, err := os.Stat(filepath.Join(dir, SkillFileName))
	if err != nil {
		return fmt.Errorf("missing %s in %s", SkillFileName, dir)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file in %s", SkillFileName, dir)
	}
	return nil
}

// ReadSkillMetadata parses the optional frontmatter of SKILL.md.
func ReadSkillMetadata(dir string) (name, description, body string, err error) {
	data, err := os.ReadFile(filepath.Join(dir, SkillFileName))
	if err != nil {
		return "", "", "", err
	}
	name, description, body = ParseFrontmatter(string(data))
	return name, description, body, nil
}

// ParseFrontmatter reads simple name and description fields from a SKILL.md
// frontmatter block and returns the remaining body.
func ParseFrontmatter(content string) (name, description, body string) {
	body = content
	text := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return "", "", content
	}
	end := strings.Index(text[4:], "\n---")
	if end < 0 {
		return "", "", content
	}
	block := text[4 : 4+end]
	body = text[4+end+4:]
	body = strings.TrimPrefix(body, "\n")
	for _, line := range strings.Split(block, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		value = strings.Trim(value, `"'`)
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "name":
			name = value
		case "description":
			description = value
		}
	}
	return name, description, body
}

// FormatFrontmatter builds a SKILL.md with the given metadata and body.
func FormatFrontmatter(name, description, body string) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("name: " + name + "\n")
	if description != "" {
		b.WriteString("description: " + description + "\n")
	}
	b.WriteString("---\n\n")
	b.WriteString(strings.TrimLeft(strings.ReplaceAll(body, "\r\n", "\n"), "\n"))
	if !strings.HasSuffix(body, "\n") {
		b.WriteString("\n")
	}
	return b.String()
}
