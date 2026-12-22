package main

import (
	"math"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

type legendItem struct {
	label string
	color ui.Color
}

type donutSeg struct {
	value float64
	color ui.Color
}

func (a *app) iconTile(c *ui.Context, ic *ui.SVG, color ui.Color, size float32) ui.Element {
	return ui.Box(c).Size(size, size).Radius(size * 0.3).Background(color.Alpha(0.14)).
		Center().Children(func() {
		ui.Icon(c, ic).FontSize(size * 0.62).TextColor(color)
	})
}

func (a *app) card(c *ui.Context, title string, ic *ui.SVG, color ui.Color, body func()) ui.Element {
	return a.cardMode(c, title, ic, color, true, body)
}

// panel is a card without the chevron: a card that holds settings rather than
// opening a page.
func (a *app) panel(c *ui.Context, title string, ic *ui.SVG, color ui.Color, body func()) ui.Element {
	return a.cardMode(c, title, ic, color, false, body)
}

// navCard is a card that opens a page: the whole card is a button, so the
// chevron, the title and the body all respond.
func (a *app) navCard(c *ui.Context, title string, ic *ui.SVG, color ui.Color, onOpen func(), body func()) ui.Element {
	p := a.pal
	e := ui.ButtonBase(c).FillWidth().AlignItems(ui.Stretch).Padding(0).Radius(12).
		Background(p.card).Border(1, p.border).Cursor(ui.CursorPointer)
	if e.Hovered() {
		e.Border(1, p.accent.Alpha(0.45))
	}
	e.Children(func() {
		ui.Column(c).FillWidth().Padding(16).Gap(10).Children(func() {
			ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
				a.iconTile(c, ic, color, 24)
				ui.Text(c, title).FontSize(15).Bold().TextColor(color).SingleLine()
				ui.Spacer(c)
				ui.Icon(c, iconChevron).FontSize(11).TextColor(p.muted)
			})
			body()
		})
	})
	if e.Clicked() {
		onOpen()
	}
	return e
}

func (a *app) cardMode(c *ui.Context, title string, ic *ui.SVG, color ui.Color, arrow bool, body func()) ui.Element {
	p := a.pal
	pad, gap, titleSize, iconSize := float32(16), float32(10), float32(15), float32(24)
	if a.compact {
		pad, gap, titleSize, iconSize = 10, 6, 14, 22
	}
	return ui.Column(c).Padding(pad).Gap(gap).Radius(12).Background(p.card).Border(1, p.border).
		Children(func() {
			ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
				a.iconTile(c, ic, color, iconSize)
				ui.Text(c, title).FontSize(titleSize).Bold().TextColor(color).SingleLine()
				if arrow {
					ui.Spacer(c)
					ui.Icon(c, iconChevron).FontSize(11).TextColor(p.muted)
				}
			})
			body()
		})
}

func (a *app) stat(c *ui.Context, label, value string) {
	p := a.pal
	ls, vs := float32(12), float32(15)
	if a.compact {
		ls, vs = 11.5, 14
	}
	ui.Column(c).Gap(3).Children(func() {
		ui.Text(c, label).FontSize(ls).TextColor(p.muted).SingleLine()
		ui.Text(c, value).FontSize(vs).Bold().TextColor(p.text).SingleLine()
	})
}

func (a *app) statPair(c *ui.Context, label string, v uint64) {
	n, u := bytesPair(v)
	a.statUnit(c, label, n, u)
}

func (a *app) statUnit(c *ui.Context, label, value, unit string) {
	p := a.pal
	ls, vs, us := float32(12), float32(15), float32(11)
	if a.compact {
		ls, vs, us = 11.5, 14, 10.5
	}
	ui.Column(c).Gap(3).Children(func() {
		ui.Text(c, label).FontSize(ls).TextColor(p.muted).SingleLine()
		ui.Row(c).Gap(2).AlignItems(ui.End).Children(func() {
			ui.Text(c, value).FontSize(vs).Bold().TextColor(p.text).SingleLine()
			ui.Text(c, unit).FontSize(us).TextColor(p.muted).SingleLine()
		})
	})
}

