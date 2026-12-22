package main

import (
	"fmt"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *app) sourceText(s string) string {
	switch s {
	case "system":
		return a.T("System")
	case "flatpak":
		return "Flatpak"
	case "registry":
		return "Registry"
	case "desktop":
		return "Desktop"
	default:
		return "App"
	}
}

func (a *app) filteredSoftware() []Software {
	q := strings.ToLower(strings.TrimSpace(a.swQuery))
	rows := make([]Software, 0, len(a.software))
	for _, s := range a.software {
		if q != "" && !strings.Contains(strings.ToLower(s.Name), q) &&
			!strings.Contains(strings.ToLower(s.Publisher), q) &&
			!strings.Contains(strings.ToLower(s.ID), q) {
			continue
		}
		rows = append(rows, s)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return strings.ToLower(rows[i].Name) < strings.ToLower(rows[j].Name)
	})
	return rows
}

func (a *app) softwarePage(c *ui.Context) {
	p := a.pal
	a.swRows = a.filteredSoftware()
	if a.swSel >= len(a.swRows) {
		a.swSel = -1
	}
	ui.Column(c).Fill().Padding(12, 20, 12).Gap(8).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.SearchField(c, &a.swQuery).Width(240).Label(a.T("Search"))
			ui.Spacer(c)
			if a.swLoading {
				ui.Spinner(c).Size(14, 14)
			}
			ui.Text(c, fmt.Sprintf("%d", len(a.swRows))).FontSize(10.5).TextColor(p.muted)
			if ui.Button(c, a.T("Refresh")).Clicked() {
				go a.reloadSoftware()
			}
		})
		if len(a.swRows) == 0 {
			a.empty(c, a.T("Software Empty"))
			return
		}
		cols := []ui.TableColumn{
			{ID: "name", Title: a.T("Name"), Width: 0, MinWidth: 320},
			{ID: "version", Title: a.T("Version"), Width: 130},
			{ID: "source", Title: a.T("Source"), Width: 100},
			{ID: "size", Title: a.T("Size"), Width: 110, Align: ui.End},
		}
		a.swList.Key = func(i int) any { return a.swRows[i].ID + a.swRows[i].Path }
		a.swList.Selected = &a.swSel
		ui.Table(c, &a.swList, cols, len(a.swRows), func(row, col int) {
			x := a.swRows[row]
			switch col {
			case 0:
				ui.Row(c).Height(32).Gap(8).AlignItems(ui.Center).Children(func() {
					tile := ui.Box(c).Size(24, 24).Radius(6).Center()
					if x.Icon != nil {
						tile.Background(p.border.Alpha(0.35))
					} else {
						tile.Background(p.accent.Alpha(0.14))
					}
					tile.Children(func() {
						if x.Icon != nil {
							ui.Image(c, x.Icon).Size(20, 20)
						} else {
							ui.Text(c, initial(x.Name)).FontSize(9).Bold().TextColor(p.accent)
						}
					})
					ui.Text(c, x.Name).FontSize(12).SingleLine()
				})
			case 1:
				ui.Text(c, orDash(x.Version)).FontSize(12).SingleLine()
			case 2:
				ui.Text(c, a.sourceText(x.Source)).FontSize(10.5).TextColor(a.cellMuted(c, &a.swList, row == a.swSel)).SingleLine()
			case 3:
				if x.Size > 0 {
					ui.Text(c, bytesText(x.Size)).FontSize(12)
				} else {
					ui.Text(c, "—").FontSize(12).TextColor(a.cellMuted(c, &a.swList, row == a.swSel))
				}
			}
		}).Grow(1).FillHeight().MinHeight(0).ScrollbarAxes(true, false)
		ui.Row(c).Gap(10).AlignItems(ui.Center).Background(p.bg).Padding(4, 0).Children(func() {
			if a.swSel >= 0 && a.swSel < len(a.swRows) {
				x := a.swRows[a.swSel]
				if x.Icon != nil {
					ui.Image(c, x.Icon).Size(20, 20)
				}
				ui.Text(c, x.Name).FontSize(12).Bold().SingleLine()
				ui.Text(c, orDash(x.Publisher)).FontSize(10).TextColor(p.muted).SingleLine()
				ui.Spacer(c)
				link := ui.ButtonBase(c).Height(24).Padding(0, 8).Radius(6).Center().Cursor(ui.CursorPointer)
				if link.Hovered() {
					link.Background(p.hover)
				}
				link.Children(func() {
					ui.Text(c, a.T("Details")).FontSize(11.5).TextColor(p.accent)
				})
				if link.Clicked() {
					a.openDetail(x)
				}
				system := x.Source == "system"
				if system {
					ui.Button(c, a.T("Uninstall")).Disabled(true).Tooltip(a.T("Uninstall Disabled"))
				} else if ui.PrimaryButton(c, a.T("Uninstall")).Clicked() {
					a.confirmSW = x
					a.confirmOpen = true
				}
			} else {
				ui.Text(c, a.T("Select software")).FontSize(10.5).TextColor(p.muted)
				ui.Spacer(c)
			}
		})
	})
	if a.confirmOpen {
		msg := fmt.Sprintf(a.T("Uninstall Message Linux"), a.confirmSW.Name)
		switch runtime.GOOS {
		case "darwin":
			msg = fmt.Sprintf(a.T("Uninstall Message Mac"), a.confirmSW.Name)
		case "windows":
			msg = fmt.Sprintf(a.T("Uninstall Message Win"), a.confirmSW.Name)
		}
		switch ui.AlertDialog(c, &a.confirmOpen, a.T("Confirm Uninstall"), msg, a.T("Cancel"), a.T("Uninstall")) {
		case 1:
			a.uninstall(a.confirmSW)
		}
	}
}

