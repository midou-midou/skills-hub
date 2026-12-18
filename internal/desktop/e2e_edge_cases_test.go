package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"skills-hub/internal/skills"
)

func waitNotBusy(t *testing.T, app *App) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		app.mu.Lock()
		busy := app.busy
		app.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("timed out waiting for background job to finish")
}

func TestEdgeCasesSkillCreationValidation(t *testing.T) {
	app := newTestApp(t)

	// 1. Empty and whitespace-only skill name: blocked on UI layer with warning notice, no disk change.
	for _, emptyName := range []string{"", "   ", "\t\n"} {
		app.mu.Lock()
		app.notices = nil
		app.beginCreateLocked()
		app.editName = emptyName
		app.editBody = "body"
		app.saveEditorLocked(false)
		notices := append([]Notice(nil), app.notices...)
		stillCreating := app.editMode == 1
		app.mu.Unlock()

		if !stillCreating {
			t.Fatalf("empty name %q should keep create editor open", emptyName)
		}
		if len(notices) == 0 || notices[0].Level != NoticeWarning || !strings.Contains(notices[0].Title, "请输入技能名称") {
			t.Fatalf("empty name %q expected warning notice, got %+v", emptyName, notices)
		}
	}

	// 2. Illegal characters, path traversal, Windows reserved names, too long, and duplicate name.
	badNames := []struct {
		name      string
		wantError string
	}{
		{"bad/name", "invalid skill name"},
		{"bad\\name", "invalid skill name"},
		{"bad:name", "invalid skill name"},
		{"bad*name?", "invalid skill name"},
		{"..", "invalid skill name"},
		{"trailing.", "invalid skill name"},
		{"CON", "reserved skill name"},
		{"NUL", "reserved skill name"},
		{"COM1", "reserved skill name"},
		{strings.Repeat("a", 101), "too long"},
		{"alpha", "already exists"},
	}

	for _, tc := range badNames {
		app.mu.Lock()
		app.notices = nil
		app.beginCreateLocked()
		app.editName = tc.name
		app.editBody = "body"
		app.saveEditorLocked(false)
		app.mu.Unlock()

		waitNotBusy(t, app)

		app.mu.Lock()
		notices := append([]Notice(nil), app.notices...)
		stillCreating := app.editMode == 1
		app.mu.Unlock()

		if !stillCreating {
			t.Fatalf("bad name %q should keep editor open after failure", tc.name)
		}
		if len(notices) == 0 || notices[0].Level != NoticeError {
			t.Fatalf("bad name %q expected error notice, got %+v", tc.name, notices)
		}
		if !strings.Contains(notices[0].Message, tc.wantError) && !strings.Contains(notices[0].Title, tc.wantError) {
			t.Fatalf("bad name %q expected error containing %q, got title=%q msg=%q", tc.name, tc.wantError, notices[0].Title, notices[0].Message)
		}
	}
}

