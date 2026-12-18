package desktop

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"skills-hub/internal/agentdirs"
	"skills-hub/internal/skills"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("SKILLS_HUB_CONFIG_DIR", t.TempDir())
	svc, err := skills.Open(nil)
	if err != nil {
		t.Fatalf("open service: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	root := t.TempDir()
	if err := svc.SetRepoSource(root); err != nil {
		t.Fatalf("set repo source: %v", err)
	}
	if _, err := svc.CreateSkill("alpha", "示例 Skill，用于演示代码规范与审查流程", "# Alpha Skill\n\nBody content.\n"); err != nil {
		t.Fatalf("create skill: %v", err)
	}
	if _, err := svc.CreateSkill("beta-docs", "自动生成接口文档与变更摘要", "# Beta Docs\n\nDoc helper.\n"); err != nil {
		t.Fatalf("create second skill: %v", err)
	}
	targetDir := filepath.Join(t.TempDir(), "agent-skills")
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		t.Fatalf("mkdir target: %v", err)
	}
	if err := svc.UpdateConfig(func(config *skills.Config) error {
		_, err := config.AddDirectory(skills.AgentDirectory{
			Agent: "claude", Scope: skills.UserScope, Path: targetDir, Discovery: skills.DiscoveryCustom,
		})
		return err
	}); err != nil {
		t.Fatalf("add directory: %v", err)
	}
	skill, _ := svc.SkillByName("alpha")
	target := svc.Targets()[0]
	if results := svc.Install(skills.InstallOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}}); results[0].Status != skills.StatusOK {
		t.Fatalf("install: %s %s", results[0].Status, results[0].Message)
	}
	app := &App{
		svc:           svc,
		started:       true,
		themePreset:   DefaultThemePreset,
		theme:         LightTheme(),
		installSkills: map[string]bool{},
	}
	app.installSkills[skill.ID] = true
	app.mu.Lock()
	app.reloadLocked()
	app.checks = svc.Check(nil, nil)
	app.installPreview = svc.PreviewInstall([]string{skill.ID}, []string{target.ID})
	app.mu.Unlock()
	return app
}

func TestBuiltinSolidColorPresets(t *testing.T) {
	presets := ThemePresets()
	if len(presets) != 7 {
		t.Fatalf("expected 7 built-in low-saturation solid color presets, got %d", len(presets))
	}
	seenID := map[string]bool{}
	seenHex := map[string]bool{}
	for _, preset := range presets {
		if preset.ID == "" || preset.Name == "" || preset.Hex == "" {
			t.Fatalf("preset missing metadata: %+v", preset)
		}
		if seenID[preset.ID] {
			t.Fatalf("duplicate preset ID: %s", preset.ID)
		}
		if seenHex[preset.Hex] {
			t.Fatalf("duplicate preset Hex: %s", preset.Hex)
		}
		seenID[preset.ID] = true
		seenHex[preset.Hex] = true

		light := BuildTheme(preset.ID, false)
		dark := BuildTheme(preset.ID, true)
		if light.Dark || !dark.Dark {
			t.Fatalf("mode flag mismatch for %s", preset.ID)
		}
		if light.PresetID != preset.ID || dark.PresetID != preset.ID {
			t.Fatalf("preset ID mismatch for %s", preset.ID)
		}
		if light.Accent.A != 255 || dark.Accent.A != 255 {
			t.Fatalf("accent must be a pure solid color for %s", preset.ID)
		}
	}
	// Fallback returns default preset.
	if fallback := FindPreset("unknown-id"); fallback.ID != DefaultThemePreset {
		t.Fatalf("expected fallback %q, got %q", DefaultThemePreset, fallback.ID)
	}
}

func TestSidebarSpotlightAndNavigation(t *testing.T) {
	app := newTestApp(t)
	view := ui.NewTester(app.view, 1366, 900)
	view.Move(400, 450)
	base := view.Image().RGBAAt(110, 450)
	view.Move(110, 450)
	if view.Image().RGBAAt(110, 450) == base {
		t.Fatal("sidebar did not light up under pointer")
	}
	view.Move(110, 600)
	if view.Image().RGBAAt(110, 450) != base {
		t.Fatal("spotlight did not follow pointer")
	}
	target, ok := view.Find(tabTitle(3))
	if !ok {
		t.Fatal("missing sync navigation")
	}
	view.ClickAt(target.X+5, target.Y+5)
	if app.tab != 3 {
		t.Fatal("sidebar navigation did not switch tabs")
	}
}

