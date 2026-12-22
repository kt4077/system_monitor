package vpn

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// View draws the whole page.
func (t *Tool) View(c *ui.Context, e Env) {
	t.mu.Lock()
	t.lang = e.Lang
	t.mu.Unlock()
	setLang(e.Lang)
	subs, nodes := t.lists()
	connected, connecting, tun, sysProxy := t.state()
	ui.Row(c).Grow(1).MinHeight(0).Gap(10).Children(func() {
		t.subPane(c, e, subs, nodes)
		t.nodePane(c, e, nodes)
		t.connPane(c, e, nodes, connected, connecting, tun, sysProxy)
	})
	if t.subOpen {
		t.subDialog(c, e)
	}
	if t.nodeOpen {
		t.nodeDialog(c, e)
	}
}

// ---- The subscriptions, on the left.

func (t *Tool) subPane(c *ui.Context, e Env, subs []Subscription, nodes []Node) {
	p := e.Theme
	ui.Column(c).Width(268).Shrink(0).FillHeight().Background(p.Card).Border(1, p.Border).
		Radius(10).Padding(12, 12, 10).Justify(ui.Start).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			iconTile(c, icGlobe, p.Teal, 22)
			ui.Text(c, e.T("Subscriptions")).FontSize(13.5).Bold().TextColor(p.Text).Shrink(0)
			ui.Spacer(c)
			addBtn(c, p, e.T("Add Subscription"), func() {
				t.subForm = SubForm{}
				t.subOpen = true
			})
		})
		ui.Box(c).Height(8).Shrink(0)
		ui.Scroll(c).Grow(1).MinHeight(0).ScrollbarAxes(false, false).Children(func() {
			ui.Column(c).Gap(6).Justify(ui.Start).AlignItems(ui.Stretch).Children(func() {
				if len(subs) == 0 {
					ui.Text(c, e.T("No Subs")).FontSize(10).TextColor(p.Muted).Padding(2, 0, 6)
				}
				for i := range subs {
					t.subCard(c, e, subs[i])
				}
				ui.Box(c).Height(4).Shrink(0)
				ui.Box(c).Height(1).FillWidth().Shrink(0).Background(p.Border)
				ui.Box(c).Height(4).Shrink(0)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					iconTile(c, icServer, p.Amber, 22)
					ui.Text(c, e.T("Manual Nodes")).FontSize(12.5).Bold().TextColor(p.Text).Shrink(0)
					ui.Spacer(c)
					addBtn(c, p, e.T("Add Node"), func() {
						t.nodeForm = NodeForm{}
						t.nodeOpen = true
					})
				})
				ui.Text(c, e.T("Manual Hint")).FontSize(10).TextColor(p.Muted).Padding(2, 0, 2)
				for _, n := range nodes {
					if n.SubID != 0 {
						continue
					}
					t.manualRow(c, e, n)
				}
			})
		})
	})
}

// subCard is one subscription: what it holds, how much is left, when it
// ends.
func (t *Tool) subCard(c *ui.Context, e Env, s Subscription) {
	p := e.Theme
	card := ui.ButtonBase(c).FillWidth().Shrink(0).Padding(9, 9).Radius(8).AlignItems(ui.Stretch).
		Justify(ui.Start).Cursor(ui.CursorPointer)
	card.Background(p.Bg).Border(1, p.Border)
	if t.subFilter == s.ID {
		card.Border(1.5, p.Accent)
	}
	card.Children(func() {
		ui.Column(c).Gap(6).FillWidth().Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, s.Name).FontSize(12.5).Bold().TextColor(p.Text).Grow(1).MinWidth(0).SingleLine()
				if smallBtn(c, p, icRefresh).Clicked() {
					go func() {
						if err := t.RefreshSub(s.ID); err != nil {
							t.setNotice(err.Error(), true)
						}
					}()
				}
				if smallBtn(c, p, icTrash).Clicked() {
					go func() {
						if err := t.DeleteSub(s.ID); err != nil {
							t.setNotice(err.Error(), true)
						}
					}()
				}
				pill(c, p, fmt.Sprintf("%d", s.Nodes), p.Teal)
			})
			updated := e.T("Never")
			if !s.Updated.IsZero() {
				updated = ago(s.Updated)
			}
			ui.Text(c, updated).FontSize(10).TextColor(p.Muted)
			if s.Total > 0 {
				ratio := float32(s.Used) / float32(s.Total)
				ui.Box(c).Height(4).FillWidth().Radius(2).Background(p.Track).Children(func() {
					ui.Box(c).WidthPercent(clamp01(ratio) * 100).Height(4).Radius(2).Background(p.Teal)
				})
				ui.Row(c).Children(func() {
					ui.Text(c, fmt.Sprintf("%s / %s", bytesText(s.Used), bytesText(s.Total))).
						FontSize(10).TextColor(p.Muted).Grow(1).MinWidth(0)
					if !s.Expire.IsZero() {
						ui.Text(c, fmt.Sprintf("%s %s", e.T("Expires"), s.Expire.Format("01-02"))).
							FontSize(10).TextColor(p.Muted)
					}
				})
			}
		})
	})
	if card.Clicked() {
		if t.subFilter == s.ID {
			t.subFilter = 0
		} else {
			t.subFilter = s.ID
		}
	}
}

