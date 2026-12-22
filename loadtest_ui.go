package main

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// ltTool is the load test tool's state: the configuration being written,
// the run in flight and the report it left.
type ltTool struct {
	mu     sync.Mutex
	notify func()

	cfg                                              ltConfig
	concText, durText, totalText, rateText, timeText string
	engine                                           *ltEngine
	run                                              *ltResult // the report showing
	runID                                            int64

	configs []ltConfig
	runs    []ltRun
	picked  int64 // the saved configuration chosen

	compare bool
	selA    int64
	selB    int64

	loaded     bool
	listOpen   bool
	exportOpen bool
	notice     string
	noticeErr  bool
}

func newLTTool() *ltTool {
	t := &ltTool{listOpen: true, cfg: ltConfig{
		Name: T("LT Local HTTP"), Proto: ltHTTP, Target: "http://127.0.0.1:8080/",
		Method: "GET", Concurrency: 20, Duration: 10, Timeout: 5000,
	}}
	t.syncTexts()
	return t
}

func (t *ltTool) setNotify(fn func()) { t.notify = fn }

// syncTexts writes the configuration's numbers into the fields.
func (t *ltTool) syncTexts() {
	t.concText = strconv.Itoa(max(t.cfg.Concurrency, 1))
	t.durText = strconv.Itoa(max(t.cfg.Duration, 1))
	t.totalText = strconv.Itoa(t.cfg.Total)
	t.rateText = strconv.Itoa(t.cfg.Rate)
	t.timeText = strconv.Itoa(max(t.cfg.Timeout, 100))
	if t.cfg.Method == "" {
		t.cfg.Method = "GET"
	}
}

// applyTexts reads the fields back into the configuration.
func (t *ltTool) applyTexts() {
	if n, err := strconv.Atoi(strings.TrimSpace(t.concText)); err == nil && n > 0 {
		t.cfg.Concurrency = n
	}
	if n, err := strconv.Atoi(strings.TrimSpace(t.durText)); err == nil && n > 0 {
		t.cfg.Duration = n
	}
	if n, err := strconv.Atoi(strings.TrimSpace(t.totalText)); err == nil && n >= 0 {
		t.cfg.Total = n
	}
	if n, err := strconv.Atoi(strings.TrimSpace(t.rateText)); err == nil && n >= 0 {
		t.cfg.Rate = n
	}
	if n, err := strconv.Atoi(strings.TrimSpace(t.timeText)); err == nil && n >= 100 {
		t.cfg.Timeout = n
	}
	t.syncTexts()
}

func (t *ltTool) wake() {
	if t.notify != nil {
		t.notify()
	}
}

// running tells whether a run is in flight.
func (t *ltTool) running() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.engine != nil && !t.engine.finished()
}

// startRun begins a run of the configuration as it is.
func (t *ltTool) startRun(store *appStore) {
	if t.running() {
		return
	}
	cfg := t.cfg
	if cfg.Target == "" {
		t.say(T("LT Need Target"), true)
		return
	}
	e := newLTEngine(cfg)
	if lg, err := openLTLog(cfg.Name); err == nil {
		e.log = lg
	}
	t.mu.Lock()
	t.engine = e
	t.run = nil
	t.mu.Unlock()
	e.begin()
	t.say(T("LT Running"), false)
	go func() {
		e.waitDone()
		r := e.result()
		if e.log != nil {
			e.log.close()
			r.LogLines = e.log.lines
		}
		t.mu.Lock()
		t.run = &r
		t.mu.Unlock()
		if store != nil {
			if id, err := store.ltSaveRun(cfg.ID, cfg.Name, cfg.Proto, r); err == nil {
				t.mu.Lock()
				t.runID = id
				t.mu.Unlock()
			}
		}
		t.say(Tf("LT Done", r.Total, r.SuccessRate()), false)
	}()
}

func (t *ltTool) stopRun() {
	t.mu.Lock()
	e := t.engine
	t.mu.Unlock()
	if e != nil {
		e.stop()
	}
}

