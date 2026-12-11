package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// renderSettings renders Tab 5: Appearance (shadcn/ui solid color selector with
// 7 built-in low-saturation palettes + Light/Dark mode) and Maintenance/Recovery.
func (a *App) renderSettings(c *ui.Context) {
	t := a.theme
	ui.Column(c).Grow(1).FillHeight().Gap(SpacingL).Children(func() {
		PageHeader(c, t, "设置与维护", "自定义纯色系 shadcn/ui 外观主题，并维护本地版本记录与中断恢复", nil)

		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(SpacingL).Children(func() {
				a.renderAppearanceCard(c)
				a.renderMaintenanceCards(c)
			})
		})
	})
}

func (a *App) renderAppearanceCard(c *ui.Context) {
	t := a.theme
	Card(c, t).FillWidth().Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(SpacingM).Children(func() {
			SectionTitleWithDesc(c, t, "外观与纯色主题", "内置 7 种低饱和纯色系配色，支持浅色与深色模式并自动持久保存")
			ui.Spacer(c).Grow(1)

			// Light / Dark segmented switcher in shadcn style
			ui.Row(c).
				Background(t.Muted).
				Border(1, t.Border).
				Radius(RadiusM).
				Padding(3).
				Gap(3).
				Children(func() {
					a.renderModePill(c, iconSun, "浅色模式", false)
					a.renderModePill(c, iconMoon, "深色模式", true)
				})
		})

		DividerThemed(c, t)

		// 7 built-in low-saturation solid color cards (exact 4-column grid)
		presets := ThemePresets()
		ui.Grid(c).FillWidth().Columns(4).Gap(SpacingS).Children(func() {
			for _, preset := range presets {
				a.renderPresetCard(c, preset)
			}
		})

		// Live solid-color component preview bar
		Panel(c, t).FillWidth().Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(SpacingS).Children(func() {
				ui.Text(c, "实时预览").FontSize(FontSizeS).FontWeight(600).TextColor(t.Text)
				SubtleText(c, t, fmt.Sprintf("当前：%s · %s", t.PresetName, func() string {
					if t.Dark {
						return "深色"
					}
					return "浅色"
				}()))
				ui.Spacer(c).Grow(1)
				ShadButtonSm(c, t, "主要按钮", "primary")
				ShadButtonSm(c, t, "次要按钮", "secondary")
				ShadButtonSm(c, t, "描边按钮", "outline")
				StatusBadge(c, t, "主题强调", "accent")
				StatusBadge(c, t, "已同步", "success")
				StatusBadge(c, t, "待处理", "warning")
			})
		})
	})
}

func (a *App) renderModePill(c *ui.Context, icon *ui.SVG, label string, dark bool) {
	t := a.theme
	active := a.darkMode == dark
	bg := ui.Transparent
	fg := t.TextMuted
	if active {
		bg = t.Card
		fg = t.Text
	}
	btn := ui.ButtonBase(c).
		Cursor(ui.CursorPointer).
		Background(bg).
		Radius(RadiusS).
		PaddingX(10).
		PaddingY(5).
		Gap(5).
		AlignItems(ui.Center)
	if active {
		btn = btn.Border(1, t.Border)
	}
	btn.Children(func() {
		ui.Icon(c, icon).Size(13, 13).TextColor(fg)
		ui.Text(c, label).FontSize(FontSizeS).FontWeight(500).TextColor(fg)
	})
	if btn.Clicked() && a.darkMode != dark {
		a.applyThemeLocked(a.themePreset, dark)
	}
}

func (a *App) renderPresetCard(c *ui.Context, preset ThemePreset) {
	t := a.theme
	active := t.PresetID == preset.ID

	swatch := preset.LightAccent
	softBg := preset.LightAccentSoft
	if t.Dark {
		swatch = preset.DarkAccent
		softBg = preset.DarkAccentSoft
	}

	cardBg := t.Card
	borderColor := t.Border
	borderWidth := float32(1)
	if active {
		cardBg = softBg
		borderColor = swatch
		borderWidth = 1.5
	}

	btn := ui.ButtonBase(c).
		Cursor(ui.CursorPointer).
		FillWidth().
		Background(cardBg).
		Border(borderWidth, borderColor).
		Radius(RadiusL).
		Padding(12).
		AlignItems(ui.Start)

	if !active && btn.Hovered() {
		btn = btn.Background(t.SurfaceHover)
	}

	btn.Children(func() {
		ui.Column(c).FillWidth().Gap(SpacingS).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(SpacingS).Children(func() {
				// Pure solid color block
				ui.Row(c).
					Size(28, 28).
					Center().
					Radius(RadiusM).
					Background(swatch).
					Children(func() {
						if active {
							fg := preset.LightAccentFg
							if t.Dark {
								fg = preset.DarkAccentFg
							}
							ui.Icon(c, iconCheck).Size(14, 14).TextColor(fg)
						}
					})
				ui.Column(c).Grow(1).Gap(1).Children(func() {
					ui.Text(c, preset.Name).FontSize(FontSizeM).FontWeight(600).TextColor(t.Text)
					SubtleText(c, t, preset.Hex)
				})
				if active {
					StatusBadge(c, t, "当前", "accent")
				}
			})
			MutedText(c, t, preset.Description)
		})
	})

	if btn.Clicked() {
		a.applyThemeLocked(preset.ID, a.darkMode)
	}
}