// manualRow is a node entered by hand.
func (t *Tool) manualRow(c *ui.Context, e Env, n Node) {
	p := e.Theme
	row := ui.ButtonBase(c).FillWidth().Height(34).Shrink(0).Padding(0, 8).Gap(6).Radius(6).
		AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer)
	if row.Hovered() {
		row.Background(p.Hover)
	}
	row.Children(func() {
		ui.Icon(c, icLock).FontSize(11).TextColor(p.Muted)
		ui.Text(c, n.Name).FontSize(12).TextColor(p.Text).Grow(1).MinWidth(0).SingleLine()
		ui.Text(c, n.Proto).FontSize(10).Bold().TextColor(protoColor(n.Proto, p))
		if smallBtn(c, p, icEdit).Clicked() {
			t.editNode(n)
		}
		if smallBtn(c, p, icTrash).Clicked() {
			go func() { _ = t.DeleteNode(n.ID) }()
		}
	})
	if row.Clicked() {
		t.Pick(n.ID)
	}
}

// ---- The nodes, in the middle.

func (t *Tool) nodePane(c *ui.Context, e Env, nodes []Node) {
	p := e.Theme
	shown := t.visibleNodes(nodes)
	picked := t.pickedID()
	ui.Column(c).Grow(1).Basis(0).MinWidth(0).FillHeight().Background(p.Card).Border(1, p.Border).
		Radius(10).Padding(12, 12, 10).Justify(ui.Start).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			iconTile(c, icServer, p.Accent, 22)
			ui.Text(c, e.T("Nodes")).FontSize(13.5).Bold().TextColor(p.Text).Shrink(0)
			pill(c, p, fmt.Sprintf("%d", len(shown)), p.Muted)
			ui.Spacer(c)
			label := e.T("Test Latency")
			if t.testing {
				label = e.T("Testing")
			}
			if ui.Button(c, label).Clicked() && !t.testing {
				t.TestAll()
			}
		})
		ui.Box(c).Height(8).Shrink(0)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			// The icon sits in a box as tall as the field beside it, so
			// the two line up whatever the field's own padding is.
			ui.Box(c).Width(26).Height(30).Center().Shrink(0).Children(func() {
				ui.Icon(c, icSearch).FontSize(15).TextColor(p.Muted)
			})
			ui.Box(c).Grow(1).MinWidth(0).Children(func() {
				ui.TextInput(c, &t.query).Placeholder(e.T("Search Placeholder")).Label(e.T("Search Nodes"))
			})
		})
		ui.Box(c).Height(6).Shrink(0)
		ui.Scroll(c).Grow(1).MinHeight(0).ScrollbarAxes(false, false).Children(func() {
			ui.Column(c).Gap(2).Justify(ui.Start).AlignItems(ui.Stretch).Children(func() {
				if len(shown) == 0 {
					ui.Box(c).Height(80).Center().Children(func() {
						msg := e.T("No Nodes")
						if len(nodes) > 0 {
							msg = e.T("No Match")
						}
						ui.Text(c, msg).FontSize(11.5).TextColor(p.Muted)
					})
				}
				for _, n := range shown {
					t.nodeRow(c, e, n, n.ID == picked)
				}
			})
		})
	})
}

