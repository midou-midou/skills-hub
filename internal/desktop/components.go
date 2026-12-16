package desktop

import (
	"github.com/egoist/mygo/ui"
)

// shadcn/ui solid-color component primitives.

// stateColor maps a localized skill state to a badge variant.
func stateColor(state string) string {
	switch state {
	case "已同步", "健康", "可用", "成功":
		return "success"
	case "待同步", "待重试":
		return "info"
	case "冲突", "断链", "权限不足", "失败":
		return "danger"
	case "未同步", "待恢复", "未安装", "未核验":
		return "warning"
	default:
		return "default"
	}
}

// HStack creates a vertically centered horizontal container.
func HStack(c *ui.Context, gap float32) ui.Element {
	return ui.Row(c).Gap(gap).AlignItems(ui.Center)
}

// VStack creates a vertical stack container.
func VStack(c *ui.Context, gap float32) ui.Element {
	return ui.Column(c).Gap(gap)
}

// Card creates a bordered shadcn/ui solid-surface card.
func Card(c *ui.Context, theme Theme) ui.Element {
	return ui.Column(c).
		Background(theme.Card).
		Border(1, theme.Border).
		Radius(RadiusL).
		Padding(SpacingL).
		Gap(SpacingM).
		Shadow(0, 1, 2, 0, theme.ShadowColor)
}

// CompactCard creates a tighter bordered shadcn/ui card for stat blocks and rows.
func CompactCard(c *ui.Context, theme Theme) ui.Element {
	return ui.Column(c).
		Background(theme.Card).
		Border(1, theme.Border).
		Radius(RadiusL).
		Padding(14).
		Gap(SpacingS).
		Shadow(0, 1, 2, 0, theme.ShadowColor)
}

// Panel creates a subtle recessed solid container inside a card or modal.
func Panel(c *ui.Context, theme Theme) ui.Element {
	return ui.Column(c).
		Background(theme.Card2).
		Border(1, theme.Border).
		Radius(RadiusM).
		Padding(SpacingM).
		Gap(SpacingS)
}

// SectionHeader renders a shadcn/ui section heading.
func SectionHeader(c *ui.Context, theme Theme, title string) ui.Element {
	return ui.Text(c, title).
		FontSize(FontSizeL).
		FontWeight(600).
		TextColor(theme.Text)
}

// SectionTitleWithDesc renders a section heading with muted helper copy.
func SectionTitleWithDesc(c *ui.Context, theme Theme, title, desc string) {
	ui.Column(c).Gap(3).Children(func() {
		SectionHeader(c, theme, title)
		if desc != "" {
			MutedText(c, theme, desc)
		}
	})
}

// PageHeader renders a top-of-page title, description and optional right-side actions.
func PageHeader(c *ui.Context, theme Theme, title, desc string, actions func()) {
	ui.Row(c).FillWidth().Gap(SpacingM).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(FontSize2X).FontWeight(600).TextColor(theme.Text)
			if desc != "" {
				MutedText(c, theme, desc)
			}
		})
		if actions != nil {
			ui.Row(c).Gap(SpacingS).AlignItems(ui.Center).Children(actions)
		}
	})
}

// MutedText renders secondary text.
func MutedText(c *ui.Context, theme Theme, text string) ui.Element {
	return ui.Text(c, text).
		FontSize(FontSizeS).
		TextColor(theme.TextMuted)
}

// SubtleText renders small auxiliary labels.
func SubtleText(c *ui.Context, theme Theme, text string) ui.Element {
	return ui.Text(c, text).
		FontSize(FontSizeXS).
		TextColor(theme.TextSubtle)
}

// DividerThemed renders a 1px solid hairline separator.
func DividerThemed(c *ui.Context, theme Theme) ui.Element {
	return ui.Box(c).
		Height(1).
		FillWidth().
		Background(theme.Line)
}

