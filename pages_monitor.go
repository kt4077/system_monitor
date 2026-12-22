package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

func shortAgo(sec int) string {
	if sec <= 0 {
		return "now"
	}
	if sec%60 == 0 {
		return fmt.Sprintf("-%dm", sec/60)
	}
	return fmt.Sprintf("-%ds", sec)
}

func (a *app) chartLabels() []string {
	r := a.rangeSeconds()
	return []string{shortAgo(r), shortAgo(r * 3 / 4), shortAgo(r / 2), shortAgo(r / 4), "now"}
}

func (a *app) pressurePill(c *ui.Context) {
	p := a.pal
	level := a.snap.Mem.PressureLevel
	switch level {
	case 2:
		a.pill(c, a.T("Warning"), p.amber)
	case 4:
		a.pill(c, a.T("Critical"), p.red)
	default:
		a.pill(c, a.T("Normal"), p.green)
	}
}

func (a *app) overviewPage(c *ui.Context) {
	p := a.pal
	gap := float32(14)
	if a.compact {
		gap = 10
	}
	ui.Grid(c).Columns(3).Gap(gap).Children(func() {
		a.cpuCard(c)
		a.memCard(c)
		a.gpuCard(c)
		a.diskCard(c)
		a.netCard(c)
		a.battCard(c)
	})
	ui.Row(c).Gap(gap).AlignItems(ui.Stretch).Children(func() {
		a.memTypeCard(c).Grow(1).Basis(0)
		a.memAppsCard(c).Grow(1).Basis(0)
		a.topAppsCard(c, a.T("Top CPU"), p.accent).Grow(1).Basis(0)
	})
}

func (a *app) cpuCard(c *ui.Context) ui.Element {
	p := a.pal
	cpu := a.snap.CPU
	return a.navCard(c, a.T("CPU"), iconCPU, p.accent, func() { a.page = "cpu" }, func() {
		a.big(c, pct(cpu.Total), "%", a.overviewBig)
		ui.Row(c).Gap(16).Children(func() {
			a.stat(c, a.T("User"), pct(cpu.User)+"%")
			a.stat(c, a.T("System"), pct(cpu.System)+"%")
			temp := "—"
			if cpu.HasTemp {
				temp = fmt.Sprintf("%.0f °C", cpu.TempC)
			}
			a.stat(c, a.T("Temperature"), temp)
		})
		a.dotChart(c, [][]float64{a.points(a.hist.cpuUser), a.points(a.hist.cpuSystem)},
			[]ui.Color{p.accent, p.red}, 100, a.chartH, nil)
	})
}

func (a *app) memCard(c *ui.Context) ui.Element {
	p := a.pal
	m := a.snap.Mem
	n, u := bytesPair(m.Used)
	return a.navCard(c, a.T("Memory"), iconMemory, p.green, func() { a.page = "memory" }, func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			a.big(c, n, u, a.overviewBig)
			ui.Spacer(c)
			a.pressurePill(c)
		})
		ui.Row(c).Gap(16).Children(func() {
			an, au := bytesPair(m.App)
			wn, wu := bytesPair(m.Wired)
			cn, cu := bytesPair(m.Compressed)
			a.statUnit(c, a.T("App"), an, au)
			a.statUnit(c, a.T("Wired"), wn, wu)
			a.statUnit(c, a.T("Compressed"), cn, cu)
		})
		a.dotChart(c, [][]float64{a.points(a.hist.memApp), a.points(a.hist.memWired), a.points(a.hist.memComp)},
			[]ui.Color{p.green, p.amber, p.accent}, float64(max(m.Total, 1)), a.chartH, nil)
	})
}

func (a *app) gpuCard(c *ui.Context) ui.Element {
	p := a.pal
	g := a.snap.GPU
	return a.navCard(c, a.T("GPU"), iconGPU, p.pink, func() { a.page = "gpu" }, func() {
		if !g.Available {
			ui.Text(c, a.T("Unavailable")).FontSize(26).Bold().TextColor(p.muted)
			ui.Text(c, a.T("GPU Unavailable")).FontSize(11).TextColor(p.muted)
			return
		}
		a.big(c, pct(g.Util), "%", a.overviewBig)
		ui.Row(c).Gap(16).Children(func() {
			mn, mu := bytesPair(g.MemUsed)
			a.statUnit(c, a.T("Memory"), mn, mu)
			a.stat(c, a.T("Renderer"), pct(g.Renderer)+"%")
			a.stat(c, a.T("Tiler"), pct(g.Tiler)+"%")
		})
		a.dotChart(c, [][]float64{a.points(a.hist.gpu)}, []ui.Color{p.pink}, 100, a.chartH, nil)
	})
}