func (t *ltTool) say(s string, err bool) {
	t.mu.Lock()
	t.notice, t.noticeErr = s, err
	t.mu.Unlock()
	t.wake()
}

// loadConfigs refreshes the saved list.
func (t *ltTool) loadConfigs(store *appStore) {
	if store == nil {
		return
	}
	t.mu.Lock()
	t.configs = store.ltConfigs()
	t.runs = store.ltAllRuns(50)
	t.mu.Unlock()
	t.wake()
}

// ---- The page

func (a *app) ltPage(c *ui.Context) {
	t := a.lt
	// The configurations and runs of earlier sessions come in as the page
	// opens, once.
	t.mu.Lock()
	first := !t.loaded
	t.loaded = true
	t.mu.Unlock()
	if first {
		go t.loadConfigs(a.store)
	}
	ui.Column(c).Fill().Padding(14, 20, 14).Gap(10).Children(func() {
		a.diskBackRow(c)
		ui.Row(c).Grow(1).MinHeight(0).Gap(10).Children(func() {
			a.ltConfigPane(c)
			a.ltResultPane(c)
		})
		if st := t.noticeNow(); st != "" {
			color := a.pal.muted
			if t.noticeErrNow() {
				color = a.pal.red
			}
			ui.Text(c, st).FontSize(9.5).TextColor(color).SingleLine()
		}
	})
	if t.exportNow() {
		a.ltExportDialog(c)
	}
}

func (t *ltTool) noticeNow() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.notice
}

func (t *ltTool) noticeErrNow() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.noticeErr
}

func (t *ltTool) exportNow() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.exportOpen
}

