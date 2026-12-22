package main

import (
	"fmt"
	"log"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"system_monitor/tools/accounts"
	"system_monitor/tools/mdpage"
	"system_monitor/tools/mindmap"
	"system_monitor/tools/vpn"
)

type collector interface {
	Sample(prev *Sample) Sample
}

type history struct {
	cpuUser, cpuSystem []float64
	memApp, memWired   []float64
	memComp, memUsed   []float64
	gpu                []float64
	diskR, diskW       []float64
	netDown, netUp     []float64
	power              []float64
}

func pushCap(p *[]float64, v float64) {
	*p = append(*p, v)
	if len(*p) > 3600 {
		*p = (*p)[len(*p)-3600:]
	}
}

func (h *history) push(s Sample) {
	pushCap(&h.cpuUser, s.CPU.User)
	pushCap(&h.cpuSystem, s.CPU.System)
	pushCap(&h.memApp, float64(s.Mem.App))
	pushCap(&h.memWired, float64(s.Mem.Wired))
	pushCap(&h.memComp, float64(s.Mem.Compressed))
	pushCap(&h.memUsed, float64(s.Mem.Used))
	pushCap(&h.gpu, s.GPU.Util)
	pushCap(&h.diskR, s.Disk.ReadBps)
	pushCap(&h.diskW, s.Disk.WriteBps)
	pushCap(&h.netDown, s.Net.DownBps)
	pushCap(&h.netUp, s.Net.UpBps)
	pushCap(&h.power, s.Battery.Watts)
}

func tail(v []float64, n int) []float64 {
	if len(v) <= n {
		return v
	}
	return v[len(v)-n:]
}

type app struct {
	win *mygo.Window
	col collector
	pal palette

	settings Settings
	page     string

	// the note the data page shows after a backup or an import
	backupMu     sync.Mutex
	backupNote   string
	backupFailed bool

	rangeIdx int
	snap     Sample
	hist     history

	interval atomic.Int32

	procs      []Proc
	procRows   []Proc
	procList   ui.ListState
	procQuery  string
	procFilter int
	procSel    int
	procSort   ui.SortOrder

	conns     []Connection
	connRows  []Connection
	connList  ui.ListState
	connQuery string
	connAt    time.Time

	software  []Software
	swRows    []Software
	swList    ui.ListState
	swQuery   string
	swSel     int
	swLoading bool
	swAt      time.Time

	confirmOpen bool
	confirmSW   Software
	notice      string

	tray          *mygo.Tray
	flyout        *mygo.Window
	lastTrayTitle string
	lastTrayTip   string
	trayImgKey    string
	trayImg       []byte

	tool        string
	disk        diskState
	clean       cleanState
	net         netTool
	netLogList  ui.ListState
	store       *appStore
	ssh         *sshTool
	lt          *ltTool
	vpn         *vpn.Tool
	mm          *mindmap.Tool
	mp          *mdpage.Tool
	acc         *accounts.Tool
	mpWeb       *mygo.WebView
	mpWebFailed bool
	mpLast      string
	mpAt        time.Time
	mpLoaded    bool
	mpLoads     int
	sshTabs     []*sshTool
	sshLeftW    float32
	sshRightW   float32
	netLogTop   int64
	releasing   bool
	releaseMsg  string
	releaseErr  bool

	autostart     bool
	autostartMsg  string
	quitting      bool
	panelClosedAt time.Time
	trayAt        time.Time
	detailSheet   appDetailState

	compact      bool
	chartH       float32
	detailChartH float32
	overviewBig  float32
	donutSize    float32

	lastUpdate time.Time
}

func (a *app) rangeSeconds() int {
	switch a.rangeIdx {
	case 0:
		return 60
	case 1:
		return 300
	case 2:
		return 900
	default:
		return 3600
	}
}

func (a *app) points(v []float64) []float64 {
	n := a.rangeSeconds()
	if a.interval.Load() > 1 {
		n = n / int(a.interval.Load())
	}
	return tail(v, n)
}

