package mdpage

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// A theme is a look for the page, in the values both the preview and the
// HTML it copies need: a platform keeps the inline styles of what it pastes,
// so every rule the theme has is written on its elements.
type theme struct {
	key    string
	name   string // the dictionary key of its name
	bg     ui.Color
	text   ui.Color
	muted  ui.Color
	accent ui.Color
	codeBg ui.Color
	quote  ui.Color
	serif  bool
	body   float32 // body size in points, which HTML writes as pixels
	pad    float32 // inside the page
	radius float32
}

// themes are the choices. Every one keeps body text above 7:1 contrast on its
// background: a page read on a phone must not be pale.
func themes() []theme {
	return []theme{
		{
			key: "plain", name: "Theme Plain",
			bg: ui.Hex("#ffffff"), text: ui.Hex("#1f2328"), muted: ui.Hex("#6b7280"),
			accent: ui.Hex("#1f6feb"), codeBg: ui.Hex("#f6f8fa"), quote: ui.Hex("#f0f4fa"),
			body: 16, pad: 24, radius: 8,
		},
		{
			key: "classic", name: "Theme Classic",
			bg: ui.Hex("#fbf8f2"), text: ui.Hex("#2b2620"), muted: ui.Hex("#7a6f5f"),
			accent: ui.Hex("#9a3b2e"), codeBg: ui.Hex("#f2ece0"), quote: ui.Hex("#f4eee2"),
			serif: true, body: 16, pad: 28, radius: 4,
		},
		{
			key: "business", name: "Theme Business",
			bg: ui.Hex("#ffffff"), text: ui.Hex("#1b2733"), muted: ui.Hex("#5b6b7c"),
			accent: ui.Hex("#1c3d5a"), codeBg: ui.Hex("#f1f5f9"), quote: ui.Hex("#eef3f8"),
			body: 16, pad: 26, radius: 6,
		},
		{
			key: "warm", name: "Theme Warm",
			bg: ui.Hex("#fff8f3"), text: ui.Hex("#3a2a22"), muted: ui.Hex("#8a6a58"),
			accent: ui.Hex("#e8590c"), codeBg: ui.Hex("#fdeee4"), quote: ui.Hex("#fdeee4"),
			body: 16, pad: 24, radius: 10,
		},
		{
			key: "forest", name: "Theme Forest",
			bg: ui.Hex("#f7faf7"), text: ui.Hex("#1e2b22"), muted: ui.Hex("#5c7264"),
			accent: ui.Hex("#2f9e44"), codeBg: ui.Hex("#eef5ef"), quote: ui.Hex("#eaf3ec"),
			body: 16, pad: 24, radius: 8,
		},
		{
			key: "night", name: "Theme Night",
			bg: ui.Hex("#15171a"), text: ui.Hex("#e6e8eb"), muted: ui.Hex("#9aa4b2"),
			accent: ui.Hex("#5aa9ff"), codeBg: ui.Hex("#1e2126"), quote: ui.Hex("#1b1e23"),
			body: 16, pad: 24, radius: 8,
		},
	}
}

// themeCount is how many there are.
func themeCount() int { return len(themes()) }

// mdTheme is the markdown view's theme, under a shorter name.
type mdTheme = markdown.Theme

// headingStyle is one heading of the preview. Its size is in ems of the
// body size, as the view takes it: a point size here draws a heading a
// tenth of the text, which reads as a blank line.
func headingStyle(em float32, color ui.Color, rule bool) markdown.HeadingStyle {
	return markdown.HeadingStyle{Size: em, Weight: 700, Color: color, Rule: false}
}

// previewTheme is the theme as the native markdown view reads it.
func (t theme) previewTheme() *mdTheme {
	th := &mdTheme{
		FontSize:       t.body * 0.92,
		LineHeight:     1.8,
		Text:           t.text,
		Muted:          t.muted,
		Link:           t.accent,
		Strong:         t.text,
		Code:           t.text,
		CodeBackground: t.codeBg,
		QuoteBar:       t.accent,
		QuoteText:      t.muted,
		BlockSpacing:   0.85,
		ListIndent:     1.6,
	}
	if t.serif {
		th.Font = "Songti SC"
	}
	th.Headings[0] = headingStyle(1.55, t.text, true)
	th.Headings[1] = headingStyle(1.3, t.text, true)
	th.Headings[2] = headingStyle(1.12, t.text, true)
	th.Headings[3] = headingStyle(1, t.text, true)
	th.Headings[4] = headingStyle(0.95, t.muted, true)
	th.Headings[5] = headingStyle(0.9, t.muted, true)
	return th
}