// ltConfigPane is the left side: the configuration and the saved ones.
func (a *app) ltConfigPane(c *ui.Context) {
	p := a.pal
	t := a.lt
	cfg := &t.cfg
	ui.Column(c).Width(340).Shrink(0).FillHeight().Background(p.card).Border(1, p.border).Radius(10).
		Padding(12, 12, 10).Justify(ui.Start).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			a.iconTile(c, iconBolt, p.amber, 22)
			ui.Text(c, a.T("Load Test")).FontSize(12.5).Bold().TextColor(p.text).Shrink(0)
			ui.Spacer(c)
			a.pill(c, cfg.protoName(), p.amber)
		})
		ui.Box(c).Height(8).Shrink(0)
		// The form scrolls with its scroll bar showing: the fields
		// below the fold would look missing otherwise.
		ui.Scroll(c).Grow(1).MinHeight(0).ScrollbarAxes(false, false).Children(func() {
			ui.Column(c).Gap(9).Justify(ui.Start).Children(func() {
				field := func(label string, fn func()) {
					ui.Column(c).Gap(4).Children(func() {
						ui.Text(c, label).FontSize(10).TextColor(p.muted)
						fn()
					})
				}
				field(a.T("Name"), func() { ui.TextInput(c, &cfg.Name).Label(a.T("Name")) })
				field(a.T("Protocol"), func() {
					ui.Box(c).Height(2).Shrink(0)
					a.accentSegmented(c, &cfg.Proto, "HTTP", "TCP", "UDP", "WS")
				})
				label := a.T("URL")
				if cfg.Proto != ltHTTP {
					label = a.T("Address")
				}
				field(label, func() { ui.TextInput(c, &cfg.Target).Label(label) })
				if cfg.Proto == ltHTTP {
					ui.Column(c).Gap(3).Children(func() {
						ui.Text(c, a.T("Method")).FontSize(10).TextColor(p.muted)
						ui.Select(c, &cfg.Method, ltMethods).Label(a.T("Method"))
					})
				}
				ui.Row(c).Gap(8).Children(func() {
					ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
						ui.Text(c, a.T("Concurrency")).FontSize(10).TextColor(p.muted)
						ui.TextInput(c, &t.concText).Label(a.T("Concurrency"))
					})
					ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
						ui.Text(c, a.T("Duration")).FontSize(10).TextColor(p.muted)
						ui.TextInput(c, &t.durText).Label(a.T("Duration"))
					})
				})
				ui.Text(c, a.T("Limits Hint")).FontSize(9).TextColor(p.muted).SingleLine().Padding(3, 0, 1)
				ui.Row(c).Gap(6).Children(func() {
					ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
						ui.Text(c, a.T("Total Requests")).FontSize(10).TextColor(p.muted)
						ui.TextInput(c, &t.totalText).Label(a.T("Total Requests"))
					})
					ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
						ui.Text(c, a.T("Rate")).FontSize(10).TextColor(p.muted)
						ui.TextInput(c, &t.rateText).Label(a.T("Rate"))
					})
					ui.Column(c).Gap(3).Width(92).Children(func() {
						ui.Text(c, a.T("Timeout")).FontSize(10).TextColor(p.muted)
						ui.TextInput(c, &t.timeText).Label(a.T("Timeout"))
					})
				})
				if cfg.Proto != ltHTTP {
					ui.Checkbox(c, &cfg.WaitReply, "").Label(a.T("Wait Reply"))
				}
				if cfg.Proto == ltHTTP {
					ui.Box(c).Height(2).Shrink(0)
					a.ltKVPairs(c, a.T("Headers"), &cfg.HeaderKV, "Content-Type")
					ui.Box(c).Height(2).Shrink(0)
					ui.Column(c).Gap(6).Children(func() {
						ui.Text(c, a.T("Body")).FontSize(10).TextColor(p.muted)
						a.accentSegmented(c, &cfg.BodyMode, a.T("No Body"), a.T("Raw"), a.T("Form"))
						switch cfg.BodyMode {
						case ltBodyNone:
							ui.Text(c, a.T("No Body Hint")).FontSize(9.5).TextColor(p.muted).Padding(2, 0, 4)
						case ltBodyKV:
							a.ltKVPairs(c, "", &cfg.BodyKV, "key")
						default:
							ui.TextArea(c, &cfg.Body).Height(48).Label(a.T("Request Body"))
						}
					})
				} else {
					bodyLabel := a.T("Payload")
					field(bodyLabel, func() { ui.TextArea(c, &cfg.Body).Height(64).Label(bodyLabel) })
				}
				// Room at the end of the scroll, so the last field is
				// not cut by the buttons.
				ui.Box(c).Height(12).Shrink(0)
			})
		})
		ui.Box(c).Height(10).Shrink(0)
		ui.Box(c).Height(1).FillWidth().Shrink(0).Background(p.border)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(12, 0, 6).Children(func() {
			if t.running() {
				if ui.PrimaryButton(c, a.T("Stop")).Clicked() {
					t.stopRun()
				}
			} else if ui.PrimaryButton(c, a.T("Start")).Clicked() {
				t.applyTexts()
				t.startRun(a.store)
			}
			if ui.Button(c, a.T("New")).Clicked() {
				t.mu.Lock()
				t.cfg = ltConfig{
					Name: a.T("New Test"), Proto: ltHTTP, Target: "http://127.0.0.1:8080/",
					Method: "GET", Concurrency: 20, Duration: 10, Timeout: 5000,
				}
				t.syncTexts()
				t.mu.Unlock()
				t.say(a.T("Ready For a New Test"), false)
			}
			if ui.Button(c, a.T("Save")).Clicked() {
				t.applyTexts()
				if a.store != nil {
					id, err := a.store.ltSaveConfig(*cfg)
					if err != nil {
						t.say(err.Error(), true)
					} else {
						cfg.ID = id
						t.loadConfigs(a.store)
						t.say(a.T("Configuration Saved"), false)
					}
				}
			}
		})
		ui.Box(c).Height(6).Shrink(0)
		ui.Divider(c)
		// The saved configurations scroll on their own, so the form
		// and its buttons stay where they are.
		head := ui.ButtonBase(c).Height(22).Gap(6).AlignItems(ui.Center).Justify(ui.Start).
			Cursor(ui.CursorPointer)
		head.Children(func() {
			ic := iconChevronDown
			if !t.listOpen {
				ic = iconForward
			}
			ui.Icon(c, ic).FontSize(9).TextColor(p.muted)
			ui.Text(c, a.T("Saved Configurations")).FontSize(10).Bold().LetterSpacing(0.4).
				TextColor(p.muted)
			a.pill(c, fmt.Sprintf("%d", len(t.configs)), p.amber)
		})
		if head.Clicked() {
			t.mu.Lock()
			t.listOpen = !t.listOpen
			t.mu.Unlock()
			t.wake()
		}
		if !t.listOpen {
			return
		}
		ui.Box(c).Height(4).Shrink(0)
		if len(t.configs) == 0 {
			ui.Text(c, a.T("No Saved Configurations")).FontSize(10).TextColor(p.muted).Padding(2, 0, 6)
		} else {
			// The list keeps its own room, so the form above it does
			// not shrink as configurations pile up.
			ui.Scroll(c).Height(118).Shrink(0).ScrollbarAxes(false, false).Children(func() {
				ui.Column(c).Gap(2).Justify(ui.Start).Children(func() {
					for _, saved := range t.configs {
						a.ltSavedRow(c, saved)
					}
				})
			})
		}
	})
}

