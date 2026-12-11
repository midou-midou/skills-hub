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
	if err := svc.SetSyncRoot(root); err != nil {
		t.Fatalf("set root: %v", err)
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
		svc:            svc,
		started:        true,
		themePreset:    DefaultThemePreset,
		theme:          LightTheme(),
		importChecked:  map[string]bool{},
		importNames:    map[string]string{},
		installSkills:  map[string]bool{},
		installTargets: map[string]bool{},
	}
	app.installSkills[skill.ID] = true
	app.installTargets[target.ID] = true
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
	app.importEntries = []agentdirs.SkillEntry{{Name: "alpha", Dir: filepath.Join(app.svc.Config().SyncRoot, "alpha")}}
	app.importChecked = map[string]bool{app.importEntries[0].Dir: true}
	app.importNames = map[string]string{app.importEntries[0].Dir: "alpha"}
	app.importOpen = true
	app.mu.Unlock()
	renderTo(t, app, filepath.Join(output, "modal-import.png"))

	app.mu.Lock()
	app.importOpen = false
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
	app.migrateOpen = true
	app.migrateRoot = t.TempDir()
	app.migration, _ = app.svc.PreviewMigration(app.migrateRoot)
	app.mu.Unlock()
	renderTo(t, app, filepath.Join(output, "modal-migrate.png"))

	app.mu.Lock()
	app.migrateOpen = false
	app.editMode = 1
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
		app.tab = 5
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

func renderTo(t *testing.T, app *App, path string) {
	t.Helper()
	image := ui.Render(app.view, 1220, 820, 1)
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
