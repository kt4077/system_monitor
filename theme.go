package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"
)

type palette struct {
	dark    bool
	bg      ui.Color
	sidebar ui.Color
	card    ui.Color
	hover   ui.Color
	border  ui.Color
	text    ui.Color
	muted   ui.Color
	accent  ui.Color
	green   ui.Color
	amber   ui.Color
	pink    ui.Color
	teal    ui.Color
	red     ui.Color
	track   ui.Color
}

func paletteFor(dark bool) palette {
	if dark {
		return palette{
			dark: true,
			bg:   ui.Hex("#171719"), sidebar: ui.Hex("#111113"), card: ui.Hex("#1E1E21"),
			hover: ui.Hex("#26262A"), border: ui.Hex("#2E2E33"),
			text: ui.Hex("#F2F2F5"), muted: ui.Hex("#98989F"),
			accent: ui.Hex("#3B82F6"), green: ui.Hex("#30D158"), amber: ui.Hex("#FF9F0A"),
			pink: ui.Hex("#FF375F"), teal: ui.Hex("#40C8E0"), red: ui.Hex("#FF453A"),
			track: ui.Hex("#2A2A2E"),
		}
	}
	return palette{
		bg: ui.Hex("#FFFFFF"), sidebar: ui.Hex("#F5F5F7"), card: ui.Hex("#F7F7F9"),
		hover: ui.Hex("#EDEDF1"), border: ui.Hex("#E8E8ED"),
		text: ui.Hex("#1D1D1F"), muted: ui.Hex("#86868B"),
		accent: ui.Hex("#0A6CF5"), green: ui.Hex("#22C55E"), amber: ui.Hex("#F59E0B"),
		pink: ui.Hex("#EC4899"), teal: ui.Hex("#14B8A6"), red: ui.Hex("#EF4444"),
		track: ui.Hex("#ECECF0"),
	}
}

func themeFor(p palette) *ui.Theme {
	var t *ui.Theme
	if p.dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	t.Background = p.bg
	t.Surface = p.card
	t.SurfaceHover = p.hover
	t.SurfacePressed = p.hover
	t.Border = p.border
	t.Text = p.text
	t.TextMuted = p.muted
	t.Accent = p.accent
	t.AccentHover = p.accent
	t.AccentPressed = p.accent
	t.AccentText = ui.Hex("#FFFFFF")
	t.InactiveAccent = p.accent
	t.Danger = p.red
	t.Warning = p.amber
	t.Success = p.green
	t.Selection = p.accent.Alpha(0.22)
	t.Focus = p.accent.Alpha(0.5)
	t.Radius = 7
	t.Spacing = 4
	t.FontSize = 13
	if p.dark {
		t.Scrollbar = ui.RGBA(255, 255, 255, 0.28)
	} else {
		t.Scrollbar = ui.RGBA(0, 0, 0, 0.24)
	}
	return t
}

func settingsPath() string {
	return filepath.Join(dataDir(), "settings.json")
}

// dataDir is where the app keeps its data: the database and the settings. A
// test points CLM_DATA_DIR somewhere else, so that it never touches what a
// user has kept.
func dataDir() string {
	if d := os.Getenv("CLM_DATA_DIR"); d != "" {
		return d
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = homeDir()
	}
	return filepath.Join(dir, "Clm0123")
}

func loadSettings() Settings {
	s := Settings{Theme: "system", Language: "zh", Interval: 1, TrayMetrics: []string{"memory"}}
	b, err := os.ReadFile(settingsPath())
	if err != nil {
		return s
	}
	_ = json.Unmarshal(b, &s)
	if s.Interval < 1 || s.Interval > 10 {
		s.Interval = 1
	}
	if s.Language != "zh" && s.Language != "en" {
		s.Language = "zh"
	}
	switch s.Theme {
	case "light", "dark", "system":
	default:
		s.Theme = "system"
	}
	valid := map[string]bool{"cpu": true, "memory": true, "network": true, "disk": true, "gpu": true, "battery": true}
	var metrics []string
	for _, m := range s.TrayMetrics {
		if valid[m] {
			metrics = append(metrics, m)
		}
	}
	s.TrayMetrics = metrics
	if len(s.MindmapRecent) > 5 {
		s.MindmapRecent = s.MindmapRecent[:5]
	}
	if s.MindmapPalette < 0 || s.MindmapPalette > 10 {
		s.MindmapPalette = 0
	}
	if s.MindmapFormat < 0 || s.MindmapFormat > 4 {
		s.MindmapFormat = 0
	}
	if s.MindmapLink < 0 || s.MindmapLink > 5 {
		s.MindmapLink = 0
	}
	return s
}

func saveSettings(s Settings) {
	path := settingsPath()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, b, 0o644)
}
