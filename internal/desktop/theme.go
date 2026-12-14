package desktop

import (
	"github.com/egoist/mygo/ui"
)

// DefaultThemePreset is the built-in default shadcn/ui solid theme preset.
const DefaultThemePreset = "celadon"

// ThemePreset defines one of the 7 built-in low-saturation solid color themes.
type ThemePreset struct {
	ID          string
	Name        string
	Description string
	Hex         string
	Swatch      ui.Color

	LightAccent        ui.Color
	LightAccentHover   ui.Color
	LightAccentPressed ui.Color
	LightAccentSoft    ui.Color
	LightAccentBorder  ui.Color
	LightAccentFg      ui.Color

	DarkAccent        ui.Color
	DarkAccentHover   ui.Color
	DarkAccentPressed ui.Color
	DarkAccentSoft    ui.Color
	DarkAccentBorder  ui.Color
	DarkAccentFg      ui.Color
}

var builtinPresets = []ThemePreset{
	{
		ID:                 "zinc",
		Name:               "石墨灰",
		Description:        "经典中性石墨纯色",
		Hex:                "#3F444C",
		Swatch:             ui.RGB(0x3F, 0x44, 0x4C),
		LightAccent:        ui.RGB(0x3F, 0x44, 0x4C),
		LightAccentHover:   ui.RGB(0x2E, 0x32, 0x38),
		LightAccentPressed: ui.RGB(0x20, 0x23, 0x28),
		LightAccentSoft:    ui.RGB(0xF0, 0xF1, 0xF3),
		LightAccentBorder:  ui.RGB(0xD5, 0xD8, 0xDD),
		LightAccentFg:      ui.RGB(0xFF, 0xFF, 0xFF),
		DarkAccent:         ui.RGB(0xD4, 0xD6, 0xDC),
		DarkAccentHover:    ui.RGB(0xE4, 0xE6, 0xEB),
		DarkAccentPressed:  ui.RGB(0xB8, 0xBB, 0xC4),
		DarkAccentSoft:     ui.RGB(0x23, 0x25, 0x2A),
		DarkAccentBorder:   ui.RGB(0x3A, 0x3D, 0x45),
		DarkAccentFg:       ui.RGB(0x11, 0x12, 0x15),
	},
	{
		ID:                 "slate-blue",
		Name:               "雾霾蓝",
		Description:        "克制静谧的钢灰蓝",
		Hex:                "#5B728A",
		Swatch:             ui.RGB(0x5B, 0x72, 0x8A),
		LightAccent:        ui.RGB(0x5B, 0x72, 0x8A),
		LightAccentHover:   ui.RGB(0x4C, 0x61, 0x76),
		LightAccentPressed: ui.RGB(0x3F, 0x51, 0x64),
		LightAccentSoft:    ui.RGB(0xEE, 0xF2, 0xF6),
		LightAccentBorder:  ui.RGB(0xCF, 0xD9, 0xE3),
		LightAccentFg:      ui.RGB(0xFF, 0xFF, 0xFF),
		DarkAccent:         ui.RGB(0x7E, 0x97, 0xB0),
		DarkAccentHover:    ui.RGB(0x8F, 0xA7, 0xBF),
		DarkAccentPressed:  ui.RGB(0x6C, 0x85, 0x9E),
		DarkAccentSoft:     ui.RGB(0x1B, 0x23, 0x2C),
		DarkAccentBorder:   ui.RGB(0x2E, 0x3C, 0x4B),
		DarkAccentFg:       ui.RGB(0x0F, 0x14, 0x1A),
	},
	{
		ID:                 "sage",
		Name:               "鼠尾草",
		Description:        "柔和沉静的植物灰绿",
		Hex:                "#5C7C6B",
		Swatch:             ui.RGB(0x5C, 0x7C, 0x6B),
		LightAccent:        ui.RGB(0x5C, 0x7C, 0x6B),
		LightAccentHover:   ui.RGB(0x4D, 0x6A, 0x5B),
		LightAccentPressed: ui.RGB(0x3F, 0x58, 0x4B),
		LightAccentSoft:    ui.RGB(0xEE, 0xF4, 0xF0),
		LightAccentBorder:  ui.RGB(0xCE, 0xDD, 0xD4),
		LightAccentFg:      ui.RGB(0xFF, 0xFF, 0xFF),
		DarkAccent:         ui.RGB(0x7F, 0xA1, 0x8E),
		DarkAccentHover:    ui.RGB(0x90, 0xB1, 0x9E),
		DarkAccentPressed:  ui.RGB(0x6E, 0x8F, 0x7D),
		DarkAccentSoft:     ui.RGB(0x1A, 0x24, 0x1F),
		DarkAccentBorder:   ui.RGB(0x2D, 0x3E, 0x35),
		DarkAccentFg:       ui.RGB(0x0E, 0x15, 0x11),
	},
	{
		ID:                 "celadon",
		Name:               "苍青瓷",
		Description:        "清透低饱和青瓷色调",
		Hex:                "#547D80",
		Swatch:             ui.RGB(0x54, 0x7D, 0x80),
		LightAccent:        ui.RGB(0x54, 0x7D, 0x80),
		LightAccentHover:   ui.RGB(0x45, 0x69, 0x6C),
		LightAccentPressed: ui.RGB(0x38, 0x57, 0x59),
		LightAccentSoft:    ui.RGB(0xED, 0xF4, 0xF4),
		LightAccentBorder:  ui.RGB(0xCC, 0xDC, 0xDD),
		LightAccentFg:      ui.RGB(0xFF, 0xFF, 0xFF),
		DarkAccent:         ui.RGB(0x78, 0xA1, 0xA4),
		DarkAccentHover:    ui.RGB(0x89, 0xB0, 0xB3),
		DarkAccentPressed:  ui.RGB(0x67, 0x90, 0x93),
		DarkAccentSoft:     ui.RGB(0x19, 0x24, 0x25),
		DarkAccentBorder:   ui.RGB(0x2B, 0x3F, 0x41),
		DarkAccentFg:       ui.RGB(0x0D, 0x15, 0x16),
	},
	{
		ID:                 "lavender",
		Name:               "丁香灰",
		Description:        "雅致低饱和烟紫灰",
		Hex:                "#746B8E",
		Swatch:             ui.RGB(0x74, 0x6B, 0x8E),
		LightAccent:        ui.RGB(0x74, 0x6B, 0x8E),
		LightAccentHover:   ui.RGB(0x63, 0x5A, 0x7A),
		LightAccentPressed: ui.RGB(0x53, 0x4B, 0x68),
		LightAccentSoft:    ui.RGB(0xF2, 0xF0, 0xF6),
		LightAccentBorder:  ui.RGB(0xD8, 0xD3, 0xE3),
		LightAccentFg:      ui.RGB(0xFF, 0xFF, 0xFF),
		DarkAccent:         ui.RGB(0x98, 0x8F, 0xB3),
		DarkAccentHover:    ui.RGB(0xA8, 0xA0, 0xC1),
		DarkAccentPressed:  ui.RGB(0x86, 0x7D, 0xA1),
		DarkAccentSoft:     ui.RGB(0x21, 0x1E, 0x2A),
		DarkAccentBorder:   ui.RGB(0x38, 0x33, 0x47),
		DarkAccentFg:       ui.RGB(0x13, 0x11, 0x19),
	},
	{
		ID:                 "rose",
		Name:               "干玫瑰",
		Description:        "温润复古的干枯玫瑰",
		Hex:                "#966872",
		Swatch:             ui.RGB(0x96, 0x68, 0x72),
		LightAccent:        ui.RGB(0x96, 0x68, 0x72),
		LightAccentHover:   ui.RGB(0x82, 0x58, 0x61),
		LightAccentPressed: ui.RGB(0x6E, 0x49, 0x51),
		LightAccentSoft:    ui.RGB(0xF6, 0xEF, 0xF0),
		LightAccentBorder:  ui.RGB(0xE3, 0xD2, 0xD6),
		LightAccentFg:      ui.RGB(0xFF, 0xFF, 0xFF),
		DarkAccent:         ui.RGB(0xB8, 0x8B, 0x95),
		DarkAccentHover:    ui.RGB(0xC6, 0x9D, 0xA6),
		DarkAccentPressed:  ui.RGB(0xA5, 0x79, 0x83),
		DarkAccentSoft:     ui.RGB(0x28, 0x1E, 0x20),
		DarkAccentBorder:   ui.RGB(0x44, 0x33, 0x37),
		DarkAccentFg:       ui.RGB(0x18, 0x10, 0x12),
	},
	{
		ID:                 "clay",
		Name:               "暖陶土",
		Description:        "质朴低饱和燕麦陶褐",
		Hex:                "#8B6F5C",
		Swatch:             ui.RGB(0x8B, 0x6F, 0x5C),
		LightAccent:        ui.RGB(0x8B, 0x6F, 0x5C),
		LightAccentHover:   ui.RGB(0x78, 0x5E, 0x4D),
		LightAccentPressed: ui.RGB(0x65, 0x4F, 0x40),
		LightAccentSoft:    ui.RGB(0xF5, 0xF0, 0xEC),
		LightAccentBorder:  ui.RGB(0xE0, 0xD4, 0xCB),
		LightAccentFg:      ui.RGB(0xFF, 0xFF, 0xFF),
		DarkAccent:         ui.RGB(0xAD, 0x90, 0x7C),
		DarkAccentHover:    ui.RGB(0xBC, 0xA1, 0x8F),
		DarkAccentPressed:  ui.RGB(0x9A, 0x7E, 0x6B),
		DarkAccentSoft:     ui.RGB(0x26, 0x20, 0x1B),
		DarkAccentBorder:   ui.RGB(0x41, 0x36, 0x2E),
		DarkAccentFg:       ui.RGB(0x17, 0x12, 0x0F),
	},
}

