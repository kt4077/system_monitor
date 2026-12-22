package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	stddraw "image/draw"
	stdpng "image/png"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"system_monitor/tools/accounts"
	"system_monitor/tools/mdpage"
	"system_monitor/tools/mindmap"
	"system_monitor/tools/vpn"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func (a *app) toolboxPage(c *ui.Context) {
	if a.tool == "disk" {
		a.diskToolPage(c)
		return
	}
	if a.tool == "clean" {
		a.cleanPage(c)
		return
	}
	if a.tool == "netdebug" {
		a.netDebugPage(c)
		return
	}
	if a.tool == "ssh" {
		a.sshPage(c)
		return
	}
	if a.tool == "loadtest" {
		a.ltPage(c)
		return
	}
	if a.tool == "vpn" {
		a.vpnPage(c)
		return
	}
	if a.tool == "mindmap" {
		a.mmPage(c)
		return
	}
	if a.tool == "mdpage" {
		a.mpPage(c)
		return
	}
	if a.tool == "accounts" {
		a.accPage(c)
		return
	}
	p := a.pal
	gap := float32(14)
	if a.compact {
		gap = 10
	}
	// As many cards as the window holds, so a wide one has no half-empty
	// rows.
	w, _ := c.Size()
	avail := w - 206 - 48            // the sidebar and the page's padding
	cols := int((avail + 150) / 300) // a card takes about 300 points
	if cols < 2 {
		cols = 2
	}
	if cols > 6 {
		cols = 6
	}
	ui.Scroll(c).Grow(1).Padding(18, 24, 24).Children(func() {
		ui.Column(c).Gap(8).Children(func() {
			ui.Text(c, a.T("All Tools")).FontSize(11).Bold().LetterSpacing(0.4).TextColor(p.muted)
			ui.Grid(c).Columns(cols).Gap(gap).Children(func() {
				a.toolCard(c, "disk", a.T("Disk Space Analyzer"), a.T("Disk Analyzer Subtitle"), iconDisk, p.amber)
				a.toolCard(c, "clean", a.T("Disk Cleanup"), a.T("Cleanup Subtitle"), iconTrash, p.green)
				a.toolCard(c, "netdebug", a.T("Network Debug"), a.T("Net Debug Subtitle"), iconNetwork, p.teal)
				a.toolCard(c, "ssh", a.T("SSH Manager"), a.T("SSH Subtitle"), iconTerminal, p.accent)
				a.toolCard(c, "loadtest", a.T("Load Test"), a.T("Load Test Subtitle"), iconBolt, p.pink)
				a.toolCard(c, "vpn", a.T("VPN"), a.T("VPN Subtitle"), iconShield, p.teal)
				a.toolCard(c, "mindmap", a.T("Mindmap"), a.T("Mindmap Subtitle"), iconMindmap, p.accent)
				a.toolCard(c, "mdpage", a.T("MD Page"), a.T("MD Page Subtitle"), iconPage, p.pink)
				a.toolCard(c, "accounts", a.T("Accounts"), a.T("Accounts Subtitle"), iconLock, p.amber)
				a.toolPlaceholder(c)
			})
		})
	})
}

func (a *app) toolCard(c *ui.Context, id, name, desc string, ic *ui.SVG, color ui.Color) {
	p := a.pal
	e := ui.ButtonBase(c).FillWidth().AlignItems(ui.Center).Padding(14, 14).Gap(12).Radius(11).
		Background(p.card).Border(1, p.border).Cursor(ui.CursorPointer)
	if e.Hovered() {
		e.Background(p.hover)
	}
	e.Children(func() {
		a.iconTile(c, ic, color, 34)
		ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, name).FontSize(13).Bold().TextColor(p.text).SingleLine()
			ui.Text(c, desc).FontSize(11).TextColor(p.muted).SingleLine()
		})
	})
	if e.Clicked() {
		a.openTool(id)
	}
}

func (a *app) toolPlaceholder(c *ui.Context) {
	p := a.pal
	ui.Row(c).FillWidth().AlignItems(ui.Center).Padding(14, 14).Gap(12).Radius(11).
		Background(p.card.Alpha(0.55)).Border(1, p.border).
		Children(func() {
			a.iconTile(c, iconPlus, p.muted, 34)
			ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, a.T("More Tools")).FontSize(13).Bold().TextColor(p.muted).SingleLine()
				ui.Text(c, a.T("More Coming")).FontSize(11).TextColor(p.muted).SingleLine()
			})
		})
}