// ShadButton renders a shadcn/ui button variant ("primary", "secondary", "outline", "ghost", "destructive").
func ShadButton(c *ui.Context, theme Theme, label, variant string) ui.Element {
	return shadButton(c, theme, label, variant, nil, false)
}

// ShadButtonIcon renders a shadcn/ui button with a leading monochrome SVG icon.
func ShadButtonIcon(c *ui.Context, theme Theme, icon *ui.SVG, label, variant string) ui.Element {
	return shadButton(c, theme, label, variant, icon, false)
}

// ShadButtonSm renders a compact shadcn/ui button for table rows and toolbars.
func ShadButtonSm(c *ui.Context, theme Theme, label, variant string) ui.Element {
	return shadButton(c, theme, label, variant, nil, true)
}

func shadButton(c *ui.Context, theme Theme, label, variant string, icon *ui.SVG, small bool) ui.Element {
	btn := ui.ButtonBase(c).Cursor(ui.CursorPointer).Radius(RadiusM)
	if small {
		btn = btn.PaddingX(10).PaddingY(5).Gap(5)
	} else {
		btn = btn.Height(37).PaddingX(14).Gap(6)
	}

	var bg, hoverBg, pressedBg, fg ui.Color
	switch variant {
	case "primary":
		bg = theme.Accent
		hoverBg = theme.AccentHover
		pressedBg = theme.AccentPressed
		fg = theme.AccentFg
	case "sync":
		bg, hoverBg, pressedBg, fg = theme.Success, ui.RGB(0, 96, 85), ui.RGB(0, 76, 68), ui.RGB(255, 255, 255)
	case "outline":
		bg, hoverBg, pressedBg, fg = ui.RGB(248, 245, 255), ui.RGB(238, 231, 255), ui.RGB(226, 215, 255), ui.RGB(101, 61, 183)
		btn = btn.Border(1, ui.RGB(215, 201, 249))
	case "danger":
		bg, hoverBg, pressedBg, fg = ui.Transparent, theme.DangerSoft, theme.DangerSoft, theme.Danger
	case "secondary":
		bg = theme.AccentSoft
		hoverBg = theme.SurfacePressed
		pressedBg = theme.Border
		fg = theme.Accent
	case "destructive":
		bg = theme.Danger
		hoverBg = theme.DangerHover
		pressedBg = theme.DangerHover
		fg = theme.DangerFg
	case "ghost":
		bg = ui.Transparent
		hoverBg = theme.Muted
		pressedBg = theme.SurfacePressed
		fg = theme.TextMuted
	default:
		bg = ui.Transparent
		hoverBg = theme.Muted
		pressedBg = theme.SurfacePressed
		fg = theme.Text
	}

	fill := bg
	if btn.Pressed() {
		fill = pressedBg
	} else if btn.Hovered() {
		fill = hoverBg
		if variant == "ghost" {
			fg = theme.Text
		}
	}

	btn = buttonMotion(btn).Background(fill)

	fontSize := float32(FontSizeM)
	iconSize := float32(14)
	if small {
		fontSize = FontSizeS
		iconSize = 13
	}

	return btn.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(iconSize, iconSize).TextColor(fg)
		}
		ui.Text(c, label).FontSize(fontSize).FontWeight(500).TextColor(fg)
	})
}

// StatusBadge renders a shadcn/ui solid-tint bordered status badge.
func StatusBadge(c *ui.Context, theme Theme, label string, colorType string) ui.Element {
	var bg, fg, border ui.Color
	switch colorType {
	case "success":
		bg, fg, border = theme.SuccessSoft, theme.Success, theme.SuccessBorder
	case "warning":
		bg, fg, border = theme.WarningSoft, theme.Warning, theme.WarningBorder
	case "danger":
		bg, fg, border = theme.DangerSoft, theme.Danger, theme.DangerBorder
	case "info":
		bg, fg, border = theme.InfoSoft, theme.Info, theme.InfoBorder
	case "accent":
		bg, fg, border = theme.AccentSoft, theme.Accent, theme.AccentBorder
	default:
		bg, fg, border = theme.Muted, theme.TextMuted, theme.Border
	}

	return ui.Row(c).
		Background(bg).
		Border(1, border).
		Radius(RadiusS).
		PaddingY(2).
		PaddingX(7).
		AlignItems(ui.Center).
		Children(func() {
			ui.Text(c, label).
				FontSize(FontSizeXS).
				FontWeight(500).
				TextColor(fg)
		})
}