func (a *app) diskCard(c *ui.Context) ui.Element {
	p := a.pal
	d := a.snap.Disk
	free := uint64(0)
	if len(d.Volumes) > 0 {
		free = d.Volumes[0].Free
	}
	return a.navCard(c, a.T("Disk"), iconDisk, p.amber, func() { a.page = "disk" }, func() {
		fn, fu := bytesPair(free)
		a.big(c, fn, fu, a.overviewBig)
		ui.Row(c).Gap(16).Children(func() {
			a.stat(c, a.T("Reading"), rateText(d.ReadBps))
			a.stat(c, a.T("Writing"), rateText(d.WriteBps))
			rn, ru := bytesPair(d.ReadTotal)
			a.statUnit(c, a.T("Read"), rn, ru)
		})
		a.dotChart(c, [][]float64{a.points(a.hist.diskR), a.points(a.hist.diskW)},
			[]ui.Color{p.accent, p.amber}, 0, a.chartH, nil)
	})
}

func (a *app) netCard(c *ui.Context) ui.Element {
	p := a.pal
	n := a.snap.Net
	return a.navCard(c, a.T("Network"), iconNetwork, p.teal, func() { a.page = "network" }, func() {
		dn, du := ratePair(n.DownBps)
		a.big(c, dn, du, a.overviewBig)
		ui.Row(c).Gap(16).Children(func() {
			a.stat(c, a.T("Uploading"), rateText(n.UpBps))
			rn, ru := bytesPair(n.RecvTotal)
			a.statUnit(c, a.T("Received"), rn, ru)
			sn, su := bytesPair(n.SentTotal)
			a.statUnit(c, a.T("Sent"), sn, su)
		})
		a.dotChart(c, [][]float64{a.points(a.hist.netDown), a.points(a.hist.netUp)},
			[]ui.Color{p.teal, p.accent}, 0, a.chartH, nil)
	})
}

func (a *app) battCard(c *ui.Context) ui.Element {
	p := a.pal
	b := a.snap.Battery
	return a.navCard(c, a.T("Battery"), iconBattery, p.green, func() { a.page = "energy" }, func() {
		if !b.Present {
			ui.Text(c, a.T("No battery")).FontSize(24).Bold().TextColor(p.muted)
			return
		}
		a.big(c, pct(b.Percent), "%", a.overviewBig)
		state := a.T("On Battery")
		if b.OnAC {
			state = a.T("On Power Adapter")
		}
		ui.Text(c, state).FontSize(11).TextColor(p.muted)
		ui.Row(c).Gap(16).Children(func() {
			a.stat(c, a.T("Remaining"), func() string {
				if b.TimeLeft != "" {
					return b.TimeLeft
				}
				if b.OnAC {
					return "—"
				}
				return "—"
			}())
			a.stat(c, a.T("Power"), fmt.Sprintf("%.1f W", b.Watts))
			a.stat(c, a.T("Health"), pct(b.Health)+"%")
		})
		a.bar(c, b.Percent/100, p.green)
	})
}

func (a *app) memTypeCard(c *ui.Context) ui.Element {
	p := a.pal
	m := a.snap.Mem
	segs := []donutSeg{
		{float64(m.App), p.green},
		{float64(m.Wired), p.amber},
		{float64(m.Compressed), p.accent},
		{float64(m.Cached), p.muted},
		{float64(m.Free), p.track},
	}
	return a.panel(c, a.T("Memory by Type"), iconMemory, p.green, func() {
		ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
			usedPct := float64(m.Used) / float64(max(m.Total, 1)) * 100
			a.donut(c, segs, pct(usedPct)+"%", a.T("Used"), a.donutSize)
			ui.Column(c).Gap(5).Grow(1).Children(func() {
				for _, it := range []struct {
					label string
					value uint64
					color ui.Color
				}{
					{a.T("App"), m.App, p.green},
					{a.T("Wired"), m.Wired, p.amber},
					{a.T("Compressed"), m.Compressed, p.accent},
					{a.T("Cached"), m.Cached, p.muted},
					{a.T("Free"), m.Free, p.track},
				} {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(7, 7).Radius(3.5).Background(it.color)
						ui.Text(c, it.label).FontSize(11.5).TextColor(p.muted).Grow(1).SingleLine()
						ui.Text(c, bytesText(it.value)).FontSize(11.5).TextColor(p.text).SingleLine()
					})
				}
			})
		})
	})
}

