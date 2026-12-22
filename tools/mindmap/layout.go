package mindmap

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// metrics is the geometry of one map, in points, at one zoom step.
type metrics struct {
	font     float32
	padX     float32 // inside a node, left and right
	padY     float32 // inside a node, top and bottom
	hGap     float32 // between a parent and its children
	vGap     float32 // between siblings
	maxText  float32
	width    float32 // of the whole map
	height   float32
	radius   float32
	linkWide float32
}

func scale(zoom float32) metrics {
	return metrics{
		font:     10 * zoom,
		padX:     13 * zoom,
		padY:     7 * zoom,
		hGap:     30 * zoom,
		vGap:     10 * zoom,
		maxText:  260 * zoom,
		radius:   7 * zoom,
		linkWide: 1.3 * zoom,
	}
}

// layout places the visible part of the tree, growing to the right: every
// node sits at the left of its depth's column, centred on the rows its
// subtree takes.
func layout(c *ui.Context, root *node, zoom float32) metrics {
	m := scale(zoom)
	m.measure(c, root)
	m.place(root, 0, 0)
	m.width, m.height = extent(root)
	return m
}

// measure sizes a node by its text and the height its subtree needs.
func (m metrics) measure(c *ui.Context, n *node) {
	// The lines are broken here, so that the page and every export show the
	// same ones: a node is as wide as its widest line.
	n.lines = wrapText(n.text, m.maxText, m.font)
	w := float32(0)
	for _, line := range n.lines {
		if lw := textWidth(line, m.font); lw > w {
			w = lw
		}
	}
	n.w = w + 2*m.padX
	if n.w < 36*m.font/9.5 {
		n.w = 36 * m.font / 9.5
	}
	// A folded node carries a count beside its text.
	if n.collapsed && len(n.children) > 0 {
		n.w += 26 * m.font / 9.5
	}
	n.h = lineHeight(m.font)*float32(len(n.lines)) + 2*m.padY

	kids := n.visibleChildren()
	if len(kids) == 0 {
		n.subH = n.h
		return
	}
	total := float32(0)
	for _, k := range kids {
		m.measure(c, k)
		total += k.subH
	}
	total += m.vGap * float32(len(kids)-1)
	if total < n.h {
		total = n.h
	}
	n.subH = total
}

// place puts a node at x, top of its subtree, and its children to its right.
func (m metrics) place(n *node, x, top float32) {
	n.x = x
	n.y = top + (n.subH-n.h)/2
	kids := n.visibleChildren()
	if len(kids) == 0 {
		return
	}
	total := float32(0)
	for _, k := range kids {
		total += k.subH
	}
	total += m.vGap * float32(len(kids)-1)
	y := top + (n.subH-total)/2
	for _, k := range kids {
		m.place(k, x+n.w+m.hGap, y)
		y += k.subH + m.vGap
	}
}

// extent is the size of the map, from the root's top left corner.
func extent(root *node) (float32, float32) {
	var w, h float32
	walkVisible(root, func(n *node) {
		if n.x+n.w > w {
			w = n.x + n.w
		}
		if n.y+n.h > h {
			h = n.y + n.h
		}
	})
	return w, h
}

// walkVisible calls fn for every node that shows.
func walkVisible(root *node, fn func(n *node)) {
	fn(root)
	for _, k := range root.visibleChildren() {
		walkVisible(k, fn)
	}
}

// depth is how far a node is from the root.
func depth(n *node) int {
	d := 0
	for p := n.parent; p != nil; p = p.parent {
		d++
	}
	return d
}

// cloneTree copies the tree, folds and all, so that an export can lay it out
// without moving the nodes the page is drawing.
func cloneTree(n *node) *node {
	if n == nil {
		return nil
	}
	out := &node{text: n.text, collapsed: n.collapsed, lines: n.lines}
	for _, c := range n.children {
		cp := cloneTree(c)
		cp.parent = out
		out.children = append(out.children, cp)
	}
	return out
}

// lineHeightFactor is how tall a line is, as a multiple of the font size,
// as Element.LineHeight takes it.
const lineHeightFactor = 1.35

// lineHeight is how tall a line of text is, in points.
func lineHeight(font float32) float32 { return font * lineHeightFactor }

// wrapText breaks text into lines that fit width, by how wide its runes are:
// a CJK rune takes a font's square, a Latin one about half. A space is where
// a Latin line prefers to break; a line of CJK breaks anywhere.
func wrapText(s string, width, font float32) []string {
	if s == "" {
		return []string{""}
	}
	if textWidth(s, font) <= width {
		return []string{s}
	}
	limits := []rune(s)
	var lines []string
	var cur []rune
	var curW float32
	breakAt := -1 // the last space in cur
	for _, r := range limits {
		rw := runeWidth(r, font)
		if curW+rw > width && len(cur) > 0 {
			if breakAt > 0 {
				lines = append(lines, strings.TrimSpace(string(cur[:breakAt])))
				cur = append([]rune{}, cur[breakAt+1:]...)
			} else {
				lines = append(lines, string(cur))
				cur = cur[:0]
			}
			curW = textWidth(string(cur), font)
			breakAt = -1
			for i, c := range cur {
				if c == ' ' {
					breakAt = i
				}
			}
		}
		cur = append(cur, r)
		curW += rw
		if r == ' ' || r == '-' || r == '/' {
			breakAt = len(cur) - 1
		}
	}
	if len(cur) > 0 {
		lines = append(lines, strings.TrimSpace(string(cur)))
	}
	return lines
}

// textWidth is how wide text is, by the rune widths.
func textWidth(s string, font float32) float32 {
	var w float32
	for _, r := range s {
		w += runeWidth(r, font)
	}
	return w
}

// runeWidth is an estimate of a rune's width: a wide one (CJK, fullwidth) is
// the font's size, a narrow one a bit over half.
func runeWidth(r rune, font float32) float32 {
	if r == ' ' {
		return font * 0.30
	}
	if r < 0x1100 {
		return font * 0.55
	}
	if r >= 0xFF00 && r <= 0xFFEF {
		return font
	}
	switch {
	case r >= 0x1100 && r <= 0x115F, // Hangul Jamo
		r >= 0x2E80 && r <= 0xA4CF,   // CJK radicals to Yi
		r >= 0xAC00 && r <= 0xD7A3,   // Hangul syllables
		r >= 0xF900 && r <= 0xFAFF,   // CJK compatibility
		r >= 0xFE30 && r <= 0xFE4F,   // CJK compatibility forms
		r >= 0x1F300 && r <= 0x1FAFF: // emoji
		return font
	}
	return font * 0.55
}
