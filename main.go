package main

import (
	"log"
	"runtime/debug"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"system_monitor/tools/mdpage"
	"system_monitor/tools/mindmap"
)

func main() {
	// The app holds a few tens of megabytes; tell the collector so, and it
	// will give the rest back instead of growing to twice what it needs.
	debug.SetMemoryLimit(96 << 20)
	debug.SetGCPercent(60)
	// One instance only: a second launch hands its command line to the
	// first and exits, instead of opening another copy of the app.
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	a := &app{
		page:       "overview",
		settings:   loadSettings(),
		procSel:    -1,
		swSel:      -1,
		procFilter: 0,
		procSort:   ui.SortOrder{Column: "cpu", Descending: true},
		sshLeftW:   262,
		sshRightW:  300,
	}
	appLang.Store(a.settings.Language)
	a.col = newCollector()
	a.net = newNetTool()
	a.autostart = autostartEnabled()
	a.mm = mindmap.New()
	a.mp = mdpage.New()
	a.mm.SetPalette(a.settings.MindmapPalette)
	a.mm.SetFormat(a.settings.MindmapFormat)
	a.mm.SetLink(a.settings.MindmapLink)
	a.net.notify = func() {
		if a.tool == "netdebug" && a.win != nil {
			a.win.Invalidate()
		}
	}
	mygo.App.SetName("Clm0123")
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:                "Clm0123",
			Width:                1200,
			Height:               800,
			MinWidth:             1024,
			MinHeight:            700,
			TitleBarStyle:        mygo.TitleBarHidden,
			TrafficLightPosition: &mygo.Point{X: 16, Y: 18},
			BackgroundColor:      "light-dark(#ffffff, #171719)",
			Content:              ui.View(a.view),
		})
		a.openTools()
		a.start()
		// A binary run from source has no app bundle to read an icon from,
		// so the Dock shows a generic one: give it the app's own.
		if len(iconPNG) > 0 {
			if err := mygo.App.Dock.SetIcon(iconPNG); err != nil {
				log.Printf("dock icon: %v", err)
			}
		}
		a.setupTray()
		if a.tray != nil {
			a.win.OnClose(func(e *mygo.CloseEvent) {
				if a.quitting {
					return
				}
				e.PreventDefault()
				a.win.Hide()
			})
		}
		mygo.App.OnSecondInstance(func([]string, string) { a.showMain() })
		var cleanupStarted, cleanupDone bool
		mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
			if cleanupDone || a.vpn == nil {
				a.quitting = true
				a.closeSSH()
				return
			}
			e.PreventDefault()
			if cleanupStarted {
				return
			}
			cleanupStarted = true
			a.closeSSH()
			network := a.vpn
			go func() {
				network.Close()
				a.win.Update(func() { cleanupDone = true; mygo.App.Quit() })
			}()
		})
		setupDebug(a)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