func TestEdgeCasesDeletedLinkAndTargetRecovery(t *testing.T) {
	app := newTestApp(t)
	skill, _ := app.svc.SkillByName("alpha")
	if err := app.svc.SyncDefaultEligibility(); err != nil {
		t.Fatalf("sync default eligibility: %v", err)
	}
	if _, err := app.svc.SetSyncSelection([]string{skill.ID}); err != nil {
		t.Fatalf("set sync selection: %v", err)
	}
	app.svc.SyncSelection(skills.SyncOptions{})

	target := app.svc.Targets()[0]
	linkPath := target.LinkPath(skill.Name)

	// 1. User manually deletes the created link on disk.
	if err := os.Remove(linkPath); err != nil {
		t.Fatalf("remove link: %v", err)
	}
	checks := app.svc.Check(nil, nil)
	app.mu.Lock()
	app.reloadLocked()
	app.checks = checks
	app.tab = 0
	app.mu.Unlock()

	view := ui.NewTester(app.view, 1366, 900)
	if _, ok := view.Find("异常"); !ok {
		t.Fatal("expected 异常 badge in library after link deletion")
	}

	// Open detail sync tab: should show 未安装 and 重试.
	app.mu.Lock()
	app.selectSkillLocked(skill.ID)
	app.detailTab = 2
	app.detailOpen = true
	app.mu.Unlock()
	view = ui.NewTester(app.view, 1366, 900)
	if _, ok := view.Find("未安装"); !ok {
		t.Fatal("expected 未安装 badge in skill detail sync tab after link deletion")
	}
	if _, ok := view.Find("重试"); !ok {
		t.Fatal("expected 重试 button in skill detail sync tab after link deletion")
	}

	// Sync / retry should automatically recreate the link and restore healthy state.
	report := app.svc.SyncSelection(skills.SyncOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}})
	if len(report) == 0 || !report[0].Status.Success() {
		t.Fatalf("expected sync retry to restore deleted link, got %+v", report)
	}
	checks = app.svc.Check(nil, nil)
	app.mu.Lock()
	app.reloadLocked()
	app.checks = checks
	app.detailOpen = false
	app.mu.Unlock()

	view = ui.NewTester(app.view, 1366, 900)
	if _, ok := view.Find("已同步"); !ok {
		t.Fatal("expected 已同步 badge after link recovery")
	}

	// 2. User deletes the entire target directory itself.
	if err := os.RemoveAll(target.Path); err != nil {
		t.Fatalf("remove target dir: %v", err)
	}
	checks = app.svc.Check(nil, nil)
	app.mu.Lock()
	app.reloadLocked()
	app.checks = checks
	app.mu.Unlock()
	view = ui.NewTester(app.view, 1366, 900)
	if _, ok := view.Find("异常"); !ok {
		t.Fatal("expected 异常 badge after target directory deletion")
	}
	// Sync should recreate the target directory and link cleanly.
	report = app.svc.SyncSelection(skills.SyncOptions{SkillIDs: []string{skill.ID}})
	if len(report) == 0 || !report[0].Status.Success() {
		t.Fatalf("expected sync to recreate deleted target directory, got %+v", report)
	}
	if _, err := os.Lstat(linkPath); err != nil {
		t.Fatalf("expected recreated link at %s, got err=%v", linkPath, err)
	}

	// 3. User replaces link with a plain directory (conflict): sync must NOT overwrite it.
	if err := os.Remove(linkPath); err != nil {
		t.Fatalf("remove link for conflict: %v", err)
	}
	userFile := filepath.Join(linkPath, "keep-me.txt")
	if err := os.MkdirAll(linkPath, 0755); err != nil {
		t.Fatalf("mkdir conflicting dir: %v", err)
	}
	if err := os.WriteFile(userFile, []byte("user data"), 0644); err != nil {
		t.Fatalf("write user file: %v", err)
	}
	report = app.svc.SyncSelection(skills.SyncOptions{SkillIDs: []string{skill.ID}})
	if len(report) == 0 || report[0].Status.Success() {
		t.Fatalf("expected sync to fail on conflict rather than overwrite, got %+v", report)
	}
	data, err := os.ReadFile(userFile)
	if err != nil || string(data) != "user data" {
		t.Fatalf("conflict resolution must preserve user directory content, err=%v data=%q", err, data)
	}
}