func (a *app) settingsPage(c *ui.Context) {
	p := a.pal
	ui.Scroll(c).Grow(1).Padding(18, 24, 24).Children(func() {
		ui.Column(c).Gap(14).WidthPercent(100).Children(func() {
			a.panel(c, a.T("About this app"), iconOverview, p.accent, func() {
				ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
					if appIcon != nil {
						ui.Image(c, appIcon).Size(52, 52)
					} else {
						a.iconTile(c, iconBolt, p.accent, 52)
					}
					ui.Column(c).Gap(3).Grow(1).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "Clm0123").FontSize(22).Bold().TextColor(p.text)
							a.pill(c, "v1.0.0", p.accent)
						})
						ui.Text(c, a.T("App subtitle")+" · Go + MyGo").FontSize(10.5).TextColor(p.muted)
					})
					a.pill(c, a.T("Running"), p.green)
				})
				ui.Divider(c)
				ui.Grid(c).Columns(3).GapX(28).GapY(10).Children(func() {
					a.stat(c, a.T("Host"), a.snap.Host.Name)
					a.stat(c, a.T("OS"), a.snap.Host.OS)
					a.stat(c, a.T("Model"), a.snap.Host.Model)
					a.stat(c, a.T("CPU"), a.snap.Host.CPUBrand)
					a.statPair(c, a.T("Memory"), a.snap.Host.MemTotal)
					a.stat(c, a.T("Uptime"), durationText(a.snap.Host.Uptime))
				})
			})
			ui.Row(c).Gap(14).AlignItems(ui.Stretch).Children(func() {
				a.panel(c, a.T("Appearance"), iconMoon, p.accent, func() {
					ui.Text(c, a.T("Appearance Hint")).FontSize(10.5).TextColor(p.muted)
					ui.Row(c).Gap(8).Children(func() {
						a.themeTile(c, "system", a.T("Follow System"))
						a.themeTile(c, "light", a.T("Light"))
						a.themeTile(c, "dark", a.T("Dark"))
					})
				}).Grow(1).Basis(0)
				a.panel(c, a.T("Language"), iconGlobe, p.teal, func() {
					ui.Text(c, a.T("Language Hint")).FontSize(10.5).TextColor(p.muted)
					ui.Column(c).Gap(8).Children(func() {
						a.langRow(c, "zh", "中文", "简体中文")
						a.langRow(c, "en", "English", "English")
					})
				}).Grow(1).Basis(0)
			})
			a.panel(c, a.T("Startup"), iconBolt, p.green, func() {
				ui.Text(c, a.T("Startup Hint")).FontSize(10.5).TextColor(p.muted)
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					on := a.autostart
					if ui.Switch(c, &on).Changed() {
						a.toggleAutostart(on)
					}
					ui.Text(c, a.T("Launch at login")).FontSize(12).TextColor(p.text)
					ui.Spacer(c)
					if a.autostartMsg != "" {
						color := p.muted
						if !autostartEnabled() && a.autostart {
							color = p.red
						}
						ui.Text(c, a.autostartMsg).FontSize(9.5).TextColor(color).SingleLine()
					}
				})
			})
			a.panel(c, a.T("Data"), iconSoftware, p.accent, func() {
				ui.Text(c, a.T("Data Hint")).FontSize(10.5).TextColor(p.muted)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if ui.Button(c, a.T("Export Data")).Clicked() {
						a.exportData()
					}
					if ui.Button(c, a.T("Import Data")).Clicked() {
						a.importData()
					}
					if note, failed := a.backupStatus(); note != "" {
						color := p.green
						if failed {
							color = p.red
						}
						ui.Text(c, note).FontSize(10).TextColor(color).SingleLine()
					}
				})
			})
			a.panel(c, a.T("Menu Bar"), iconOverview, p.teal, func() {
				ui.Text(c, a.T("Menu Bar Hint")).FontSize(10.5).TextColor(p.muted)
				metrics := []struct{ key, label string }{
					{"cpu", "CPU"},
					{"memory", a.T("Memory")},
					{"network", a.T("Network")},
					{"disk", a.T("Disk")},
					{"gpu", a.T("GPU")},
					{"battery", a.T("Battery")},
				}
				ui.Row(c).Gap(20).Children(func() {
					for _, m := range metrics {
						on := slices.Contains(a.settings.TrayMetrics, m.key)
						if ui.Checkbox(c, &on, m.label).Changed() {
							a.setTrayMetric(m.key, on)
						}
					}
				})

			})
			ui.Row(c).Gap(14).AlignItems(ui.Stretch).Children(func() {
				a.panel(c, a.T("Refresh interval"), iconRefresh, p.amber, func() {
					ui.Text(c, a.T("Refresh Hint")).FontSize(10.5).TextColor(p.muted)
					opts := []int{1, 2, 5}
					idx := 0
					for i, v := range opts {
						if v == a.settings.Interval {
							idx = i
						}
					}
					initial := idx
					if ui.Segmented(c, &idx, "1s", "2s", "5s").Width(180).Changed() && idx != initial {
						a.settings.Interval = opts[idx]
						a.interval.Store(int32(opts[idx]))
						saveSettings(a.settings)
					}
					a.keyValue(c, a.T("Updated"), a.lastUpdate.Format("15:04:05"))
				}).Grow(1).Basis(0)
				a.panel(c, a.T("Details"), iconSettings, p.muted, func() {
					a.keyValue(c, a.T("Version"), "1.0.0")
					a.keyValue(c, a.T("Built with"), "Go · MyGo")
					a.keyValue(c, a.T("Processes"), intText(len(a.procs)))
					a.keyValue(c, a.T("Connections"), intText(len(a.conns)))
				}).Grow(1).Basis(0)
			})
		})
	})
}