// ltSavedRow is one saved configuration: click to load it, × to delete it.
func (a *app) ltSavedRow(c *ui.Context, saved ltConfig) {
	p := a.pal
	t := a.lt
	ui.Row(c).Height(30).Gap(6).Children(func() {
		btn := ui.ButtonBase(c).Grow(1).MinWidth(0).Height(30).Padding(0, 6).Gap(6).Radius(6).
			AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer)
		if btn.Hovered() {
			btn.Background(p.hover)
		}
		btn.Children(func() {
			ui.Text(c, saved.protoName()).FontSize(8.5).Bold().TextColor(p.amber).Width(30).Shrink(0)
			ui.Column(c).Gap(1).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, saved.Name).FontSize(10.5).TextColor(p.text).SingleLine()
				ui.Text(c, saved.Target).FontSize(8.5).TextColor(p.muted).SingleLine()
			})
		})
		if btn.Clicked() {
			t.mu.Lock()
			t.cfg = saved
			t.syncTexts()
			t.mu.Unlock()
			t.say(a.T("Configuration Loaded"), false)
		}
		del := ui.ButtonBase(c).Size(20, 20).Radius(5).Center().Cursor(ui.CursorPointer).
			Tooltip(a.T("Delete"))
		if del.Hovered() {
			del.Background(p.red.Alpha(0.12))
		}
		del.Children(func() {
			ui.Icon(c, iconClose).FontSize(9).TextColor(p.muted)
		})
		if del.Clicked() {
			if a.store != nil {
				_ = a.store.ltDeleteConfig(saved.ID)
				t.loadConfigs(a.store)
				t.say(a.T("Configuration Deleted"), false)
			}
		}
	})
}

// ---- The right side: what the run is doing, or what it did.

func (a *app) ltResultPane(c *ui.Context) {
	p := a.pal
	t := a.lt
	ui.Column(c).Grow(1).Basis(0).MinWidth(0).FillHeight().Background(p.card).Border(1, p.border).
		Radius(10).Padding(14, 14, 12).Justify(ui.Start).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.T("Report")).FontSize(12.5).Bold().TextColor(p.text).Shrink(0)
			switch {
			case t.running():
				a.pill(c, a.T("Running"), p.green)
			case t.runNow() != nil:
				a.pill(c, a.T("Done"), p.accent)
			default:
				a.pill(c, a.T("Not Started"), p.muted)
			}
			ui.Spacer(c)
			if t.compareNow() {
				if ui.Button(c, a.T("Back to Report")).Clicked() {
					t.setCompare(false)
				}
			} else {
				if ui.Button(c, a.T("Compare")).Clicked() {
					t.setCompare(true)
				}
				if ui.Button(c, a.T("Export")).Clicked() {
					t.setExport(true)
				}
			}
		})
		ui.Box(c).Height(10).Shrink(0)
		switch {
		case t.running():
			a.ltLive(c)
		case t.compareNow():
			a.ltCompare(c)
		case t.run != nil:
			a.ltReport(c, *t.run)
		default:
			ui.Box(c).Grow(1).MinHeight(0).Center().Children(func() {
				ui.Column(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconBolt).FontSize(26).TextColor(p.border)
					ui.Text(c, a.T("No Run Yet")).FontSize(11).TextColor(p.muted)
				})
			})
		}
	})
}