func (t *Tool) nodeRow(c *ui.Context, e Env, n Node, picked bool) {
	p := e.Theme
	row := ui.ButtonBase(c).FillWidth().Height(40).Shrink(0).Padding(0, 8).Gap(8).Radius(6).
		AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer)
	if picked {
		row.Background(p.Accent.Alpha(0.09)).Border(1, p.Accent.Alpha(0.5))
	} else if row.Hovered() {
		row.Background(p.Hover)
	}
	row.Children(func() {
		lat, color := latencyOf(n.Latency, p)
		ui.Box(c).Size(7, 7).Radius(4).Background(color).Shrink(0)
		ui.Column(c).Gap(1).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, n.Name).FontSize(12.5).TextColor(p.Text).SingleLine()
			ui.Text(c, n.Addr()).FontSize(10).TextColor(p.Muted).SingleLine()
		})
		ui.Text(c, n.Proto).FontSize(10).Bold().TextColor(protoColor(n.Proto, p)).Width(56).Shrink(0)
		ui.Text(c, lat).FontSize(11).TextColor(color).Width(54).Shrink(0)
		if picked {
			ui.Icon(c, icCheck).FontSize(11).TextColor(p.Accent)
		} else {
			ui.Box(c).Size(11, 11).Shrink(0)
		}
		if smallBtn(c, p, icEdit).Tooltip(e.T("Edit Node")).Clicked() {
			t.editNode(n)
		}
	})
	if row.Clicked() {
		t.Pick(n.ID)
	}
}

// visibleNodes are the nodes the page shows: the chosen subscription, and
// what the search finds.
func (t *Tool) visibleNodes(nodes []Node) []Node {
	q := strings.ToLower(strings.TrimSpace(t.query))
	var out []Node
	for _, n := range nodes {
		if t.subFilter != 0 && n.SubID != t.subFilter {
			continue
		}
		if q != "" {
			hay := strings.ToLower(n.Name + " " + n.Proto + " " + n.Addr())
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, n)
	}
	return out
}

// ---- The connection, on the right.