func (a *app) themeTile(c *ui.Context, key, label string) {
	p := a.pal
	selected := a.settings.Theme == key
	tile := ui.ButtonBase(c).Grow(1).Basis(0).Padding(6).Radius(9).Cursor(ui.CursorPointer).
		AlignItems(ui.Stretch).Justify(ui.Start)
	if selected {
		tile.Background(p.accent.Alpha(0.08)).Border(1.5, p.accent)
	} else {
		tile.Background(p.bg).Border(1, p.border)
	}
	tile.Children(func() {
		ui.Column(c).Gap(6).FillWidth().Children(func() {
			ui.Box(c).Height(46).FillWidth().Radius(6).Draw(func(pt *ui.Painter, r ui.Rect) {
				light, dark := paletteFor(false), paletteFor(true)
				pt.Clip(r, 6, func() {
					switch key {
					case "system":
						pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W / 2, H: r.H}, light.bg, 0)
						pt.Fill(ui.Rect{X: r.X + r.W/2, Y: r.Y, W: r.W / 2, H: r.H}, dark.bg, 0)
						pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * 0.13, H: r.H}, light.sidebar, 0)
						pt.Fill(ui.Rect{X: r.X + r.W/2, Y: r.Y, W: r.W * 0.13, H: r.H}, dark.sidebar, 0)
						pt.Fill(ui.Rect{X: r.X + r.W*0.2, Y: r.Y + 8, W: r.W * 0.24, H: r.H - 16}, light.card, 3)
						pt.Fill(ui.Rect{X: r.X + r.W*0.58, Y: r.Y + 8, W: r.W * 0.3, H: r.H - 16}, dark.card, 3)
						pt.Stroke(ui.Rect{X: r.X + r.W*0.2, Y: r.Y + 8, W: r.W * 0.24, H: r.H - 16}, light.border, 3, 1)
						pt.Stroke(ui.Rect{X: r.X + r.W*0.58, Y: r.Y + 8, W: r.W * 0.3, H: r.H - 16}, dark.border, 3, 1)
					default:
						pv := light
						if key == "dark" {
							pv = dark
						}
						pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, pv.bg, 0)
						pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * 0.2, H: r.H}, pv.sidebar, 0)
						pt.Fill(ui.Rect{X: r.X + r.W*0.28, Y: r.Y + 8, W: r.W * 0.64, H: r.H - 16}, pv.card, 3)
						pt.Stroke(ui.Rect{X: r.X + r.W*0.28, Y: r.Y + 8, W: r.W * 0.64, H: r.H - 16}, pv.border, 3, 1)
						pt.Fill(ui.Rect{X: r.X + r.W*0.33, Y: r.Y + 14, W: r.W * 0.18, H: 3}, pv.accent, 1.5)
					}
				})
			})
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(10).TextColor(p.text).Grow(1).SingleLine()
				if selected {
					ui.Icon(c, iconCheck).FontSize(12).TextColor(p.accent)
				}
			})
		})
	})
	if tile.Clicked() {
		a.settings.Theme = key
		saveSettings(a.settings)
		a.win.Invalidate()
	}
}

