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

func TestScanDirectoryReportsSkippedEntries(t *testing.T) {
	dir := t.TempDir()
	valid := filepath.Join(dir, "alpha")
	if err := os.MkdirAll(valid, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(valid, skills.SkillFileName), []byte("---\nname: alpha\ndescription: demo\n---\nbody"), 0644); err != nil {
		t.Fatalf("write skill: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "incomplete"), 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	outside := t.TempDir()
	link := filepath.Join(dir, "outside-link")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	report := ScanDirectory(skills.AgentDirectory{
		ID: "dir-1", Agent: "claude", Scope: skills.UserScope, Path: dir, Discovery: skills.DiscoveryBuiltin,
	})
	if !report.Available {
		t.Fatalf("directory should be available: %s", report.Error)
	}
	if len(report.Skills) != 1 {
		t.Fatalf("expected one skill, got %+v", report.Skills)
	}
	if report.Skills[0].Name != "alpha" || report.Skills[0].Description != "demo" {
		t.Fatalf("unexpected skill: %+v", report.Skills[0])
	}
	if len(report.Skipped) != 2 {
		t.Fatalf("expected two skipped entries, got %+v", report.Skipped)
	}
}

func TestScanReportsUnavailableDirectory(t *testing.T) {
	report := ScanDirectory(skills.AgentDirectory{
		ID: "dir-1", Agent: "claude", Scope: skills.UserScope,
		Path: filepath.Join(t.TempDir(), "missing"),
	})
	if report.Available || report.Error == "" {
		t.Fatalf("missing directory should be reported unavailable")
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
