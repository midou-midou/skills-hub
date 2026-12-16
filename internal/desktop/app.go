// Package desktop builds the native Skills Hub window on top of the skills
// service. It owns UI state only; every filesystem decision goes through the
// service.
package desktop

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"skills-hub/internal/agentdirs"
	"skills-hub/internal/platform"
	"skills-hub/internal/skills"
)

// App is the window state. Every field is guarded by mu: the view holds it
// while building, background jobs take it before publishing results.
type App struct {
	skillActionsOpen     bool
	eligibilityOpen      bool
	eligibilityDirectory skills.AgentDirectory

	selectionDraft        map[string]bool
	hideWindow            func()
	directoryForm         bool
	remoteIntervalSource  string
	remoteIntervalInput   string
	remoteIntervalFocused bool
	replaceDirectoryID    string
	replaceDirectoryPath  string
	mu                    sync.Mutex
	svc                   *skills.Service
	openErr               error
	auth                  platform.Authorizer
	services              ui.Services
	servicesSet           bool
	started               bool

	theme       Theme
	themePreset string
	darkMode    bool

	tab      int
	status   string
	busy     bool
	progress Progress
	results  []skills.Result

	config        skills.Config
	skills        []skills.Skill
	targets       []skills.Target
	installations []skills.Installation
	checks        []skills.CheckResult

	query       string
	agentFilter string
	scopeFilter int
	stateFilter string

	detailTab  int
	detailOpen bool
	selected   string
	files      []skills.FileEntry
	detailText string
	detailMD5  string
	detailPath string

	repoSourceInput string
	projectName     string
	projectPath     string
	customAgent     string
	customPath      string
	customScope     int
	customProject   string

	installSkills   map[string]bool
	selectionSource string
	installPreview  []skills.InstallPreview
	installMessage  string

	editMode     int
	editName     string
	editDesc     string
	editBody     string
	editFile     string
	editOriginal string
	editConflict bool
	editExpected string
	editMessage  string

	renameOpen    bool
	renameValue   string
	renameMessage string

	deleteOpen    bool
	deleteMessage string

	rebuildConfirm  bool
	rebuildMessage  string
	pendingCount    int
	maintenanceOpen bool

	formMessage string
}

// Run starts the native window.
func Run() {
	app := &App{
		installSkills: map[string]bool{},
	}
	auth := platform.SystemAuthorizer{}
	svc, err := skills.Open(auth)
	app.svc = svc
	app.auth = auth
	app.openErr = err
	if err != nil {
		app.status = "配置无法读取：" + err.Error()
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if svc != nil {
			svc.RunBackground(ctx, func() {
				app.mu.Lock()
				if app.started && !app.busy {
					app.reloadLocked()
				}
				app.mu.Unlock()
				app.invalidate()
			})
		}
	}()

	var (
		quitting     atomic.Bool
		shutdownOnce sync.Once
		trayMu       sync.Mutex
		trayRef      *mygo.Tray
	)
	shutdown := func() {
		shutdownOnce.Do(func() {
			quitting.Store(true)
			cancel()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
			}
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				app.mu.Lock()
				busy := app.busy
				app.mu.Unlock()
				if !busy {
					break
				}
				time.Sleep(25 * time.Millisecond)
			}
			trayMu.Lock()
			tray := trayRef
			trayRef = nil
			trayMu.Unlock()
			if tray != nil {
				tray.Destroy()
			}
			if svc != nil {
				_ = svc.Close()
			}
		})
	}
	requestQuit := func() {
		quitting.Store(true)
		mygo.App.Quit()
	}

	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	go func() {
		select {
		case <-sigCh:
			requestQuit()
		case <-ctx.Done():
		}
	}()

	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		quitting.Store(true)
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		shutdown()
	})
	mygo.App.WhenReady(func() {
		window := mygo.NewWindow(mygo.WindowOptions{
			Title:     "Skills Hub",
			Width:     1366,
			Height:    900,
			MinWidth:  980,
			MinHeight: 660,
			StateKey:  "main",
			Content:   ui.View(app.view),
		})
		app.hideWindow = window.Close
		open := func() {
			app.mu.Lock()
			app.reloadLocked()
			app.mu.Unlock()
			window.Show()
			window.Restore()
		}
		menu := mygo.NewMenu([]*mygo.MenuItem{
			{Label: "打开 Skills Hub", Click: func(*mygo.MenuItem, *mygo.Window) { open() }},
			{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { requestQuit() }},
		})
		tray, trayErr := mygo.NewTray(mygo.TrayOptions{ID: "skills-hub", Title: "Skills Hub", ToolTip: "Skills Hub", Icon: trayIcon(), Menu: menu})
		if trayErr == nil {
			trayMu.Lock()
			trayRef = tray
			trayMu.Unlock()
			tray.OnClick(open)
		}
		window.OnClose(func(event *mygo.CloseEvent) {
			if quitting.Load() {
				return
			}
			event.PreventDefault()
			if trayErr != nil {
				window.Minimize()
				return
			}
			window.Hide()
		})
	})
	runErr := mygo.App.Run()
	shutdown()
	if runErr != nil {
		log.Print(runErr)
	}
}

