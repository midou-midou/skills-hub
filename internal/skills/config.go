package skills

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"skills-hub/internal/platform"
)

const configFileName = "config.json"

// ConfigDir returns the application configuration directory. The environment
// override keeps tests and portable runs out of the user's real settings.
func ConfigDir() (string, error) {
	base := os.Getenv("SKILLS_HUB_CONFIG_DIR")
	if base == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(dir, "skills-hub")
	}
	return platform.CleanAbsolute(base)
}

// ConfigPath is the full path of config.json.
func ConfigPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, configFileName), nil
}

// DefaultConfig is the configuration of a fresh installation.
func DefaultConfig() Config {
	return Config{FormatVersion: FormatVersion}
}

// LoadConfig reads the configuration, returning the default when none exists.
func LoadConfig() (Config, error) {
	path, err := ConfigPath()
	if err != nil {
		return Config{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return DefaultConfig(), nil
	}
	if err != nil {
		return Config{}, err
	}
	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return Config{}, fmt.Errorf("%s is damaged: %w", path, err)
	}
	if config.RepoSource == "" {
		var legacy struct {
			SyncRoot string `json:"syncRoot"`
		}
		if err := json.Unmarshal(data, &legacy); err == nil && legacy.SyncRoot != "" {
			config.RepoSource = legacy.SyncRoot
		}
	}
	if err := config.Normalize(); err != nil {
		return Config{}, err
	}
	if err := config.Validate(); err != nil {
		return Config{}, fmt.Errorf("%s is invalid: %w", path, err)
	}
	return config, nil
}

// SaveConfig normalizes, validates and atomically publishes the configuration.
func SaveConfig(config Config) error {
	if err := config.Normalize(); err != nil {
		return err
	}
	if err := config.Validate(); err != nil {
		return err
	}
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	return platform.Publish(path, data)
}

// Normalize makes every stored path absolute and fills the format version.
func (c *Config) Normalize() error {
	if c.FormatVersion == 0 {
		c.FormatVersion = FormatVersion
	}
	if c.RepoSource != "" {
		root, err := platform.CleanAbsolute(c.RepoSource)
		if err != nil {
			return err
		}
		c.RepoSource = root
	}
	for i := range c.Projects {
		path, err := platform.CleanAbsolute(c.Projects[i].Path)
		if err != nil {
			return err
		}
		c.Projects[i].Path = path
		if c.Projects[i].ID == "" {
			c.Projects[i].ID = stableID("project", path)
		}
	}
	for i := range c.Directories {
		path, err := platform.CleanAbsolute(c.Directories[i].Path)
		if err != nil {
			return err
		}
		c.Directories[i].Path = path
		if c.Directories[i].ID == "" {
			c.Directories[i].ID = DirectoryID(c.Directories[i])
		}
	}
	return nil
}

// ProjectByID finds a registered project.
func (c Config) ProjectByID(id string) (Project, bool) {
	for _, project := range c.Projects {
		if project.ID == id {
			return project, true
		}
	}
	return Project{}, false
}

// AddProject registers a project root and returns the stored project.
func (c *Config) AddProject(name, path string) (Project, error) {
	absolute, err := platform.CleanAbsolute(path)
	if err != nil {
		return Project{}, err
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return Project{}, err
	}
	if !info.IsDir() {
		return Project{}, fmt.Errorf("project path is not a directory: %s", absolute)
	}
	if strings.TrimSpace(name) == "" {
		name = filepath.Base(absolute)
	}
	for _, existing := range c.Projects {
		if platform.SamePath(existing.Path, absolute) {
			return existing, nil
		}
	}
	project := Project{ID: stableID("project", absolute), Name: name, Path: absolute}
	c.Projects = append(c.Projects, project)
	return project, nil
}

// RemoveProject forgets a project and its project-level directories.
func (c *Config) RemoveProject(id string) {
	projects := c.Projects[:0]
	for _, project := range c.Projects {
		if project.ID != id {
			projects = append(projects, project)
		}
	}
	c.Projects = projects
	directories := c.Directories[:0]
	for _, dir := range c.Directories {
		if dir.ProjectID != id {
			directories = append(directories, dir)
		}
	}
	c.Directories = directories
}

// AddDirectory registers one agent directory, deduplicating by real path.
func (c *Config) AddDirectory(dir AgentDirectory) (AgentDirectory, error) {
	absolute, err := platform.CleanAbsolute(dir.Path)
	if err != nil {
		return AgentDirectory{}, err
	}
	dir.Path = absolute
	if dir.ID == "" {
		dir.ID = DirectoryID(dir)
	}
	if err := dir.Validate(); err != nil {
		return AgentDirectory{}, err
	}
	if dir.Scope == ProjectScope {
		project, ok := c.ProjectByID(dir.ProjectID)
		if !ok {
			return AgentDirectory{}, fmt.Errorf("%w: project %s", ErrNotFound, dir.ProjectID)
		}
		if !platform.Within(project.Path, absolute) && !platform.SamePath(project.Path, absolute) {
			return AgentDirectory{}, errors.New("project directory must be inside its project")
		}
	}
	for _, existing := range c.Directories {
		if existing.Scope == dir.Scope && existing.ProjectID == dir.ProjectID && platform.SamePath(existing.Path, absolute) {
			return existing, nil
		}
	}
	c.Directories = append(c.Directories, dir)
	return dir, nil
}

// RemoveDirectory forgets one directory by ID.
func (c *Config) RemoveDirectory(id string) {
	kept := c.Directories[:0]
	for _, dir := range c.Directories {
		if dir.ID != id {
			kept = append(kept, dir)
		}
	}
	c.Directories = kept
}

// DirectoryID derives a stable ID from the agent, scope, project and path.
func DirectoryID(dir AgentDirectory) string {
	return stableID("dir", dir.Agent, string(dir.Scope), dir.ProjectID, strings.ToLower(dir.Path))
}

// SkillID derives a stable skill identity from its source.
func SkillID(source string) string {
	return stableID("skill", source)
}

func stableID(prefix string, parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return prefix + "-" + hex.EncodeToString(sum[:8])
}