// runNow is the report showing, if any.
func (t *ltTool) runNow() *ltResult {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.run
}

func (t *ltTool) compareNow() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.compare
}

func (t *ltTool) setCompare(on bool) {
	t.mu.Lock()
	t.compare = on
	t.mu.Unlock()
	t.wake()
}

func (t *ltTool) setExport(on bool) {
	t.mu.Lock()
	t.exportOpen = on
	t.mu.Unlock()
	t.wake()
}

// ltLive draws the run as it goes.
func (a *app) ltLive(c *ui.Context) {
	p := a.pal
	t := a.lt
	t.mu.Lock()
	e := t.engine
	t.mu.Unlock()
	if e == nil {
		return
	}
	total, ok, fail, in, out, rps, p50, p99, secs := e.snapshot()
	ui.Row(c).Gap(24).Children(func() {
		a.ltBig(c, fmt.Sprintf("%.0f", rps), a.T("RPS"), p.accent)
		a.ltBig(c, fmt.Sprintf("%d", total), a.T("Requests"), p.text)
		rate := 0.0
		if total > 0 {
			rate = float64(ok) / float64(total) * 100
		}
		a.ltBig(c, fmt.Sprintf("%.1f%%", rate), a.T("Success"), p.green)
		a.ltBig(c, fmt.Sprintf("%.0f", p99), "P99 ms", p.amber)
	})
	ui.Box(c).Height(10).Shrink(0)
	a.ltTimeline(c, secs, p.accent)
	ui.Box(c).Height(8).Shrink(0)
	ui.Row(c).Gap(20).Children(func() {
		a.ltSmall(c, a.T("Failures"), fmt.Sprintf("%d", fail), p.red)
		a.ltSmall(c, "P50", fmt.Sprintf("%.0f ms", p50), p.text)
		a.ltSmall(c, a.T("Traffic"), bytesText(uint64(in+out)), p.muted)
		a.ltSmall(c, a.T("Elapsed"), e.elapsed().Round(time.Second).String(), p.muted)
	})
}

// ltTimeline draws the requests a second.
func (a *app) ltTimeline(c *ui.Context, secs []ltSecond, color ui.Color) {
	p := a.pal
	var peak int64
	for _, s := range secs {
		if s.Count > peak {
			peak = s.Count
		}
	}
	ui.Box(c).Height(110).Radius(8).Background(p.bg).Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.Clip(r, 8, func() {
			if peak == 0 {
				pt.Text(r.X+10, r.Y+r.H/2, "—", 10, p.muted)
				return
			}
			n := len(secs)
			if n < 2 {
				n = 2
			}
			bw := (r.W - 20) / float32(n)
			for i, s := range secs {
				h := float32(s.Count) / float32(peak) * (r.H - 24)
				x := r.X + 10 + float32(i)*bw
				y := r.Y + r.H - 12 - h
				pt.Fill(ui.Rect{X: x, Y: y, W: max(bw-1, 1), H: h}, color.Alpha(0.85), 1)
				if s.Errors > 0 {
					eh := float32(s.Errors) / float32(peak) * (r.H - 24)
					pt.Fill(ui.Rect{X: x, Y: y + h - eh, W: max(bw-1, 1), H: eh}, p.red, 1)
				}
			}
			label := fmt.Sprintf("peak %d/s", peak)
			pt.Text(r.X+r.W-float32(len(label))*5.5-8, r.Y+6, label, 9, p.muted)
		})
	})
}

func (a *app) ltBig(c *ui.Context, value, label string, color ui.Color) {
	p := a.pal
	ui.Column(c).Gap(1).Children(func() {
		ui.Text(c, value).FontSize(24).Bold().TextColor(color)
		ui.Text(c, label).FontSize(9.5).TextColor(p.muted)
	})
}