func trayIcon() []byte {
	icon := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for y := 4; y < 20; y++ {
		for x := 4; x < 20; x++ {
			if x >= 9 && x <= 14 && (y == 8 || y == 12 || y == 16) {
				icon.Set(x, y, color.White)
			} else {
				icon.Set(x, y, color.RGBA{R: 62, G: 88, B: 165, A: 255})
			}
		}
	}
	var encoded bytes.Buffer
	_ = png.Encode(&encoded, icon)
	return encoded.Bytes()
}

func (a *App) view(c *ui.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.servicesSet {
		a.services = c.Services()
		a.servicesSet = true
	}
	if !a.started {
		a.started = true
		a.reloadLocked()
		a.autoDiscoverIfEmptyLocked(agentdirs.CurrentEnv())
		a.themePreset = FindPreset(a.config.ThemePreset).ID
		a.darkMode = a.config.ThemeDark
		a.theme = BuildTheme(a.themePreset, a.darkMode)
		if a.svc != nil {
			a.svc.SetProgress(a.reportProgress)
		}
		if a.svc != nil && a.svc.HasStore() {
			a.startJobLocked("启动检查", func() ([]skills.Result, error) {
				return a.svc.RecoverPending(), nil
			}, func() {
				a.checks = a.svc.Check(nil, nil)
			})
		}
		if a.svc != nil {
			a.repoSourceInput = a.config.RepoSource
		}
	}
	if a.theme.PresetID == "" {
		if a.themePreset == "" {
			a.themePreset = FindPreset(a.config.ThemePreset).ID
		}
		a.theme = BuildTheme(a.themePreset, a.darkMode)
	}
	a.render(c)
}

func (a *App) autoDiscoverIfEmptyLocked(env agentdirs.Env) {
	if a.svc == nil || len(a.config.Directories) > 0 {
		return
	}
	if len(agentdirs.Defaults(a.config.Projects, env)) == 0 {
		return
	}
	if err := a.svc.UpdateConfig(func(config *skills.Config) error {
		if len(config.Directories) > 0 {
			return nil
		}
		agentdirs.EnsureDefaults(config, config.Projects, env)
		return nil
	}); err == nil {
		a.reloadLocked()
	}
}

// applyThemeLocked switches the active solid color theme preset and/or mode,
// then persists the preference to config.json in the background.
func (a *App) applyThemeLocked(presetID string, dark bool) {
	preset := FindPreset(presetID)
	a.themePreset = preset.ID
	a.darkMode = dark
	a.theme = BuildTheme(preset.ID, dark)
	a.config.ThemePreset = preset.ID
	a.config.ThemeDark = dark
	if a.svc != nil {
		svc := a.svc
		savedPreset := preset.ID
		savedDark := dark
		go func() {
			_ = svc.UpdateConfig(func(cfg *skills.Config) error {
				cfg.ThemePreset = savedPreset
				cfg.ThemeDark = savedDark
				return nil
			})
		}()
	}
}