func (a *app) openTool(id string) {
	a.page = "toolbox"
	a.tool = id
	if id == "disk" && a.disk.phase == 0 {
		a.disk.visual = true
	}
	if id == "clean" && a.clean.phase == 0 {
		a.startCleanScan()
	}
	a.win.Invalidate()
}

func (a *app) diskToolPage(c *ui.Context) {
	switch a.disk.phase {
	case 1:
		a.diskScanning(c)
	case 2:
		a.diskResults(c)
	default:
		a.diskLanding(c)
	}
}

func (a *app) diskBackRow(c *ui.Context) {
	p := a.pal
	ui.Row(c).Height(30).Children(func() {
		b := ui.ButtonBase(c).Height(28).Padding(0, 8).Gap(6).Radius(6).Cursor(ui.CursorPointer)
		if b.Hovered() {
			b.Background(p.hover)
		}
		b.Children(func() {
			ui.Icon(c, iconBack).FontSize(12).TextColor(p.muted)
			ui.Text(c, a.T("Back to Toolbox")).FontSize(11).TextColor(p.muted)
		})
		if b.Clicked() {
			a.tool = ""
			a.win.Invalidate()
		}
	})
}

func (a *app) toolLanding(c *ui.Context, title, desc, startLabel, note string, ic *ui.SVG, color ui.Color, start func(), features, chips []string) {
	p := a.pal
	ui.Column(c).Fill().Padding(20, 24, 20).Children(func() {
		a.diskBackRow(c)
		ui.Spacer(c)
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(12).Justify(ui.Center).Padding(16, 24, 0, 20).Children(func() {
				ui.Text(c, title).FontSize(30).Bold().TextColor(p.text).SingleLine()
				ui.Text(c, desc).FontSize(12).TextColor(p.muted).MaxLines(2)
				if ui.PrimaryButton(c, startLabel).Width(160).Clicked() {
					start()
				}
				ui.Column(c).Gap(6).Padding(6, 0, 0, 0).Children(func() {
					for _, f := range features {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, iconCheck).FontSize(11).TextColor(p.green)
							ui.Text(c, f).FontSize(11).TextColor(p.muted).SingleLine()
						})
					}
				})
			})
			ui.Column(c).Width(func() float32 {
				if a.compact {
					return 360
				}
				return 440
			}()).Shrink(0).Justify(ui.Center).Gap(14).Children(func() {
				size := float32(320)
				if a.compact {
					size = 280
				}
				ring := ui.Box(c).Size(size+28, size+28).Radius((size+28)/2).Border(1, color.Alpha(0.18)).Center()
				ring.Children(func() {
					ui.Box(c).Size(size, size).Radius(size / 2).Background(color.Alpha(0.10)).Center().Children(func() {
						ui.Icon(c, ic).FontSize(size * 0.46).TextColor(color.Alpha(0.9))
					})
				})
				ui.Row(c).Gap(8).Wrap().Justify(ui.Center).Children(func() {
					for _, ch := range chips {
						a.pill(c, ch, color)
					}
				})
			})
		})
		ui.Spacer(c)
		ui.Text(c, note).FontSize(9.5).TextColor(p.muted).Padding(0, 0, 4, 20)
	})
}

func (a *app) diskLanding(c *ui.Context) {
	a.toolLanding(c, a.T("Disk Space Analyzer"), a.T("Disk Analyzer Subtitle"), a.T("Start Analysis"), a.T("Landing Disk Note"),
		iconDisk, a.pal.amber, a.startDiskScan,
		[]string{a.T("Landing Disk Feature 1"), a.T("Landing Disk Feature 2"), a.T("Landing Disk Feature 3")},
		[]string{"Users", "Library", "Applications"})
}