func (t *Tool) connPane(c *ui.Context, e Env, nodes []Node, connected, connecting, tun, sysProxy bool) {
	p := e.Theme
	upRate, downRate, upTotal, downTotal := t.rates()
	t.mu.Lock()
	node := t.active
	if node.ID == 0 {
		node, _ = t.pickedNodeLocked()
	}
	pending := node.ID != 0 && node.ID != t.picked
	t.mu.Unlock()
	stateColor := p.Muted
	switch {
	case connecting:
		stateColor = p.Amber
	case connected:
		stateColor = p.Green
	}
	stateText := e.T("Disconnected")
	switch {
	case connecting:
		stateText = e.T("Connecting")
	case connected:
		stateText = e.T("Connected")
	}

	ui.Column(c).Width(300).Shrink(0).FillHeight().Background(p.Card).Border(1, p.Border).
		Radius(10).Padding(12, 12, 10).Justify(ui.Start).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			iconTile(c, icShield, p.Pink, 22)
			ui.Text(c, e.T("Connection")).FontSize(13.5).Bold().TextColor(p.Text).Shrink(0)
			ui.Spacer(c)
			pill(c, p, stateText, stateColor)
		})
		ui.Box(c).Height(14).Shrink(0)
		ui.Box(c).Height(96).Center().Children(func() {
			btn := ui.ButtonBase(c).Size(84, 84).Radius(42).Center().Cursor(ui.CursorPointer).
				Background(stateColor.Alpha(0.12)).Border(2, stateColor.Alpha(0.55))
			if btn.Hovered() {
				btn.Background(stateColor.Alpha(0.2))
			}
			btn.Children(func() {
				ui.Icon(c, icPower).FontSize(34).TextColor(stateColor)
			})
			if btn.Clicked() {
				if connected || connecting {
					t.Disconnect()
				} else {
					t.Connect()
				}
			}
		})
		ui.Box(c).Height(6).Shrink(0)
		ui.Column(c).Gap(2).AlignItems(ui.Center).Children(func() {
			name := e.T("Not Selected")
			lat := ""
			if node.ID != 0 {
				name = node.Name
				if node.Latency < 0 {
					lat = "—"
				} else {
					lat = fmt.Sprintf("%d ms", node.Latency)
				}
			}
			if pending {
				name += " · " + e.T("Reconnect to switch")
			}
			ui.Text(c, name).FontSize(13.5).Bold().TextColor(p.Text).SingleLine()
			ui.Text(c, lat).FontSize(11.5).TextColor(p.Muted)
		})
		ui.Box(c).Height(12).Shrink(0)
		ui.Box(c).Height(1).FillWidth().Shrink(0).Background(p.Border)
		ui.Box(c).Height(10).Shrink(0)
		ui.Row(c).Gap(14).Children(func() {
			rateCol(c, p, icUp, fmt.Sprintf("%s/s", bytesText(int64(upRate))), p.Accent)
			rateCol(c, p, icDown, fmt.Sprintf("%s/s", bytesText(int64(downRate))), p.Green)
		})
		ui.Box(c).Height(4).Shrink(0)
		ui.Row(c).Gap(14).Children(func() {
			ui.Text(c, fmt.Sprintf("%s ↑ %s", e.T("Traffic"), bytesText(upTotal))).
				FontSize(10.5).TextColor(p.Muted)
			ui.Text(c, fmt.Sprintf("↓ %s", bytesText(downTotal))).FontSize(10.5).TextColor(p.Muted)
		})
		ui.Box(c).Height(12).Shrink(0)
		switchRow(c, e, p, e.T("TUN Mode"), e.T("TUN Hint"), tun, p.Amber, func(on bool) {
			t.SetTun(on)
		})
		switchRow(c, e, p, e.T("System Proxy"), e.T("System Proxy Hint"), sysProxy, p.Teal, func(on bool) {
			t.SetSysProxy(on)
		})
		switchRow(c, e, p, e.T("CN Direct"), e.T("CN Direct Hint"), t.directChina(), p.Green, func(on bool) {
			t.SetCnDirect(on)
		})
		switchRow(c, e, p, e.T("Multiplex"), e.T("Multiplex Hint"), t.muxOn(), p.Teal, func(on bool) {
			t.SetMux(on)
		})
		ui.Box(c).Height(10).Shrink(0)
		ui.Box(c).Height(1).FillWidth().Shrink(0).Background(p.Border)
		ui.Box(c).Height(8).Shrink(0)
		ui.Text(c, e.T("Activity")).FontSize(10.5).Bold().LetterSpacing(0.4).TextColor(p.Muted)
		ui.Box(c).Height(4).Shrink(0)
		logs := t.logLines()
		ui.Scroll(c).Grow(1).MinHeight(0).ScrollbarAxes(false, false).Children(func() {
			ui.Column(c).Gap(3).Justify(ui.Start).Children(func() {
				if len(logs) == 0 {
					ui.Text(c, e.T("No Logs")).FontSize(10.5).TextColor(p.Muted)
				}
				for _, l := range logs {
					ui.Text(c, l).FontSize(10.5).TextColor(p.Muted).SingleLine()
				}
			})
		})
	})
}

// ---- Small pieces the page shares.

func iconTile(c *ui.Context, ic *ui.SVG, color ui.Color, size float32) ui.Element {
	return ui.Box(c).Size(size, size).Radius(size * 0.3).Background(color.Alpha(0.14)).
		Center().Children(func() {
		ui.Icon(c, ic).FontSize(size * 0.62).TextColor(color)
	})
}

func pill(c *ui.Context, p Theme, label string, color ui.Color) ui.Element {
	return ui.Box(c).Height(19).Padding(0, 7).Radius(10).Background(color.Alpha(0.14)).
		Center().Children(func() {
		ui.Text(c, label).FontSize(10.5).Bold().TextColor(color)
	})
}

func addBtn(c *ui.Context, p Theme, tip string, fn func()) {
	b := ui.ButtonBase(c).Size(20, 20).Radius(5).Center().Cursor(ui.CursorPointer).Tooltip(tip)
	if b.Hovered() {
		b.Background(p.Hover)
	}
	b.Children(func() { ui.Icon(c, icPlus).FontSize(11).TextColor(p.Muted) })
	if b.Clicked() {
		fn()
	}
}