func (a *app) langRow(c *ui.Context, key, label, sub string) {
	p := a.pal
	selected := a.settings.Language == key
	row := ui.ButtonBase(c).Height(44).Padding(0, 10).Gap(8).Radius(8).AlignItems(ui.Center).
		Justify(ui.Start).Cursor(ui.CursorPointer)
	if selected {
		row.Background(p.accent.Alpha(0.08)).Border(1, p.accent)
	} else {
		row.Background(p.bg).Border(1, p.border)
	}
	row.Children(func() {
		ui.Column(c).Gap(1).Grow(1).Children(func() {
			ui.Text(c, label).FontSize(12).Bold().TextColor(p.text)
			ui.Text(c, sub).FontSize(9).TextColor(p.muted)
		})
		if selected {
			ui.Icon(c, iconCheck).FontSize(12).TextColor(p.accent)
		}
	})
	if row.Clicked() {
		a.settings.Language = key
		appLang.Store(key)
		saveSettings(a.settings)
		a.win.Invalidate()
	}
}

// cellMuted is the color of secondary text in a table cell: muted, unless
// the row is chosen while the table has the focus and shows it in the accent,
// where the text on it is the theme's.
func (a *app) cellMuted(c *ui.Context, list *ui.ListState, selected bool) ui.Color {
	t := c.Theme()
	if selected && list.Emphasized(c) {
		return t.AccentText
	}
	return t.TextMuted
}