func TestViewRendersEveryTab(t *testing.T) {
	app := newTestApp(t)
	output := os.Getenv("SKILLS_HUB_RENDER_DIR")
	if output == "" {
		output = t.TempDir()
	}
	if err := os.MkdirAll(output, 0755); err != nil {
		t.Fatalf("mkdir output: %v", err)
	}
	for tab := 0; tab < 6; tab++ {
		app.mu.Lock()
		app.tab = tab
		app.detailOpen = false
		app.editMode = 0
		app.mu.Unlock()
		renderTo(t, app, filepath.Join(output, "tab"+string(rune('0'+tab))+".png"))
	}
	// Also render Skill detail view on tab 0.
	app.mu.Lock()
	app.tab = 0
	app.detailOpen = true
	app.mu.Unlock()
	renderTo(t, app, filepath.Join(output, "tab0-detail.png"))
}

func TestModalsRender(t *testing.T) {
	app := newTestApp(t)
	output := os.Getenv("SKILLS_HUB_RENDER_DIR")
	if output == "" {
		output = t.TempDir()
	}
	if err := os.MkdirAll(output, 0755); err != nil {
		t.Fatalf("mkdir output: %v", err)
	}
	app.mu.Lock()
	skill, _ := app.svc.SkillByName("alpha")
	app.selected = skill.ID
	app.renameOpen = true
	app.renameValue = "alpha-renamed"
	app.mu.Unlock()
	renderTo(t, app, filepath.Join(output, "modal-rename.png"))

	app.mu.Lock()
	app.renameOpen = false
	app.deleteOpen = true
	app.mu.Unlock()
	renderTo(t, app, filepath.Join(output, "modal-delete.png"))

	app.mu.Lock()
	app.deleteOpen = false
	app.editMode = 1
	app.detailOpen = true
	app.selected = ""
	app.editName = "new-skill"
	app.editBody = "Body"
	app.mu.Unlock()
	renderTo(t, app, filepath.Join(output, "editor-new.png"))
}

func TestAllSevenPresetsAndDarkThemeRender(t *testing.T) {
	app := newTestApp(t)
	output := os.Getenv("SKILLS_HUB_RENDER_DIR")
	if output == "" {
		output = t.TempDir()
	}
	if err := os.MkdirAll(output, 0755); err != nil {
		t.Fatalf("mkdir output: %v", err)
	}
	for _, preset := range ThemePresets() {
		app.mu.Lock()
		app.tab = 4
		app.themePreset = preset.ID
		app.darkMode = false
		app.theme = BuildTheme(preset.ID, false)
		app.mu.Unlock()
		renderTo(t, app, filepath.Join(output, "theme-"+preset.ID+"-light.png"))

		app.mu.Lock()
		app.darkMode = true
		app.theme = BuildTheme(preset.ID, true)
		app.mu.Unlock()
		renderTo(t, app, filepath.Join(output, "theme-"+preset.ID+"-dark.png"))
	}
}

func TestThemePreferencePersistsInConfig(t *testing.T) {
	t.Setenv("SKILLS_HUB_CONFIG_DIR", t.TempDir())
	svc, err := skills.Open(nil)
	if err != nil {
		t.Fatalf("open service: %v", err)
	}
	defer svc.Close()

	if err := svc.UpdateConfig(func(cfg *skills.Config) error {
		cfg.ThemePreset = "sage"
		cfg.ThemeDark = true
		return nil
	}); err != nil {
		t.Fatalf("save theme preference: %v", err)
	}

	reloaded, err := skills.LoadConfig()
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	if reloaded.ThemePreset != "sage" || !reloaded.ThemeDark {
		t.Fatalf("expected sage+dark persisted, got preset=%q dark=%v", reloaded.ThemePreset, reloaded.ThemeDark)
	}
}

