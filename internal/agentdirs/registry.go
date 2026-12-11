package agentdirs

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"skills-hub/internal/platform"
	"skills-hub/internal/skills"
)

// Env is the host information the built-in rules resolve against.
type Env struct {
	GOOS    string
	Home    string
	Getenv  func(string) string
	HomeAlt string
}

// CurrentEnv reads the running host.
func CurrentEnv() Env {
	home, _ := os.UserHomeDir()
	env := Env{GOOS: runtime.GOOS, Home: home, Getenv: os.Getenv}
	if runtime.GOOS == "windows" {
		env.HomeAlt = os.Getenv("USERPROFILE")
	}
	return env
}

func (e Env) home() string {
	if e.Home != "" {
		return e.Home
	}
	if e.HomeAlt != "" {
		return e.HomeAlt
	}
	return os.Getenv("HOME")
}

func (e Env) getenv(key string) string {
	if e.Getenv == nil {
		return os.Getenv(key)
	}
	return e.Getenv(key)
}

// Rule is one built-in agent directory convention.
type Rule struct {
	Agent          string
	OverrideEnv    string
	UserBase       func(e Env) string
	ProjectSubpath string
}

// Rules is the built-in, verifiable list. Claude and Codex both publish an
// environment override and a per-user default.
func Rules() []Rule {
	return []Rule{
		{
			Agent:       "claude",
			OverrideEnv: "CLAUDE_CONFIG_DIR",
			UserBase: func(e Env) string {
				return filepath.Join(e.home(), ".claude")
			},
			ProjectSubpath: filepath.Join(".claude", "skills"),
		},
		{
			Agent:       "codex",
			OverrideEnv: "CODEX_HOME",
			UserBase: func(e Env) string {
				if e.GOOS == "windows" {
					if profile := e.getenv("USERPROFILE"); profile != "" {
						return filepath.Join(profile, ".codex")
					}
				}
				return filepath.Join(e.home(), ".codex")
			},
			ProjectSubpath: filepath.Join(".codex", "skills"),
		},
	}
}

// UserDirectory resolves the user-level skills directory for a rule, telling
// whether an agent-specific override supplied it.
func UserDirectory(rule Rule, env Env) (string, bool) {
	base := ""
	override := false
	if rule.OverrideEnv != "" {
		if value := strings.TrimSpace(env.getenv(rule.OverrideEnv)); value != "" {
			base = value
			override = true
		}
	}
	if base == "" {
		base = rule.UserBase(env)
	}
	return filepath.Join(base, "skills"), override
}

// ProjectDirectory resolves the project-level skills directory for a rule.
func ProjectDirectory(rule Rule, projectPath string) string {
	return filepath.Join(projectPath, rule.ProjectSubpath)
}

// Defaults returns the built-in directories that exist on this host, deduped by
// real path and with project scope tied to registered projects.
func Defaults(projects []skills.Project, env Env) []skills.AgentDirectory {
	var found []skills.AgentDirectory
	seen := map[string]bool{}
	add := func(dir skills.AgentDirectory) {
		info, err := os.Stat(dir.Path)
		if err != nil || !info.IsDir() {
			return
		}
		resolved, err := platform.Resolve(dir.Path)
		if err != nil {
			return
		}
		key := strings.ToLower(resolved) + "|" + string(dir.Scope) + "|" + dir.ProjectID
		if seen[key] {
			return
		}
		seen[key] = true
		dir.Path = resolved
		if dir.ID == "" {
			dir.ID = skills.DirectoryID(dir)
		}
		found = append(found, dir)
	}
	for _, rule := range Rules() {
		path, override := UserDirectory(rule, env)
		discovery := skills.DiscoveryBuiltin
		if override {
			discovery = skills.DiscoveryOverride
		}
		add(skills.AgentDirectory{
			Agent:     rule.Agent,
			Scope:     skills.UserScope,
			Path:      path,
			Discovery: discovery,
		})
		for _, project := range projects {
			add(skills.AgentDirectory{
				Agent:     rule.Agent,
				Scope:     skills.ProjectScope,
				ProjectID: project.ID,
				Path:      ProjectDirectory(rule, project.Path),
				Discovery: skills.DiscoveryBuiltin,
			})
		}
	}
	return found
}

// EnsureDefaults adds built-in directories missing from the configuration.
func EnsureDefaults(config *skills.Config, projects []skills.Project, env Env) []skills.AgentDirectory {
	var added []skills.AgentDirectory
	for _, dir := range Defaults(projects, env) {
		exists := false
		for _, existing := range config.Directories {
			if platform.SamePath(existing.Path, dir.Path) &&
				existing.Scope == dir.Scope && existing.ProjectID == dir.ProjectID {
				exists = true
				break
			}
		}
		if exists {
			continue
		}
		stored, err := config.AddDirectory(dir)
		if err != nil {
			continue
		}
		added = append(added, stored)
	}
	return added
}