// startJobLocked runs one operation off the UI thread. The caller holds mu.
func (a *App) startJobLocked(title string, fn func() ([]skills.Result, error), after func()) {
	if a.busy {
		a.formMessage = "已有操作正在执行"
		return
	}
	a.busy = true
	a.progress = Progress{Running: true, Title: title}
	a.status = title + "…"
	go func() {
		results, err := fn()
		a.mu.Lock()
		a.busy = false
		a.progress = Progress{}
		if after != nil {
			after()
		}
		a.reloadLocked()
		if err != nil {
			a.status = title + "失败：" + err.Error()
			a.results = results
		} else {
			a.results = results
			a.status = title + "完成：" + summarize(results)
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

// startTaskLocked runs work that returns an error only.
func (a *App) startTaskLocked(title string, fn func() error, after func()) {
	a.startJobLocked(title, func() ([]skills.Result, error) {
		return nil, fn()
	}, after)
}

func (a *App) invalidate() {
	a.mu.Lock()
	services := a.services
	ready := a.servicesSet
	a.mu.Unlock()
	if ready {
		services.Invalidate()
	}
}

// reportProgress receives per-item progress from batch operations.
func (a *App) reportProgress(done, total int, message string) {
	a.mu.Lock()
	if a.busy {
		a.progress.Done = done
		a.progress.Total = total
		a.progress.Message = message
	}
	a.mu.Unlock()
	a.invalidate()
}

// reloadLocked refreshes the cached view of the service. The caller holds mu.
func (a *App) reloadLocked() {
	if a.svc == nil {
		return
	}
	a.config = a.svc.Config()
	if a.selectionSource != a.config.RepoSource {
		a.selectionDraft = nil
		a.selectionSource = a.config.RepoSource
		a.installSkills = map[string]bool{}
		for _, id := range a.svc.Profile().SelectedSkillIDs {
			a.installSkills[id] = true
		}
	}
	if a.repoSourceInput == "" {
		a.repoSourceInput = a.config.RepoSource
	}
	a.skills = a.svc.Skills()
	a.targets = a.svc.Targets()
	a.installations = a.svc.Installations("")
	if store, err := a.svc.Store(); err == nil {
		a.pendingCount = len(store.PendingOperations())
	} else {
		a.pendingCount = 0
	}
	if a.selected == "" && len(a.skills) > 0 {
		a.selected = a.skills[0].ID
	}
	a.loadDetailLocked()
}

func (a *App) loadDetailLocked() {
	a.files = nil
	a.detailText = ""
	a.detailMD5 = ""
	a.detailPath = ""
	if a.selected == "" || a.svc == nil {
		return
	}
	skill, ok := a.svc.Skill(a.selected)
	if !ok {
		a.selected = ""
		return
	}
	files, err := a.svc.SkillFiles(skill.ID)
	if err == nil {
		a.files = files
	}
	text, digest, err := a.svc.ReadSkillText(skill.ID, skills.SkillFileName)
	if err == nil {
		a.detailText = text
		a.detailMD5 = digest
		a.detailPath = skills.SkillFileName
	}
}

func (a *App) render(c *ui.Context) {
	t := v4Theme()
	a.theme = t
	c.SetTheme(t.UITheme())
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		ui.Row(c).Grow(1).FillWidth().Children(func() {
			a.renderSidebar(c)
			ui.Box(c).Width(1).FillHeight().Background(t.Border)
			ui.Column(c).Grow(1).FillHeight().Background(t.Background).Children(func() {
				a.renderTopbar(c)
				DividerThemed(c, t)
				ui.Column(c).Grow(1).FillWidth().PaddingX(37).PaddingY(26).Gap(17).Children(func() {
					if a.openErr != nil {
						ShadAlert(c, t, "配置读取失败", a.openErr.Error(), "danger")
					}
					if a.svc != nil {
						if err := a.svc.StoreError(); err != nil {
							ShadAlert(c, t, "仓库源不可用", err.Error(), "danger")
						}
					}
					if a.formMessage != "" {
						ShadAlert(c, t, "", a.formMessage, "warning")
					}

					switch a.tab {
					case 0:
						a.renderLibrary(c)
					case 3:
						a.renderV4Directories(c)
					case 4:
						a.renderRuntime(c)
					case 5:
						a.renderV4Repo(c)
					default:
						a.renderLibrary(c)
					}

					if strings.Contains(a.status, "失败：") && !a.busy {
						MutedText(c, t, a.status).Ellipsis(a.status)
					}
				})
			})
		})
	})
	a.renderV4Detail(c)
	a.renderV4SkillActions(c)
	if len(a.results) > 0 && !a.busy {
		open := true
		ShadDialog(c, t, &open, 510, func() { a.renderResultsDrawer(c) })
		if !open {
			a.results = nil
		}
	}
	a.renderModals(c)
}

func (a *App) renderTopbar(c *ui.Context) {
	t := a.theme
	ui.Row(c).
		FillWidth().
		Height(68).
		PaddingX(37).
		Gap(SpacingS).
		AlignItems(ui.Center).
		Background(t.Surface).
		Children(func() {
			if a.svc != nil {
				profile := a.svc.Profile()
				if !a.busy && ShadButtonSm(c, t, "⌑  "+valueOr(a.config.RepoSource, "选择源文件夹")+"  ⌄", "ghost").Clicked() {
					a.pickSource()
				}
				if profile.RepoType != "" {
					StatusBadge(c, t, v4RepoType(string(profile.RepoType)), "default")
				}

			}
			ui.Spacer(c).Grow(1)
			if a.busy {
				ui.Row(c).
					Background(t.AccentSoft).
					Border(1, t.AccentBorder).
					Radius(RadiusFull).
					PaddingX(10).
					PaddingY(4).
					Gap(6).
					AlignItems(ui.Center).
					Children(func() {
						ui.Spinner(c)
						ui.Text(c, a.progress.Text()).FontSize(FontSizeXS).FontWeight(500).TextColor(t.Accent)
					})
			}
			if a.svc != nil {
				p := a.svc.Profile()
				if p.RemoteStatus.State == skills.RemoteUpdatesAvailable || p.RemoteStatus.State == skills.RemoteError {
					label := "↓  远端有更新"
					if p.RemoteStatus.State == skills.RemoteError {
						label = "远端检查失败"
					}
					if ShadButtonSm(c, t, label, "outline").Clicked() {
						a.tab = 5
					}
				}
			}
			if ShadButtonSm(c, t, "×", "ghost").Clicked() && a.hideWindow != nil {
				go a.hideWindow()
			}

		})
}

func (a *App) renderResultsDrawer(c *ui.Context) {
	t := a.theme
	ui.Column(c).
		FillWidth().
		Background(t.Card).
		Border(1, t.Border).
		Radius(RadiusL).
		Padding(SpacingM).
		Gap(SpacingS).
		Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(SpacingS).Children(func() {
				ui.Text(c, "最近操作结果").FontSize(FontSizeS).FontWeight(600).TextColor(t.Text)
				OutlineTag(c, t, summarize(a.results))
				ui.Spacer(c).Grow(1)
				if ShadButtonSm(c, t, "收起", "ghost").Clicked() {
					a.results = nil
				}
			})
			DividerThemed(c, t)
			ui.Column(c).FillWidth().MaxHeight(108).Children(func() {
				ui.Scroll(c).Children(func() {
					ui.Column(c).FillWidth().Gap(6).Children(func() {
						for _, result := range a.results {
							resultLine(c, t, result)
						}
					})
				})
			})
		})
}

