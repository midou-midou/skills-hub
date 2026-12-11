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

func (e Env) homes() []string {
	var list []string
	add := func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		for _, existing := range list {
			if platform.SamePath(existing, path) {
				return
			}
		}
		list = append(list, path)
	}
	add(e.home())
	if e.HomeAlt != "" {
		add(e.HomeAlt)
	}
	return list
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

// ignoredDotDirs lists non-agent dot folders in a user's home directory that
// should never be auto-discovered as agent directories.
var ignoredDotDirs = map[string]bool{
	strings.ToLower(skills.MetadataDirName): true,
	".config":                               true,
	".cache":                                true,
	".local":                                true,
	".trash":                                true,
	".git":                                  true,
	".ssh":                                  true,
	".gnupg":                                true,
	".npm":                                  true,
	".cargo":                                true,
	".rustup":                               true,
	".pyenv":                                true,
	".nvm":                                  true,
	".docker":                               true,
	".kube":                                 true,
	".m2":                                   true,
	".gradle":                               true,
	".android":                              true,
	".cocoapods":                            true,
	".pub-cache":                            true,
	".spotlight-v100":                       true,
	".fseventsd":                            true,
}

func homeDotRule(agent, dotDir string) Rule {
	return Rule{
		Agent: agent,
		UserBase: func(e Env) string {
			return filepath.Join(e.home(), dotDir)
		},
		ProjectSubpath: filepath.Join(dotDir, "skills"),
	}
}

// Rules is the built-in, verifiable list of known agent directory conventions.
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
		homeDotRule("cursor", ".cursor"),
		homeDotRule("gemini", ".gemini"),
		{
			Agent: "antigravity",
			UserBase: func(e Env) string {
				return filepath.Join(e.home(), ".gemini", "antigravity")
			},
			ProjectSubpath: filepath.Join(".agent", "skills"),
		},
		homeDotRule("agents", ".agents"),
		{
			Agent: "windsurf",
			UserBase: func(e Env) string {
				return filepath.Join(e.home(), ".codeium", "windsurf")
			},
			ProjectSubpath: filepath.Join(".windsurf", "skills"),
		},
		{
			Agent: "copilot",
			UserBase: func(e Env) string {
				return filepath.Join(e.home(), ".copilot")
			},
			ProjectSubpath: filepath.Join(".github", "skills"),
		},
		homeDotRule("opencode", ".opencode"),
		homeDotRule("cline", ".cline"),
		homeDotRule("roo", ".roo"),
		homeDotRule("trae", ".trae"),
		homeDotRule("kiro", ".kiro"),
		homeDotRule("qwen", ".qwen"),
		homeDotRule("continue", ".continue"),
		homeDotRule("goose", ".goose"),
		homeDotRule("augment", ".augment"),
		homeDotRule("codebuddy", ".codebuddy"),
	}
}

// DiscoverUserDotDirs scans top-level dot folders in the user's home directory
// for any `.<name>/skills` subdirectories.
func DiscoverUserDotDirs(env Env) []skills.AgentDirectory {
	var found []skills.AgentDirectory
	for _, home := range env.homes() {
		entries, err := os.ReadDir(home)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasPrefix(name, ".") || len(name) <= 1 {
				continue
			}
			if ignoredDotDirs[strings.ToLower(name)] {
				continue
			}
			skillsPath := filepath.Join(home, name, "skills")
			info, err := os.Stat(skillsPath)
			if err != nil || !info.IsDir() {
				continue
			}
			agent := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(name, ".")))
			if agent == "" {
				continue
			}
			found = append(found, skills.AgentDirectory{
				Agent:     agent,
				Scope:     skills.UserScope,
				Path:      skillsPath,
				Discovery: skills.DiscoveryAuto,
			})
		}
	}
	return found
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

// Defaults returns the built-in and auto-discovered user dot-folder directories
// that exist on this host, deduped by real path and with project scope tied to
// registered projects.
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
	for _, dir := range DiscoverUserDotDirs(env) {
		add(dir)
	}
	return found
}

func overlapsRepo(repoSource, targetPath string) bool {
	if strings.TrimSpace(repoSource) == "" {
		return false
	}
	left, right := filepath.Clean(repoSource), filepath.Clean(targetPath)
	if resolved, err := platform.Resolve(repoSource); err == nil {
		left = resolved
	}
	if resolved, err := platform.Resolve(targetPath); err == nil {
		right = resolved
	}
	if strings.EqualFold(left, right) {
		return true
	}
	return platform.Within(left, right) || platform.Within(right, left)
}

// EnsureDefaults adds built-in and auto-discovered directories missing from
// the configuration, skipping any path that overlaps RepoSource.
func EnsureDefaults(config *skills.Config, projects []skills.Project, env Env) []skills.AgentDirectory {
	var added []skills.AgentDirectory
	for _, dir := range Defaults(projects, env) {
		if overlapsRepo(config.RepoSource, dir.Path) {
			continue
		}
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
