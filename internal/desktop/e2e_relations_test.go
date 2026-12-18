package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"skills-hub/internal/skills"
)

func TestE2ESkillDirectoryRelationsWorkflow(t *testing.T) {
	t.Setenv("SKILLS_HUB_CONFIG_DIR", t.TempDir())
	svc, err := skills.Open(nil)
	if err != nil {
		t.Fatalf("open service: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })

	repoRoot := t.TempDir()
	if err := svc.SetRepoSource(repoRoot); err != nil {
		t.Fatalf("set repo source: %v", err)
	}
	alpha, err := svc.CreateSkill("alpha", "代码审查与规范检查技能", "# Alpha\n\nReview checklist.\n")
	if err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	if _, err := svc.CreateSkill("beta-docs", "自动生成接口文档与变更摘要", "# Beta Docs\n\nDoc helper.\n"); err != nil {
		t.Fatalf("create beta-docs: %v", err)
	}

	// Prepare 4 directories: 2 user enabled, 1 project enabled, 1 user disabled.
	claudeDir := filepath.Join(t.TempDir(), "claude-skills")
	cursorDir := filepath.Join(t.TempDir(), "cursor-skills")
	windsurfDir := filepath.Join(t.TempDir(), "windsurf-skills")
	projectRoot := filepath.Join(t.TempDir(), "demo-app")
	projectCodexDir := filepath.Join(projectRoot, ".codex", "skills")
	for _, dir := range []string{claudeDir, cursorDir, windsurfDir, projectCodexDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	var codexID, cursorID string
	if err := svc.UpdateConfig(func(cfg *skills.Config) error {
		proj, err := cfg.AddProject("demo-app", projectRoot)
		if err != nil {
			return err
		}
		if _, err := cfg.AddDirectory(skills.AgentDirectory{
			Agent: "claude", Scope: skills.UserScope, Path: claudeDir, Discovery: skills.DiscoveryBuiltin,
		}); err != nil {
			return err
		}
		dCursor, err := cfg.AddDirectory(skills.AgentDirectory{
			Agent: "cursor", Scope: skills.UserScope, Path: cursorDir, Discovery: skills.DiscoveryBuiltin,
		})
		if err != nil {
			return err
		}
		cursorID = dCursor.ID
		dCodex, err := cfg.AddDirectory(skills.AgentDirectory{
			Agent: "codex", Scope: skills.ProjectScope, ProjectID: proj.ID, Path: projectCodexDir, Discovery: skills.DiscoveryAuto,
		})
		if err != nil {
			return err
		}
		codexID = dCodex.ID
		if _, err := cfg.AddDirectory(skills.AgentDirectory{
			Agent: "windsurf", Scope: skills.UserScope, Path: windsurfDir, Discovery: skills.DiscoveryCustom, SyncDisabled: true,
		}); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatalf("configure directories: %v", err)
	}

	if err := svc.SyncDefaultEligibility(); err != nil {
		t.Fatalf("sync default eligibility: %v", err)
	}
	if results, err := svc.SetSyncSelection([]string{alpha.ID}); err != nil {
		t.Fatalf("set sync selection: %v", err)
	} else {
		for _, res := range results {
			if !res.Status.Success() {
				t.Fatalf("unexpected link failure: %+v", res)
			}
		}
	}
	if report := svc.SyncSelection(skills.SyncOptions{}); len(report) == 0 || !report[0].Status.Success() {
		t.Fatalf("sync selection failed: %+v", report)
	}

	app := &App{
		svc:           svc,
		started:       true,
		themePreset:   DefaultThemePreset,
		theme:         LightTheme(),
		installSkills: map[string]bool{alpha.ID: true},
	}
	app.mu.Lock()
	app.reloadLocked()
	app.checks = svc.Check(nil, nil)
	app.tab = 0
	app.libraryView = 0
	app.mu.Unlock()

	outDir := os.Getenv("SKILLS_HUB_E2E_DIR")
	maybeRender := func(name string) {
		if outDir == "" {
			return
		}
		if err := os.MkdirAll(outDir, 0755); err != nil {
			t.Fatalf("mkdir e2e output: %v", err)
		}
		renderTo(t, app, filepath.Join(outDir, name))
	}

	// 1. Card view: verify chips for synced alpha and "未关联同步目录" for unsynced beta-docs.
	view := ui.NewTester(app.view, 1366, 900)
	for _, want := range []string{"alpha", "beta-docs", "claude", "cursor", "codex · demo-app", "已同步", "未同步", "未关联同步目录"} {
		if _, ok := view.Find(want); !ok {
			t.Fatalf("card view missing %q", want)
		}
	}
	maybeRender("e2e-01-library-cards.png")

	// 2. Click a directory chip -> opens skill detail directly on 同步目录 tab.
	chip, ok := view.Find("claude")
	if !ok {
		t.Fatal("missing claude chip")
	}
	view.ClickAt(chip.X+5, chip.Y+5)
	if !app.detailOpen || app.detailTab != 2 {
		t.Fatalf("expected detail drawer open on tab 2, got open=%v tab=%d", app.detailOpen, app.detailTab)
	}
	for _, want := range []string{"已同步 3/3 个启用目录", "已启用同步目录 (3)", "未开启同步的目录 (1)", "windsurf", "未开启", "demo-app", "用户级"} {
		if _, ok := view.Find(want); !ok {
			t.Fatalf("skill detail sync tab missing %q", want)
		}
	}
	maybeRender("e2e-03-skill-detail-sync-tab.png")

	// 3. List view + directory filter.
	app.mu.Lock()
	app.detailOpen = false
	app.libraryView = 1
	app.mu.Unlock()
	view = ui.NewTester(app.view, 1366, 900)
	if _, ok := view.Find("同步目录"); !ok {
		t.Fatal("list view missing 同步目录 column header")
	}
	maybeRender("e2e-02-library-list.png")

	app.mu.Lock()
	app.dirFilter = codexID
	app.mu.Unlock()
	view = ui.NewTester(app.view, 1366, 900)
	if _, ok := view.Find("alpha"); !ok {
		t.Fatal("directory filter should include alpha")
	}
	if _, ok := view.Find("beta-docs"); ok {
		t.Fatal("directory filter should exclude unsynced beta-docs")
	}

	// 4. Directories page: subtitle, count badges, reverse detail drawer, and jump-back to skill detail.
	app.mu.Lock()
	app.dirFilter = ""
	app.tab = 3
	app.mu.Unlock()
	view = ui.NewTester(app.view, 1366, 900)
	if _, ok := view.Find("展示自动识别的 Agent 内置技能目录与手动添加的同步目录，开启同步后将自动关联技能。"); !ok {
		t.Fatal("directories page missing optimized subtitle")
	}
	badge, ok := view.Find("已同步 1/1 项")
	if !ok {
		t.Fatal("directories page missing synced count badge")
	}
	maybeRender("e2e-04-directories.png")

	view.ClickAt(badge.X+5, badge.Y+5)
	if !app.dirDetailOpen {
		t.Fatal("clicking directory row should open directory detail drawer")
	}
	// Re-mount tester so the drawer finishes its slide-in transition before interacting inside it.
	view = ui.NewTester(app.view, 1366, 900)
	for _, want := range []string{"关联技能 · 共 2 项", "健康 1", "alpha", "beta-docs"} {
		if _, ok := view.Find(want); !ok {
			t.Fatalf("directory detail drawer missing %q", want)
		}
	}
	maybeRender("e2e-05-directory-detail-drawer.png")

	// Click alpha inside directory detail drawer -> jump back to library + skill detail sync tab.
	alphaRow, ok := view.Find("alpha")
	if !ok {
		t.Fatal("missing alpha in directory detail drawer")
	}
	view.ClickAt(alphaRow.X+5, alphaRow.Y+5)
	if app.dirDetailOpen || app.tab != 0 || !app.detailOpen || app.detailTab != 2 {
		t.Fatalf("expected jump-back to tab 0 skill detail tab 2, got dirOpen=%v tab=%d detailOpen=%v detailTab=%d",
			app.dirDetailOpen, app.tab, app.detailOpen, app.detailTab)
	}

	// 5. Simulate a real link conflict in cursor directory and verify anomaly surfacing end-to-end.
	cursorLink := filepath.Join(cursorDir, "alpha")
	if err := os.RemoveAll(cursorLink); err != nil {
		t.Fatalf("remove cursor link: %v", err)
	}
	if err := os.MkdirAll(cursorLink, 0755); err != nil {
		t.Fatalf("create conflicting dir: %v", err)
	}
	_ = cursorID
	checks := svc.Check(nil, nil)
	app.mu.Lock()
	app.detailOpen = false
	app.libraryView = 0
	app.tab = 0
	app.reloadLocked()
	app.checks = checks
	app.mu.Unlock()

	view = ui.NewTester(app.view, 1366, 900)
	for _, want := range []string{"异常 2/3", "异常  1"} {
		if _, ok := view.Find(want); !ok {
			t.Fatalf("library view missing anomaly indicator %q", want)
		}
	}
	maybeRender("e2e-06-conflict-library.png")

	app.mu.Lock()
	app.tab = 3
	app.mu.Unlock()
	view = ui.NewTester(app.view, 1366, 900)
	if _, ok := view.Find("1 项异常"); !ok {
		t.Fatal("directories page missing 1 项异常 badge after conflict")
	}
	maybeRender("e2e-07-conflict-directories.png")
}