func (a *App) renderStatusBar(c *ui.Context) {
	t := a.theme
	HStack(c, SpacingM).
		FillWidth().
		Height(32).
		PaddingX(SpacingL).
		Background(t.Surface).
		Children(func() {
			dotColor := t.Success
			if a.openErr != nil || (a.svc != nil && a.svc.StoreError() != nil) {
				dotColor = t.Danger
			} else if a.config.RepoSource == "" {
				dotColor = t.Warning
			}
			ui.Box(c).Size(7, 7).Radius(RadiusFull).Background(dotColor)
			status := a.status
			if status == "" {
				status = "就绪"
			}
			MutedText(c, t, status).Grow(1).Ellipsis(status)
			if a.config.RepoSource == "" {
				StatusBadge(c, t, "未设置仓库源", "warning")
			} else {
				if a.svc != nil {
					last := a.svc.Profile().LastBackgroundSync
					if !last.IsZero() {
						SubtleText(c, t, "最近自动同步 "+last.Local().Format("15:04"))
					}
				}

			}
		})
}

type navItem struct {
	tab  int
	icon *ui.SVG
}

func (a *App) renderSidebar(c *ui.Context) {
	t := a.theme
	rail := ui.Column(c).Width(239).FillHeight().Clip().
		Gradient(ui.RGB(211, 226, 255), ui.RGB(225, 218, 250), 160)
	rail.Children(func() {
		ui.Box(c).Absolute().Left(-65).Top(98).Size(210, 230).Radius(105).Background(ui.RGB(115, 222, 225)).Blur(36)
		ui.Box(c).Absolute().Right(-54).Bottom(105).Size(210, 240).Radius(105).Background(ui.RGB(168, 161, 255)).Blur(38)
		glass := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Background(ui.RGBA(255, 255, 255, .59)).Border(1, ui.RGBA(255, 255, 255, .8))

		x, y, over := glass.PointerPosition()
		spot := ui.Box(c).Absolute()
		if over {
			spot.Left(x-128).Top(y-128).Size(256, 256).
				RadialGradient(ui.RadialGradient{Radius: 128, Stops: []ui.GradientStop{
					{Color: ui.RGBA(255, 255, 255, .97)}, {Color: ui.RGBA(255, 255, 255, 0), At: 1},
				}})
		}
		ui.Column(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).PaddingX(15).Gap(5).Children(func() {
			ui.Row(c).Height(70).PaddingX(10).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Image(c, v4Logo).Size(33, 36)
				ui.Text(c, "Skills Hub").FontSize(21).FontWeight(700).TextColor(t.Text)
			})
			ui.Row(c).Height(48).PaddingX(15).AlignItems(ui.End).Children(func() { SubtleText(c, t, "工作区") })
			for _, item := range []navItem{{0, iconLibrary}, {3, iconFolder}, {4, iconSync}} {
				a.renderNavItem(c, item)
			}
			ui.Row(c).Height(42).PaddingX(15).AlignItems(ui.End).Children(func() { SubtleText(c, t, "配置") })
			a.renderNavItem(c, navItem{5, iconSettings})
			ui.Spacer(c).Grow(1)
			ui.Image(c, v4Processor).Width(209).Height(176)
			DividerThemed(c, t)
			ui.Row(c).Height(76).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(8, 8).Radius(4).Background(t.Success)
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, "后台运行中").FontWeight(600).TextColor(t.Text)
					label := "本地定时同步已暂停"
					if a.svc != nil && len(a.svc.Profile().EligibleTargetIDs) > 0 {
						label = "每 15 分钟同步一次"
					}
					SubtleText(c, t, label)
				})
				if ShadButtonSm(c, t, "⋯", "ghost").Clicked() {
					a.tab = 4
				}
			})

		})
	})
}