// ThemePresets returns the 7 built-in low-saturation solid color presets.
func ThemePresets() []ThemePreset {
	out := make([]ThemePreset, len(builtinPresets))
	copy(out, builtinPresets)
	return out
}

// FindPreset resolves a preset by ID, falling back to the default preset.
func FindPreset(id string) ThemePreset {
	for _, preset := range builtinPresets {
		if preset.ID == id {
			return preset
		}
	}
	if id != DefaultThemePreset {
		return FindPreset(DefaultThemePreset)
	}
	return builtinPresets[0]
}

// Theme holds the shadcn/ui solid-color design tokens for the desktop UI.
type Theme struct {
	PresetID   string
	PresetName string
	Dark       bool

	// Primary solid accent
	Accent        ui.Color
	AccentHover   ui.Color
	AccentPressed ui.Color
	AccentSoft    ui.Color
	AccentBorder  ui.Color
	AccentFg      ui.Color

	// Neutral surfaces (strictly solid colors)
	Background     ui.Color // Main canvas background
	Sidebar        ui.Color // Sidebar panel background
	Surface        ui.Color // Control / header surface
	SurfaceHover   ui.Color // Hover state for surface/ghost items
	SurfacePressed ui.Color // Pressed state
	Card           ui.Color // Card & dialog background
	Card2          ui.Color // Table header / recessed solid panel
	Muted          ui.Color // Muted secondary fill (secondary buttons, neutral pills)

	// Borders
	Border      ui.Color // Standard 1px shadcn border
	BorderInput ui.Color // Input border
	Line        ui.Color // Hairline divider

	// Typography
	Text       ui.Color // Foreground
	TextMuted  ui.Color // Muted foreground
	TextSubtle ui.Color // Subtle helper text

	// Low-saturation solid semantic colors
	Success       ui.Color
	SuccessSoft   ui.Color
	SuccessBorder ui.Color

	Warning       ui.Color
	WarningSoft   ui.Color
	WarningBorder ui.Color

	Danger       ui.Color
	DangerHover  ui.Color
	DangerSoft   ui.Color
	DangerBorder ui.Color
	DangerFg     ui.Color

	Info       ui.Color
	InfoSoft   ui.Color
	InfoBorder ui.Color

	// Selection & overlay
	Selection   ui.Color
	Overlay     ui.Color
	ShadowColor ui.Color
}