func (a *app) diskScanning(c *ui.Context) {
	p := a.pal
	path := a.disk.currentPath
	if path == "" {
		path = a.disk.volumePath
	}
	ui.Column(c).Fill().Padding(16).Children(func() {
		a.diskBackRow(c)
		ui.Spacer(c)
		card := ui.Column(c).Width(520).Gap(14).Center().AlignSelf(ui.Center)
		card.Children(func() {
			ring := ui.Box(c).Size(120, 120).Radius(60).Border(1, p.amber.Alpha(0.18)).Center()
			ring.Children(func() {
				a.iconTile(c, iconDisk, p.amber, 72)
			})
			ui.Text(c, fmt.Sprintf(a.T("Scanning"), a.disk.volumeName)).FontSize(22).Bold().TextColor(p.text)
			ui.Text(c, path).FontSize(10).TextColor(p.muted).SingleLine().MaxWidth(440).TruncateMiddle().TextAlign(ui.Center)
			if a.disk.scanned > 0 {
				ui.Text(c, fmt.Sprintf(a.T("Scanned Amount"), bytesText(uint64(a.disk.scanned)))).FontSize(9.5).TextColor(p.muted)
			}
			ui.Progress(c, -1).Width(320).TextColor(p.green)
			if ui.Button(c, a.T("Cancel")).Clicked() {
				a.cancelDiskScan()
			}
		})
		ui.Spacer(c)
	})
}

func (a *app) diskResults(c *ui.Context) {
	if a.disk.current == nil {
		if a.disk.root == nil {
			a.disk.phase = 0
			a.diskLanding(c)
			return
		}
		a.disk.current = a.disk.root
	}
	ui.Column(c).Fill().Padding(12, 16, 12).Gap(10).Children(func() {
		a.diskToolbar(c)
		ui.Row(c).Grow(1).Gap(12).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			a.diskList(c)
			a.diskPane(c)
		})
	})
}

func (a *app) diskToolbar(c *ui.Context) {
	p := a.pal
	ui.Row(c).Height(32).Gap(6).AlignItems(ui.Center).Children(func() {
		back := ui.ButtonBase(c).Size(28, 28).Radius(7).Center().Cursor(ui.CursorPointer).
			Tooltip(a.T("Back to Toolbox"))
		if back.Hovered() {
			back.Background(p.hover)
		}
		back.Children(func() {
			ui.Icon(c, iconBack).FontSize(13).TextColor(p.muted)
		})
		if back.Clicked() {
			a.tool = ""
			a.win.Invalidate()
		}
		ui.Box(c).Width(1).Height(18).Background(p.border)
		a.diskNavButton(c, iconBack, len(a.disk.history) > 0, a.diskGoBack)
		a.diskNavButton(c, iconForward, len(a.disk.forward) > 0, a.diskGoForward)
		ui.Box(c).Width(1).Height(18).Background(p.border)
		a.diskBreadcrumb(c)
		ui.Spacer(c)
		ui.Text(c, a.T("Visual Mode")).FontSize(10.5).TextColor(p.muted)
		visual := a.disk.visual
		if ui.Switch(c, &visual).Label(a.T("Visual Mode")).Changed() {
			a.disk.visual = visual
		}
		if ui.Button(c, a.T("Rescan")).Clicked() {
			a.startDiskScan()
		}
	})
}

func (a *app) diskNavButton(c *ui.Context, ic *ui.SVG, enabled bool, fn func()) {
	p := a.pal
	b := ui.ButtonBase(c).Size(28, 28).Radius(7).Center().Disabled(!enabled).Cursor(ui.CursorPointer)
	if enabled && b.Hovered() {
		b.Background(p.hover)
	}
	b.Children(func() {
		ui.Icon(c, ic).FontSize(12).TextColor(p.muted)
	})
	if b.Clicked() {
		fn()
	}
}

func (a *app) diskBreadcrumb(c *ui.Context) {
	p := a.pal
	if len(a.disk.path) == 0 {
		ui.Text(c, a.disk.volumeName).FontSize(10.5).Bold().TextColor(p.text).SingleLine()
		return
	}
	ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
		for i, n := range a.disk.path {
			if i > 0 {
				ui.Text(c, "›").FontSize(10).TextColor(p.muted)
			}
			seg := ui.ButtonBase(c).Padding(2, 4).Radius(4).Children(func() {
				t := ui.Text(c, n.Name).FontSize(10.5).SingleLine()
				if i == len(a.disk.path)-1 {
					t.Bold().TextColor(p.text)
				} else {
					t.TextColor(p.muted)
				}
			})
			if seg.Clicked() {
				a.diskJump(i)
			}
		}
	})
}