func (a *app) start() {
	a.interval.Store(int32(max(a.settings.Interval, 1)))
	go func() {
		var prev Sample
		for {
			s := a.col.Sample(&prev)
			prev = s
			a.win.Update(func() { a.apply(s) })
			time.Sleep(time.Duration(a.interval.Load()) * time.Second)
		}
	}()
	go a.reloadSoftware()
	go func() {
		for {
			// lsof takes a process of its own: only run it while the
			// connections page shows, and rarely otherwise.
			wait := 30 * time.Second
			if a.page == "connections" || a.page == "overview" {
				wait = 5 * time.Second
			}
			conns, err := listConnections()
			if err == nil {
				a.win.Update(func() {
					a.conns = conns
					a.connAt = time.Now()
				})
			}
			time.Sleep(wait)
		}
	}()
}

func (a *app) apply(s Sample) {
	a.snap = s
	a.procs = s.Procs
	a.hist.push(s)
	a.lastUpdate = time.Now()
	a.updateTray()
	a.refreshPanel()
}

func (a *app) reloadSoftware() {
	a.win.Update(func() { a.swLoading = true })
	list, err := listSoftware()
	a.win.Update(func() {
		a.swLoading = false
		a.swAt = time.Now()
		if err != nil {
			a.notice = err.Error()
			return
		}
		a.software = list
		a.refreshPanel()
	})
}

func (a *app) uninstall(s Software) {
	failed := a.T("Uninstall Failed")
	done := a.T("Uninstall")
	go func() {
		err := uninstallSoftware(s)
		a.win.Update(func() {
			if err != nil {
				a.notice = fmt.Sprintf(failed, err)
				return
			}
			a.notice = fmt.Sprintf("%s: %s", done, s.Name)
		})
		a.reloadSoftware()
	}()
}

func (a *app) view(c *ui.Context) {
	w, h := c.Size()
	a.compact = h < 740 || w < 1120
	a.chartH, a.detailChartH, a.overviewBig, a.donutSize = 90, 150, 32, 116
	if a.compact {
		a.chartH, a.detailChartH, a.overviewBig, a.donutSize = 64, 110, 28, 100
	}
	if h < 700 {
		a.chartH, a.donutSize = 44, 80
	}
	dark := a.settings.Theme == "dark" || (a.settings.Theme == "system" && c.Theme().Dark)
	a.pal = paletteFor(dark)
	c.SetTheme(themeFor(a.pal))

	if a.notice != "" {
		c.Toast(a.notice)
		a.notice = ""
	}

	root := ui.Row(c).Fill().AlignItems(ui.Stretch)
	var body ui.Element
	root.Children(func() {
		a.sidebar(c)
		body = ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).FillHeight().Background(a.pal.bg)
		body.Children(func() {
			a.titlebar(c)
			a.content(c)
		})
	})
	// The details sheet covers the window, sidebar and all, as a dialog does.
	if a.detailSheet.open && a.page == "software" {
		a.detailSheetView(c)
	}
	if os.Getenv("CLM_LOG") == "1" {
		log.Printf("root=%v main=%v bar=%+v", root.Bounds(), body.Bounds(), c.TitleBar())
	}
}

