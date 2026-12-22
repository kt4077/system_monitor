package main

import (
	"fmt"
	"log"
	"os"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
)

func procFilterMatch(p Proc, filter int) bool {
	switch filter {
	case 1: // apps
		if strings.Contains(p.Path, ".app/") {
			return true
		}
		return p.Path != "" && !isSystemPath(p.Path)
	case 2: // system
		return isSystemPath(p.Path)
	}
	return true
}

func isSystemPath(path string) bool {
	if path == "" {
		return false
	}
	for _, pre := range []string{"/System/", "/usr/", "/sbin/", "/bin/", "/Library/", `C:\Windows`} {
		if strings.HasPrefix(path, pre) {
			return true
		}
	}
	return false
}

func (a *app) filteredProcs() []Proc {
	q := strings.ToLower(strings.TrimSpace(a.procQuery))
	rows := make([]Proc, 0, len(a.procs))
	for _, p := range a.procs {
		if !procFilterMatch(p, a.procFilter) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(p.Name), q) && !strings.Contains(strings.ToLower(p.User), q) && !strings.Contains(fmt.Sprint(p.PID), q) {
			continue
		}
		rows = append(rows, p)
	}
	col := a.procSort.Column
	if col == "" {
		col = "cpu"
	}
	desc := a.procSort.Descending
	sort.SliceStable(rows, func(i, j int) bool {
		x, y := rows[i], rows[j]
		var less bool
		switch col {
		case "name":
			less = strings.ToLower(x.Name) < strings.ToLower(y.Name)
		case "memory":
			less = x.Mem < y.Mem
		case "threads":
			less = x.Threads < y.Threads
		case "cputime":
			less = x.CPUTime < y.CPUTime
		case "pid":
			less = x.PID < y.PID
		default:
			less = x.CPU < y.CPU
		}
		if desc {
			return !less
		}
		return less
	})
	return rows
}

func (a *app) processesPage(c *ui.Context) {
	p := a.pal
	a.procRows = a.filteredProcs()
	if os.Getenv("CLM_LOG") == "1" {
		log.Printf("procs rows=%d sel=%d", len(a.procRows), a.procSel)
	}
	if a.procSel >= len(a.procRows) {
		a.procSel = len(a.procRows) - 1
	}
	if a.procSel < -1 {
		a.procSel = -1
	}
	ui.Column(c).Fill().Padding(12, 20, 10).Gap(8).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.SearchField(c, &a.procQuery).Width(220).Label(a.T("Search"))
			ui.Segmented(c, &a.procFilter, a.T("All"), a.T("Apps"), a.T("System")).Label("Filter")
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("%d / %d", len(a.procRows), len(a.procs))).FontSize(10.5).TextColor(p.muted)
		})
		ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			cols := []ui.TableColumn{
				{ID: "name", Title: a.T("Name"), Width: 0, MinWidth: 240, Sortable: true},
				{ID: "cpu", Title: "% CPU", Width: 80, Align: ui.End, Sortable: true},
				{ID: "memory", Title: a.T("Memory"), Width: 96, Align: ui.End, Sortable: true},
				{ID: "threads", Title: a.T("Threads"), Width: 64, Align: ui.End, Sortable: true},
				{ID: "cputime", Title: a.T("CPU Time"), Width: 88, Align: ui.End, Sortable: true},
				{ID: "pid", Title: a.T("PID"), Width: 62, Align: ui.End, Sortable: true},
			}
			a.procList.Key = func(i int) any { return a.procRows[i].PID }
			a.procList.KeepOffset = true
			a.procList.Selected = &a.procSel
			a.procList.Sort = &a.procSort
			ui.Table(c, &a.procList, cols, len(a.procRows), func(row, col int) {
				x := a.procRows[row]
				switch col {
				case 0:
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(16, 16).Radius(4).Background(p.accent.Alpha(0.14)).Center().Children(func() {
							ui.Text(c, initial(x.Name)).FontSize(9).Bold().TextColor(p.accent)
						})
						ui.Text(c, x.Name).FontSize(12).SingleLine()
					})
				case 1:
					t := ui.Text(c, pct(x.CPU)).FontSize(12)
					if x.CPU > 50 && row != a.procSel {
						t.TextColor(p.red).Bold()
					} else if x.CPU > 50 {
						t.Bold()
					}
				case 2:
					ui.Text(c, bytesText(x.Mem)).FontSize(12)
				case 3:
					ui.Text(c, fmt.Sprint(x.Threads)).FontSize(12)
				case 4:
					ui.Text(c, clockText(x.CPUTime)).FontSize(12)
				case 5:
					ui.Text(c, fmt.Sprint(x.PID)).FontSize(12)
				}
			}).Grow(1).FillHeight().MinHeight(0).MinWidth(0).ScrollbarAxes(true, false)
		})
		if a.procSel >= 0 && a.procSel < len(a.procRows) {
			a.procInspector(c, a.procRows[a.procSel]).Absolute().Right(12).Top(50).Bottom(38).Width(286)
		}
		ui.Row(c).Gap(14).AlignItems(ui.Center).Background(p.bg).Padding(4, 0).Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(p.accent)
			ui.Text(c, "CPU "+pct(a.snap.CPU.Total)+"%").FontSize(10).TextColor(p.muted)
			ui.Box(c).Size(6, 6).Radius(3).Background(p.green)
			ui.Text(c, a.T("Memory")+" "+bytesText(a.snap.Mem.Used)).FontSize(10).TextColor(p.muted)
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("%d %s", len(a.procs), a.T("Processes"))).FontSize(10).TextColor(p.muted)
		})
	})
}