func (a *app) memAppsCard(c *ui.Context) ui.Element {
	p := a.pal
	n := 6
	if a.compact {
		n = 4
	}
	procs := topBy(a.procs, func(x Proc) float64 { return float64(x.Mem) }, n)
	var total uint64
	for _, x := range a.procs {
		total += x.Mem
	}
	return a.panel(c, a.T("Memory by App"), iconSoftware, p.green, func() {
		ui.Text(c, bytesText(total)+" "+a.T("Used")).FontSize(11).TextColor(p.muted)
		ui.Grid(c).Columns(2).Gap(6).Children(func() {
			for _, x := range procs {
				ui.Column(c).Padding(6).Gap(3).Radius(7).Background(p.bg).Border(1, p.border).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(20, 20).Radius(5).Background(p.green.Alpha(0.16)).Center().Children(func() {
							ui.Text(c, initial(x.Name)).FontSize(10).Bold().TextColor(p.green)
						})
						ui.Text(c, x.Name).FontSize(10.5).TextColor(p.text).MaxLines(2)
					})
					ui.Text(c, bytesText(x.Mem)).FontSize(10.5).TextColor(p.muted).SingleLine()
				})
			}
		})
	})
}

func initial(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return "?"
	}
	return string(r[0])
}

func topBy(procs []Proc, score func(Proc) float64, n int) []Proc {
	out := make([]Proc, len(procs))
	copy(out, procs)
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if score(out[j]) > score(out[i]) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	if len(out) > n {
		out = out[:n]
	}
	return out
}

func (a *app) topAppsCard(c *ui.Context, title string, color ui.Color) ui.Element {
	p := a.pal
	n := 6
	gap := float32(7)
	if a.compact {
		n, gap = 3, 5
	}
	procs := topBy(a.procs, func(x Proc) float64 { return x.CPU }, n)
	return a.panel(c, title, iconCPU, color, func() {
		ui.Column(c).Gap(gap).Children(func() {
			for _, x := range procs {
				ui.Column(c).Gap(3).Children(func() {
					ui.Row(c).Children(func() {
						ui.Text(c, x.Name).FontSize(12.5).TextColor(p.text).Grow(1).SingleLine()
						ui.Text(c, pct(x.CPU)+"%").FontSize(12.5).TextColor(p.muted).SingleLine()
					})
					a.bar(c, x.CPU/100, color)
				})
			}
		})
	})
}

func (a *app) cpuPage(c *ui.Context) {
	p := a.pal
	cpu := a.snap.CPU
	a.panel(c, a.T("CPU"), iconCPU, p.accent, func() {
		ui.Row(c).AlignItems(ui.End).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, a.T("Now")).FontSize(10.5).TextColor(p.muted)
				a.big(c, pct(cpu.Total), "%", 34)
			})
			ui.Spacer(c)
			a.legend(c, legendItem{a.T("User"), p.accent}, legendItem{a.T("System"), p.red})
		})
		ui.Row(c).Gap(24).Children(func() {
			a.stat(c, a.T("User"), pct(cpu.User)+"%")
			a.stat(c, a.T("System"), pct(cpu.System)+"%")
			temp := "—"
			if cpu.HasTemp {
				temp = fmt.Sprintf("%.0f °C", cpu.TempC)
			}
			a.stat(c, a.T("Temperature"), temp)
			avg := 0.0
			if len(cpu.PerCore) > 0 {
				for _, v := range cpu.PerCore {
					avg += v
				}
				avg /= float64(len(cpu.PerCore))
			}
			a.stat(c, a.T("Average"), pct(avg)+"%")
		})
		a.dotChart(c, [][]float64{a.points(a.hist.cpuUser), a.points(a.hist.cpuSystem)},
			[]ui.Color{p.accent, p.red}, 100, a.detailChartH, a.chartLabels())
	})
	ui.Row(c).Gap(14).AlignItems(ui.Stretch).Children(func() {
		a.coresCard(c).Grow(2).Basis(0)
		a.activityCard(c).Grow(1).Basis(0)
	})
	a.navCard(c, a.T("Top CPU"), iconCPU, p.accent, func() { a.openProcesses("cpu", true) }, func() {
		a.topColumns(c, a.procs, func(x Proc) float64 { return x.CPU }, func(x Proc) string { return pct(x.CPU) + "%" }, p.accent, 8)
	})
}

