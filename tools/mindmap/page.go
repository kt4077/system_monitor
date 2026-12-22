package mindmap

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// pad is the room around the map inside the scroll area, and slack the room
// beyond it, so that a map smaller than the window can still be dragged: a
// canvas that only moves when its content overflows feels broken.
const (
	pad   = 24
	slack = 600
)

// View draws the tool: a header with the file and its actions, then the map
// itself in a scroll area.
func (t *Tool) View(c *ui.Context, e Env) {
	t.env = e
	setLang(e.Lang)

	t.mu.Lock()
	root, zoom := t.root, t.zoom
	dirty := t.dirty
	t.mu.Unlock()

	ui.Column(c).Fill().Gap(10).Children(func() {
		t.header(c, e, root)
		if root == nil {
			t.empty(c, e)
			return
		}
		if dirty || t.m.width == 0 {
			t.m = layout(c, root, zoom)
			t.mu.Lock()
			t.dirty = false
			t.mu.Unlock()
		}
		t.mapView(c, e, root, t.m)
	})
}

func (t *Tool) header(c *ui.Context, e Env, root *node) {
	p := e.Theme
	t.mu.Lock()
	path := t.path
	t.mu.Unlock()

	ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		ui.Column(c).Gap(2).Grow(1).MinWidth(110).Children(func() {
			ui.Text(c, T("Mindmap")).FontSize(10.5).Bold().TextColor(p.Muted).LetterSpacing(0.4)
			name := T("Open Markdown")
			if path != "" {
				name = baseName(path)
			}
			ui.Text(c, name).FontSize(14.5).Bold().TextColor(p.Text).SingleLine()
			if root != nil {
				line := Tf("Nodes Count", countNodes(root))
				if msg, failed := t.noticeText(); msg != "" {
					line = msg
					if failed {
						ui.Text(c, line).FontSize(9.5).TextColor(p.Red).SingleLine()
						return
					}
					ui.Text(c, line).FontSize(9.5).TextColor(p.Green).SingleLine()
					return
				}
				ui.Text(c, line).FontSize(9.5).TextColor(p.Muted).SingleLine()
			}
		})
		if ui.Button(c, T("Open File")).Clicked() {
			t.askOpen(e)
		}
		if root == nil {
			return
		}
		if ui.Button(c, T("Reload")).Clicked() {
			go func() { _ = t.Reload() }()
		}
		// One button, showing what the map is not: the map open offers to
		// fold it, the map folded offers to open it.
		if t.fullyExpanded() {
			if ui.Button(c, T("Collapse All")).Tooltip(T("Hint Collapse")).Clicked() {
				t.collapseAll()
			}
		} else if ui.Button(c, T("Expand All")).Tooltip(T("Hint Fold")).Clicked() {
			t.expandAll()
		}
		if ui.Button(c, "−").Disabled(t.zoomLow()).Clicked() {
			t.setZoom(nextZoom(t.zoomNow(), false))
		}
		ui.Text(c, t.zoomLabel()).FontSize(10.5).TextColor(p.Muted).Width(34)
		if ui.Button(c, "+").Disabled(t.zoomHigh()).Clicked() {
			t.setZoom(nextZoom(t.zoomNow(), true))
		}
		t.paletteSelect(c, e)
		t.linkSelect(c, e)
		t.formatSelect(c, e)
		if ui.PrimaryButton(c, T("Export")).Clicked() {
			t.askExport(e)
		}
	})
}

// paletteSelect is the menu of colour sets, the way the mind map apps offer
// theirs.
func (t *Tool) paletteSelect(c *ui.Context, e Env) {
	pals := palettes(e.Theme)
	names := make([]string, len(pals))
	for i, pal := range pals {
		names[i] = T(pal.name)
	}
	idx := t.Palette()
	if idx < 0 || idx >= len(names) {
		idx = 0
	}
	t.mu.Lock()
	if !contains(names, t.paletteName) {
		t.paletteName = names[idx]
	}
	sel := ui.Select(c, &t.paletteName, names).Width(104)
	chosen, changed := t.paletteName, sel.Changed()
	t.mu.Unlock()
	if changed {
		for i, n := range names {
			if n == chosen {
				t.SetPalette(i)
				return
			}
		}
	}
}

// linkSelect is the menu of connector shapes.
func (t *Tool) linkSelect(c *ui.Context, e Env) {
	names := linkNames()
	idx := t.Link()
	if idx < 0 || idx >= len(names) {
		idx = 0
	}
	t.mu.Lock()
	if !contains(names, t.linkName) {
		t.linkName = names[idx]
	}
	sel := ui.Select(c, &t.linkName, names).Width(104)
	chosen, changed := t.linkName, sel.Changed()
	t.mu.Unlock()
	if changed {
		for i, n := range names {
			if n == chosen {
				t.SetLink(i)
				return
			}
		}
	}
}