func smallBtn(c *ui.Context, p Theme, ic *ui.SVG) ui.Element {
	b := ui.ButtonBase(c).Size(22, 22).Radius(5).Center().Cursor(ui.CursorPointer)
	if b.Hovered() {
		b.Background(p.Hover)
	}
	b.Children(func() { ui.Icon(c, ic).FontSize(12).TextColor(p.Muted) })
	return b
}

func switchRow(c *ui.Context, e Env, p Theme, label, hint string, on bool, color ui.Color, fn func(bool)) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(0, 0, 8).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(color).Shrink(0)
		ui.Column(c).Gap(1).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, label).FontSize(12).TextColor(p.Text)
			ui.Text(c, hint).FontSize(10).TextColor(p.Muted).SingleLine()
		})
		v := on
		if ui.Switch(c, &v).Changed() {
			fn(v)
		}
	})
}

func rateCol(c *ui.Context, p Theme, ic *ui.SVG, value string, color ui.Color) {
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, ic).FontSize(10).TextColor(color)
		ui.Text(c, value).FontSize(12).Bold().TextColor(p.Text)
	})
}

func latencyOf(ms int, p Theme) (string, ui.Color) {
	switch {
	case ms < 0:
		return "—", p.Muted
	case ms < 80:
		return fmt.Sprintf("%d ms", ms), p.Green
	case ms < 150:
		return fmt.Sprintf("%d ms", ms), p.Amber
	}
	return fmt.Sprintf("%d ms", ms), p.Red
}

func protoColor(proto string, p Theme) ui.Color {
	switch proto {
	case "SS":
		return p.Teal
	case "VMess":
		return p.Accent
	case "VLESS":
		return p.Pink
	case "Trojan":
		return p.Amber
	}
	return p.Muted
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return trs("Ago Now")
	case d < time.Hour:
		return trs("Ago Minutes", int(d.Minutes()))
	case d < 24*time.Hour:
		return trs("Ago Hours", int(d.Hours()))
	}
	return trs("Ago Days", int(d.Hours()/24))
}

func bytesText(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// ---- The dialogs of the page, in the middle of it.

// accentSegmented is the app's segmented control: the chosen one wears the
// theme's accent, not the system's dark fill.
func accentSegmented(c *ui.Context, p Theme, value *int, labels ...string) {
	ui.Row(c).Height(30).Padding(2).Gap(2).Radius(7).Border(1, p.Border).Background(p.Bg).
		Children(func() {
			for i, label := range labels {
				i := i
				seg := ui.ButtonBase(c).Height(26).Padding(0, 14).Radius(5).Center().
					Cursor(ui.CursorPointer)
				if *value == i {
					seg.Background(p.Accent)
				} else if seg.Hovered() {
					seg.Background(p.Hover)
				}
				seg.Children(func() {
					color := p.Muted
					if *value == i {
						color = ui.Hex("#FFFFFF")
					}
					ui.Text(c, label).FontSize(11.5).Bold().TextColor(color)
				})
				if seg.Clicked() {
					*value = i
				}
			}
		})
}

// labeled puts a field's name above it, as the forms of the app do.
func labeled(c *ui.Context, p Theme, label string, build func()) {
	ui.Column(c).Gap(3).Children(func() {
		ui.Text(c, label).FontSize(10).TextColor(p.Muted)
		build()
	})
}

// overlay puts a scrim over the page and a card in its middle.
func overlay(c *ui.Context, p Theme, width float32, build func()) {
	scrim := ui.ButtonBase(c).Absolute().Top(0).Bottom(0).Start(0).End(0).Cursor(ui.CursorDefault)
	if p.Dark {
		scrim.Background(ui.Hex("#000000").Alpha(0.45))
	} else {
		scrim.Background(ui.Hex("#000000").Alpha(0.22))
	}
	scrim.Children(func() {})
	card := ui.ButtonBase(c).Absolute().Top(0).Bottom(0).Start(0).End(0).Center().Cursor(ui.CursorDefault)
	card.Children(func() {
		ui.Column(c).Width(width).Radius(14).Background(p.Card).Border(1, p.Border).
			Padding(18, 18, 16).Gap(10).Children(build)
	})
}

// subDialog adds a subscription.
func (t *Tool) subDialog(c *ui.Context, e Env) {
	p := e.Theme
	overlay(c, p, 420, func() {
		ui.Text(c, e.T("Add Subscription")).FontSize(15).Bold().TextColor(p.Text)
		ui.Text(c, e.T("Sub Hint")).FontSize(10).TextColor(p.Muted).MaxLines(2)
		ui.Box(c).Height(2).Shrink(0)
		labeled(c, p, e.T("Subscription Name"), func() {
			ui.TextInput(c, &t.subForm.Name).Label(e.T("Subscription Name"))
		})
		labeled(c, p, e.T("Subscription URL"), func() {
			ui.TextInput(c, &t.subForm.URL).Label(e.T("Subscription URL"))
		})
		ui.Box(c).Height(6).Shrink(0)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c)
			if ui.Button(c, e.T("Cancel")).Clicked() {
				t.subOpen = false
			}
			if ui.PrimaryButton(c, e.T("Save")).Clicked() {
				form := t.subForm
				t.subOpen = false
				go func() {
					if err := t.AddSub(strings.TrimSpace(form.Name), form.URL); err != nil {
						t.setNotice(err.Error(), true)
					}
				}()
			}
		})
	})
}