func (a *app) sidebar(c *ui.Context) {
	p := a.pal
	bar := c.TitleBar()
	top := bar.Bottom
	if bar.Left > 0 && bar.Bottom == 0 {
		top = bar.Height
	}
	side := ui.Column(c).Width(206).Shrink(0).FillHeight().Background(p.sidebar).
		Padding(top+12, 8, 10, 8)
	side.Children(func() {
		ui.Row(c).Gap(9).AlignItems(ui.Center).Padding(4, 8, 14).Children(func() {
			if appIcon != nil {
				ui.Image(c, appIcon).Size(26, 26)
			} else {
				a.iconTile(c, iconOverview, p.accent, 26)
			}
			ui.Column(c).Gap(0).Children(func() {
				ui.Text(c, "Clm0123").FontSize(15).Bold().TextColor(p.text).SingleLine()
				ui.Text(c, a.T("App subtitle")).FontSize(9.5).TextColor(p.muted).SingleLine()
			})
		})
		ui.Column(c).Gap(2).Children(func() {
			a.navItem(c, "overview", a.T("Overview"), iconOverview, p.accent, "")
			a.navItem(c, "processes", a.T("Processes"), iconProcess, p.accent, intText(len(a.procs)))
			a.navItem(c, "connections", a.T("Connections"), iconLink, p.accent, intText(len(a.conns)))
		})

		a.sectionLabel(c, a.T("Hardware"))
		ui.Column(c).Gap(2).Children(func() {
			a.navItem(c, "cpu", a.T("CPU"), iconCPU, p.accent, pct(a.snap.CPU.Total)+"%")
			a.navItem(c, "memory", a.T("Memory"), iconMemory, p.green, pct(float64(a.snap.Mem.Used)/float64(max(a.snap.Mem.Total, 1))*100)+"%")
			a.navItem(c, "gpu", a.T("GPU"), iconGPU, p.pink, pct(a.snap.GPU.Util)+"%")
			a.navItem(c, "disk", a.T("Disk"), iconDisk, p.amber, rateText(a.snap.Disk.ReadBps+a.snap.Disk.WriteBps))
			a.navItem(c, "network", a.T("Network"), iconNetwork, p.teal, rateText(a.snap.Net.DownBps+a.snap.Net.UpBps))
			a.navItem(c, "energy", a.T("Energy"), iconEnergy, p.amber, pct(a.snap.Battery.Percent)+"%")
		})

		a.sectionLabel(c, a.T("System"))
		ui.Column(c).Gap(2).Children(func() {
			a.navItem(c, "software", a.T("Software"), iconSoftware, p.accent, intText(len(a.software)))
			a.navItem(c, "toolbox", a.T("Toolbox"), iconToolbox, p.amber, "")
			a.navItem(c, "settings", a.T("Settings"), iconSettings, p.muted, "")
		})

		ui.Spacer(c)
		ui.Column(c).Gap(1).Padding(4, 10, 2).Children(func() {
			ui.Text(c, a.snap.Host.Name).FontSize(11).Bold().TextColor(p.text).SingleLine()
			ui.Text(c, a.snap.Host.Model).FontSize(9.5).TextColor(p.muted).SingleLine()
			ui.Text(c, durationText(a.snap.Host.Uptime)).FontSize(9.5).TextColor(p.muted).SingleLine()
		})
	})
}

func (a *app) titlebar(c *ui.Context) {
	p := a.pal
	bar := c.TitleBar()
	title, subtitle := a.pageTitle()
	row := ui.Row(c).Height(max(bar.Height, 54)).Shrink(0).AlignItems(ui.Center).Gap(8).
		Padding(0, bar.Right+20, 0, 24).DragWindow()
	var head, t1, t2 ui.Element
	row.Children(func() {
		head = ui.Column(c).Gap(1)
		head.Children(func() {
			t1 = ui.Text(c, title).FontSize(19).Bold().TextColor(p.text).SingleLine()
			t2 = ui.Text(c, subtitle).FontSize(10.5).TextColor(p.muted).SingleLine()
		})
		ui.Spacer(c)
		if a.isMonitorPage() {
			a.rangeControl(c)
		}
		ui.Box(c).Width(4)
		a.iconButton(c, iconGlobe, a.T("Language"), func() {
			if a.settings.Language == "zh" {
				a.settings.Language = "en"
			} else {
				a.settings.Language = "zh"
			}
			saveSettings(a.settings)
			a.win.Invalidate()
		})
		themeIcon := iconMoon
		if p.dark {
			themeIcon = iconSun
		}
		a.iconButton(c, themeIcon, a.T("Appearance"), func() {
			if p.dark {
				a.settings.Theme = "light"
			} else {
				a.settings.Theme = "dark"
			}
			saveSettings(a.settings)
			a.win.Invalidate()
		})
	})
	if os.Getenv("CLM_LOG") == "1" {
		log.Printf("title=%v head=%v t1=%v t2=%v", row.Bounds(), head.Bounds(), t1.Bounds(), t2.Bounds())
	}
}