func (a *app) diskList(c *ui.Context) {
	p := a.pal
	if a.disk.current == nil {
		return
	}
	ui.Column(c).Width(300).Shrink(0).FillHeight().Background(p.card).Border(1, p.border).Radius(10).Children(func() {
		ui.Scroll(c).Grow(1).Padding(6).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				kids := displayChildren(a.disk.current, 300, a.T("Other"))
				if len(kids) == 0 {
					ui.Text(c, a.T("Empty Folder")).FontSize(10.5).TextColor(p.muted).Padding(8, 10)
					return
				}
				for _, child := range kids {
					a.diskRow(c, child)
				}
			})
		})
		ui.Text(c, a.T("Double Click Hint")).FontSize(9).TextColor(p.muted).Padding(6, 8)
	})
}

func (a *app) diskRow(c *ui.Context, n *diskNode) {
	p := a.pal
	selected := a.disk.selected == n
	row := ui.ButtonBase(c).Height(44).Padding(0, 8).Gap(8).Radius(7).AlignItems(ui.Center).
		Cursor(ui.CursorPointer)
	if selected {
		row.Background(p.accent.Alpha(0.12))
	}
	row.Children(func() {
		color := p.muted
		ic := iconFile
		if n.IsDir {
			color = p.amber
			ic = iconFolder
		}
		a.iconTile(c, ic, color, 26)
		ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, n.Name).FontSize(12).TextColor(p.text).SingleLine()
			count := n.Dirs + n.Files
			if !n.IsDir {
				count = 1
			}
			ui.Text(c, fmt.Sprintf(a.T("Items"), count)).FontSize(10.5).TextColor(p.muted).SingleLine()
		})
		ui.Text(c, bytesText(uint64(n.Size))).FontSize(11).TextColor(p.muted).SingleLine().
			Width(64).TextAlign(ui.End)
		ui.Box(c).Size(10, 10).Center().Children(func() {
			if n.IsDir {
				ui.Icon(c, iconChevron).FontSize(10).TextColor(p.muted)
			}
		})
	})
	if row.DoubleClicked() {
		if n.IsDir {
			a.diskEnter(n)
		}
	} else if row.Clicked() {
		a.diskSelect(n)
	}
}

func (a *app) diskPane(c *ui.Context) {
	p := a.pal
	view := a.disk.current
	if view == nil {
		view = a.disk.root
	}
	if a.disk.selected != nil && a.disk.selected.IsDir {
		view = a.disk.selected
	}
	if view == nil {
		return
	}
	ui.Column(c).Grow(1).MinWidth(0).FillHeight().Background(p.card).Border(1, p.border).Radius(10).Children(func() {
		ui.Row(c).Height(34).Padding(0, 12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, view.Name).FontSize(11.5).Bold().TextColor(p.text).SingleLine()
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf(a.T("Folders Files"), view.Dirs, view.Files)+"  |  "+a.T("Total")+" "+bytesText(uint64(view.Size))).
				FontSize(9.5).TextColor(p.muted).SingleLine()
		})
		if a.disk.selected != nil && !a.disk.selected.IsDir {
			a.diskFile(c, a.disk.selected)
			return
		}
		kids := displayChildren(view, 60, a.T("Other"))
		if len(kids) == 0 {
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, a.T("Empty Folder")).FontSize(10.5).TextColor(p.muted)
			})
			return
		}
		if a.disk.visual {
			a.diskTreemap(c, kids)
		} else {
			a.diskGrid(c, kids)
		}
	})
}

