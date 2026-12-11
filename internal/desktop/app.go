// Package desktop builds the native Skills Hub window on top of the skills
// service. It owns UI state only; every filesystem decision goes through the
// service.
package desktop

import (
	"fmt"
	"log"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"skills-hub/internal/agentdirs"
	"skills-hub/internal/platform"
	"skills-hub/internal/skills"
)

// App is the window state. Every field is guarded by mu: the view holds it
// while building, background jobs take it before publishing results.
type App struct {
	mu          sync.Mutex
	svc         *skills.Service
	openErr     error
	auth        platform.Authorizer
	services    ui.Services
	servicesSet bool
	started     bool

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

	detailOpen    bool
	selected      string
	files         []skills.FileEntry
	detailText    string
	detailMD5     string
	detailPath    string

	scan    agentdirs.Report
	scanned bool

	importOpen    bool
	importEntries []agentdirs.SkillEntry
	importChecked map[string]bool
	importNames   map[string]string
	importReplace bool
	importMessage string

	syncRootInput string
	projectName   string
	projectPath   string
	customAgent   string
	customPath    string
	customScope   int
	customProject string
	importPath    string

	installSkills  map[string]bool
	installTargets map[string]bool
	installPreview []skills.InstallPreview
	installReplace bool
	installMessage string

	editMode     int
	editName     string
	editDesc     string
	editBody     string
	editFile     string
	editDigest   string
	editExpected string
	editMessage  string

	renameOpen    bool
	renameValue   string
	renameReplace bool
	renameMessage string

	deleteOpen    bool
	deleteMessage string

	migrateOpen    bool
	migrateRoot    string
	migration      skills.MigrationPreview
	migrateMessage string

	rebuildConfirm bool
	rebuildMessage string
	pendingCount   int

	formMessage string
}

// Run starts the native window.
func Run() {
	app := &App{
		importChecked:  map[string]bool{},
		importNames:    map[string]string{},
		installSkills:  map[string]bool{},
		installTargets: map[string]bool{},
	}
	auth := platform.SystemAuthorizer{}
	svc, err := skills.Open(auth)
	app.svc = svc
	app.auth = auth
	app.openErr = err
	if err != nil {
		app.status = "配置无法读取：" + err.Error()
	}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:     "Skills Hub",
			Width:     1220,
			Height:    820,
			MinWidth:  980,
			MinHeight: 660,
			StateKey:  "main",
			Content:   ui.View(app.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	if svc != nil {
		_ = svc.Close()
	}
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
			a.syncRootInput = a.config.SyncRoot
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
	if a.syncRootInput == "" {
		a.syncRootInput = a.config.SyncRoot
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
	t := a.theme
	c.SetTheme(t.UITheme())
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		ui.Row(c).Grow(1).FillWidth().Children(func() {
			a.renderSidebar(c)
			ui.Box(c).Width(1).FillHeight().Background(t.Border)
			ui.Column(c).Grow(1).FillHeight().Background(t.Background).Children(func() {
				a.renderTopbar(c)
				DividerThemed(c, t)
				ui.Column(c).Grow(1).FillWidth().Padding(SpacingXL).Gap(SpacingL).Children(func() {
					if a.openErr != nil {
						ShadAlert(c, t, "配置读取失败", a.openErr.Error(), "danger")
					}
					if a.svc != nil {
						if err := a.svc.StoreError(); err != nil {
							ShadAlert(c, t, "同步根不可用", err.Error(), "danger")
						}
					}
					if a.formMessage != "" {
						ShadAlert(c, t, "", a.formMessage, "warning")
					}

					switch a.tab {
					case 0:
						a.renderLibrary(c)
					case 1:
						a.renderDiscover(c)
					case 2:
						a.renderInstall(c)
					case 3:
						a.renderSync(c)
					case 4:
						a.renderDirectories(c)
					case 5:
						a.renderSettings(c)
					default:
						a.renderLibrary(c)
					}

					if len(a.results) > 0 {
						a.renderResultsDrawer(c)
					}
				})
			})
		})
		DividerThemed(c, t)
		a.renderStatusBar(c)
	})
	a.renderModals(c)
}