func TestEdgeCasesDeletedRepoSourceOnStartupAndRuntime(t *testing.T) {
	// Case A: Repo source deleted before app starts (startup open).
	cfgDir := t.TempDir()
	t.Setenv("SKILLS_HUB_CONFIG_DIR", cfgDir)
	repoDir := t.TempDir()

	svc1, err := skills.Open(nil)
	if err != nil {
		t.Fatalf("open svc1: %v", err)
	}
	if err := svc1.SetRepoSource(repoDir); err != nil {
		t.Fatalf("set repo source: %v", err)
	}
	if _, err := svc1.CreateSkill("alpha", "desc", "# Alpha\n"); err != nil {
		t.Fatalf("create skill: %v", err)
	}
	_ = svc1.Close()

	// Delete the entire repo source directory on disk.
	if err := os.RemoveAll(repoDir); err != nil {
		t.Fatalf("remove repoDir: %v", err)
	}

	svc2, err := skills.Open(nil)
	if err != nil {
		t.Fatalf("open svc2 should not fatal when repo source is missing: %v", err)
	}
	defer svc2.Close()
	if svc2.HasStore() {
		t.Fatal("expected HasStore() == false when repo source was deleted before startup")
	}
	if svc2.StoreError() == nil {
		t.Fatal("expected StoreError() != nil when repo source was deleted before startup")
	}

	app := &App{
		svc:           svc2,
		started:       true,
		themePreset:   DefaultThemePreset,
		theme:         LightTheme(),
		installSkills: map[string]bool{},
	}
	app.mu.Lock()
	app.reloadLocked()
	app.tab = 0
	app.mu.Unlock()

	view := ui.NewTester(app.view, 1366, 900)
	if _, ok := view.Find("技能仓库目录不可用"); !ok {
		t.Error("Case A UX gap: startup with deleted repo source does not explain that configured repo is unavailable")
	}

	// Case B: Repo source deleted while app is running.
	appB := newTestApp(t)
	skill, _ := appB.svc.SkillByName("alpha")
	if err := appB.svc.SyncDefaultEligibility(); err != nil {
		t.Fatalf("sync default eligibility: %v", err)
	}
	if _, err := appB.svc.SetSyncSelection([]string{skill.ID}); err != nil {
		t.Fatalf("set sync selection: %v", err)
	}
	appB.svc.SyncSelection(skills.SyncOptions{})

	runningRepo := appB.svc.Config().RepoSource
	if err := os.RemoveAll(runningRepo); err != nil {
		t.Fatalf("remove running repo: %v", err)
	}
	checks := appB.svc.Check(nil, nil)
	report := appB.svc.SyncSelection(skills.SyncOptions{})
	if len(report) == 0 || report[0].Status != skills.StatusSourceUnavailable {
		t.Fatalf("expected StatusSourceUnavailable when repo deleted at runtime, got %+v", report)
	}
	appB.mu.Lock()
	appB.reloadLocked()
	appB.checks = checks
	appB.tab = 0
	appB.mu.Unlock()

	viewB := ui.NewTester(appB.view, 1366, 900)
	if _, ok := viewB.Find("源仓库目录不可用"); !ok {
		t.Error("Case B UX gap: runtime deletion of repo source does not show an alert banner in library view")
	}
}

func TestEdgeCasesExternalEditConflict(t *testing.T) {
	app := newTestApp(t)
	skill, _ := app.svc.SkillByName("alpha")

	app.mu.Lock()
	app.selectSkillLocked(skill.ID)
	app.detailOpen = true
	app.beginEditFileLocked(skill.ID, skills.SkillFileName)
	app.editBody = "# My local edit\n"
	app.mu.Unlock()

	// External editor modifies SKILL.md while drawer is open.
	skillMD := filepath.Join(app.svc.SkillDir(skill), skills.SkillFileName)
	if err := os.WriteFile(skillMD, []byte("# External modification\n"), 0644); err != nil {
		t.Fatalf("external edit: %v", err)
	}

	app.mu.Lock()
	app.saveEditorLocked(false)
	app.mu.Unlock()
	waitNotBusy(t, app)

	app.mu.Lock()
	conflict := app.editConflict
	app.mu.Unlock()
	if !conflict {
		t.Fatal("expected editConflict == true on external modification")
	}
	view := ui.NewTester(app.view, 1366, 900)
	for _, want := range []string{"检测到外部修改冲突", "载入外部版本", "保留我的内容"} {
		if _, ok := view.Find(want); !ok {
			t.Fatalf("expected conflict UI element %q", want)
		}
	}
}