func (a *app) diskTreemap(c *ui.Context, nodes []*diskNode) {
	p := a.pal
	colors := []ui.Color{p.accent, p.green, p.amber, p.pink, p.teal, p.red}
	var el ui.Element
	el = ui.Box(c).Grow(1).MinHeight(0).Padding(8).Draw(func(pt *ui.Painter, r ui.Rect) {
		tiles := layoutTreemap(nodes, r.W, r.H)
		a.disk.tiles = tiles
		px, py, inside := el.PointerPosition()
		hover := -1
		if inside {
			for i, t := range tiles {
				if px >= t.X && px < t.X+t.W && py >= t.Y && py < t.Y+t.H {
					hover = i
					break
				}
			}
		}
		for i, t := range tiles {
			col := p.muted
			if t.Node.IsDir {
				col = colors[i%len(colors)]
			}
			rect := ui.Rect{X: r.X + t.X + 1, Y: r.Y + t.Y + 1, W: t.W - 2, H: t.H - 2}
			if rect.W <= 0 || rect.H <= 0 {
				continue
			}
			pt.Fill(rect, col.Alpha(0.14), 6)
			pt.Stroke(rect, col.Alpha(0.35), 6, 1)
			if i == hover || a.disk.selected == t.Node {
				pt.Stroke(rect, p.accent, 6, 1.5)
			}
			if rect.W > 56 && rect.H > 24 {
				pt.Clip(rect, 6, func() {
					name := truncateName(t.Node.Name, int((rect.W-12)/6.5))
					pt.Text(rect.X+7, rect.Y+7, name, 11, p.text)
					if rect.H > 42 {
						pt.Text(rect.X+7, rect.Y+24, bytesText(uint64(t.Node.Size)), 9.5, p.muted)
					}
				})
			}
		}
		if hover >= 0 {
			n := tiles[hover].Node
			label := n.Name + "  " + bytesText(uint64(n.Size))
			tw := float32(len([]rune(label)))*6 + 16
			tr := ui.Rect{X: r.X + (r.W-tw)/2, Y: r.Y + r.H - 26, W: tw, H: 20}
			pt.Fill(tr, p.text.Alpha(0.92), 6)
			pt.Text(tr.X+8, tr.Y+4, label, 9.5, p.bg)
		}
	})
	px, py, inside := el.PointerPosition()
	hit := -1
	if inside {
		for i, t := range a.disk.tiles {
			if px >= t.X && px < t.X+t.W && py >= t.Y && py < t.Y+t.H {
				hit = i
				break
			}
		}
	}
	if hit < 0 {
		return
	}
	n := a.disk.tiles[hit].Node
	if el.DoubleClicked() {
		if n.IsDir {
			a.diskEnter(n)
		}
	} else if el.Clicked() {
		a.diskSelect(n)
	}
}

func (a *app) diskGrid(c *ui.Context, nodes []*diskNode) {
	p := a.pal
	cols := 4
	if a.compact {
		cols = 3
	}
	ui.Scroll(c).Grow(1).Padding(10).Children(func() {
		ui.Grid(c).Columns(cols).Gap(8).Children(func() {
			for _, n := range nodes {
				n := n
				e := ui.ButtonBase(c).Height(86).Padding(8).Radius(8).Background(p.bg).
					Border(1, p.border).AlignItems(ui.Stretch).Cursor(ui.CursorPointer)
				e.Children(func() {
					ui.Column(c).Gap(4).FillWidth().Children(func() {
						ui.Row(c).AlignItems(ui.Center).Children(func() {
							color := p.muted
							ic := iconFile
							if n.IsDir {
								color = p.amber
								ic = iconFolder
							}
							a.iconTile(c, ic, color, 22)
							ui.Spacer(c)
							ui.Text(c, bytesText(uint64(n.Size))).FontSize(9).TextColor(p.muted).SingleLine()
						})
						ui.Text(c, n.Name).FontSize(10.5).TextColor(p.text).SingleLine()
					})
				})
				if e.DoubleClicked() {
					if n.IsDir {
						a.diskEnter(n)
					}
				} else if e.Clicked() {
					a.diskSelect(n)
				}
			}
		})
	})
}

func (a *app) diskFile(c *ui.Context, n *diskNode) {
	p := a.pal
	ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
		a.iconTile(c, iconFile, p.muted, 64)
		ui.Text(c, n.Name).FontSize(18).Bold().TextColor(p.text).SingleLine()
		ui.Text(c, bytesText(uint64(n.Size))).FontSize(13).TextColor(p.muted)
		ui.Text(c, n.Path).FontSize(9.5).TextColor(p.muted).SingleLine()
		if !n.ModTime.IsZero() {
			ui.Text(c, n.ModTime.Format("2006-01-02 15:04")).FontSize(9.5).TextColor(p.muted)
		}
	})
}