// nodeDialog adds a node by hand or edits one already kept: a subscription
// node too, whose tunnel fields are shown as they are.
func (t *Tool) nodeDialog(c *ui.Context, e Env) {
	p := e.Theme
	overlay(c, p, 460, func() {
		title, hint := e.T("Add Node"), e.T("Node Hint")
		if t.nodeForm.ID != 0 {
			title, hint = e.T("Edit Node"), e.T("Edit Node Hint")
		}
		ui.Text(c, title).FontSize(15).Bold().TextColor(p.Text)
		ui.Text(c, hint).FontSize(10).TextColor(p.Muted).MaxLines(2)
		ui.Box(c).Height(2).Shrink(0)
		labeled(c, p, e.T("Subscription Name"), func() {
			ui.TextInput(c, &t.nodeForm.Name).Label(e.T("Subscription Name"))
		})
		f := &t.nodeForm
		if f.ID != 0 {
			// A kept node keeps its protocol: the fields differ, and delete
			// and add says that better than a switch that empties them.
			labeled(c, p, e.T("Protocol"), func() {
				ui.Row(c).Height(30).AlignItems(ui.Center).Children(func() {
					ui.Text(c, f.ProtoName()).FontSize(12).Bold().
						TextColor(protoColor(f.ProtoName(), p))
				})
			})
		} else {
			labeled(c, p, e.T("Protocol"), func() {
				accentSegmented(c, p, &f.Proto, "SS", "SOCKS5", "HTTP")
			})
		}
		ui.Row(c).Gap(8).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, e.T("Server")).FontSize(10).TextColor(p.Muted)
				ui.TextInput(c, &f.Host).Label(e.T("Server"))
			})
			ui.Column(c).Gap(3).Width(96).Children(func() {
				ui.Text(c, e.T("Port")).FontSize(10).TextColor(p.Muted)
				ui.TextInput(c, &f.Port).Label(e.T("Port"))
			})
		})
		switch f.Proto {
		case 0: // SS: the method goes where a user name would
			ui.Row(c).Gap(8).AlignItems(ui.Stretch).Children(func() {
				ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, e.T("Password")).FontSize(10).TextColor(p.Muted)
					ui.TextInput(c, &f.Pass).Label(e.T("Password"))
				})
				ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, e.T("Method")).FontSize(10).TextColor(p.Muted)
					ui.TextInput(c, &f.User).Placeholder("aes-256-gcm").Label(e.T("Method"))
				})
			})
		case 1, 2, 5: // SOCKS5, HTTP, Trojan: a user name and a password
			ui.Row(c).Gap(8).AlignItems(ui.Stretch).Children(func() {
				ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, e.T("Username")).FontSize(10).TextColor(p.Muted)
					ui.TextInput(c, &f.User).Label(e.T("Username"))
				})
				ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, e.T("Password")).FontSize(10).TextColor(p.Muted)
					ui.TextInput(c, &f.Pass).Label(e.T("Password"))
				})
			})
		case 3, 4: // VMess, VLESS: a UUID, and a flow on VLESS
			ui.Row(c).Gap(8).AlignItems(ui.Stretch).Children(func() {
				ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, e.T("UUID")).FontSize(10).TextColor(p.Muted)
					ui.TextInput(c, &f.UUID).Label(e.T("UUID"))
				})
				if f.Proto == 4 {
					ui.Column(c).Gap(3).Width(150).Children(func() {
						ui.Text(c, e.T("Flow")).FontSize(10).TextColor(p.Muted)
						ui.TextInput(c, &f.Flow).Placeholder("xtls-rprx-vision").Label(e.T("Flow"))
					})
				}
			})
		}
		if tunneled(f.Proto) {
			ui.Row(c).Gap(8).AlignItems(ui.Stretch).Children(func() {
				ui.Column(c).Gap(3).Width(110).Children(func() {
					ui.Text(c, e.T("Network")).FontSize(10).TextColor(p.Muted)
					ui.TextInput(c, &f.Network).Placeholder("ws").Label(e.T("Network"))
				})
				ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, e.T("Path")).FontSize(10).TextColor(p.Muted)
					ui.TextInput(c, &f.Path).Placeholder("/").Label(e.T("Path"))
				})
			})
			ui.Row(c).Gap(8).AlignItems(ui.Stretch).Children(func() {
				ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, e.T("Host Header")).FontSize(10).TextColor(p.Muted)
					ui.TextInput(c, &f.HostHeader).Label(e.T("Host Header"))
				})
				ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, e.T("SNI")).FontSize(10).TextColor(p.Muted)
					ui.TextInput(c, &f.SNI).Label(e.T("SNI"))
				})
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Switch(c, &f.TLS)
				ui.Text(c, e.T("TLS")).FontSize(11).TextColor(p.Text)
			})
			if f.Reality {
				// REALITY: the keys the server's own handshake wants.
				ui.Row(c).Gap(8).AlignItems(ui.Stretch).Children(func() {
					ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
						ui.Text(c, e.T("Public Key")).FontSize(10).TextColor(p.Muted)
						ui.TextInput(c, &f.PublicKey).Label(e.T("Public Key"))
					})
					ui.Column(c).Gap(3).Width(120).Children(func() {
						ui.Text(c, e.T("Short ID")).FontSize(10).TextColor(p.Muted)
						ui.TextInput(c, &f.ShortID).Label(e.T("Short ID"))
					})
				})
			}
		}
		ui.Box(c).Height(6).Shrink(0)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c)
			if ui.Button(c, e.T("Cancel")).Clicked() {
				t.nodeOpen = false
			}
			if ui.PrimaryButton(c, e.T("Save")).Clicked() {
				form := t.nodeForm
				t.nodeOpen = false
				go func() { t.saveNode(form) }()
			}
		})
	})
}