func (a *app) coresCard(c *ui.Context) ui.Element {
	p := a.pal
	cores := a.snap.CPU.PerCore
	perf := a.snap.CPU.PerfN
	return a.panel(c, a.T("Cores"), iconCPU, p.accent, func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("%d %s", len(cores), a.T("Logical processors"))).FontSize(10.5).TextColor(p.muted)
			ui.Spacer(c)
			if perf > 0 {
				a.legend(c, legendItem{a.T("Performance"), p.accent}, legendItem{a.T("Efficiency"), p.amber})
			}
		})
		ui.Column(c).Gap(7).Children(func() {
			for i, v := range cores {
				color := p.accent
				if perf > 0 && i >= perf {
					color = p.amber
				}
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("Core %d", i+1)).FontSize(11.5).TextColor(p.muted).Width(54).SingleLine()
					a.bar(c, v/100, color).Grow(1)
					ui.Text(c, pct(v)+"%").FontSize(11.5).Bold().TextColor(p.text).Width(44).TextAlign(ui.End)
				})
			}
		})
	})
}

func (a *app) activityCard(c *ui.Context) ui.Element {
	p := a.pal
	cpu := a.snap.CPU
	return a.panel(c, a.T("Activity"), iconEnergy, p.muted, func() {
		a.keyValue(c, a.T("Load 1m"), fmt.Sprintf("%.2f", cpu.Load1))
		a.keyValue(c, a.T("Load 5m"), fmt.Sprintf("%.2f", cpu.Load5))
		a.keyValue(c, a.T("Load 15m"), fmt.Sprintf("%.2f", cpu.Load15))
		ui.Divider(c)
		a.keyValue(c, a.T("Processes"), intText(len(a.procs)))
		a.keyValue(c, a.T("Threads"), intText(cpu.Threads))
		a.keyValue(c, a.T("Uptime"), durationText(a.snap.Host.Uptime))
	})
}

func (a *app) topColumns(c *ui.Context, procs []Proc, score func(Proc) float64, val func(Proc) string, color ui.Color, n int) {
	p := a.pal
	top := topBy(procs, score, n)
	half := (len(top) + 1) / 2
	ui.Row(c).Gap(24).AlignItems(ui.Start).Children(func() {
		for _, part := range [][]Proc{top[:half], top[half:]} {
			ui.Column(c).Gap(6).Grow(1).Basis(0).Children(func() {
				for _, x := range part {
					ui.Row(c).Gap(6).Children(func() {
						ui.Text(c, x.Name).FontSize(10.5).TextColor(p.text).Grow(1).SingleLine()
						ui.Text(c, val(x)).FontSize(10.5).TextColor(p.muted).SingleLine()
					})
				}
			})
		}
	})
}