func (a *App) renderNavItem(c *ui.Context, item navItem) {
	t := a.theme
	active := item.tab == a.tab

	btn := ui.ButtonBase(c).
		Cursor(ui.CursorPointer).
		FillWidth().
		PaddingX(10).
		Height(44).
		Gap(12).
		Radius(RadiusM).
		AlignItems(ui.Center)

	bg := ui.Transparent
	fg := t.TextMuted
	iconColor := t.TextSubtle
	weight := 500
	if active {
		bg = ui.RGBA(255, 255, 255, .74)
		fg = t.Accent
		iconColor = t.Accent
		weight = 600
	} else if btn.Hovered() {
		bg = ui.RGBA(255, 255, 255, .47)
		fg = t.Text
		iconColor = t.Text
	}

	btn = btn.Background(bg)

	btn.Children(func() {
		ui.Icon(c, item.icon).Size(15, 15).TextColor(iconColor)
		ui.Text(c, tabTitle(item.tab)).FontSize(FontSizeM).FontWeight(weight).TextColor(fg).Grow(1)
		if item.tab == 0 {
			badgeBg := t.Muted
			badgeFg := t.TextMuted
			if active {
				badgeBg = t.Accent
				badgeFg = t.AccentFg
			}
			ui.Row(c).Background(badgeBg).Radius(RadiusS).PaddingX(6).PaddingY(1).Children(func() {
				ui.Text(c, fmt.Sprint(len(a.skills))).FontSize(10).FontWeight(600).TextColor(badgeFg)
			})
		} else if item.tab == 3 && len(a.targets) > 0 {
			ui.Row(c).Background(t.Muted).Radius(RadiusS).PaddingX(6).PaddingY(1).Children(func() {
				ui.Text(c, fmt.Sprint(len(a.targets))).FontSize(10).FontWeight(500).TextColor(t.TextMuted)
			})
		}
	})

	if btn.Clicked() {
		a.tab = item.tab
		a.formMessage = ""
		if item.tab != 0 {
			a.detailOpen = false
			a.editMode = 0
		}
	}
}

func tabTitle(tab int) string {
	switch tab {
	case 1:
		return "安装分发"
	case 2:
		return "同步中心"
	case 3:
		return "同步目录"
	case 4:
		return "同步记录"
	case 5:
		return "源仓库"
	default:
		return "技能库"
	}
}

func (a *App) renderModals(c *ui.Context) {
	a.renderRenameModal(c)
	a.renderDeleteModal(c)
}

func (a *App) selectSkillLocked(id string) {
	a.selected = id
	a.editMode = 0
	a.editMessage = ""
	a.loadDetailLocked()
}