// formatSelect is the menu of export formats.
func (t *Tool) formatSelect(c *ui.Context, e Env) {
	names := []string{T("Format SVG"), T("Format PNG"), T("Format JPEG"), T("Format HTML"), T("Format Outline")}
	idx := t.Format()
	if idx < 0 || idx >= len(names) {
		idx = 0
	}
	t.mu.Lock()
	if !contains(names, t.formatName) {
		t.formatName = names[idx]
	}
	sel := ui.Select(c, &t.formatName, names).Width(104)
	chosen, changed := t.formatName, sel.Changed()
	t.mu.Unlock()
	if changed {
		for i, n := range names {
			if n == chosen {
				t.SetFormat(i)
				return
			}
		}
	}
}

func (t *Tool) zoomNow() float32 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.zoom
}

func (t *Tool) zoomLow() bool  { return t.zoomNow() <= 0.41 }
func (t *Tool) zoomHigh() bool { return t.zoomNow() >= 2.49 }

// empty is the page before a file is open: what to do, and the files opened
// before.
func (t *Tool) empty(c *ui.Context, e Env) {
	p := e.Theme
	ui.Box(c).Grow(1).Center().Children(func() {
		ui.Column(c).Gap(10).MaxWidth(420).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("No File Yet")).FontSize(15).Bold().TextColor(p.Text)
			ui.Text(c, T("Empty Hint")).FontSize(11).TextColor(p.Muted).MaxLines(3).TextAlign(ui.Center)
			if ui.PrimaryButton(c, T("Open File")).Clicked() {
				t.askOpen(e)
			}
			if len(e.Recent) == 0 {
				return
			}
			ui.Text(c, T("Recent")).FontSize(10).Bold().TextColor(p.Muted).LetterSpacing(0.4)
			for _, r := range e.Recent {
				r := r
				ui.Row(c).Gap(4).AlignItems(ui.Center).Width(340).Children(func() {
					if ui.Button(c, baseName(r)).Grow(1).Clicked() {
						go func() {
							if err := t.Open(r); err != nil {
								t.setNotice(Tf("Err Read", err.Error()), true)
							}
						}()
					}
					del := ui.Button(c, "×").Tooltip(T("Forget"))
					if e.Forget != nil && del.Clicked() {
						e.Forget(r)
						t.wake()
					}
				})
			}
		})
	})
}

// mapView is the map inside a scroll area: links painted on a layer under
// the nodes, which are real elements so that a click folds them.
func (t *Tool) mapView(c *ui.Context, e Env, root *node, m metrics) {
	w, h := m.width+2*pad+2*slack, m.height+2*pad+2*slack
	sc := ui.ScrollBoth(c).Grow(1).MinHeight(0).TrackScroll(&t.pan).HandleInput(t.onInput)
	t.drag(sc)
	sc.Children(func() {
		ui.Box(c).Width(w).Height(h).Shrink(0).Children(func() {
			t.paintMap(c, e, root, m, slack)
		})
	})
}

// paintMap draws the links and the nodes of a map at its own size, without a
// scroll area: the page wraps it in one, an export paints it into a window of
// its own.
func (t *Tool) paintMap(c *ui.Context, e Env, root *node, m metrics, origin float32) {
	ui.Box(c).Absolute().Left(0).Top(0).Width(m.width + 2*origin).Height(m.height + 2*origin).
		Draw(func(pt *ui.Painter, r ui.Rect) { t.links(pt, r, root, m, e, origin) })
	walkVisible(root, func(n *node) { t.drawNode(c, e, root, n, m, origin) })
}

// onInput turns the wheel and a pinch into a zoom, the way an editor's
// canvas does: the point under the pointer stays under it.
func (t *Tool) onInput(ev ui.InputEvent) bool {
	switch ev.Kind {
	case ui.InputScroll:
		if ev.DY == 0 {
			return false
		}
		// A trackpad sends pixels, a wheel notches: one step a notch.
		step := float32(-ev.DY) * 0.0018
		if !ev.Precise {
			step = float32(-ev.DY) * 0.09
		}
		if step > 0.35 {
			step = 0.35
		}
		if step < -0.35 {
			step = -0.35
		}
		t.zoomAt(ev.X, ev.Y, t.zoomNow()*(1+step))
		return true
	case ui.InputZoom:
		if ev.Scale <= 0 {
			return false
		}
		t.zoomAt(ev.X, ev.Y, t.zoomNow()*ev.Scale)
		return true
	}
	return false
}