func (a *app) memoryPage(c *ui.Context) {
	p := a.pal
	m := a.snap.Mem
	a.panel(c, a.T("Memory"), iconMemory, p.green, func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, fmt.Sprintf("%s %s", a.T("In use of"), bytesText(m.Total))).FontSize(10.5).TextColor(p.muted)
				un, uu := bytesPair(m.Used)
				a.big(c, un, uu, 34)
			})
			ui.Spacer(c)
			a.pressurePill(c)
		})
		ui.Row(c).Gap(20).Children(func() {
			a.statPair(c, a.T("App"), m.App)
			a.statPair(c, a.T("Wired"), m.Wired)
			a.statPair(c, a.T("Compressed"), m.Compressed)
			a.statPair(c, a.T("Cached"), m.Cached)
			a.statPair(c, a.T("Free"), m.Free)
		})
		ui.Box(c).Height(8).Radius(4).Background(p.track).Draw(func(pt *ui.Painter, r ui.Rect) {
			pt.Clip(r, 4, func() {
				x := r.X
				total := float64(max(m.Total, 1))
				for _, seg := range []struct {
					v uint64
					c ui.Color
				}{{m.App, p.green}, {m.Wired, p.amber}, {m.Compressed, p.accent}, {m.Cached, p.muted}} {
					w := float32(float64(seg.v) / total * float64(r.W))
					if w <= 0 {
						continue
					}
					pt.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: r.H}, seg.c, 0)
					x += w
				}
			})
		})
		a.dotChart(c, [][]float64{a.points(a.hist.memApp), a.points(a.hist.memWired), a.points(a.hist.memComp)},
			[]ui.Color{p.green, p.amber, p.accent}, float64(max(m.Total, 1)), a.detailChartH, a.chartLabels())
	})
	ui.Row(c).Gap(14).AlignItems(ui.Stretch).Children(func() {
		a.memTypeCard(c).Grow(1).Basis(0)
		a.pressureCard(c).Grow(1).Basis(0)
		a.swapCard(c).Grow(1).Basis(0)
	})
	a.navCard(c, a.T("Top Memory"), iconMemory, p.green, func() { a.openProcesses("memory", true) }, func() {
		a.topColumns(c, a.procs, func(x Proc) float64 { return float64(x.Mem) },
			func(x Proc) string { return bytesText(x.Mem) }, p.green, 8)
	})
}

func (a *app) pressureCard(c *ui.Context) ui.Element {
	p := a.pal
	m := a.snap.Mem
	return a.panel(c, a.T("Memory Pressure"), iconThermo, p.amber, func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			a.donut(c, []donutSeg{{m.Pressure, p.green}, {100 - m.Pressure, p.track}},
				pct(m.Pressure)+"%", a.T("Pressure"), 116)
			ui.Column(c).Gap(6).Grow(1).Children(func() {
				a.keyValue(c, a.T("Page ins"), fmt.Sprintf("%.1f/s", m.PageInRate))
				a.keyValue(c, a.T("Free"), bytesText(m.Free))
				a.keyValue(c, a.T("Used"), bytesText(m.Used))
			})
		})
	})
}

func (a *app) swapCard(c *ui.Context) ui.Element {
	p := a.pal
	m := a.snap.Mem
	return a.panel(c, a.T("Swap"), iconDisk, p.accent, func() {
		ui.Text(c, a.T("Written to disk")).FontSize(10.5).TextColor(p.muted)
		a.big(c, bytesText(m.SwapUsed), "", 26)
		a.bar(c, float64(m.SwapUsed)/float64(max(m.SwapTotal, 1)), p.accent)
		a.keyValue(c, a.T("Swap size"), bytesText(m.SwapTotal))
		a.keyValue(c, a.T("Compressed"), bytesText(m.Compressed))
	})
}

func (a *app) diskPage(c *ui.Context) {
	p := a.pal
	d := a.snap.Disk
	a.panel(c, a.T("Disk Activity"), iconDisk, p.amber, func() {
		ui.Row(c).AlignItems(ui.End).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, a.T("Reading and writing")).FontSize(10.5).TextColor(p.muted)
				a.big(c, rateText(d.ReadBps+d.WriteBps), "", 32)
			})
			ui.Spacer(c)
			a.legend(c, legendItem{a.T("Writing"), p.amber}, legendItem{a.T("Reading"), p.accent})
		})
		ui.Row(c).Gap(24).Children(func() {
			a.stat(c, a.T("Reading"), rateText(d.ReadBps))
			a.stat(c, a.T("Writing"), rateText(d.WriteBps))
			a.statPair(c, a.T("Read"), d.ReadTotal)
			a.statPair(c, a.T("Written"), d.WriteTotal)
		})
		a.dotChart(c, [][]float64{a.points(a.hist.diskW), a.points(a.hist.diskR)},
			[]ui.Color{p.amber, p.accent}, 0, a.detailChartH, a.chartLabels())
	})
	ui.Column(c).Gap(14).Children(func() {
		for _, v := range d.Volumes {
			vol := v
			a.panel(c, vol.Name, iconDisk, p.amber, func() {
				fn, fu := bytesPair(vol.Free)
				a.big(c, fn, fu, 28)
				a.bar(c, 1-float64(vol.Free)/float64(max(vol.Total, 1)), p.amber)
				ui.Row(c).Gap(20).Children(func() {
					a.statPair(c, a.T("Used"), vol.Total-vol.Free)
					a.stat(c, a.T("Format"), vol.FS)
					a.stat(c, a.T("Device"), vol.Device)
				})
			})
		}
	})
}