func (a *app) ltSmall(c *ui.Context, label, value string, color ui.Color) {
	p := a.pal
	ui.Row(c).Gap(6).Children(func() {
		ui.Text(c, label).FontSize(9.5).TextColor(p.muted)
		ui.Text(c, value).FontSize(10.5).Bold().TextColor(color)
	})
}

// ltReport is the report of a finished run: the summary stays, the error
// samples scroll under it.
func (a *app) ltReport(c *ui.Context, r ltResult) {
	p := a.pal
	ui.Column(c).Grow(1).MinHeight(0).Justify(ui.Start).Children(func() {
		ui.Row(c).Gap(24).Children(func() {
			a.ltBig(c, fmt.Sprintf("%.0f", r.RPS), a.T("RPS"), p.accent)
			a.ltBig(c, fmt.Sprintf("%.1f%%", r.SuccessRate()), a.T("Success"), p.green)
			a.ltBig(c, fmt.Sprintf("%.0f ms", r.P99), "P99", p.amber)
			a.ltBig(c, fmt.Sprintf("%d", r.Total), a.T("Requests"), p.text)
		})
		ui.Box(c).Height(8).Shrink(0)
		a.ltTimeline(c, r.Timeline, p.accent)
		ui.Box(c).Height(6).Shrink(0)
		ui.Grid(c).Columns(2).GapX(24).GapY(0).Children(func() {
			a.detailItem(c, a.T("Latency"), fmt.Sprintf("%.0f / %.1f / %.0f / %.0f / %.0f / %.0f ms",
				r.MinMS, r.AvgMS, r.P50, r.P90, r.P99, r.MaxMS))
			a.detailItem(c, a.T("Success Fail"), fmt.Sprintf("%d / %d", r.OK, r.Fail))
			a.detailItem(c, a.T("Duration"), r.Duration.Round(time.Millisecond).String())
			a.detailItem(c, a.T("Traffic"), bytesText(uint64(r.BytesOut))+" ↑ / "+bytesText(uint64(r.BytesIn))+" ↓")
		})
		if len(r.Status) > 0 {
			ui.Row(c).Gap(8).Wrap().Padding(2, 0, 4).Children(func() {
				keys := make([]string, 0, len(r.Status))
				for k := range r.Status {
					keys = append(keys, k)
				}
				sortStrings(keys)
				for _, k := range keys {
					bad := k != "200" && !strings.HasPrefix(k, "2")
					color := p.green
					if bad {
						color = p.red
					}
					a.pill(c, fmt.Sprintf("%s × %d", k, r.Status[k]), color)
				}
			})
		}
		if r.LogPath != "" {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(2, 0, 2).Children(func() {
				ui.Text(c, a.T("Request Log")).FontSize(10).Bold().LetterSpacing(0.4).TextColor(p.muted)
				a.pill(c, fmt.Sprintf("%d", r.LogLines), p.accent)
				ui.Text(c, filepath.Base(r.LogPath)).FontSize(9.5).TextColor(p.muted).
					SingleLine().Grow(1).MinWidth(0)
				if ui.Button(c, a.T("Reveal")).Clicked() {
					_ = revealPath(r.LogPath)
				}
			})
		}
		if len(r.Errors) > 0 {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(4, 0, 2).Children(func() {
				ui.Text(c, a.T("Errors")).FontSize(10).Bold().LetterSpacing(0.4).TextColor(p.muted)
				a.pill(c, fmt.Sprintf("%d", len(r.Errors)), p.red)
			})
			ui.Scroll(c).Grow(1).MinHeight(48).ScrollbarAxes(false, false).Children(func() {
				ui.Column(c).Gap(3).Justify(ui.Start).Children(func() {
					for _, e := range r.Errors {
						ui.Text(c, e).FontSize(9.5).TextColor(p.red).SingleLine()
					}
				})
			})
		} else {
			ui.Box(c).Height(4).Shrink(0)
		}
	})
}

func sortStrings(v []string) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && v[j] < v[j-1]; j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}