// saveNode keeps the node typed in the dialog. An edit starts from the node
// it was opened on, so every field the form does not show — reality's keys,
// cipher, latency, subscription — survives the save.
func (t *Tool) saveNode(f NodeForm) {
	port, err := strconv.Atoi(strings.TrimSpace(f.Port))
	if err != nil || port < 1 || port > 65535 {
		t.setNotice(t.tr("Err Bad Port"), true)
		return
	}
	name := strings.TrimSpace(f.Name)
	if name == "" {
		name = strings.TrimSpace(f.Host)
	}
	t.mu.Lock()
	base := t.editing
	t.mu.Unlock()
	n := base
	if f.ID == 0 {
		n = Node{}
	}
	n.ID = f.ID
	n.Name = name
	n.Proto = f.ProtoName()
	n.Host = strings.TrimSpace(f.Host)
	n.Port = port
	switch f.Proto {
	case 0: // SS: method and password
		n.Password, n.Method = f.Pass, f.User
	case 1, 2: // SOCKS5, HTTP
		n.Username, n.Password = f.User, f.Pass
	case 3: // VMess: a UUID
		n.UUID = strings.TrimSpace(f.UUID)
		if n.Security == "" {
			n.Security = "auto"
		}
	case 4: // VLESS: a UUID and a flow
		n.UUID, n.Flow = strings.TrimSpace(f.UUID), strings.TrimSpace(f.Flow)
	case 5: // Trojan: a password
		n.Password = f.Pass
	}
	if tunneled(f.Proto) {
		n.Network = firstNonEmpty(strings.TrimSpace(f.Network), "tcp")
		n.Path = strings.TrimSpace(f.Path)
		n.HostHeader = strings.TrimSpace(f.HostHeader)
		n.SNI = strings.TrimSpace(f.SNI)
		n.TLS = f.TLS
		if n.Reality {
			n.PublicKey = strings.TrimSpace(f.PublicKey)
			n.ShortID = strings.TrimSpace(f.ShortID)
		}
	}
	if n.ID != 0 && n.SubID != 0 {
		// A subscription node keeps the key it had before the first edit: a
		// refresh finds it again by that key.
		if n.Origin == "" {
			n.Origin = NodeKey(base)
		}
		n.Edited = true
	}
	var err2 error
	if n.ID != 0 {
		err2 = t.UpdateNode(n)
	} else {
		err2 = t.AddNode(n)
	}
	if err2 != nil {
		t.setNotice(err2.Error(), true)
	}
}