// zoomAt zooms so that the point under (x, y) stays there: the map grows
// around the pointer, not around its corner.
func (t *Tool) zoomAt(x, y, z float32) {
	t.mu.Lock()
	old := t.zoom
	t.mu.Unlock()
	if z < 0.4 {
		z = 0.4
	}
	if z > 2.5 {
		z = 2.5
	}
	if z == old || old == 0 {
		return
	}
	ratio := z / old
	t.mu.Lock()
	t.pan.X = slack + (t.pan.X-slack+x)*ratio - x
	t.pan.Y = slack + (t.pan.Y-slack+y)*ratio - y
	t.zoom, t.dirty = z, true
	t.mu.Unlock()
	t.wake()
}

// drag scrolls the map while the pointer holds it: the pointer's position is
// read against the scroll area, which stays where it is, so the distance it
// moved is the distance the map moves.
func (t *Tool) drag(sc ui.Element) {
	x, y, over := sc.PointerPosition()
	_, _, down := sc.PressedPointer()
	if down && over {
		if t.dragOn {
			if dx, dy := x-t.dragX, y-t.dragY; dx != 0 || dy != 0 {
				t.pan.X -= dx
				t.pan.Y -= dy
			}
		}
		t.dragOn, t.dragX, t.dragY = true, x, y
		return
	}
	t.dragOn = false
}

func (t *Tool) links(pt *ui.Painter, r ui.Rect, root *node, m metrics, e Env, origin float32) {
	var path ui.Path
	colors := hues(e.Theme, t.Palette())
	style := t.Link()
	walkVisible(root, func(n *node) {
		for _, k := range n.visibleChildren() {
			hue := branchHue(colors, root, k)
			x0 := r.X + origin + n.x + n.w
			y0 := r.Y + origin + n.y + n.h/2
			x1 := r.X + origin + k.x
			y1 := r.Y + origin + k.y + k.h/2
			addLink(&path, style, x0, y0, x1, y1, m)
			addDash(&path, style, m)
			// One colour per branch, so the eye can follow it.
			pt.StrokePath(&path, m.linkWide, hue.Alpha(0.55))
			path = ui.Path{}
		}
	})
}

func (t *Tool) drawNode(c *ui.Context, e Env, root, n *node, m metrics, origin float32) {
	p := e.Theme
	hue := branchHue(hues(e.Theme, t.Palette()), root, n)
	bg, fg, border := hue.Alpha(0.12), p.Text, hue.Alpha(0.45)
	if n == root {
		bg, fg, border = hue, ui.Hex("#FFFFFF"), hue
	}
	b := ui.ButtonBase(c).Absolute().Left(origin+n.x).Top(origin+n.y).Width(n.w).Height(n.h).
		Radius(m.radius).Cursor(ui.CursorPointer).Background(bg).Border(1, border).Center()
	if b.Hovered() && n != root {
		b.Background(hue.Alpha(0.22))
	}
	b.Children(func() {
		lines := n.lines
		if len(lines) == 0 {
			lines = []string{n.text}
		}
		ui.Column(c).Gap(0).AlignItems(ui.Center).Children(func() {
			for _, line := range lines {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, line).FontSize(m.font).TextColor(fg).SingleLine().
						LineHeight(lineHeightFactor)
					if n.collapsed && len(n.children) > 0 && line == lines[len(lines)-1] {
						badge(c, p, hue, "+"+strconv.Itoa(n.foldCount()), m)
					}
				})
			}
		})
	})
	if b.Clicked() {
		t.toggle(n)
	}
}

func badge(c *ui.Context, p Theme, hue ui.Color, text string, m metrics) {
	ui.Box(c).Height(14 * m.font / 9.5).PaddingX(5).Radius(7 * m.font / 9.5).
		Background(hue.Alpha(0.18)).Center().Children(func() {
		ui.Text(c, text).FontSize(8.5 * m.font / 9.5).TextColor(hue).SingleLine()
	})
}

// contains tells whether a menu still holds its value: after the state is
// set from elsewhere, the value it shows has to follow the index again.
func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func baseName(path string) string {
	if i := strings.LastIndexAny(path, "/\\"); i >= 0 {
		return path[i+1:]
	}
	return path
}

func countNodes(root *node) int {
	n := 0
	walkAll(root, func(*node) { n++ })
	return n
}

// askOpen asks the system for a markdown file and maps it.
func (t *Tool) askOpen(e Env) {
	if e.Pick == nil {
		return
	}
	go func() {
		path, err := e.Pick()
		if err != nil || path == "" {
			return
		}
		if err := t.Open(path); err != nil {
			t.setNotice(Tf("Err Read", err.Error()), true)
		}
	}()
}

// askExport writes the map as an SVG file.
func (t *Tool) askExport(e Env) {
	if e.Save == nil {
		return
	}
	data, name, err := t.export(t.Format())
	if err != nil {
		t.setNotice(err.Error(), true)
		return
	}
	go func() {
		if err := e.Save(name, data); err != nil {
			t.setNotice(Tf("Err Export", err.Error()), true)
			return
		}
		t.setNotice(Tf("Exported", name), false)
	}()
}
