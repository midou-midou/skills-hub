package skills

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"skills-hub/internal/platform"
)

type recordingAuthorizer struct {
	mu    sync.Mutex
	calls []platform.Request
	err   error
}

func (a *recordingAuthorizer) Authorize(req platform.Request) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls = append(a.calls, req)
	return a.err
}

func (a *recordingAuthorizer) count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.calls)
}

func newTestService(t *testing.T) *Service {
	t.Helper()
	t.Setenv("SKILLS_HUB_CONFIG_DIR", t.TempDir())
	svc, err := Open(&recordingAuthorizer{})
	if err != nil {
		t.Fatalf("open service: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	root := t.TempDir()
	if err := svc.SetRepoSource(root); err != nil {
		t.Fatalf("set repo source: %v", err)
	}
	return svc
}

func addTarget(t *testing.T, svc *Service, agent string) Target {
	t.Helper()
	dir := filepath.Join(t.TempDir(), agent+"-skills")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("create target dir: %v", err)
	}
	directory := AgentDirectory{
		Agent: agent, Scope: UserScope, Path: dir, Discovery: DiscoveryCustom,
	}
	var stored AgentDirectory
	if err := svc.UpdateConfig(func(config *Config) error {
		var err error
		stored, err = config.AddDirectory(directory)
		return err
	}); err != nil {
		t.Fatalf("add directory: %v", err)
	}
	target, ok := svc.Target(stored.ID)
	if !ok {
		t.Fatalf("target %s not found", stored.ID)
	}
	return target
}

func writeSkill(t *testing.T, dir, name, description string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("mkdir skill: %v", err)
	}
	body := "# " + name + "\n"
	content := FormatFrontmatter(name, description, body)
	if err := os.WriteFile(filepath.Join(dir, SkillFileName), []byte(content), 0644); err != nil {
		t.Fatalf("write SKILL.md: %v", err)
	}
	for rel, value := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatalf("mkdir attachment dir: %v", err)
		}
		if err := os.WriteFile(path, []byte(value), 0644); err != nil {
			t.Fatalf("write attachment: %v", err)
		}
	}
}

func mustAddRepoSkill(t *testing.T, svc *Service, name, description string, files map[string]string) Skill {
	t.Helper()
	dir := filepath.Join(svc.Config().RepoSource, name)
	writeSkill(t, dir, name, description, files)
	if _, err := svc.RefreshRepo(); err != nil {
		t.Fatalf("refresh repo: %v", err)
	}
	skill, ok := svc.SkillByName(name)
	if !ok {
		t.Fatalf("skill %q not discovered after refresh", name)
	}
	return skill
}

func requireLink(t *testing.T, link, target string) {
	t.Helper()
	ok, info, err := platform.VerifyLink(link, target)
	if err != nil {
		t.Fatalf("verify link %s: %v", link, err)
	}
	if !ok {
		t.Fatalf("link %s does not point to %s (state %s, target %s)", link, target, info.State, info.Resolved)
	}
}

func requireNoLink(t *testing.T, link string) {
	t.Helper()
	info, err := platform.InspectLink(link)
	if err != nil {
		t.Fatalf("inspect %s: %v", link, err)
	}
	if info.State != platform.LinkMissing {
		t.Fatalf("expected %s to be missing, got %s", link, info.State)
	}
}