// BuildTheme builds a solid-color shadcn/ui Theme for the chosen preset and mode.
func BuildTheme(presetID string, dark bool) Theme {
	preset := FindPreset(presetID)
	if dark {
		return Theme{
			PresetID:      preset.ID,
			PresetName:    preset.Name,
			Dark:          true,
			Accent:        preset.DarkAccent,
			AccentHover:   preset.DarkAccentHover,
			AccentPressed: preset.DarkAccentPressed,
			AccentSoft:    preset.DarkAccentSoft,
			AccentBorder:  preset.DarkAccentBorder,
			AccentFg:      preset.DarkAccentFg,

			Background:     ui.RGB(0x0B, 0x0B, 0x0E),
			Sidebar:        ui.RGB(0x0F, 0x10, 0x13),
			Surface:        ui.RGB(0x13, 0x14, 0x18),
			SurfaceHover:   ui.RGB(0x1C, 0x1D, 0x22),
			SurfacePressed: ui.RGB(0x25, 0x26, 0x2D),
			Card:           ui.RGB(0x12, 0x13, 0x17),
			Card2:          ui.RGB(0x17, 0x18, 0x1D),
			Muted:          ui.RGB(0x1C, 0x1D, 0x23),

			Border:      ui.RGB(0x26, 0x27, 0x2E),
			BorderInput: ui.RGB(0x30, 0x32, 0x3B),
			Line:        ui.RGB(0x22, 0x23, 0x2A),

			Text:       ui.RGB(0xF4, 0xF4, 0xF6),
			TextMuted:  ui.RGB(0xA1, 0xA3, 0xAD),
			TextSubtle: ui.RGB(0x74, 0x76, 0x80),

			Success:       ui.RGB(0x6E, 0xA8, 0x88),
			SuccessSoft:   ui.RGB(0x16, 0x23, 0x1C),
			SuccessBorder: ui.RGB(0x28, 0x42, 0x34),

			Warning:       ui.RGB(0xC9, 0x9D, 0x5E),
			WarningSoft:   ui.RGB(0x26, 0x1F, 0x15),
			WarningBorder: ui.RGB(0x45, 0x37, 0x23),

			Danger:       ui.RGB(0xB8, 0x60, 0x60),
			DangerHover:  ui.RGB(0xC7, 0x70, 0x70),
			DangerSoft:   ui.RGB(0x27, 0x17, 0x17),
			DangerBorder: ui.RGB(0x47, 0x29, 0x29),
			DangerFg:     ui.RGB(0xFF, 0xFF, 0xFF),

			Info:       ui.RGB(0x7A, 0x9D, 0xBD),
			InfoSoft:   ui.RGB(0x17, 0x21, 0x2B),
			InfoBorder: ui.RGB(0x29, 0x3B, 0x4D),

			Selection:   preset.DarkAccentSoft,
			Overlay:     ui.RGBA(0x00, 0x00, 0x00, 0.56),
			ShadowColor: ui.RGBA(0x00, 0x00, 0x00, 0.28),
		}
	}
	return Theme{
		PresetID:      preset.ID,
		PresetName:    preset.Name,
		Dark:          false,
		Accent:        preset.LightAccent,
		AccentHover:   preset.LightAccentHover,
		AccentPressed: preset.LightAccentPressed,
		AccentSoft:    preset.LightAccentSoft,
		AccentBorder:  preset.LightAccentBorder,
		AccentFg:      preset.LightAccentFg,

		Background:     ui.RGB(0xFA, 0xFA, 0xFA),
		Sidebar:        ui.RGB(0xFF, 0xFF, 0xFF),
		Surface:        ui.RGB(0xFF, 0xFF, 0xFF),
		SurfaceHover:   ui.RGB(0xF4, 0xF4, 0xF5),
		SurfacePressed: ui.RGB(0xE8, 0xE8, 0xEC),
		Card:           ui.RGB(0xFF, 0xFF, 0xFF),
		Card2:          ui.RGB(0xF7, 0xF7, 0xF8),
		Muted:          ui.RGB(0xF4, 0xF4, 0xF5),

		Border:      ui.RGB(0xE4, 0xE4, 0xE7),
		BorderInput: ui.RGB(0xD4, 0xD4, 0xD8),
		Line:        ui.RGB(0xEC, 0xEC, 0xEF),

		Text:       ui.RGB(0x11, 0x12, 0x16),
		TextMuted:  ui.RGB(0x64, 0x67, 0x72),
		TextSubtle: ui.RGB(0x8C, 0x90, 0x9B),

		Success:       ui.RGB(0x3D, 0x7A, 0x5A),
		SuccessSoft:   ui.RGB(0xEC, 0xF4, 0xEF),
		SuccessBorder: ui.RGB(0xCB, 0xE1, 0xD4),

		Warning:       ui.RGB(0x9A, 0x6B, 0x2F),
		WarningSoft:   ui.RGB(0xFA, 0xF3, 0xE8),
		WarningBorder: ui.RGB(0xE9, 0xD6, 0xBC),

		Danger:       ui.RGB(0xA6, 0x4B, 0x4B),
		DangerHover:  ui.RGB(0x91, 0x3E, 0x3E),
		DangerSoft:   ui.RGB(0xFA, 0xEE, 0xEE),
		DangerBorder: ui.RGB(0xE7, 0xCA, 0xCA),
		DangerFg:     ui.RGB(0xFF, 0xFF, 0xFF),

		Info:       ui.RGB(0x4A, 0x6B, 0x8A),
		InfoSoft:   ui.RGB(0xED, 0xF2, 0xF7),
		InfoBorder: ui.RGB(0xCC, 0xD9, 0xE6),

		Selection:   preset.LightAccentSoft,
		Overlay:     ui.RGBA(0x09, 0x09, 0x0B, 0.36),
		ShadowColor: ui.RGBA(0x09, 0x09, 0x0B, 0.05),
	}
}