func (a *App) renderTopbar(c *ui.Context) {
	t := a.theme
	ui.Row(c).
		FillWidth().
		Height(48).
		PaddingX(SpacingXL).
		Gap(SpacingS).
		AlignItems(ui.Center).
		Background(t.Surface).
		Children(func() {
			MutedText(c, t, "Skills Hub")
			SubtleText(c, t, "/")
			ui.Text(c, tabTitle(a.tab)).FontSize(FontSizeM).FontWeight(600).TextColor(t.Text)
			if a.tab == 0 && (a.detailOpen || a.editMode != 0) {
				SubtleText(c, t, "/")
				label := "详情"
				if a.editMode == 1 {
					label = "新建 Skill"
				} else if a.selected != "" && a.svc != nil {
					if skill, ok := a.svc.Skill(a.selected); ok {
						label = skill.Name
					}
				}
				MutedText(c, t, label)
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
			if a.pendingCount > 0 {
				btn := ui.ButtonBase(c).
					Cursor(ui.CursorPointer).
					Background(t.WarningSoft).
					Border(1, t.WarningBorder).
					Radius(RadiusM).
					PaddingX(8).
					PaddingY(4).
					Children(func() {
						ui.Text(c, fmt.Sprintf("待恢复 %d", a.pendingCount)).
							FontSize(FontSizeXS).
							FontWeight(500).
							TextColor(t.Warning)
					})
				if btn.Clicked() {
					a.tab = 5
				}
			}
			// Theme swatch indicator pill -> jumps to appearance settings
			themeBtn := ui.ButtonBase(c).
				Cursor(ui.CursorPointer).
				Background(t.Card).
				Border(1, t.Border).
				Radius(RadiusM).
				PaddingX(9).
				PaddingY(4).
				Gap(6).
				AlignItems(ui.Center).
				Children(func() {
					ui.Box(c).Size(10, 10).Radius(RadiusFull).Background(t.Accent)
					ui.Text(c, t.PresetName).FontSize(FontSizeXS).FontWeight(500).TextColor(t.TextMuted)
				})
			if themeBtn.Clicked() {
				a.tab = 5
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
			} else if a.config.SyncRoot == "" {
				dotColor = t.Warning
			}
			ui.Box(c).Size(7, 7).Radius(RadiusFull).Background(dotColor)
			status := a.status
			if status == "" {
				status = "就绪"
			}
			MutedText(c, t, status).Grow(1).Ellipsis(status)
			if a.config.SyncRoot == "" {
				StatusBadge(c, t, "未设置同步根", "warning")
			} else {
				SubtleText(c, t, "同步根: "+a.config.SyncRoot)
			}
		})
}

type navItem struct {
	tab  int
	icon *ui.SVG
}

func (a *App) renderSidebar(c *ui.Context) {
	t := a.theme
	ui.Column(c).
		Width(236).
		FillHeight().
		Padding(SpacingL).
		Gap(SpacingL).
		Background(t.Sidebar).
		Children(func() {
			// Brand header
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Row(c).
					Size(30, 30).
					Center().
					Radius(RadiusM).
					Background(t.Accent).
					Children(func() {
						ui.Icon(c, iconLayers).Size(16, 16).TextColor(t.AccentFg)
					})
				ui.Column(c).Gap(1).Children(func() {
					ui.Text(c, "Skills Hub").FontSize(FontSizeL).FontWeight(700).TextColor(t.Text)
					SubtleText(c, t, "本地技能同步工作台")
				})
			})

			DividerThemed(c, t)

			// Navigation groups
			for _, group := range []struct {
				title string
				items []navItem
			}{
				{"工作空间", []navItem{
					{0, iconLibrary},
					{1, iconDiscover},
					{2, iconInstall},
					{3, iconSync},
				}},
				{"系统管理", []navItem{
					{4, iconFolder},
					{5, iconSettings},
				}},
			} {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					ui.Text(c, group.title).
						FontSize(FontSizeXS).
						FontWeight(600).
						TextColor(t.TextSubtle).
						PaddingX(10).
						PaddingBottom(2)
					for _, item := range group.items {
						a.renderNavItem(c, item)
					}
				})
			}

			ui.Spacer(c).Grow(1)
			DividerThemed(c, t)

			// Quick 7-color solid theme selector + Light/Dark switch
			ui.Column(c).FillWidth().Gap(SpacingS).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "纯色主题 · "+t.PresetName).
						FontSize(FontSizeXS).
						FontWeight(500).
						TextColor(t.TextMuted).
						Grow(1)
					modeIcon := iconMoon
					modeLabel := "深色"
					if a.darkMode {
						modeIcon = iconSun
						modeLabel = "浅色"
					}
					modeBtn := ui.ButtonBase(c).
						Cursor(ui.CursorPointer).
						Background(t.Muted).
						Border(1, t.Border).
						Radius(RadiusS).
						PaddingX(7).
						PaddingY(3).
						Gap(4).
						AlignItems(ui.Center).
						Children(func() {
							ui.Icon(c, modeIcon).Size(11, 11).TextColor(t.TextMuted)
							ui.Text(c, modeLabel).FontSize(10).FontWeight(500).TextColor(t.TextMuted)
						})
					if modeBtn.Clicked() {
						a.applyThemeLocked(a.themePreset, !a.darkMode)
					}
				})

				// 7 built-in low-saturation solid color swatches
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					for _, preset := range ThemePresets() {
						preset := preset
						selected := preset.ID == t.PresetID
						ringColor := t.Border
						if selected {
							ringColor = t.Text
						}
						swatchColor := preset.LightAccent
						if t.Dark {
							swatchColor = preset.DarkAccent
						}
						btn := ui.ButtonBase(c).
							Cursor(ui.CursorPointer).
							Tooltip(preset.Name + " " + preset.Hex).
							Size(24, 24).
							Center().
							Radius(RadiusFull).
							Background(t.Card).
							Border(func() float32 {
								if selected {
									return 2
								}
								return 1
							}(), ringColor).
							Children(func() {
								ui.Box(c).Size(14, 14).Radius(RadiusFull).Background(swatchColor)
							})
						if btn.Clicked() {
							a.applyThemeLocked(preset.ID, a.darkMode)
						}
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
		PaddingY(8).
		Gap(9).
		Radius(RadiusM).
		AlignItems(ui.Center)

	bg := ui.Transparent
	fg := t.TextMuted
	iconColor := t.TextSubtle
	weight := 500
	if active {
		bg = t.AccentSoft
		fg = t.Accent
		iconColor = t.Accent
		weight = 600
	} else if btn.Hovered() {
		bg = t.Muted
		fg = t.Text
		iconColor = t.Text
	}

	btn = btn.Background(bg)
	if active {
		btn = btn.Border(1, t.AccentBorder)
	}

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
		} else if item.tab == 4 && len(a.targets) > 0 {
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
		return "发现与导入"
	case 2:
		return "安装分发"
	case 3:
		return "同步中心"
	case 4:
		return "目录与项目"
	case 5:
		return "设置与维护"
	default:
		return "技能库"
	}
}

func (a *App) renderModals(c *ui.Context) {
	a.renderImportModal(c)
	a.renderRenameModal(c)
	a.renderDeleteModal(c)
	a.renderMigrateModal(c)
}

func (a *App) selectSkillLocked(id string) {
	a.selected = id
	a.editMode = 0
	a.editMessage = ""
	a.loadDetailLocked()
}
