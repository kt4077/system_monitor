package mindmap

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	stdpng "image/png"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestExports checks each format carries the map: the vector, the page that
// wraps it, and the outline's indentation.
func TestExports(t *testing.T) {
	root := parse("# 标题\n## 子项\n- 叶子\n")
	root.x, root.y, root.w, root.h = 0, 0, 80, 20
	root.children[0].x, root.children[0].y, root.children[0].w, root.children[0].h = 106, 0, 70, 20

	tool := New()
	tool.root = root
	tool.m = metrics{font: 9.5, padX: 10, padY: 5.5, radius: 6, linkWide: 1.3}
	tool.m.width, tool.m.height = extent(root)

	for _, f := range []int{FormatSVG, FormatHTML, FormatOutline} {
		data, name, err := tool.export(f)
		if err != nil {
			t.Fatalf("format %d: %v", f, err)
		}
		if len(data) == 0 || name == "" {
			t.Fatalf("format %d gave %d bytes, name %q", f, len(data), name)
		}
	}

	html, _, _ := tool.export(FormatHTML)
	if !strings.Contains(string(html), "<!DOCTYPE html>") || !strings.Contains(string(html), "<svg") {
		t.Fatalf("html is not a page with the map:\n%s", html)
	}

	md, name, _ := tool.export(FormatOutline)
	if !strings.HasSuffix(name, ".md") {
		t.Fatalf("outline name = %q", name)
	}
	want := "- 标题\n  - 子项\n    - 叶子\n"
	if string(md) != want {
		t.Fatalf("outline =\n%q\nwant\n%q", md, want)
	}
}

// TestPictureCrops checks the picture export keeps only the ink: the window
// it renders into is larger than the map.
func TestPictureCrops(t *testing.T) {
	tool := New()
	tool.root = parse("# 标题\n- 一\n")

	// A white 200x100 canvas with a blue square at 10,10 to 60x40.
	tool.env.Render = func(size func() (float32, float32),
		draw func(c *ui.Context, ox, oy float32)) ([]byte, error) {
		img := image.NewRGBA(image.Rect(0, 0, 200, 100))
		for i := range img.Pix {
			img.Pix[i] = 0xff
		}
		for y := 10; y < 50; y++ {
			for x := 10; x < 70; x++ {
				img.Set(x, y, color.RGBA{0x3b, 0x82, 0xf6, 0xff})
			}
		}
		var buf bytes.Buffer
		if err := stdpng.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes(), nil
	}

	data, name, err := tool.export(FormatPNG)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(name, ".png") {
		t.Fatalf("name = %q", name)
	}
	cfg, err := stdpng.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 60 || cfg.Height != 40 {
		t.Fatalf("cropped to %dx%d, want 60x40", cfg.Width, cfg.Height)
	}

	jpg, name, err := tool.export(FormatJPEG)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(name, ".jpg") || len(jpg) < 100 {
		t.Fatalf("jpeg: name %q, %d bytes", name, len(jpg))
	}
	cfg, err = jpeg.DecodeConfig(bytes.NewReader(jpg))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 60 || cfg.Height != 40 {
		t.Fatalf("jpeg is %dx%d, want 60x40", cfg.Width, cfg.Height)
	}
}

// TestZoomKeepsThePoint checks the wheel's zoom: the point under the pointer
// stays under it, so the map grows around the cursor.
func TestZoomKeepsThePoint(t *testing.T) {
	tool := New()
	tool.pan.X, tool.pan.Y = slack, slack
	tool.zoom = 1

	// The top left corner of the map is at view 0: it stays there.
	tool.zoomAt(0, 0, 2)
	if tool.zoom != 2 || tool.pan.X != slack || tool.pan.Y != slack {
		t.Fatalf("zoom %v pan %v,%v", tool.zoom, tool.pan.X, tool.pan.Y)
	}

	// A point 100 to the right, growing by a quarter: the map point under
	// it moves from slack+100 to slack+125, so the view keeps it at 100.
	tool.zoomAt(100, 50, 2.5)
	if tool.zoom != 2.5 {
		t.Fatalf("zoom = %v", tool.zoom)
	}
	wantX := float32(slack + 25)
	if tool.pan.X != wantX {
		t.Fatalf("pan.X = %v, want %v", tool.pan.X, wantX)
	}

	// The limits hold.
	tool.zoomAt(0, 0, 100)
	if tool.zoom != 2.5 {
		t.Fatalf("zoom = %v, want 2.5", tool.zoom)
	}
	tool.zoomAt(0, 0, 0.01)
	if tool.zoom != 0.4 {
		t.Fatalf("zoom = %v, want 0.4", tool.zoom)
	}
}

// TestWheelInput checks that the wheel and a pinch are taken, and that a
// trackpad's small moves zoom less than a wheel's notch.
func TestWheelInput(t *testing.T) {
	tool := New()
	tool.zoom = 1
	tool.pan.X, tool.pan.Y = slack, slack

	if !tool.onInput(ui.InputEvent{Kind: ui.InputScroll, DY: -1, Precise: false}) {
		t.Fatal("the wheel was left to the scroll container")
	}
	wheeled := tool.zoom
	if wheeled <= 1 {
		t.Fatalf("a notch up zooms in, got %v", wheeled)
	}

	tool.zoom = 1
	tool.onInput(ui.InputEvent{Kind: ui.InputScroll, DY: -1, Precise: true})
	if tool.zoom >= wheeled {
		t.Fatalf("a trackpad pixel zooms less than a notch: %v vs %v", tool.zoom, wheeled)
	}

	tool.zoom = 1
	if !tool.onInput(ui.InputEvent{Kind: ui.InputZoom, Scale: 1.5}) {
		t.Fatal("the pinch was left")
	}
	if tool.zoom != 1.5 {
		t.Fatalf("pinch zoom = %v", tool.zoom)
	}
}

// TestFormatRoundTrips checks that a chosen format survives the menu: the
// widget's name is rebuilt from the index, so the two never disagree.
func TestFormatRoundTrips(t *testing.T) {
	tool := New()
	for i := 0; i < formatCount(); i++ {
		tool.SetFormat(i)
		if tool.Format() != i {
			t.Fatalf("SetFormat(%d) read %d", i, tool.Format())
		}
	}
	// Out of range lands on the first, not on nothing.
	tool.SetFormat(99)
	if tool.Format() != 0 {
		t.Fatalf("SetFormat(99) = %d", tool.Format())
	}
}
