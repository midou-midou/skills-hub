package desktop

import "github.com/egoist/mygo/ui"

func lucideIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` +
			body +
			`</svg>`,
	))
}

// Lucide-style crisp monochrome vector icons for the shadcn/ui desktop interface.
var (
	iconLayers = lucideIcon(
		`<polygon points="12 2 2 7 12 12 22 7 12 2"/>` +
			`<polyline points="2 17 12 22 22 17"/>` +
			`<polyline points="2 12 12 17 22 12"/>`,
	)
	iconLibrary = lucideIcon(
		`<rect x="3" y="3" width="7" height="7" rx="1"/>` +
			`<rect x="14" y="3" width="7" height="7" rx="1"/>` +
			`<rect x="14" y="14" width="7" height="7" rx="1"/>` +
			`<rect x="3" y="14" width="7" height="7" rx="1"/>`,
	)
	iconDiscover = lucideIcon(
		`<circle cx="11" cy="11" r="8"/>` +
			`<line x1="21" y1="21" x2="16.65" y2="16.65"/>`,
	)
	iconInstall = lucideIcon(
		`<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/>` +
			`<path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>`,
	)
	iconSync = lucideIcon(
		`<polyline points="23 4 23 10 17 10"/>` +
			`<polyline points="1 20 1 14 7 14"/>` +
			`<path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15"/>`,
	)
	iconFolder = lucideIcon(
		`<path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/>`,
	)
	iconSettings = lucideIcon(
		`<circle cx="12" cy="12" r="3"/>` +
			`<path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>`,
	)
	iconSun = lucideIcon(
		`<circle cx="12" cy="12" r="4"/>` +
			`<line x1="12" y1="2" x2="12" y2="4"/>` +
			`<line x1="12" y1="20" x2="12" y2="22"/>` +
			`<line x1="4.93" y1="4.93" x2="6.34" y2="6.34"/>` +
			`<line x1="17.66" y1="17.66" x2="19.07" y2="19.07"/>` +
			`<line x1="2" y1="12" x2="4" y2="12"/>` +
			`<line x1="20" y1="12" x2="22" y2="12"/>` +
			`<line x1="6.34" y1="17.66" x2="4.93" y2="19.07"/>` +
			`<line x1="19.07" y1="4.93" x2="17.66" y2="6.34"/>`,
	)
	iconMoon = lucideIcon(
		`<path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/>`,
	)
	iconPlus = lucideIcon(
		`<line x1="12" y1="5" x2="12" y2="19"/>` +
			`<line x1="5" y1="12" x2="19" y2="12"/>`,
	)
	iconCheck = lucideIcon(
		`<polyline points="20 6 9 17 4 12"/>`,
	)
	iconChevronLeft = lucideIcon(
		`<polyline points="15 18 9 12 15 6"/>`,
	)
	iconFile = lucideIcon(
		`<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/>` +
			`<polyline points="14 2 14 8 20 8"/>`,
	)
	iconDownload = lucideIcon(
		`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/>` +
			`<polyline points="7 10 12 15 17 10"/>` +
			`<line x1="12" y1="15" x2="12" y2="3"/>`,
	)
	iconShield = lucideIcon(
		`<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>`,
	)
	iconList = lucideIcon(
		`<line x1="8" y1="6" x2="21" y2="6"/>` +
			`<line x1="8" y1="12" x2="21" y2="12"/>` +
			`<line x1="8" y1="18" x2="21" y2="18"/>` +
			`<line x1="3" y1="6" x2="3.01" y2="6"/>` +
			`<line x1="3" y1="12" x2="3.01" y2="12"/>` +
			`<line x1="3" y1="18" x2="3.01" y2="18"/>`,
	)
	iconGrid = lucideIcon(
		`<rect x="3" y="3" width="7" height="7" rx="1"/>` +
			`<rect x="14" y="3" width="7" height="7" rx="1"/>` +
			`<rect x="14" y="14" width="7" height="7" rx="1"/>` +
			`<rect x="3" y="14" width="7" height="7" rx="1"/>`,
	)
	iconEdit = lucideIcon(
		`<path d="M12 20h9"/>` +
			`<path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z"/>`,
	)
	iconRename = lucideIcon(
		`<path d="M4 7V4h16v3"/>` +
			`<path d="M9 20h6"/>` +
			`<path d="M12 4v16"/>`,
	)
	iconUpload = lucideIcon(
		`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/>` +
			`<polyline points="17 8 12 3 7 8"/>` +
			`<line x1="12" y1="3" x2="12" y2="15"/>`,
	)
	iconUnlink = lucideIcon(
		`<path d="M18.84 12.25l1.72-1.71h-.02a5.004 5.004 0 0 0-.12-7.07 5.006 5.006 0 0 0-6.95 0l-1.72 1.71"/>` +
			`<path d="M5.17 11.75l-1.71 1.71a5.004 5.004 0 0 0 .12 7.07 5.006 5.006 0 0 0 6.95 0l1.71-1.71"/>` +
			`<line x1="8" y1="2" x2="8" y2="5"/>` +
			`<line x1="2" y1="8" x2="5" y2="8"/>` +
			`<line x1="16" y1="19" x2="16" y2="22"/>` +
			`<line x1="19" y1="16" x2="22" y2="16"/>`,
	)
	iconTrash = lucideIcon(
		`<polyline points="3 6 5 6 21 6"/>` +
			`<path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>`,
	)
)