// ltCompare puts two runs side by side.
func (a *app) ltCompare(c *ui.Context) {
	p := a.pal
	t := a.lt
	t.mu.Lock()
	runs := append([]ltRun(nil), t.runs...)
	selA, selB := t.selA, t.selB
	t.mu.Unlock()
	if len(runs) < 2 {
		ui.Box(c).Grow(1).MinHeight(0).Center().Children(func() {
			ui.Text(c, a.T("Need Two Runs")).FontSize(11).TextColor(p.muted)
		})
		return
	}
	if selA == 0 {
		selA, selB = runs[1].ID, runs[0].ID
	}
	var a1, b1 ltRun
	for _, r := range runs {
		if r.ID == selA {
			a1 = r
		}
		if r.ID == selB {
			b1 = r
		}
	}
	ui.Scroll(c).Grow(1).MinHeight(0).ScrollbarAxes(false, false).Children(func() {
		ui.Column(c).Gap(8).Justify(ui.Start).Children(func() {
			ui.Text(c, a.T("Compare Runs")).FontSize(11).Bold().TextColor(p.text)
			row := func(label, va, vb string, better int) {
				ui.Row(c).Height(26).AlignItems(ui.Center).Children(func() {
					ui.Text(c, label).FontSize(10).TextColor(p.muted).Width(150).Shrink(0)
					ca, cb := p.text, p.text
					if better == 1 {
						ca = p.green
					} else if better == 2 {
						cb = p.green
					}
					ui.Text(c, va).FontSize(11).Bold().TextColor(ca).Width(140).Shrink(0)
					ui.Text(c, vb).FontSize(11).Bold().TextColor(cb).Width(140).Shrink(0)
				})
			}
			ui.Row(c).Height(24).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "").Width(150).Shrink(0)
				ui.Text(c, a1.Name+" · "+a1.Result.StartedAt.Format("15:04:05")).FontSize(9.5).TextColor(p.muted).Width(140).Shrink(0)
				ui.Text(c, b1.Name+" · "+b1.Result.StartedAt.Format("15:04:05")).FontSize(9.5).TextColor(p.muted).Width(140).Shrink(0)
			})
			cmp := func(fa, fb float64) int {
				switch {
				case fa > fb:
					return 1
				case fb > fa:
					return 2
				}
				return 0
			}
			row("RPS", fmt.Sprintf("%.0f", a1.Result.RPS), fmt.Sprintf("%.0f", b1.Result.RPS),
				cmp(a1.Result.RPS, b1.Result.RPS))
			row(a.T("Success"), fmt.Sprintf("%.1f%%", a1.Result.SuccessRate()),
				fmt.Sprintf("%.1f%%", b1.Result.SuccessRate()),
				cmp(a1.Result.SuccessRate(), b1.Result.SuccessRate()))
			// lower is better for the latencies
			row("P50", fmt.Sprintf("%.0f ms", a1.Result.P50), fmt.Sprintf("%.0f ms", b1.Result.P50),
				cmp(b1.Result.P50, a1.Result.P50))
			row("P99", fmt.Sprintf("%.0f ms", a1.Result.P99), fmt.Sprintf("%.0f ms", b1.Result.P99),
				cmp(b1.Result.P99, a1.Result.P99))
			row(a.T("Requests"), fmt.Sprintf("%d", a1.Result.Total), fmt.Sprintf("%d", b1.Result.Total), 0)
			ui.Text(c, a.T("Pick Two Runs")).FontSize(9.5).TextColor(p.muted).Padding(8, 0, 2)
			for _, r := range runs {
				r := r
				btn := ui.ButtonBase(c).Height(26).Gap(8).Padding(0, 6).Radius(6).
					AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer)
				if btn.Hovered() {
					btn.Background(p.hover)
				}
				btn.Children(func() {
					mark := "  "
					if r.ID == selA {
						mark = "A "
					} else if r.ID == selB {
						mark = "B "
					}
					ui.Text(c, mark).FontSize(9).Bold().TextColor(p.accent).Width(16).Shrink(0)
					ui.Text(c, r.Name+" · "+r.Result.StartedAt.Format("01-02 15:04:05")).
						FontSize(10).TextColor(p.text).SingleLine().Grow(1).MinWidth(0)
					ui.Text(c, fmt.Sprintf("%.0f/s", r.Result.RPS)).FontSize(9.5).TextColor(p.muted)
				})
				if btn.Clicked() {
					t.mu.Lock()
					if t.selA == r.ID {
						t.selA = 0
					} else if t.selB == r.ID {
						t.selB = 0
					} else if t.selA == 0 {
						t.selA = r.ID
					} else {
						t.selB = r.ID
					}
					t.mu.Unlock()
					t.wake()
				}
			}
		})
	})
}