func truncateName(s string, n int) string {
	if n < 2 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n < 4 {
		return string(r[:n])
	}
	return string(r[:n-1]) + "…"
}

// vpnPage draws the VPN tool, which lives in its own package.
func (a *app) vpnPage(c *ui.Context) {
	p := a.pal
	ui.Column(c).Fill().Padding(14, 20, 14).Gap(10).Children(func() {
		a.diskBackRow(c)
		if a.vpn == nil {
			ui.Text(c, T("VPN No Database")).FontSize(11).TextColor(p.muted)
			return
		}
		a.vpn.View(c, vpn.Env{
			Lang: a.settings.Language,
			Theme: vpn.Theme{
				Dark: p.dark, Bg: p.bg, Card: p.card, Hover: p.hover, Border: p.border,
				Text: p.text, Muted: p.muted, Accent: p.accent, Green: p.green,
				Amber: p.amber, Pink: p.pink, Teal: p.teal, Red: p.red, Track: p.track,
			},
		})
	})
}

// mmPage draws the mind map tool, which lives in its own package.
func (a *app) mmPage(c *ui.Context) {
	p := a.pal
	ui.Column(c).Fill().Padding(14, 20, 14).Gap(10).Children(func() {
		a.diskBackRow(c)
		a.mm.View(c, mindmap.Env{
			Lang: a.settings.Language,
			Theme: mindmap.Theme{
				Dark: p.dark, Bg: p.bg, Card: p.card, Hover: p.hover, Border: p.border,
				Text: p.text, Muted: p.muted, Accent: p.accent, Green: p.green,
				Amber: p.amber, Red: p.red,
			},
			Pick:            a.pickMarkdown,
			Save:            a.saveExport,
			Notify:          func() { a.win.Invalidate() },
			Recent:          a.settings.MindmapRecent,
			Remember:        a.rememberMarkdown,
			Forget:          a.forgetMarkdown,
			Palette:         a.settings.MindmapPalette,
			RememberPalette: a.rememberPalette,
			Render:          a.renderOffscreen,
			Format:          a.settings.MindmapFormat,
			RememberFormat:  a.rememberFormat,
			Link:            a.settings.MindmapLink,
			RememberLink:    a.rememberLink,
		})
	})
}

// pickMarkdown asks for a markdown file, the dialog on the app's window.
func (a *app) pickMarkdown() (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      a.win,
		Title:       mindmap.T("Open Markdown"),
		ButtonLabel: mindmap.T("Open"),
		Filters: []mygo.FileFilter{
			{Name: mindmap.T("Markdown Files"), Extensions: []string{"md", "markdown", "mdx"}},
			{Name: mindmap.T("All Files"), Extensions: []string{"*"}},
		},
	})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil
	}
	return paths[0], nil
}

// saveExport asks where to write an exported map and writes it there.
func (a *app) saveExport(name string, data []byte) error {
	home := homeDir()
	target, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      a.win,
		Title:       mindmap.T("Export"),
		ButtonLabel: mindmap.T("Save"),
		DefaultPath: filepath.Join(home, name),
		Filters:     exportFilters(name),
	})
	if err != nil {
		return err
	}
	if target == "" {
		return nil
	}
	return os.WriteFile(target, data, 0o644)
}

// rememberPalette keeps the colours the map is drawn in for the next launch.
func (a *app) rememberPalette(i int) {
	a.settings.MindmapPalette = i
	go saveSettings(a.settings)
}

// rememberLink keeps the shape of the connectors for the next launch.
func (a *app) rememberLink(i int) {
	a.settings.MindmapLink = i
	go saveSettings(a.settings)
}

// rememberFormat keeps the export format for the next launch.
func (a *app) rememberFormat(f int) {
	a.settings.MindmapFormat = f
	go saveSettings(a.settings)
}

// forgetMarkdown drops a file from the recently opened list.
func (a *app) forgetMarkdown(path string) {
	a.settings.MindmapRecent = withoutPath(a.settings.MindmapRecent, path)
	go saveSettings(a.settings)
}

