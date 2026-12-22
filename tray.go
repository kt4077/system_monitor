package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *app) setupTray() {
	if len(trayPNG) == 0 {
		return
	}
	title := a.trayTitle()
	if runtime.GOOS == "darwin" {
		title = ""
	}
	t, err := mygo.NewTray(mygo.TrayOptions{
		ID:              "clm0123",
		Icon:            trayPNG,
		IconIsTemplate:  false,
		Title:           title,
		MonospacedTitle: true,
		ToolTip:         "Clm0123",
	})
	if err != nil {
		return
	}
	a.tray = t
	a.lastTrayTitle = a.trayTitle()
	a.lastTrayTip = "Clm0123"
	items := []*mygo.MenuItem{
		{Label: a.T("Open Clm0123"), Click: func(*mygo.MenuItem, *mygo.Window) { a.showMain() }},
		{Label: a.T("Settings"), Click: func(*mygo.MenuItem, *mygo.Window) {
			a.page = "settings"
			a.showMain()
		}},
		mygo.Separator(),
		{Label: a.T("Quit"), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	}
	if runtime.GOOS == "linux" {
		// AppIndicator shows menus only, and tells nothing of clicks.
		items = append([]*mygo.MenuItem{{
			Label: a.T("Open Panel"),
			Click: func(*mygo.MenuItem, *mygo.Window) { a.togglePanel() },
		}}, items...)
		t.SetMenu(mygo.NewMenu(items))
	} else {
		t.OnClick(a.togglePanel)
		t.OnRightClick(func() {
			if a.flyout != nil {
				a.flyout.Close()
			}
			t.SetMenu(mygo.NewMenu(items))
			defer t.SetMenu(nil)
			t.PopUpMenu()
		})
	}
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		t.Destroy()
		freeAuthorization()
	})
}

func (a *app) togglePanel() {
	if a.flyout != nil {
		a.flyout.Close()
		return
	}
	if a.tray == nil {
		return
	}
	// A click that closes the panel, on the icon that opened it, goes on to
	// the icon itself on macOS: it would open the panel again at once.
	if time.Since(a.panelClosedAt) < 300*time.Millisecond {
		return
	}
	// Clicking the icon activates the app, which brings its main window
	// forward: it steps aside while the panel shows, and comes back after,
	// without taking the keyboard from the panel.
	restore := false
	if a.win != nil && a.win.IsVisible() {
		a.win.Hide()
		restore = true
	}
	a.flyout = mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:      a.tray,
		Placement: mygo.PlacementBottom,
		Gap:       4,
		Width:     340,
		Height:    520,
		Focusable: true,
		Shadow:    true,
		Popover:   true,
		Content:   ui.View(a.trayView),
	})
	a.flyout.OnClosed(func() {
		a.flyout = nil
		a.panelClosedAt = time.Now()
		if restore && a.win != nil && !a.win.IsVisible() {
			a.win.ShowInactive()
		}
	})
}

func (a *app) showMain() {
	if a.flyout != nil {
		a.flyout.Close()
	}
	a.win.Show()
	a.win.Focus()
	a.win.Invalidate()
}

func (a *app) refreshPanel() {
	if a.flyout != nil {
		a.flyout.Invalidate()
	}
}

func (a *app) updateTray() {
	if a.tray == nil {
		return
	}
	title := a.trayTitle()
	if runtime.GOOS == "darwin" {
		// Drawing and encoding the icon costs more than a sample: the menu
		// bar can wait a second for the next value.
		if time.Since(a.trayAt) < 2*time.Second {
			return
		}
		a.trayAt = time.Now()
		png := a.trayImage()
		if len(png) == 0 {
			png = trayPNG
		}
		_ = a.tray.SetIcon(png, false)
		a.tray.SetTitle("")
	} else {
		if title != a.lastTrayTitle {
			a.tray.SetTitle(title)
			a.lastTrayTitle = title
		}
	}
	tip := "Clm0123"
	if title != "" {
		tip += " · " + title
	}
	if tip != a.lastTrayTip {
		a.tray.SetToolTip(tip)
		a.lastTrayTip = tip
	}
}