// ltExportDialog asks for the format of the report to write.
func (a *app) ltExportDialog(c *ui.Context) {
	p := a.pal
	t := a.lt
	t.mu.Lock()
	run := t.run
	t.mu.Unlock()
	if run == nil {
		t.setExport(false)
		return
	}
	a.sshOverlay(c, 400, func() {
		ui.Text(c, a.T("Export Report")).FontSize(15).Bold().TextColor(p.text)
		ui.Box(c).Height(12).Shrink(0)
		ui.Text(c, a.T("Export Hint")).FontSize(10).TextColor(p.muted).MaxLines(2)
		ui.Box(c).Height(12).Shrink(0)
		ui.Row(c).Gap(8).Children(func() {
			for _, f := range []struct {
				label string
				kind  int
			}{{"JSON", ltExportJSON}, {"CSV", ltExportCSV}, {"HTML", ltExportHTML}} {
				f := f
				if ui.Button(c, f.label).Clicked() {
					t.setExport(false)
					go a.exportRun(f.kind)
				}
			}
			ui.Spacer(c)
			if ui.Button(c, a.T("Cancel")).Clicked() {
				t.setExport(false)
			}
		})
	})
}

// exportRun asks where to save the report and writes it.
func (a *app) exportRun(format int) {
	t := a.lt
	t.mu.Lock()
	run := t.run
	name := t.cfg.Name
	proto := t.cfg.protoName()
	t.mu.Unlock()
	if run == nil {
		return
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Title:       "Export report",
		DefaultPath: exportName(name, format),
	})
	if err != nil || path == "" {
		return
	}
	if err := exportReport(path, format, name, proto, *run); err != nil {
		t.say(err.Error(), true)
		return
	}
	t.say(a.T("Report Exported")+" "+filepath.Base(path), false)
}

// ltMethods are the request methods the tool offers.
var ltMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}

// ltKVPairs edits a list of names and values: add, change, remove.
func (a *app) ltKVPairs(c *ui.Context, label string, pairs *[]kvPair, placeholder string) {
	p := a.pal
	ui.Column(c).Gap(6).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(10).TextColor(p.muted)
			ui.Spacer(c)
			add := ui.ButtonBase(c).Height(20).Padding(0, 8).Radius(5).Center().
				Cursor(ui.CursorPointer).Tooltip(a.T("Add"))
			if add.Hovered() {
				add.Background(p.hover)
			}
			add.Children(func() {
				ui.Text(c, "+ "+a.T("Add")).FontSize(9.5).TextColor(p.accent)
			})
			if add.Clicked() {
				*pairs = append(*pairs, kvPair{})
			}
		})
		remove := -1
		for i := range *pairs {
			i := i
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &(*pairs)[i].K).Placeholder(placeholder).Label(a.T("Key"))
				ui.TextInput(c, &(*pairs)[i].V).Label(a.T("Value"))
				del := ui.ButtonBase(c).Size(18, 18).Radius(4).Center().Cursor(ui.CursorPointer).
					Tooltip(a.T("Delete"))
				if del.Hovered() {
					del.Background(p.red.Alpha(0.12))
				}
				del.Children(func() {
					ui.Icon(c, iconClose).FontSize(8).TextColor(p.muted)
				})
				if del.Clicked() {
					remove = i
				}
			})
		}
		if remove >= 0 {
			*pairs = append((*pairs)[:remove], (*pairs)[remove+1:]...)
		}
		if len(*pairs) == 0 {
			ui.Text(c, a.T("No Pairs")).FontSize(9.5).TextColor(p.muted).Padding(1, 0, 2)
		}
	})
}
