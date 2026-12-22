package vpn

import "github.com/egoist/mygo/ui"

// The icons the page draws, in the same stroke style as the rest of the app.
func icon(inner string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + inner + `</svg>`))
}

var (
	icShield  = icon(`<path d="M12 3 4.5 6v6c0 4.4 3 7.9 7.5 9 4.5-1.1 7.5-4.6 7.5-9V6z"/><path d="m9 12 2.2 2.2L15.5 10"/>`)
	icServer  = icon(`<rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5h.01M7 16.5h.01"/>`)
	icGlobe   = icon(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a15 15 0 0 1 0 18a15 15 0 0 1 0-18"/>`)
	icCheck   = icon(`<path d="m5 12.5 4.5 4.5L19 7"/>`)
	icPlus    = icon(`<path d="M12 5v14M5 12h14"/>`)
	icRefresh = icon(`<path d="M20 12a8 8 0 1 1-2.5-5.8M20 4v4h-4"/>`)
	icPower   = icon(`<path d="M12 4v8"/><path d="M7.5 6.8a7 7 0 1 0 9 0"/>`)
	icClose   = icon(`<path d="m6 6 12 12M18 6 6 18"/>`)
	icUp      = icon(`<path d="M12 19V5M6 11l6-6 6 6"/>`)
	icDown    = icon(`<path d="M12 5v14M6 13l6 6 6-6"/>`)
	icTrash   = icon(`<path d="M4 7h16M9 7V5h6v2M6 7l1 13h10l1-13"/>`)
	icSearch  = icon(`<circle cx="11" cy="11" r="6.5"/><path d="m16 16 4.5 4.5"/>`)
	icGauge   = icon(`<path d="M4 18a8 8 0 1 1 16 0"/><path d="m12 14 4-4"/>`)
	icLock    = icon(`<rect x="5" y="10.5" width="14" height="9" rx="2"/><path d="M8.5 10.5V8a3.5 3.5 0 0 1 7 0v2.5"/>`)
	icChevron = icon(`<path d="m6 9 6 6 6-6"/>`)
	icEdit    = icon(`<path d="M4 20h4l10-10a2.8 2.8 0 0 0-4-4L4 16z"/><path d="m14 6 4 4"/>`)
)