func (a *app) trayTitle() string {
	parts := make([]string, 0, len(a.settings.TrayMetrics))
	for _, m := range a.settings.TrayMetrics {
		if t := trayMetricText(m, a.snap); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "  |  ")
}

func trayMetricText(metric string, s Sample) string {
	switch metric {
	case "cpu":
		return pct(s.CPU.Total) + "% CPU"
	case "memory":
		return pct(float64(s.Mem.Used)/float64(max(s.Mem.Total, 1))*100) + "% MEM"
	case "network":
		return "↑" + compactRate(s.Net.UpBps) + " ↓" + compactRate(s.Net.DownBps)
	case "disk":
		if len(s.Disk.Volumes) == 0 {
			return ""
		}
		v := s.Disk.Volumes[0]
		return pct(float64(v.Total-v.Free)/float64(max(v.Total, 1))*100) + "% SSD"
	case "gpu":
		return pct(s.GPU.Util) + "% GPU"
	case "battery":
		if !s.Battery.Present {
			return ""
		}
		return pct(s.Battery.Percent) + "% BAT"
	}
	return ""
}

func compactRate(v float64) string {
	s := strings.ReplaceAll(rateText(v), " ", "")
	return strings.ReplaceAll(s, "B/s", "/s")
}

func (a *app) setTrayMetric(key string, on bool) {
	selected := map[string]bool{}
	for _, m := range a.settings.TrayMetrics {
		selected[m] = true
	}
	selected[key] = on
	order := []string{"cpu", "memory", "network", "disk", "gpu", "battery"}
	next := make([]string, 0, len(order))
	for _, m := range order {
		if selected[m] {
			next = append(next, m)
		}
	}
	a.settings.TrayMetrics = next
	saveSettings(a.settings)
	a.updateTray()
	a.refreshPanel()
}

type appMem struct {
	Name string
	Path string
	Mem  uint64
}

// topMemoryApps groups processes by the app bundle they run from, as the
// reference does: Electron's helpers count as one Electron.
func (a *app) topMemoryApps(n int) []appMem {
	index := map[string]*appMem{}
	for _, p := range a.procs {
		key, name, path := appKey(p)
		if key == "" {
			continue
		}
		m := index[key]
		if m == nil {
			m = &appMem{Name: name, Path: path}
			index[key] = m
		}
		m.Mem += p.Mem
	}
	list := make([]appMem, 0, len(index))
	for _, m := range index {
		list = append(list, *m)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Mem > list[j].Mem })
	if len(list) > n {
		list = list[:n]
	}
	return list
}

func appKey(p Proc) (key, name, path string) {
	path = p.Path
	if i := strings.Index(path, ".app/"); i >= 0 {
		path = path[:i+4]
		name = strings.TrimSuffix(filepath.Base(path), ".app")
		return path, name, path
	}
	return p.Name, p.Name, ""
}

func (a *app) appIconFor(path string) ui.ImageSource {
	if path == "" {
		return nil
	}
	for _, s := range a.software {
		if s.Icon != nil && s.Path == path {
			return s.Icon
		}
	}
	for _, s := range a.software {
		if s.Icon != nil && strings.HasPrefix(path, s.Path+"/") {
			return s.Icon
		}
	}
	return nil
}