// setNotice puts a message under the page.
func (t *Tool) setNotice(msg string, bad bool) {
	t.mu.Lock()
	t.notice, t.noticeBad = msg, bad
	t.mu.Unlock()
	t.wake()
}

// Notice is the message under the page, for the app to draw.
func (t *Tool) Notice() (string, bool) { return t.noticeNow() }

// OpenSubDialog shows the subscription form, filled in.
func (t *Tool) OpenSubDialog(name, url string) {
	t.mu.Lock()
	t.subForm = SubForm{Name: name, URL: url}
	t.subOpen = true
	t.mu.Unlock()
	t.wake()
}

// OpenNodeDialog shows the node form, filled in.
func (t *Tool) OpenNodeDialog(f NodeForm) {
	t.mu.Lock()
	t.nodeForm = f
	t.nodeOpen = true
	t.mu.Unlock()
	t.wake()
}

// DebugAddNode puts a node in without the dialog, for tests.
func (t *Tool) DebugAddNode(n Node) error { return t.AddNode(n) }

// DebugConnect connects the chosen node.
func (t *Tool) DebugConnect() { t.Connect() }

// DebugState is what a test reads.
func (t *Tool) DebugState() (connected bool, logs []string) {
	c, _, _, _ := t.state()
	return c, t.logLines()
}

// DebugSetSysProxy turns the system proxy off without a UI.
func (t *Tool) DebugSetSysProxy(on bool) { t.SetSysProxy(on) }

// editNode opens the form filled in with a node already kept, every field
// it has, so that saving changes what was edited and nothing else.
func (t *Tool) editNode(n Node) {
	t.mu.Lock()
	t.editing = n
	t.nodeForm = formFromNode(n)
	t.nodeOpen = true
	t.mu.Unlock()
	t.wake()
}

// formFromNode fills the dialog with every field a node has, so that saving
// changes what was edited and nothing else.
func formFromNode(n Node) NodeForm {
	f := NodeForm{
		ID: n.ID, Name: n.Name, Host: n.Host, Port: fmt.Sprint(n.Port),
		Proto: protoIndex(n.Proto), User: n.Username, Pass: n.Password,
		UUID: n.UUID, Flow: n.Flow, Network: n.Network, Path: n.Path,
		HostHeader: n.HostHeader, SNI: n.SNI, TLS: n.TLS,
		Reality: n.Reality, PublicKey: n.PublicKey, ShortID: n.ShortID,
		Fingerprint: n.Fingerprint,
	}
	if n.Proto == "SS" {
		f.User, f.Pass = n.Method, n.Password
	}
	return f
}

// DebugEditFirstManual opens the form on the first node entered by hand.
func (t *Tool) DebugEditFirstManual() {
	_, nodes := t.lists()
	for _, n := range nodes {
		if n.SubID == 0 {
			t.editNode(n)
			return
		}
	}
}
