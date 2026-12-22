package mindmap

import (
	"strings"
	"testing"
)

// TestSVGCarriesTheMap checks the exported file holds the whole map, folded
// nodes included as a count.
func TestSVGCarriesTheMap(t *testing.T) {
	root := parse("# 标题\n## 子项\n- 叶子\n")
	root.x, root.y, root.w, root.h = 0, 0, 80, 20
	child := root.children[0]
	child.x, child.y, child.w, child.h = 106, 0, 70, 20
	if len(child.children) > 0 {
		leaf := child.children[0]
		leaf.x, leaf.y, leaf.w, leaf.h = 202, 0, 60, 20
	}

	tool := New()
	tool.root = root
	tool.m = metrics{font: 9.5, padX: 10, padY: 5.5, hGap: 26, vGap: 8, radius: 6, linkWide: 1.3}
	tool.m.width, tool.m.height = extent(root)

	out := string(tool.svg())
	for _, want := range []string{"<svg", "标题", "子项", "<path", "<rect"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "</svg>") {
		t.Fatal("not closed")
	}
	// The exported colours are the chosen palette's.
	tool.palette = 1 // rainbow
	out = string(tool.svg())
	if !strings.Contains(out, "#3b82f6") {
		t.Fatalf("the palette's blue is missing:\n%s", out)
	}
}

// TestSVGCountsFolded makes a folded node say how much it hides.
func TestSVGCountsFolded(t *testing.T) {
	root := parse("# 标题\n## 子项\n- 叶子\n")
	root.children[0].collapsed = true
	tool := New()
	tool.root = root
	tool.m = metrics{font: 9.5, padX: 10, padY: 5.5, radius: 6, linkWide: 1.3}
	// 子项 hides 叶子: one node.
	if out := string(tool.svg()); !strings.Contains(out, "+1") {
		t.Fatalf("folded count missing:\n%s", out)
	}
}

// TestLinkShapes checks the four shapes the menu offers reach both the page
// and the exported vector.
func TestLinkShapes(t *testing.T) {
	root := parse("# 标题\n## 子项\n")
	root.x, root.y, root.w, root.h = 0, 0, 80, 20
	child := root.children[0]
	child.x, child.y, child.w, child.h = 106, 40, 70, 20

	tool := New()
	tool.root = root
	tool.m = metrics{font: 10, padX: 13, padY: 7, radius: 7, linkWide: 1.3}
	tool.m.width, tool.m.height = extent(root)

	cases := []struct {
		style int
		want  string
		dash  bool
	}{
		{LinkCurve, "C", false},
		{LinkCurveDashed, "C", true},
		{LinkElbow, "Q", false},
		{LinkElbowDashed, "Q", true},
		{LinkStraight, " L", false},
		{LinkStraightDashed, " L", true},
	}
	for _, c := range cases {
		tool.link = c.style
		out := string(tool.svg())
		if !strings.Contains(out, c.want) {
			t.Errorf("style %d: no %q in the path", c.style, c.want)
		}
		hasDash := strings.Contains(out, "stroke-dasharray")
		if hasDash != c.dash {
			t.Errorf("style %d: dashed %v, want %v", c.style, hasDash, c.dash)
		}
	}
}