// OutlineTag renders a neutral outline pill tag (used for agents, scopes, revisions).
func OutlineTag(c *ui.Context, theme Theme, label string) ui.Element {
	return ui.Row(c).
		Background(theme.Card).
		Border(1, theme.Border).
		Radius(RadiusS).
		PaddingY(2).
		PaddingX(6).
		AlignItems(ui.Center).
		Children(func() {
			ui.Text(c, label).
				FontSize(FontSizeXS).
				TextColor(theme.TextMuted)
		})
}

// ShadAlert renders a bordered solid-tint alert banner.
func ShadAlert(c *ui.Context, theme Theme, title, message, variant string) {
	var bg, fg, border ui.Color
	switch variant {
	case "danger":
		bg, fg, border = theme.DangerSoft, theme.Danger, theme.DangerBorder
	case "warning":
		bg, fg, border = theme.WarningSoft, theme.Warning, theme.WarningBorder
	case "success":
		bg, fg, border = theme.SuccessSoft, theme.Success, theme.SuccessBorder
	case "accent":
		bg, fg, border = theme.AccentSoft, theme.Accent, theme.AccentBorder
	default:
		bg, fg, border = theme.InfoSoft, theme.Info, theme.InfoBorder
	}

	ui.Row(c).
		FillWidth().
		Background(bg).
		Border(1, border).
		Radius(RadiusM).
		PaddingX(SpacingM).
		PaddingY(10).
		Gap(SpacingS).
		AlignItems(ui.Center).
		Children(func() {
			ui.Box(c).Width(3).Height(16).Radius(RadiusFull).Background(fg)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				if title != "" {
					ui.Text(c, title).FontSize(FontSizeS).FontWeight(600).TextColor(fg)
				}
				if message != "" {
					ui.Text(c, message).FontSize(FontSizeS).TextColor(theme.Text)
				}
			})
		})
}

// ShadDialog renders a shadcn/ui modal dialog with dim backdrop and crisp bordered panel.
func ShadDialog(c *ui.Context, theme Theme, open *bool, width float32, fn func()) {
	ui.DialogBase(c, open, func(backdrop ui.Element, panel ui.Element) {
		backdrop.Background(theme.Overlay)
		panel.
			Width(width).
			Background(theme.Card).
			Border(1, theme.Border).
			Radius(RadiusXL).
			Padding(SpacingXL).
			Gap(SpacingL).
			Shadow(0, 12, 28, 0, theme.ShadowColor).
			Children(fn)
	})
}

// StatCard renders one shadcn/ui dashboard KPI metric card.
func StatCard(c *ui.Context, theme Theme, label, value, caption string, accentDot ui.Color) {
	CompactCard(c, theme).Grow(1).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			MutedText(c, theme, label).Grow(1)
			ui.Box(c).Size(8, 8).Radius(RadiusFull).Background(accentDot)
		})
		ui.Text(c, value).FontSize(26).FontWeight(700).TextColor(theme.Text)
		if caption != "" {
			SubtleText(c, theme, caption)
		}
	})
}

// EmptyState renders a clean centered empty placeholder inside a card.
func EmptyState(c *ui.Context, theme Theme, title, desc string) {
	ui.Column(c).
		FillWidth().
		PaddingY(Spacing2X).
		PaddingX(SpacingXL).
		Gap(6).
		AlignItems(ui.Center).
		Children(func() {
			ui.Text(c, title).FontSize(FontSizeL).FontWeight(600).TextColor(theme.Text)
			if desc != "" {
				MutedText(c, theme, desc)
			}
		})
}