func (a *app) procInspector(c *ui.Context, x Proc) ui.Element {
	p := a.pal
	return ui.Column(c).Width(286).Shrink(0).Padding(14, 14, 12).Gap(10).Background(p.card).
		Border(1, p.border).Radius(10).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.16)).Children(func() {
		ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(34, 34).Radius(9).Background(p.accent.Alpha(0.14)).Center().Children(func() {
				ui.Text(c, initial(x.Name)).FontSize(15).Bold().TextColor(p.accent)
			})
			ui.Column(c).Gap(1).Grow(1).Children(func() {
				ui.Text(c, x.Name).FontSize(12.5).Bold().MaxLines(2)
				ui.Text(c, fmt.Sprintf("PID %d · %s", x.PID, x.User)).FontSize(9.5).TextColor(p.muted).SingleLine()
			})
			close := ui.Button(c, "").Children(func() {
				ui.Icon(c, iconClose).FontSize(12).TextColor(p.muted)
			})
			if close.Clicked() {
				a.procSel = -1
			}
		})
		ui.Row(c).Gap(6).Children(func() {
			if ui.Button(c, a.T("Quit")).Clicked() {
				a.kill(x.PID, false)
			}
			if ui.Button(c, a.T("Force Quit")).TextColor(p.red).Clicked() {
				a.kill(x.PID, true)
			}
			if x.Path != "" {
				ui.Spacer(c)
				reveal := ui.Button(c, "").Children(func() {
					ui.Icon(c, iconFolder).FontSize(12).TextColor(p.muted)
				}).Tooltip(a.T("Reveal"))
				if reveal.Clicked() {
					go revealPath(x.Path)
				}
			}
		})
		ui.Divider(c)
		ui.Text(c, a.T("Details")).FontSize(9.5).Bold().LetterSpacing(0.5).TextColor(p.muted)
		a.keyValue(c, a.T("State"), a.stateText(x.State))
		a.keyValue(c, a.T("Threads"), fmt.Sprint(x.Threads))
		a.keyValue(c, a.T("Memory"), bytesText(x.Mem))
		a.keyValue(c, a.T("CPU Time"), clockText(x.CPUTime))
		a.keyValue(c, a.T("Started"), timeText(x.Start))
		a.keyValue(c, a.T("Parent"), fmt.Sprint(x.PPID))
		ui.Text(c, a.T("Path")).FontSize(9.5).TextColor(p.muted)
		ui.Text(c, x.Path).FontSize(9.5).TextColor(p.text).Wrap()
	})
}

func (a *app) stateText(s string) string {
	zh := a.settings.Language == "zh"
	switch s {
	case "running":
		if zh {
			return T("Proc Running")
		}
		return "Running"
	case "sleeping":
		if zh {
			return T("Proc Sleeping")
		}
		return "Sleeping"
	case "stopped":
		if zh {
			return T("Proc Stopped")
		}
		return "Stopped"
	case "zombie":
		if zh {
			return T("Proc Zombie")
		}
		return "Zombie"
	case "idle":
		if zh {
			return T("Proc Idle")
		}
		return "Idle"
	}
	return s
}

func (a *app) kill(pid int32, force bool) {
	go func() {
		err := killProcess(pid, force)
		a.win.Update(func() {
			if err != nil {
				a.notice = err.Error()
			}
		})
	}()
}

func (a *app) connectionsPage(c *ui.Context) {
	p := a.pal
	q := strings.ToLower(strings.TrimSpace(a.connQuery))
	a.connRows = a.connRows[:0]
	for _, x := range a.conns {
		if q != "" && !strings.Contains(strings.ToLower(x.Process), q) &&
			!strings.Contains(strings.ToLower(x.Remote), q) &&
			!strings.Contains(strings.ToLower(x.Local), q) &&
			!strings.Contains(fmt.Sprint(x.PID), q) {
			continue
		}
		a.connRows = append(a.connRows, x)
	}
	ui.Column(c).Fill().Padding(12, 20, 10).Gap(8).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.SearchField(c, &a.connQuery).Width(240).Label(a.T("Search"))
			ui.Spacer(c)
			if !a.connAt.IsZero() {
				ui.Text(c, a.T("Updated")+" "+a.connAt.Format("15:04:05")).FontSize(10).TextColor(p.muted)
			}
			ui.Text(c, fmt.Sprintf("%d", len(a.connRows))).FontSize(10.5).TextColor(p.muted)
		})
		if len(a.connRows) == 0 {
			a.empty(c, a.T("Connection Empty"))
			return
		}
		cols := []ui.TableColumn{
			{ID: "process", Title: a.T("Process"), Width: 0, MinWidth: 180},
			{ID: "pid", Title: a.T("PID"), Width: 70, Align: ui.End},
			{ID: "local", Title: a.T("Local"), Width: 0, MinWidth: 170},
			{ID: "remote", Title: a.T("Remote"), Width: 0, MinWidth: 180},
			{ID: "state", Title: a.T("State"), Width: 100},
		}
		a.connList.Selected = nil
		ui.Table(c, &a.connList, cols, len(a.connRows), func(row, col int) {
			x := a.connRows[row]
			switch col {
			case 0:
				ui.Text(c, x.Process).FontSize(12).SingleLine()
			case 1:
				ui.Text(c, fmt.Sprint(x.PID)).FontSize(12)
			case 2:
				ui.Text(c, x.Local).FontSize(12).SingleLine()
			case 3:
				ui.Text(c, x.Remote).FontSize(12).SingleLine()
			case 4:
				ui.Text(c, x.State).FontSize(12).TextColor(p.green)
			}
		}).Grow(1).FillHeight().MinHeight(0)
	})
}