// LightTheme returns the default shadcn/ui light theme (石墨灰).
func LightTheme() Theme {
	return BuildTheme(DefaultThemePreset, false)
}

// DarkTheme returns the default shadcn/ui dark theme (石墨灰).
func DarkTheme() Theme {
	return BuildTheme(DefaultThemePreset, true)
}

// UITheme maps the shadcn/ui solid theme onto MyGo's native widget theme so
// inputs, checkboxes, selects, scrollbars and focus rings stay cohesive.
func (t Theme) UITheme() *ui.Theme {
	return &ui.Theme{
		Dark:            t.Dark,
		Background:      t.Background,
		Surface:         t.Surface,
		SurfaceHover:    t.SurfaceHover,
		SurfacePressed:  t.SurfacePressed,
		Border:          t.BorderInput,
		Text:            t.Text,
		TextMuted:       t.TextMuted,
		Accent:          t.Accent,
		AccentHover:     t.AccentHover,
		AccentPressed:   t.AccentPressed,
		AccentText:      t.AccentFg,
		InactiveAccent:  t.Accent,
		Danger:          t.Danger,
		Warning:         t.Warning,
		Success:         t.Success,
		Selection:       t.Selection,
		Focus:           t.Accent.Alpha(0.45),
		FocusRingWidth:  2,
		FocusRingOffset: 1,
		Scrollbar:       t.TextSubtle.Alpha(0.35),
		Inverse:         t.Text,
		InverseText:     t.Background,
		Radius:          RadiusM,
		Spacing:         SpacingXS,
		FontSize:        FontSizeM,
	}
}

// Spacing scale (4px grid).
const (
	SpacingXS = 4
	SpacingS  = 8
	SpacingM  = 12
	SpacingL  = 16
	SpacingXL = 24
	Spacing2X = 32
)

// Corner radii matching shadcn/ui defaults.
const (
	RadiusS    = 4
	RadiusM    = 6
	RadiusL    = 8
	RadiusXL   = 10
	RadiusFull = 999
)

// Typography scale.
const (
	FontSizeXS = 11
	FontSizeS  = 12
	FontSizeM  = 13
	FontSizeL  = 15
	FontSizeXL = 18
	FontSize2X = 22
)