// withoutPath is the list with path taken out, and nothing else moved.
func withoutPath(list []string, path string) []string {
	kept := make([]string, 0, len(list))
	for _, r := range list {
		if r != path {
			kept = append(kept, r)
		}
	}
	return kept
}

// rememberMarkdown keeps the file at the head of the recently opened list.
func (a *app) rememberMarkdown(path string) {
	recent := []string{path}
	for _, r := range a.settings.MindmapRecent {
		if r != path && len(recent) < 5 {
			recent = append(recent, r)
		}
	}
	a.settings.MindmapRecent = recent
	go saveSettings(a.settings)
}

// renderOffscreen draws a view into windows of its own, far off screen, and
// stitches what they paint: a map larger than any window comes out whole,
// at the screen's own scale.
func (a *app) renderOffscreen(size func() (float32, float32),
	draw func(c *ui.Context, ox, oy float32)) ([]byte, error) {
	const tile = 700
	var ox, oy float32
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:           "Clm0123",
		Width:           tile,
		Height:          tile,
		UseContentSize:  true,
		X:               -20000,
		Y:               -20000,
		BackgroundColor: "#ffffff",
		Content: ui.View(func(c *ui.Context) {
			ui.Box(c).FillWidth().FillHeight().Background(a.pal.bg).Clip().Children(func() {
				draw(c, ox, oy)
			})
		}),
	})
	defer win.Close()

	first, last, err := captureUntilChanged(win, nil)
	if err != nil {
		return nil, err
	}
	w, h := size()
	if w < 1 || h < 1 {
		return nil, errors.New(a.T("Export Failed"))
	}
	scale := float64(first.Bounds().Dx()) / float64(tile)
	if os.Getenv("CLM_MM_EXPORT_LOG") != "" {
		log.Printf("export: map %.0fx%.0f, tile %v, scale %.2f", w, h, first.Bounds(), scale)
	}

	out := image.NewRGBA(image.Rect(0, 0, int(float64(w)*scale+0.5), int(float64(h)*scale+0.5)))
	for y := 0; y < int(h); y += tile {
		for x := 0; x < int(w); x += tile {
			img := first
			if x != 0 || y != 0 {
				ox, oy = float32(x), float32(y)
				win.Update(func() {})
				// The frame the new corner asks for is the one to take:
				// the window keeps showing the last one until it paints.
				img, last, err = captureUntilChanged(win, last)
				if err != nil {
					return nil, err
				}
			}
			dst := image.Rect(
				int(float64(x)*scale), int(float64(y)*scale),
				min(int(float64(x+tile)*scale), out.Bounds().Dx()),
				min(int(float64(y+tile)*scale), out.Bounds().Dy()),
			)
			part := image.Rect(0, 0, dst.Dx(), dst.Dy())
			stddraw.Draw(out, dst, img, img.Bounds().Min.Add(part.Min), stddraw.Src)
		}
	}
	var buf bytes.Buffer
	if err := stdpng.Encode(&buf, out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// captureUntilChanged waits until the window paints something other than
// prev, and returns what it shows and its bytes.
func captureUntilChanged(win *mygo.Window, prev []byte) (image.Image, []byte, error) {
	deadline := time.Now().Add(3 * time.Second)
	var lastData []byte
	for {
		data, err := win.CapturePage()
		if err == nil && len(data) > 0 {
			lastData = data
			if prev == nil || !bytes.Equal(data, prev) {
				img, err := stdpng.Decode(bytes.NewReader(data))
				if err == nil {
					return img, data, nil
				}
			}
		}
		if time.Now().After(deadline) {
			if lastData != nil {
				img, err := stdpng.Decode(bytes.NewReader(lastData))
				if err == nil {
					return img, lastData, nil
				}
			}
			return nil, nil, errors.New("the offscreen window never painted")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// exportFilters is the dialog's filter for an export: it follows the file's
// own extension, since a dialog that only knows .svg saves a PNG as .svg and
// the file opens as nothing at all.
func exportFilters(name string) []mygo.FileFilter {
	ext := strings.TrimPrefix(filepath.Ext(name), ".")
	if ext == "" {
		return nil
	}
	return []mygo.FileFilter{{Name: strings.ToUpper(ext), Extensions: []string{ext}}}
}

// mpPage draws the Markdown page tool, which lives in its own package.
func (a *app) mpPage(c *ui.Context) {
	p := a.pal
	ui.Column(c).Fill().Padding(14, 20, 14).Gap(10).Children(func() {
		a.diskBackRow(c)
		a.ensureMPWeb()
		a.mp.View(c, mdpage.Env{
			Lang: a.settings.Language,
			Theme: mdpage.Theme{
				Dark: p.dark, Bg: p.bg, Card: p.card, Hover: p.hover, Border: p.border,
				Text: p.text, Muted: p.muted, Accent: p.accent, Green: p.green, Red: p.red,
			},
			Pick:   a.pickMarkdown,
			Save:   a.saveExport,
			Copy:   a.copyRich,
			Notify: func() { a.win.Invalidate() },
			Show:   a.showMPPreview,
			Native: a.mpNative,
		})
	})
}

// copyRich puts the page on the clipboard as styled HTML, with its text
// beside it: the platforms keep the styles written on the elements.
func (a *app) copyRich(html, text string) error {
	var reps []transfer.Representation
	if html != "" {
		reps = append(reps, transfer.Bytes(transfer.HTML, []byte(html)))
	}
	if text != "" {
		reps = append(reps, transfer.Bytes(transfer.Text, []byte(text)))
	}
	if len(reps) == 0 {
		return errors.New(a.T("Err Empty"))
	}
	return mygo.Clipboard.Write(transfer.New(transfer.NewItem(reps...)))
}

// ensureMPWeb gives the page tool a web view to show the page in, once.
func (a *app) ensureMPWeb() {
	if a.mpWeb != nil || a.mpWebFailed {
		return
	}
	wv, err := a.win.NewWebView(mygo.WebViewOptions{BackgroundColor: "#ffffff"})
	if err != nil {
		a.mpWebFailed = true
		return
	}
	a.mpWeb = wv
}

// mpNative is that web view as the toolkit draws it.
func (a *app) mpNative() ui.NativeWebView {
	if a.mpWeb == nil {
		return nil
	}
	return a.mpWeb
}

// showMPPreview loads the page into the web view. A build happens on every
// keystroke, and loading a page on each is wasteful: the same HTML is left
// alone, and a load waits a moment for the typing to settle.
func (a *app) showMPPreview(html string) {
	if a.mpWeb == nil {
		return
	}
	// The first loads land before the view is on the window: they are
	// repeated until one takes.
	if a.mpLoaded && (html == a.mpLast || time.Since(a.mpAt) < 300*time.Millisecond) {
		return
	}
	a.mpLast, a.mpAt = html, time.Now()
	// A file of the page, since loading one by its text leaves the view on
	// about:blank here.
	path := filepath.Join(os.TempDir(), "clm-mdpage-preview.html")
	if err := os.WriteFile(path, []byte(html), 0o644); err != nil {
		return
	}
	if err := a.mpWeb.Page().LoadURL("file://" + path); err != nil {
		a.mpWebFailed, a.mpWeb = true, nil
		return
	}
	a.mpLoads++
	if a.mpLoads > 3 {
		a.mpLoaded = true
	}
}

// accPage draws the accounts, which live in their own package.
func (a *app) accPage(c *ui.Context) {
	p := a.pal
	ui.Column(c).Fill().Padding(14, 20, 14).Gap(10).Children(func() {
		a.diskBackRow(c)
		if a.acc == nil {
			ui.Text(c, a.T("Accounts")+" — "+a.T("No Database")).FontSize(12).TextColor(p.red)
			return
		}
		a.acc.View(c, accounts.Env{
			Lang: a.settings.Language,
			Theme: accounts.Theme{
				Dark: p.dark, Bg: p.bg, Card: p.card, Hover: p.hover, Border: p.border,
				Text: p.text, Muted: p.muted, Accent: p.accent, Green: p.green,
				Amber: p.amber, Red: p.red,
			},
			Copy:   a.copyText,
			Notify: func() { a.win.Invalidate() },
		})
	})
}

// copyText puts plain text on the clipboard.
func (a *app) copyText(text string) error {
	return mygo.Clipboard.Write(transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.Text, []byte(text)))))
}