func (a *app) trayView(c *ui.Context) {
	dark := a.settings.Theme == "dark" || (a.settings.Theme == "system" && c.Theme().Dark)
	a.pal = paletteFor(dark)
	c.SetTheme(themeFor(a.pal))
	p := a.pal
	c.Root().Background(p.bg)
	box := ui.Column(c).Fill().Padding(16).Gap(10).Background(p.bg).Radius(12).Border(1, p.border)
	box.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(1).Children(func() {
				ui.Text(c, a.T("Memory Cleanup")).FontSize(15).Bold().TextColor(p.text)
				ui.Text(c, "Clm0123").FontSize(9.5).TextColor(p.muted)
			})
			ui.Spacer(c)
			rel := ui.ButtonBase(c).Height(30).Padding(0, 14).Radius(7).Background(p.accent).Center().
				Cursor(ui.CursorPointer).Disabled(a.releasing)
			rel.Children(func() {
				ui.Text(c, a.T("Release")).FontSize(12).Bold().TextColor(ui.Hex("#FFFFFF"))
			})
			if rel.Clicked() {
				a.releaseMemory()
			}
		})
		m := a.snap.Mem
		un, uu := bytesPair(m.Used)
		a.big(c, un, uu, 30)
		ui.Row(c).Children(func() {
			ui.Text(c, a.T("Reclaimable")).FontSize(10.5).TextColor(p.muted)
			ui.Spacer(c)
			ui.Text(c, bytesText(m.Cached)).FontSize(10.5).Bold().TextColor(p.green)
		})
		a.bar(c, float64(m.Used)/float64(max(m.Total, 1)), p.green)
		ui.Row(c).Children(func() {
			ui.Text(c, a.T("Memory")+" "+pct(float64(m.Used)/float64(max(m.Total, 1))*100)+"%").FontSize(10.5).TextColor(p.muted)
			ui.Spacer(c)
			ui.Text(c, bytesText(m.Used)+" / "+bytesText(m.Total)).FontSize(10.5).TextColor(p.muted)
		})
		ui.Text(c, a.T("Release Hint")).FontSize(9).TextColor(p.muted).SingleLine()
		ui.Divider(c)
		ui.Text(c, a.T("Top Memory")).FontSize(10).Bold().LetterSpacing(0.5).TextColor(p.muted)
		ui.Column(c).Gap(2).Children(func() {
			for _, x := range a.topMemoryApps(7) {
				ui.Row(c).Height(30).Gap(8).AlignItems(ui.Center).Children(func() {
					tile := ui.Box(c).Size(20, 20).Radius(5).Center()
					if src := a.appIconFor(x.Path); src != nil {
						tile.Background(p.border.Alpha(0.35)).Children(func() {
							ui.Image(c, src).Size(16, 16)
						})
					} else {
						tile.Background(p.accent.Alpha(0.14)).Children(func() {
							ui.Text(c, initial(x.Name)).FontSize(8).Bold().TextColor(p.accent)
						})
					}
					ui.Text(c, x.Name).FontSize(11.5).TextColor(p.text).Grow(1).SingleLine()
					ui.Text(c, bytesText(x.Mem)).FontSize(11).TextColor(p.muted).SingleLine()
				})
			}
		})
		if a.releaseMsg != "" {
			color := p.green
			if a.releaseErr {
				color = p.red
			}
			ui.Text(c, a.releaseMsg).FontSize(9.5).TextColor(color).SingleLine()
		}
		ui.Spacer(c)
		ui.Row(c).Gap(8).Children(func() {
			if ui.PrimaryButton(c, a.T("Open Clm0123")).Grow(1).Clicked() {
				a.showMain()
			}
			gear := ui.Button(c, "").Children(func() {
				ui.Icon(c, iconSettings).FontSize(13).TextColor(p.muted)
			}).Tooltip(a.T("Settings"))
			if gear.Clicked() {
				a.page = "settings"
				a.showMain()
			}
		})
	})
}

func (a *app) releaseMemory() {
	if a.releasing {
		return
	}
	running := a.T("Release Running")
	failed := a.T("Release Failed")
	done := a.T("Release Done")
	a.releasing = true
	a.releaseErr = false
	a.releaseMsg = running
	a.refreshPanel()
	go func() {
		err := releaseSystemMemory()
		time.Sleep(600 * time.Millisecond)
		a.win.Update(func() {
			a.releasing = false
			if err != nil {
				a.releaseMsg = fmt.Sprintf(failed, err)
				a.releaseErr = true
			} else {
				a.releaseMsg = done
				a.releaseErr = false
			}
			a.win.Invalidate()
		})
		a.refreshPanel()
	}()
}
