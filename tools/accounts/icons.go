package accounts

import "github.com/egoist/mygo/ui"

// icon is a stroke drawing of a 24-unit square, as the app's own icons are.
func icon(inner string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + inner + `</svg>`))
}

var (
	// An open eye: show the password.
	iconEye = icon(`<path d="M2 12s3.6-6.5 10-6.5S22 12 22 12s-3.6 6.5-10 6.5S2 12 2 12z"/><circle cx="12" cy="12" r="2.6"/>`)
	// A struck-through eye: hide it again.
	iconEyeOff = icon(`<path d="M2 12s3.6-6.5 10-6.5c1.5 0 2.8.4 4 .9"/><path d="M22 12s-3.6 6.5-10 6.5c-1.5 0-2.8-.4-4-.9"/><path d="M4 20 20 4"/>`)
)