func (a *app) big(c *ui.Context, value, unit string, size float32) {
	p := a.pal
	ui.Row(c).Gap(3).AlignItems(ui.End).Children(func() {
		ui.Text(c, value).FontSize(size).Bold().TextColor(p.text).SingleLine()
		ui.Text(c, unit).FontSize(12).TextColor(p.muted).Padding(0, 0, 4).SingleLine()
	})
}

func (a *app) pill(c *ui.Context, text string, color ui.Color) ui.Element {
	return ui.Row(c).Padding(3, 8).Radius(20).Background(color.Alpha(0.12)).
		Children(func() {
			ui.Text(c, text).FontSize(11).Bold().TextColor(color).SingleLine()
		})
}

func (a *app) bar(c *ui.Context, value float64, color ui.Color) ui.Element {
	return ui.Progress(c, clamp(value, 0, 1)).Height(6).TextColor(color)
}

// dotChart draws the dotted area charts of the reference: a grid of faint
// dots with the series stacked from the bottom, latest at the right.
func (a *app) dotChart(c *ui.Context, series [][]float64, colors []ui.Color, maxV float64, height float32, labels []string) ui.Element {
	p := a.pal
	if maxV <= 0 {
		for _, s := range series {
			for _, v := range s {
				if v > maxV {
					maxV = v
				}
			}
		}
	}
	if maxV <= 0 {
		maxV = 1
	}
	maxV *= 1.08
	return ui.Box(c).Height(height).Radius(8).Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.Clip(r, 8, func() {
			cols := int(r.W / 4.5)
			if cols < 56 {
				cols = 56
			}
			if cols > 96 {
				cols = 96
			}
			rows := int((r.H - 18) / 7)
			if rows < 5 {
				rows = 5
			}
			cw := r.W / float32(cols)
			ch := (r.H - 18) / float32(rows)
			dot := min(cw, ch) * 0.7
			baseY := r.Y + r.H - 14
			for x := 0; x < cols; x += 2 {
				for y := 0; y < rows; y += 2 {
					pt.Fill(ui.Rect{X: r.X + float32(x)*cw + cw/2 - dot/2, Y: r.Y + float32(y)*ch + ch/2 - dot/2, W: dot, H: dot}, p.border.Alpha(0.6), dot/2)
				}
			}
			pt.Fill(ui.Rect{X: r.X, Y: baseY, W: r.W, H: 1}, p.border.Alpha(0.7), 0)
			if len(labels) == 0 {
				if tag := a.rangeTag(); tag != "" {
					pt.Text(r.X+r.W-float32(len(tag))*6-2, r.Y+3, tag, 9, p.muted.Alpha(0.75))
				}
			}
			n := 0
			for _, s := range series {
				if len(s) > n {
					n = len(s)
				}
			}
			if n == 0 {
				return
			}
			// The samples cover as much of the chosen range as the app has
			// been running: a longer range leaves the left of the chart
			// empty instead of stretching the same data over the width, so
			// choosing a range changes what the chart shows.
			cover := a.chartCover(n)
			colStart := int(float64(cols) * (1 - cover))
			if colStart > cols-2 {
				colStart = cols - 2
			}
			if colStart < 0 {
				colStart = 0
			}
			span := cols - colStart
			sampleAt := func(s []float64, pos float64) float64 {
				if len(s) == 0 {
					return 0
				}
				if len(s) == 1 {
					return s[0]
				}
				f := pos * float64(len(s)-1)
				i := int(f)
				if i >= len(s)-1 {
					return s[len(s)-1]
				}
				frac := f - float64(i)
				return s[i]*(1-frac) + s[i+1]*frac
			}
			tops := make([]float32, cols)
			has := make([]bool, cols)
			for x := colStart; x < cols; x++ {
				pos := 0.0
				if span > 1 {
					pos = float64(x-colStart) / float64(span-1)
				}
				base := 0
				for si, s := range series {
					if len(s) == 0 {
						continue
					}
					v := sampleAt(s, pos)
					h := int(math.Round(v / maxV * float64(rows)))
					if h > rows {
						h = rows
					}
					for k := 0; k < h; k++ {
						y := rows - 1 - base - k
						if y < 0 {
							break
						}
						pt.Fill(ui.Rect{X: r.X + float32(x)*cw + cw/2 - dot/2, Y: r.Y + float32(y)*ch + ch/2 - dot/2, W: dot, H: dot}, colors[si], dot/2)
					}
					base += h
				}
				has[x] = true
				if base > 0 {
					tops[x] = r.Y + float32(rows-1-(base-1))*ch + ch/2
				} else {
					tops[x] = baseY
				}
			}
			var line ui.Path
			started := false
			for x := 0; x < cols; x++ {
				if !has[x] {
					if started {
						break
					}
					continue
				}
				if !started {
					line.MoveTo(r.X+float32(x)*cw+cw/2, tops[x])
					started = true
				} else {
					line.LineTo(r.X+float32(x)*cw+cw/2, tops[x])
				}
			}
			if started {
				pt.StrokePath(&line, 1, colors[len(colors)-1].Alpha(0.3))
			}
			for x := cols - 1; x >= 0; x-- {
				if !has[x] {
					continue
				}
				cx := r.X + float32(x)*cw + cw/2
				pt.Fill(ui.Rect{X: cx - 5, Y: tops[x] - 5, W: 10, H: 10}, colors[len(colors)-1].Alpha(0.16), 5)
				pt.Fill(ui.Rect{X: cx - 2.5, Y: tops[x] - 2.5, W: 5, H: 5}, colors[len(colors)-1], 2.5)
				break
			}
			if len(labels) > 0 {
				for i, l := range labels {
					x := r.X + 2 + (r.W-20)*float32(i)/float32(len(labels)-1)
					if i == len(labels)-1 {
						x = r.X + r.W - 24
					}
					pt.Text(x, r.Y+r.H-13, l, 10, p.muted)
				}
			}
		})
	})
}

