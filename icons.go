package main

import "github.com/egoist/mygo/ui"

func icon(inner string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + inner + `</svg>`))
}

var (
	iconOverview    = icon(`<rect x="3" y="3" width="7" height="7" rx="1.6"/><rect x="14" y="3" width="7" height="7" rx="1.6"/><rect x="3" y="14" width="7" height="7" rx="1.6"/><rect x="14" y="14" width="7" height="7" rx="1.6"/>`)
	iconProcess     = icon(`<path d="M9 6h11M9 12h11M9 18h11"/><circle cx="4.5" cy="6" r="1"/><circle cx="4.5" cy="12" r="1"/><circle cx="4.5" cy="18" r="1"/>`)
	iconLink        = icon(`<path d="M10 13a5 5 0 0 0 7 0l2-2a5 5 0 0 0-7-7l-1 1"/><path d="M14 11a5 5 0 0 0-7 0l-2 2a5 5 0 0 0 7 7l1-1"/>`)
	iconCPU         = icon(`<rect x="6" y="6" width="12" height="12" rx="2"/><rect x="9.5" y="9.5" width="5" height="5" rx="1"/><path d="M9 3v3M15 3v3M9 18v3M15 18v3M3 9h3M3 15h3M18 9h3M18 15h3"/>`)
	iconMemory      = icon(`<rect x="3" y="7" width="18" height="10" rx="2"/><path d="M7 7v10M11 7v10M15 7v10M19 7v10"/>`)
	iconGPU         = icon(`<rect x="3" y="6" width="18" height="12" rx="2"/><circle cx="9" cy="12" r="2.4"/><path d="M14 10h4M14 14h4"/>`)
	iconDisk        = icon(`<ellipse cx="12" cy="6" rx="8" ry="3"/><path d="M4 6v12c0 1.7 3.6 3 8 3s8-1.3 8-3V6"/><path d="M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"/>`)
	iconNetwork     = icon(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/>`)
	iconEnergy      = icon(`<path d="M13 2 4 14h7l-1 8 9-12h-7z"/>`)
	iconSoftware    = icon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18M8 4v5M16 4v5"/><rect x="6.5" y="12.5" width="4" height="4" rx="1"/><rect x="13.5" y="12.5" width="4" height="4" rx="1"/>`)
	iconSettings    = icon(`<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.9l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.9-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.9.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.9 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.9l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.9.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.9-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.9V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>`)
	iconChevron     = icon(`<path d="m9 18 6-6-6-6"/>`)
	iconSearch      = icon(`<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>`)
	iconTrash       = icon(`<path d="M3 6h18M8 6V4h8v2M6 6l1 14h10l1-14"/><path d="M10 10v6M14 10v6"/>`)
	iconRefresh     = icon(`<path d="M20 11a8 8 0 1 0-2.3 6.7"/><path d="M20 4v7h-7"/>`)
	iconMoon        = icon(`<path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z"/>`)
	iconSun         = icon(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>`)
	iconGlobe       = icon(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/>`)
	iconBattery     = icon(`<rect x="2" y="8" width="17" height="8" rx="2"/><path d="M21 11v2"/>`)
	iconBolt        = icon(`<path d="M13 2 4 14h7l-1 8 9-12h-7z"/>`)
	iconThermo      = icon(`<path d="M10 13V5a2 2 0 1 1 4 0v8a4 4 0 1 1-4 0z"/><path d="M12 9v6"/>`)
	iconArrowDown   = icon(`<path d="M12 4v14M6 12l6 6 6-6"/>`)
	iconArrowUp     = icon(`<path d="M12 20V6M6 12l6-6 6 6"/>`)
	iconFolder      = icon(`<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`)
	iconClose       = icon(`<path d="M6 6l12 12M18 6 6 18"/>`)
	iconCheck       = icon(`<path d="m20 6-11 11-5-5"/>`)
	iconToolbox     = icon(`<path d="M3 9h18v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><path d="M9 9V7a3 3 0 0 1 6 0v2"/><path d="M3 14h18"/>`)
	iconBack        = icon(`<path d="m15 18-6-6 6-6"/>`)
	iconForward     = icon(`<path d="m9 18 6-6-6-6"/>`)
	iconFile        = icon(`<path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z"/><path d="M14 3v6h6"/>`)
	iconPlus        = icon(`<path d="M12 5v14M5 12h14"/>`)
	iconChevronDown = icon(`<path d="m6 9 6 6 6-6"/>`)
	iconTerminal    = icon(`<rect x="2.5" y="4" width="19" height="16" rx="2.5"/><path d="m6.5 9 3 3-3 3M12.5 15h5"/>`)
	iconShield      = icon(`<path d="M12 3 4.5 6v6c0 4.4 3 7.9 7.5 9 4.5-1.1 7.5-4.6 7.5-9V6z"/><path d="m9 12 2.2 2.2L15.5 10"/>`)
	// A padlock, for what is kept behind a password.
	iconLock = icon(`<rect x="4" y="10" width="16" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/>`)
	// A page with a title rule and lines of text.
	iconPage = icon(`<rect x="4" y="3" width="16" height="18" rx="2"/><path d="M8 8h8M8 12h8M8 16h5"/>`)
	// A root to the left, two children to the right, joined: a map.
	iconMindmap = icon(`<rect x="2.5" y="9.5" width="7" height="5" rx="1.4"/><rect x="14.5" y="3.5" width="7" height="5" rx="1.4"/><rect x="14.5" y="15.5" width="7" height="5" rx="1.4"/><path d="M9.5 12h2.5c1 0 1.2-.6 1.2-1.6V6M9.5 12h2.5c1 0 1.2.6 1.2 1.6V18"/>`)
)
