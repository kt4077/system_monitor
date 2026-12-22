package mindmap

import "github.com/egoist/mygo/ui"

// The connectors a map can be drawn with: the shapes the mind map apps offer,
// straight or dashed.
const (
	LinkCurve = iota
	LinkCurveDashed
	LinkElbow
	LinkElbowDashed
	LinkStraight
	LinkStraightDashed
)

// linkCount is how many there are.
func linkCount() int { return 6 }

// linkDashed tells whether a connector is drawn in pieces.
func linkDashed(i int) bool {
	return i == LinkCurveDashed || i == LinkElbowDashed || i == LinkStraightDashed
}

// links are the names of the menu, in its order.
func linkNames() []string {
	return []string{
		T("Link Curve"),
		T("Link Curve Dashed"),
		T("Link Elbow"),
		T("Link Elbow Dashed"),
		T("Link Straight"),
		T("Link Straight Dashed"),
	}
}

// addLink puts the line from a parent's right edge to a child's left edge in
// the path, in the shape chosen.
func addLink(path *ui.Path, style int, x0, y0, x1, y1 float32, m metrics) {
	mid := (x0 + x1) / 2
	switch style {
	case LinkElbow, LinkElbowDashed:
		dy := y1 - y0
		if dy > -1 && dy < 1 {
			path.MoveTo(x0, y0)
			path.LineTo(x1, y1)
			return
		}
		sign := float32(1)
		if dy < 0 {
			sign = -1
		}
		// A small round at each corner, as the mind map apps draw theirs.
		r := 8 * m.font / 10
		if half := float32(absFloat(dy)) / 2; r > half {
			r = half
		}
		if gap := (x1 - x0) / 2; r > gap/2 {
			r = gap / 2
		}
		path.MoveTo(x0, y0)
		path.LineTo(mid-r, y0)
		path.QuadTo(mid, y0, mid, y0+sign*r)
		path.LineTo(mid, y1-sign*r)
		path.QuadTo(mid, y1, mid+r, y1)
		path.LineTo(x1, y1)
	case LinkStraight, LinkStraightDashed:
		path.MoveTo(x0, y0)
		path.LineTo(x1, y1)
	default:
		path.MoveTo(x0, y0)
		path.CubeTo(mid, y0, mid, y1, x1, y1)
	}
}

// addDash makes a path dashed, in pieces that keep their size as the map
// zooms.
func addDash(path *ui.Path, style int, m metrics) {
	if !linkDashed(style) {
		return
	}
	path.Dash(0, 4.5*m.font/10, 3.5*m.font/10)
}

func absFloat(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}
