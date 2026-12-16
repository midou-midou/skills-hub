package agentdirs

import (
	"os"
	"path/filepath"
	"testing"

	"skills-hub/internal/skills"
)

func TestUserDirectoryOverride(t *testing.T) {
	env := Env{
		GOOS: "windows",
		Home: `C:\Users\tester`,
		Getenv: func(key string) string {
			if key == "CLAUDE_CONFIG_DIR" {
				return `D:\claude`
			}
			return ""
		},
	}
	rule := Rules()[0]
	path, override := UserDirectory(rule, env)
	if !override {
		t.Fatalf("expected override")
	}
	if path != filepath.Join(`D:\claude`, "skills") {
		t.Fatalf("unexpected path %s", path)
	}
}

func TestDefaultsUseExistingDirectories(t *testing.T) {
	home := t.TempDir()
	for _, sub := range []string{filepath.Join(".claude", "skills"), filepath.Join(".codex", "skills")} {
		if err := os.MkdirAll(filepath.Join(home, sub), 0755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
	}
	project := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, ".claude", "skills"), 0755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}
	env := Env{GOOS: "linux", Home: home, Getenv: func(string) string { return "" }}
	projects := []skills.Project{{ID: "project-1", Name: "demo", Path: project}}
	dirs := Defaults(projects, env)
	if len(dirs) != 3 {
		t.Fatalf("expected two user and one project directory, got %d: %+v", len(dirs), dirs)
	}
	scopes := map[skills.Scope]int{}
	for _, dir := range dirs {
		scopes[dir.Scope]++
		if dir.ID == "" || !filepath.IsAbs(dir.Path) {
			t.Fatalf("invalid directory: %+v", dir)
		}
	}
	if scopes[skills.UserScope] != 2 || scopes[skills.ProjectScope] != 1 {
		t.Fatalf("unexpected scopes: %+v", scopes)
	}
}

func TestDefaultsDiscoverUserDotFolders(t *testing.T) {
	home := t.TempDir()
	for _, sub := range []string{
		filepath.Join(".claude", "skills"),
		filepath.Join(".cursor", "skills"),
		filepath.Join(".gemini", "antigravity", "skills"),
		filepath.Join(".codeium", "windsurf", "skills"),
		filepath.Join(".myagent", "skills"),
		filepath.Join(".ssh", "skills"),
		filepath.Join(".skills-hub", "skills"),
		filepath.Join(".cache", "skills"),
		filepath.Join(".no-skills", "other"),
		filepath.Join("not-a-dotdir", "skills"),
	} {
		if err := os.MkdirAll(filepath.Join(home, sub), 0755); err != nil {
			t.Fatalf("mkdir %s: %v", sub, err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".dotfile"), []byte("x"), 0644); err != nil {
		t.Fatalf("write dotfile: %v", err)
	}

	env := Env{GOOS: "linux", Home: home, Getenv: func(string) string { return "" }}
	dirs := Defaults(nil, env)

	got := map[string]skills.Discovery{}
	for _, dir := range dirs {
		if _, dup := got[dir.Agent]; dup {
			t.Fatalf("duplicate agent discovered: %s (%+v)", dir.Agent, dirs)
		}
		got[dir.Agent] = dir.Discovery
	}

	want := map[string]skills.Discovery{
		"claude":      skills.DiscoveryBuiltin,
		"cursor":      skills.DiscoveryBuiltin,
		"antigravity": skills.DiscoveryBuiltin,
		"windsurf":    skills.DiscoveryBuiltin,
		"myagent":     skills.DiscoveryAuto,
	}
	if len(got) != len(want) {
		t.Fatalf("expected %d directories (%v), got %d (%v)", len(want), want, len(got), got)
	}
	for agent, wantDiscovery := range want {
		if got[agent] != wantDiscovery {
			t.Fatalf("agent %s: expected discovery %q, got %q", agent, wantDiscovery, got[agent])
		}
	}
}

func TestEnsureDefaultsSkipsRepoSourceOverlap(t *testing.T) {
	home := t.TempDir()
	repo := filepath.Join(home, ".agents", "skills")
	other := filepath.Join(home, ".myagent", "skills")
	for _, dir := range []string{repo, other} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	cfg := skills.DefaultConfig()
	cfg.RepoSource = repo
	env := Env{GOOS: "linux", Home: home, Getenv: func(string) string { return "" }}

	added := EnsureDefaults(&cfg, nil, env)
	if len(added) != 1 || added[0].Agent != "myagent" {
		t.Fatalf("expected only myagent to be added, got %+v", added)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("config should remain valid: %v", err)
	}
}

func TestDiscoverInDir(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{
		filepath.Join(".claude", "skills"),
		".cursor",
		filepath.Join(".customagent", "skills"),
		".git",
		".github",
	} {
		if err := os.MkdirAll(filepath.Join(root, rel), 0755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
	}

	got := DiscoverInDir(root)
	byAgent := map[string]DiscoveredDir{}
	for _, item := range got {
		byAgent[item.Agent] = item
	}
	if len(byAgent) != 3 {
		t.Fatalf("expected 3 discovered dirs (claude, cursor, customagent), got %+v", got)
	}
	if !byAgent["claude"].Exists || byAgent["claude"].Relative != ".claude/skills" {
		t.Fatalf("unexpected claude entry: %+v", byAgent["claude"])
	}
	if byAgent["cursor"].Exists || byAgent["cursor"].Relative != ".cursor/skills" {
		t.Fatalf("unexpected cursor entry: %+v", byAgent["cursor"])
	}
	if !byAgent["customagent"].Exists || byAgent["customagent"].Relative != ".customagent/skills" {
		t.Fatalf("unexpected customagent entry: %+v", byAgent["customagent"])
	}
}

func TestDiscoverInDirDirectAgentFolder(t *testing.T) {
	base := t.TempDir()
	agentDir := filepath.Join(base, ".codebuddy")
	if err := os.MkdirAll(filepath.Join(agentDir, "skills"), 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	got := DiscoverInDir(agentDir)
	if len(got) != 1 || got[0].Agent != "codebuddy" || got[0].Relative != "skills" {
		t.Fatalf("expected codebuddy/skills, got %+v", got)
	}
}

func TestFolderLabel(t *testing.T) {
	if got := FolderLabel(filepath.Join("C:", "Users", "me", ".codebuddy")); got != "codebuddy" {
		t.Fatalf("expected codebuddy, got %q", got)
	}
	if got := FolderLabel(filepath.Join("C:", "Users", "me", "my-project")); got != "my-project" {
		t.Fatalf("expected my-project, got %q", got)
	}
}