func (a *app) networkPage(c *ui.Context) {
	p := a.pal
	n := a.snap.Net
	a.panel(c, a.T("Network"), iconNetwork, p.teal, func() {
		ui.Row(c).AlignItems(ui.End).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, a.T("Downloading")).FontSize(10.5).TextColor(p.muted)
				dn, du := ratePair(n.DownBps)
				a.big(c, dn, du, a.overviewBig)
			})
			ui.Spacer(c)
			a.legend(c, legendItem{a.T("Downloading"), p.teal}, legendItem{a.T("Uploading"), p.accent})
		})
		ui.Row(c).Gap(24).Children(func() {
			a.stat(c, a.T("Uploading"), rateText(n.UpBps))
			a.statPair(c, a.T("Received"), n.RecvTotal)
			a.statPair(c, a.T("Sent"), n.SentTotal)
			peak := 0.0
			for _, v := range a.points(a.hist.netDown) {
				if v > peak {
					peak = v
				}
			}
			a.stat(c, a.T("Peak"), rateText(peak))
		})
		a.dotChart(c, [][]float64{a.points(a.hist.netDown), a.points(a.hist.netUp)},
			[]ui.Color{p.teal, p.accent}, 0, a.detailChartH, a.chartLabels())
	})
	ui.Column(c).Gap(14).Children(func() {
		for _, ifc := range n.Ifaces {
			it := ifc
			a.panel(c, it.Name, iconNetwork, p.teal, func() {
				dn, du := ratePair(it.DownBps)
				ui.Row(c).Gap(4).AlignItems(ui.End).Children(func() {
					ui.Text(c, dn).FontSize(26).Bold().TextColor(p.text)
					ui.Text(c, du).FontSize(11).TextColor(p.muted).Padding(0, 0, 4)
				})
				ui.Row(c).Gap(20).Children(func() {
					a.stat(c, a.T("Uploading"), rateText(it.UpBps))
					a.statPair(c, a.T("Received"), it.Recv)
					a.statPair(c, a.T("Sent"), it.Sent)
				})
				ui.Divider(c)
				a.keyValue(c, "IPv4", orDash(it.IPv4))
				a.keyValue(c, "IPv6", orDash(it.IPv6))
				a.keyValue(c, "MAC", orDash(it.MAC))
			})
		}
	})
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func (a *app) gpuPage(c *ui.Context) {
	p := a.pal
	g := a.snap.GPU
	if !g.Available {
		a.panel(c, a.T("GPU"), iconGPU, p.pink, func() {
			ui.Column(c).Padding(20).Center().Gap(6).Children(func() {
				ui.Icon(c, iconGPU).FontSize(28).TextColor(p.muted)
				ui.Text(c, a.T("GPU Unavailable")).FontSize(12).TextColor(p.muted)
			})
		})
		return
	}
	a.panel(c, a.T("Graphics"), iconGPU, p.pink, func() {
		ui.Text(c, g.Name).FontSize(10.5).TextColor(p.muted)
		ui.Row(c).AlignItems(ui.End).Children(func() {
			a.big(c, pct(g.Util), "%", 34)
			ui.Spacer(c)
			peak := 0.0
			for _, v := range a.points(a.hist.gpu) {
				if v > peak {
					peak = v
				}
			}
			a.stat(c, a.T("Peak"), pct(peak)+"%")
		})
		ui.Row(c).Gap(24).Children(func() {
			a.stat(c, a.T("Renderer"), pct(g.Renderer)+"%")
			a.stat(c, a.T("Tiler"), pct(g.Tiler)+"%")
			a.statPair(c, a.T("Memory"), g.MemUsed)
		})
		a.dotChart(c, [][]float64{a.points(a.hist.gpu)}, []ui.Color{p.pink}, 100, a.detailChartH, a.chartLabels())
	})
	ui.Row(c).Gap(14).AlignItems(ui.Stretch).Children(func() {
		a.panel(c, a.T("About"), iconGPU, p.pink, func() {
			a.keyValue(c, a.T("Model"), g.Name)
			a.keyValue(c, a.T("Cores"), intText(g.Cores))
			a.keyValue(c, a.T("Memory"), bytesText(g.MemUsed))
			a.keyValue(c, a.T("Device"), fmt.Sprintf("%.0f%%", g.Util))
		}).Grow(1).Basis(0)
		a.panel(c, a.T("Engines"), iconEnergy, p.pink, func() {
			for _, e := range []struct {
				label string
				value float64
			}{{a.T("Device"), g.Util}, {a.T("Renderer"), g.Renderer}, {a.T("Tiler"), g.Tiler}} {
				ui.Column(c).Gap(4).Children(func() {
					ui.Row(c).Children(func() {
						ui.Text(c, e.label).FontSize(10.5).TextColor(p.muted).Grow(1)
						ui.Text(c, pct(e.value)+"%").FontSize(10.5).TextColor(p.text)
					})
					a.bar(c, e.value/100, p.pink)
				})
			}
		}).Grow(1).Basis(0)
	})
}