// detailSheetView draws the app's details over the list: a sheet of the
// bundle's facts, with the two actions that make sense there.
func (a *app) detailSheetView(c *ui.Context) {
	p := a.pal
	s := &a.detailSheet
	scrim := ui.ButtonBase(c).Absolute().Top(0).Bottom(0).Start(0).End(0).Cursor(ui.CursorDefault)
	if p.dark {
		scrim.Background(ui.Hex("#000000").Alpha(0.45))
	} else {
		scrim.Background(ui.Hex("#000000").Alpha(0.22))
	}
	if scrim.Clicked() {
		s.open = false
	}
	card := ui.ButtonBase(c).Absolute().Top(0).Bottom(0).Start(0).End(0).Center().Cursor(ui.CursorDefault)
	card.Children(func() {
		ui.Column(c).Width(470).Radius(14).Background(p.card).Border(1, p.border).Padding(18, 18, 16).
			Children(func() {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					tile := ui.Box(c).Size(44, 44).Radius(11).Center()
					if s.sw.Icon != nil {
						tile.Background(p.border.Alpha(0.35)).Children(func() {
							ui.Image(c, s.sw.Icon).Size(38, 38)
						})
					} else {
						tile.Background(p.accent.Alpha(0.14)).Children(func() {
							ui.Text(c, initial(s.sw.Name)).FontSize(17).Bold().TextColor(p.accent)
						})
					}
					ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
						ui.Text(c, s.sw.Name).FontSize(16).Bold().TextColor(p.text).SingleLine()
						id := s.sw.ID
						if id == "" {
							id = a.sourceText(s.sw.Source)
						}
						ui.Text(c, id).FontSize(10).TextColor(p.muted).SingleLine()
					})
					close := ui.ButtonBase(c).Size(26, 26).Radius(7).Center().Cursor(ui.CursorPointer)
					if close.Hovered() {
						close.Background(p.hover)
					}
					close.Children(func() {
						ui.Icon(c, iconClose).FontSize(11).TextColor(p.muted)
					})
					if close.Clicked() {
						s.open = false
					}
				})
				ui.Spacer(c).Height(14)
				ui.Divider(c)
				ui.Spacer(c).Height(12)
				if s.loading {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Height(120).Children(func() {
						ui.Spinner(c).Size(14, 14)
						ui.Text(c, a.T("Loading")).FontSize(11).TextColor(p.muted)
					})
				} else {
					d := s.detail
					ui.Grid(c).Columns(2).GapX(24).Children(func() {
						a.detailItem(c, a.T("Version"), orDash(d.Version))
						a.detailItem(c, a.T("Source"), a.sourceText(s.sw.Source))
						a.detailItem(c, a.T("Disk Usage"), sizeOrDash(d.Size))
						a.detailItem(c, a.T("Memory Usage"), memOrDash(d.Mem, d.Procs, a.T("Not Running"), a.T("Process Count")))
						a.detailItem(c, a.T("Installed"), dateOrDash(d.Installed))
						a.detailItem(c, a.T("Last Opened"), lastUsedText(d.LastUsed, a.T("Never")))
						a.detailItem(c, a.T("Min System"), orDash(d.MinOS))
						a.detailItem(c, a.T("Location"), orDash(shortPath(d.Path)))
					})
				}
				ui.Spacer(c).Height(14)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if ui.Button(c, a.T("Reveal")).Clicked() {
						_ = revealPath(s.sw.Path)
					}
					ui.Spacer(c)
					if s.sw.Source == "system" {
						ui.Button(c, a.T("Uninstall")).Disabled(true).Tooltip(a.T("Uninstall Disabled"))
					} else if ui.PrimaryButton(c, a.T("Uninstall")).Clicked() {
						s.open = false
						a.confirmSW = s.sw
						a.confirmOpen = true
					}
				})
			})
	})
}

// detailItem is one fact of the sheet: its name over its value.
func (a *app) detailItem(c *ui.Context, label, value string) {
	p := a.pal
	ui.Column(c).Gap(3).Padding(7, 0).MinWidth(0).Children(func() {
		ui.Text(c, label).FontSize(10).TextColor(p.muted).SingleLine()
		ui.Text(c, value).FontSize(12.5).TextColor(p.text).SingleLine()
	})
}

func sizeOrDash(n uint64) string {
	if n == 0 {
		return "—"
	}
	return bytesText(n)
}

func dateOrDash(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Format("2006-01-02 15:04")
}

func lastUsedText(t time.Time, never string) string {
	if t.IsZero() {
		return never
	}
	return t.Format("2006-01-02 15:04")
}

func memOrDash(mem uint64, procs int, idle, countFmt string) string {
	if mem == 0 {
		return idle
	}
	if procs > 1 {
		return bytesText(mem) + " · " + fmt.Sprintf(countFmt, procs)
	}
	return bytesText(mem)
}

// shortPath keeps a path readable in a narrow cell: the last two parts.
func shortPath(p string) string {
	if p == "" {
		return ""
	}
	parts := strings.Split(strings.Trim(p, "/"), "/")
	if len(parts) <= 2 {
		return p
	}
	return "…/" + strings.Join(parts[len(parts)-2:], "/")
}

// toggleAutostart turns the login item on or off, and says what came of it.
func (a *app) toggleAutostart(on bool) {
	if err := setAutostart(on); err != nil {
		a.autostartMsg = err.Error()
		a.autostart = autostartEnabled()
	} else {
		a.autostart = autostartEnabled()
		if a.autostart == on {
			a.autostartMsg = ""
		} else {
			a.autostartMsg = a.T("Startup Failed")
		}
	}
	a.win.Invalidate()
}
