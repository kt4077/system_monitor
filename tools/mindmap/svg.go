package mindmap

import (
	"fmt"
	"html"
	"strings"

	"github.com/egoist/mygo/ui"
)

// The colours of an exported map: a file is read on paper or a white page,
// whatever the app's theme is.
const (
	svgBg     = "#ffffff"
	svgText   = "#1d1d1f"
	svgMuted  = "#86868b"
	svgBorder = "#d8d8dd"
	svgAccent = "#2f6fed"
	svgFont   = "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'Helvetica Neue', sans-serif"
)

// svg draws the map as a standalone vector image: the same layout the page
// shows, without the page.
func (t *Tool) svg() []byte {
	t.mu.Lock()
	root, m := t.root, t.m
	pal := t.palette
	t.mu.Unlock()
	colors := hues(t.env.Theme, pal)
	if root == nil {
		return nil
	}

	w, h := m.width+2*pad, m.height+2*pad
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f">`,
		w, h, w, h)
	fmt.Fprintf(&b, "\n<rect width=\"100%%\" height=\"100%%\" fill=\"%s\"/>", svgBg)

	// Links first, so the nodes sit on top of them.
	b.WriteString("\n<g fill=\"none\" stroke-width=\"1.3\">")
	style := t.Link()
	walkVisible(root, func(n *node) {
		for _, k := range n.visibleChildren() {
			hue := hex(branchHue(colors, root, k))
			dash := ""
			if linkDashed(style) {
				dash = fmt.Sprintf(" stroke-dasharray=\"%.1f %.1f\"", 4.5*m.font/10, 3.5*m.font/10)
			}
			fmt.Fprintf(&b, "\n<path d=\"%s\" stroke=\"%s\" stroke-opacity=\"0.55\"%s/>",
				linkPath(style, pad+n.x+n.w, pad+n.y+n.h/2, pad+k.x, pad+k.y+k.h/2, m), hue, dash)
		}
	})
	b.WriteString("\n</g>")

	b.WriteString("\n<g>")
	walkVisible(root, func(n *node) {
		hue := hex(branchHue(colors, root, n))
		text := svgText
		if n == root {
			text = "#ffffff"
		}
		fmt.Fprintf(&b, "\n<rect x=\"%.1f\" y=\"%.1f\" width=\"%.1f\" height=\"%.1f\" rx=\"%.1f\" fill=\"%s\" fill-opacity=\"%s\" stroke=\"%s\" stroke-opacity=\"0.55\"/>",
			pad+n.x, pad+n.y, n.w, n.h, m.radius, hue, map[bool]string{true: "1", false: "0.12"}[n == root], hue)
		// One <tspan> a line, as the page breaks them.
		fmt.Fprintf(&b,
			"\n<text x=\"%.1f\" font-family=\"%s\" font-size=\"%.1f\" fill=\"%s\" dominant-baseline=\"middle\">",
			pad+n.x+m.padX, svgFont, m.font, text)
		lh := lineHeight(m.font)
		lines := n.lines
		if len(lines) == 0 {
			lines = []string{n.text}
		}
		for i, line := range lines {
			y := pad + n.y + m.padY + lh*(float32(i)+0.5)
			label := html.EscapeString(line)
			if i == len(lines)-1 && n.collapsed && len(n.children) > 0 {
				label += fmt.Sprintf("  <tspan fill=\"%s\">+%d</tspan>", svgMuted, n.foldCount())
			}
			fmt.Fprintf(&b, "\n<tspan x=\"%.1f\" y=\"%.1f\">%s</tspan>", pad+n.x+m.padX, y, label)
		}
		b.WriteString("</text>")
	})
	b.WriteString("\n</g>\n</svg>\n")
	return []byte(b.String())
}

// linkPath is a connector as SVG's path data, in the shape chosen.
func linkPath(style int, x0, y0, x1, y1 float32, m metrics) string {
	var b strings.Builder
	mid := (x0 + x1) / 2
	switch style {
	case LinkElbow, LinkElbowDashed:
		if y0 == y1 {
			fmt.Fprintf(&b, "M%.1f %.1f L%.1f %.1f", x0, y0, x1, y1)
			return b.String()
		}
		sign := float32(1)
		if y1 < y0 {
			sign = -1
		}
		r := 8 * m.font / 10
		if half := absFloat(y1-y0) / 2; r > half {
			r = half
		}
		if gap := (x1 - x0) / 2; r > gap/2 {
			r = gap / 2
		}
		fmt.Fprintf(&b, "M%.1f %.1f L%.1f %.1f Q%.1f %.1f %.1f %.1f L%.1f %.1f Q%.1f %.1f %.1f %.1f L%.1f %.1f",
			x0, y0, mid-r, y0, mid, y0, mid, y0+sign*r,
			mid, y1-sign*r, mid, y1, mid+r, y1, x1, y1)
	case LinkStraight, LinkStraightDashed:
		fmt.Fprintf(&b, "M%.1f %.1f L%.1f %.1f", x0, y0, x1, y1)
	default:
		fmt.Fprintf(&b, "M%.1f %.1f C%.1f %.1f %.1f %.1f %.1f %.1f",
			x0, y0, mid, y0, mid, y1, x1, y1)
	}
	return b.String()
}

// hex is a colour as an SVG attribute writes it.
func hex(c ui.Color) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