func (a *app) donut(c *ui.Context, segs []donutSeg, center, sub string, size float32) ui.Element {
	p := a.pal
	var total float64
	for _, s := range segs {
		total += s.value
	}
	return ui.Box(c).Size(size, size).Draw(func(pt *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		radius := r.W/2 - 12
		thick := float32(13)
		if total <= 0 {
			total = 1
		}
		start := -90.0
		for _, s := range segs {
			sweep := s.value / total * 360
			if sweep <= 0 {
				continue
			}
			steps := max(2, int(sweep/3))
			path := &ui.Path{}
			for i := 0; i <= steps; i++ {
				ang := (start + sweep*float64(i)/float64(steps)) * math.Pi / 180
				x := cx + radius*float32(math.Cos(ang))
				y := cy + radius*float32(math.Sin(ang))
				if i == 0 {
					path.MoveTo(x, y)
				} else {
					path.LineTo(x, y)
				}
			}
			pt.StrokePath(path, thick, s.color)
			start += sweep
		}
		if center != "" {
			w := float32(utf8.RuneCountInString(center)) * 11
			pt.Text(cx-w, cy-16, center, 22, p.text)
		}
		if sub != "" {
			w := float32(utf8.RuneCountInString(sub)) * 4
			pt.Text(cx-w, cy+12, sub, 10, p.muted)
		}
	})
}

func (a *app) sectionLabel(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(10.5).Bold().LetterSpacing(0.6).TextColor(a.pal.muted).
		Padding(14, 10, 4)
}