func (a *app) isMonitorPage() bool {
	switch a.page {
	case "overview", "cpu", "memory", "gpu", "disk", "network", "energy":
		return true
	}
	return false
}

func (a *app) pageTitle() (string, string) {
	h := a.snap.Host
	switch a.page {
	case "overview":
		return a.T("Overview"), h.Name + " · " + h.Model
	case "processes":
		threads := 0
		for _, p := range a.procs {
			threads += p.Threads
		}
		return a.T("Processes"), fmt.Sprintf(a.T("Processes Subtitle"), len(a.procs), threads)
	case "connections":
		return a.T("Connections"), fmt.Sprintf(a.T("Connections Subtitle"), len(a.conns))
	case "cpu":
		sub := h.CPUBrand
		if a.snap.CPU.PerfN > 0 {
			sub = fmt.Sprintf("%s · %d + %d cores", h.CPUBrand, a.snap.CPU.PerfN, len(a.snap.CPU.PerCore)-a.snap.CPU.PerfN)
		}
		return a.T("CPU"), sub
	case "memory":
		n, u := bytesPair(a.snap.Mem.Total)
		return a.T("Memory"), n + " " + u
	case "gpu":
		return a.T("GPU"), a.snap.GPU.Name
	case "disk":
		return a.T("Disk"), fmt.Sprintf("%d %s", len(a.snap.Disk.Volumes), a.T("Volume"))
	case "network":
		return a.T("Network"), fmt.Sprintf(a.T("Network Subtitle"), len(a.snap.Net.Ifaces))
	case "energy":
		return a.T("Energy"), a.T("Battery")
	case "software":
		return a.T("Software"), a.T("Software Subtitle")
	case "settings":
		return a.T("Settings"), a.T("Settings Subtitle")
	case "toolbox":
		if a.tool == "disk" {
			return a.T("Disk Space Analyzer"), a.T("Disk Analyzer Subtitle")
		}
		if a.tool == "clean" {
			return a.T("Disk Cleanup"), a.T("Cleanup Subtitle")
		}
		if a.tool == "netdebug" {
			return a.T("Network Debug"), a.T("Net Debug Subtitle")
		}
		if a.tool == "ssh" {
			return a.T("SSH Manager"), a.T("SSH Subtitle")
		}
		if a.tool == "loadtest" {
			return a.T("Load Test"), a.T("Load Test Subtitle")
		}
		if a.tool == "vpn" {
			return a.T("VPN"), a.T("VPN Subtitle")
		}
		return a.T("Toolbox"), a.T("Toolbox Subtitle")
	}
	return a.T("Overview"), ""
}

func (a *app) openProcesses(col string, desc bool) {
	a.procSort = ui.SortOrder{Column: col, Descending: desc}
	a.procQuery = ""
	a.procFilter = 0
	a.procSel = -1
	a.page = "processes"
}

func (a *app) content(c *ui.Context) {
	area := ui.Column(c).Grow(1).MinHeight(0)
	area.Children(func() {
		switch a.page {
		case "processes":
			a.processesPage(c)
		case "connections":
			a.connectionsPage(c)
		case "software":
			a.softwarePage(c)
		case "toolbox":
			a.toolboxPage(c)
		case "settings":
			a.settingsPage(c)
		default:
			ui.Scroll(c).Grow(1).MinHeight(0).Padding(18, 24, 24).Children(func() {
				ui.Column(c).Gap(14).Children(func() {
					switch a.page {
					case "cpu":
						a.cpuPage(c)
					case "memory":
						a.memoryPage(c)
					case "gpu":
						a.gpuPage(c)
					case "disk":
						a.diskPage(c)
					case "network":
						a.networkPage(c)
					case "energy":
						a.energyPage(c)
					default:
						a.overviewPage(c)
					}
				})
			})
		}
	})
}