func TestAutoDiscoverIfEmptyOnStartup(t *testing.T) {
	t.Setenv("SKILLS_HUB_CONFIG_DIR", t.TempDir())
	home := t.TempDir()
	for _, sub := range []string{filepath.Join(".claude", "skills"), filepath.Join(".custombot", "skills")} {
		if err := os.MkdirAll(filepath.Join(home, sub), 0755); err != nil {
			t.Fatalf("mkdir %s: %v", sub, err)
		}
	}
	svc, err := skills.Open(nil)
	if err != nil {
		t.Fatalf("open service: %v", err)
	}
	defer svc.Close()

	app := &App{
		svc:           svc,
		installSkills: map[string]bool{},
	}
	env := agentdirs.Env{GOOS: "linux", Home: home, Getenv: func(string) string { return "" }}

	app.mu.Lock()
	app.reloadLocked()
	app.autoDiscoverIfEmptyLocked(env)
	gotCount := len(app.config.Directories)
	app.mu.Unlock()
	if gotCount != 2 {
		t.Fatalf("expected 2 auto-discovered directories, got %d", gotCount)
	}

	// Removing one directory leaves a non-empty list; a subsequent startup pass
	// must not re-add the removed directory.
	if err := svc.UpdateConfig(func(cfg *skills.Config) error {
		for _, dir := range cfg.Directories {
			if dir.Agent == "custombot" {
				cfg.RemoveDirectory(dir.ID)
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("remove directory: %v", err)
	}

	app.mu.Lock()
	app.reloadLocked()
	app.autoDiscoverIfEmptyLocked(env)
	gotAfter := len(app.config.Directories)
	app.mu.Unlock()
	if gotAfter != 1 {
		t.Fatalf("expected removed directory to stay removed when list is non-empty, got %d", gotAfter)
	}
}

func TestBottomLiquidGlassNoticesRender(t *testing.T) {
	app := newTestApp(t)
	output := t.TempDir()
	app.mu.Lock()
	app.tab = 0
	app.busy = true
	app.progress = Progress{Running: true, Title: "同步中"}
	app.notices = []Notice{
		{ID: 1, Level: NoticeInfo, Title: "普通提示", Message: "所有技能均已是最新状态"},
		{ID: 2, Level: NoticeSuccess, Title: "一键同步技能完成", Message: "成功 2 项"},
		{ID: 3, Level: NoticeWarning, Title: "部分目标存在冲突", Message: "1 项需要确认"},
		{ID: 4, Level: NoticeError, Title: "同步失败", Message: "目标目录无写入权限"},
	}
	app.mu.Unlock()
	renderTo(t, app, filepath.Join(output, "notices-liquid-glass.png"))
}

func TestSkillDirectoryRelationsUI(t *testing.T) {
	app := newTestApp(t)
	skill, ok := app.svc.SkillByName("alpha")
	if !ok {
		t.Fatal("missing alpha skill")
	}
	if err := app.svc.SyncDefaultEligibility(); err != nil {
		t.Fatalf("sync default eligibility: %v", err)
	}
	if _, err := app.svc.SetSyncSelection([]string{skill.ID}); err != nil {
		t.Fatalf("set sync selection: %v", err)
	}
	app.mu.Lock()
	app.reloadLocked()
	app.checks = app.svc.Check(nil, nil)
	app.tab = 0
	app.libraryView = 0
	app.mu.Unlock()

	view := ui.NewTester(app.view, 1366, 900)
	// Card view should show directory chip for synced skill.
	chip, ok := view.Find("claude")
	if !ok {
		t.Fatal("expected claude directory chip in library card view")
	}
	// Clicking chip opens skill detail directly on 同步目录 tab (tab 2).
	view.ClickAt(chip.X+5, chip.Y+5)
	if !app.detailOpen || app.detailTab != 2 {
		t.Fatalf("expected detail drawer open on tab 2, got open=%v tab=%d", app.detailOpen, app.detailTab)
	}
	if _, ok := view.Find("用户级"); !ok {
		t.Fatal("expected scope tag 用户级 in skill detail sync tab")
	}

	// Switch to list view and verify column header + directory chips.
	app.mu.Lock()
	app.detailOpen = false
	app.libraryView = 1
	app.mu.Unlock()
	view = ui.NewTester(app.view, 1366, 900)
	if _, ok := view.Find("同步目录"); !ok {
		t.Fatal("expected 同步目录 column header in library list view")
	}

	// Switch to 同步目录 tab and verify subtitle, count badge, and directory detail drawer.
	app.mu.Lock()
	app.tab = 3
	app.mu.Unlock()
	view = ui.NewTester(app.view, 1366, 900)
	if _, ok := view.Find("展示自动识别的 Agent 内置技能目录与手动添加的同步目录，开启同步后将自动关联技能。"); !ok {
		t.Fatal("expected optimized subtitle on directories page")
	}
	badge, ok := view.Find("已同步 1/1 项")
	if !ok {
		t.Fatal("expected synced skill count badge on directory row")
	}
	// Clicking directory row opens directory detail drawer.
	view.ClickAt(badge.X+5, badge.Y+5)
	if !app.dirDetailOpen {
		t.Fatal("expected directory detail drawer to open")
	}
	if _, ok := view.Find("alpha"); !ok {
		t.Fatal("expected linked skill alpha inside directory detail drawer")
	}
}

func renderTo(t *testing.T, app *App, path string) {
	t.Helper()
	image := ui.Render(app.view, 1366, 900, 1)
	if image == nil {
		t.Fatalf("view did not render")
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create image: %v", err)
	}
	if err := png.Encode(file, image); err != nil {
		file.Close()
		t.Fatalf("encode image: %v", err)
	}
	file.Close()
}