func (a *app) navItem(c *ui.Context, id, label string, ic *ui.SVG, color ui.Color, value string) {
	p := a.pal
	selected := a.page == id
	row := ui.ButtonBase(c).Height(30).Padding(0, 8).Gap(8).Radius(7).AlignItems(ui.Center).
		Justify(ui.Start).Cursor(ui.CursorPointer).Label(label)
	switch {
	case selected:
		row.Background(p.accent)
	case row.Hovered():
		row.Background(p.hover)
	}
	row.Children(func() {
		if selected {
			ui.Box(c).Size(20, 20).Radius(6).Background(ui.RGBA(255, 255, 255, 0.22)).Center().Children(func() {
				ui.Icon(c, ic).FontSize(12).TextColor(ui.Hex("#FFFFFF"))
			})
		} else {
			a.iconTile(c, ic, color, 20)
		}
		txt := ui.Text(c, label).FontSize(12.5).SingleLine()
		if selected {
			txt.Bold().TextColor(ui.Hex("#FFFFFF"))
		} else {
			txt.TextColor(p.text)
		}
		ui.Spacer(c)
		if value != "" {
			v := ui.Text(c, value).FontSize(10.5).SingleLine()
			if selected {
				v.TextColor(ui.RGBA(255, 255, 255, 0.8))
			} else {
				v.TextColor(p.muted)
			}
		}
	})
	if row.Clicked() && a.page != id {
		a.page = id
		a.win.Invalidate()
	}
}

func (a *app) legend(c *ui.Context, items ...legendItem) {
	ui.Row(c).Gap(10).Wrap().Children(func() {
		for _, it := range items {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).Background(it.color)
				ui.Text(c, it.label).FontSize(11).TextColor(a.pal.muted)
			})
		}
	})
}

func (a *app) empty(c *ui.Context, text string) {
	ui.Column(c).Fill().Center().Gap(6).Children(func() {
		ui.Icon(c, iconSearch).FontSize(22).TextColor(a.pal.muted.Alpha(0.6))
		ui.Text(c, text).FontSize(12).TextColor(a.pal.muted)
	})
}

func (a *app) keyValue(c *ui.Context, label, value string) {
	p := a.pal
	ui.Row(c).Padding(7, 0).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(p.muted).SingleLine()
		ui.Spacer(c)
		ui.Text(c, value).FontSize(12).TextColor(p.text).SingleLine()
	})
}

func (a *app) rangeControl(c *ui.Context) {
	ui.Segmented(c, &a.rangeIdx, "1m", "5m", "15m", "1h").Label("Range")
}

func (a *app) iconButton(c *ui.Context, ic *ui.SVG, tip string, fn func()) {
	p := a.pal
	btn := ui.ButtonBase(c).Size(30, 30).Radius(8).Center().Cursor(ui.CursorPointer).Tooltip(tip)
	if btn.Hovered() {
		btn.Background(p.hover)
	}
	btn.Children(func() {
		ui.Icon(c, ic).FontSize(15).TextColor(p.muted)
	})
	if btn.Clicked() {
		fn()
	}
}

// chartCover is the fraction of the chosen range the history fills, so a
// chart of the last hour is nearly empty until an hour of samples exist.
// It never drops below a sliver: a chart of a freshly started app still
// shows something rather than a blank box.
func (a *app) chartCover(n int) float64 {
	expected := a.rangeSeconds() / max(int(a.interval.Load()), 1)
	if expected < 1 {
		expected = 1
	}
	cover := float64(n) / float64(expected)
	if cover > 1 {
		cover = 1
	}
	if cover < 0.15 {
		cover = 0.15
	}
	return cover
}

// rangeTag names the window the charts show, so choosing a range changes
// something on every chart, even before enough samples exist to fill it.
func (a *app) rangeTag() string {
	switch a.rangeIdx {
	case 0:
		return "1m"
	case 1:
		return "5m"
	case 2:
		return "15m"
	default:
		return "1h"
	}
}