func (a *app) energyPage(c *ui.Context) {
	p := a.pal
	b := a.snap.Battery
	if !b.Present {
		a.panel(c, a.T("Battery"), iconBattery, p.green, func() {
			ui.Column(c).Padding(20).Center().Gap(6).Children(func() {
				ui.Icon(c, iconBattery).FontSize(28).TextColor(p.muted)
				ui.Text(c, a.T("No battery")).FontSize(12).TextColor(p.muted)
			})
		})
		return
	}
	a.panel(c, a.T("Battery"), iconBattery, p.green, func() {
		ui.Row(c).Gap(24).AlignItems(ui.Center).Children(func() {
			a.donut(c, []donutSeg{{b.Percent, p.green}, {100 - b.Percent, p.track}}, pct(b.Percent)+"%", a.T("Battery"), a.donutSize+24)
			ui.Grid(c).Columns(2).GapX(40).GapY(10).Grow(1).Children(func() {
				state := a.T("On Battery")
				if b.OnAC {
					state = a.T("On Power Adapter")
				}
				a.stat(c, a.T("Remaining"), state)
				a.stat(c, a.T("Cycles"), intText(b.Cycles))
				a.statPair(c, a.T("Capacity"), b.Capacity*1<<20)
				a.stat(c, a.T("Health"), pct(b.Health)+"%")
				a.stat(c, a.T("Adapter Power"), fmt.Sprintf("%.0f W", b.Watts))
				a.stat(c, a.T("Battery Temp"), fmt.Sprintf("%.0f °C", b.TempC))
			})
		})
	})
	ui.Row(c).Gap(14).AlignItems(ui.Stretch).Children(func() {
		a.panel(c, a.T("Power"), iconEnergy, p.amber, func() {
			a.big(c, fmt.Sprintf("%.0f", b.Watts), "W", 30)
			ui.Text(c, a.T("Adapter Power")).FontSize(10.5).TextColor(p.muted)
			state := a.T("On Battery")
			if b.Charging {
				state = a.T("Charging")
			} else if b.OnAC {
				state = a.T("On Power Adapter")
			}
			a.keyValue(c, a.T("State"), state)
			a.keyValue(c, a.T("Battery"), pct(b.Percent)+"%")
		}).Grow(1).Basis(0)
		a.panel(c, a.T("Temperatures"), iconThermo, p.amber, func() {
			a.keyValue(c, a.T("CPU Temp"), func() string {
				if a.snap.CPU.HasTemp {
					return fmt.Sprintf("%.0f °C", a.snap.CPU.TempC)
				}
				return "—"
			}())
			a.keyValue(c, a.T("Battery Temp"), fmt.Sprintf("%.0f °C", b.TempC))
			a.keyValue(c, a.T("Storage"), func() string {
				if len(a.snap.Disk.Volumes) > 0 {
					return a.snap.Disk.Volumes[0].Name
				}
				return "—"
			}())
		}).Grow(1).Basis(0)
	})
}
