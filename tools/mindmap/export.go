package mindmap

import (
	"bytes"
	"fmt"
	"html"
	"image"
	"image/jpeg"
	stdpng "image/png"
	"strings"

	"github.com/egoist/mygo/ui"
)

// The formats a map leaves the app in.
const (
	FormatSVG = iota
	FormatPNG
	FormatJPEG
	FormatHTML
	FormatOutline
)

// formatCount is how many there are.
func formatCount() int { return 5 }

// export builds the file for a format: its bytes, and the name to suggest.
func (t *Tool) export(format int) ([]byte, string, error) {
	switch format {
	case FormatSVG:
		return t.svg(), t.base() + ".svg", nil
	case FormatPNG:
		data, err := t.picture(false)
		return data, t.base() + ".png", err
	case FormatJPEG:
		data, err := t.picture(true)
		return data, t.base() + ".jpg", err
	case FormatHTML:
		return t.htmlPage(), t.base() + ".html", nil
	case FormatOutline:
		return t.outline(), t.base() + ".md", nil
	}
	return nil, "", fmt.Errorf("%s", T("Err Format"))
}

// picture draws the map into a window of its own, at its full size whatever
// the page shows, and takes the pixels: the same code that draws it on the
// page draws it there, so the picture matches.
func (t *Tool) picture(asJPEG bool) ([]byte, error) {
	if t.env.Render == nil {
		return nil, fmt.Errorf("%s", T("Err No Render"))
	}
	root := cloneTree(t.rootNode())
	if root == nil {
		return nil, fmt.Errorf("%s", T("Err Parse"))
	}
	// Twice the points, so the text is drawn at the screen's own
	// resolution rather than at one pixel a point; a map already large at
	// one stays there, since the tiles are windows of their own.
	zoom, decided := float32(2), false
	png, err := t.env.Render(
		func() (float32, float32) { return t.picW, t.picH },
		func(c *ui.Context, ox, oy float32) {
			if !decided {
				if m := layout(c, root, 1); m.width > 2400 || m.height > 2400 {
					zoom = 1
				}
				decided = true
			}
			m := layout(c, root, zoom)
			t.picW, t.picH = m.width+2*pad, m.height+2*pad
			ui.Box(c).Absolute().Left(-ox).Top(-oy).
				Width(t.picW).Height(t.picH).Children(func() {
				t.paintMap(c, t.env, root, m, pad)
			})
		},
	)
	if err != nil {
		return nil, err
	}
	img, err := stdpng.Decode(bytes.NewReader(png))
	if err != nil {
		return nil, err
	}
	sub := img.(interface {
		SubImage(image.Rectangle) image.Image
	}).SubImage(inkBounds(img))
	if !asJPEG {
		var buf bytes.Buffer
		if err := stdpng.Encode(&buf, sub); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, sub, &jpeg.Options{Quality: 92}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// inkBounds is the part of the image that is not its background colour: the
// window is larger than the map, which only fills its top left corner.
func inkBounds(img image.Image) image.Rectangle {
	b := img.Bounds()
	bgR, bgG, bgB, _ := img.At(b.Min.X, b.Min.Y).RGBA()
	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, b.Min.X, b.Min.Y
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if absDiff(int(r), int(bgR)) > 0x101 || absDiff(int(g), int(bgG)) > 0x101 ||
				absDiff(int(bl), int(bgB)) > 0x101 {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		return b
	}
	return image.Rect(minX, minY, maxX+1, maxY+1)
}

func absDiff(a, b int) int {
	if a > b {
		return a - b
	}
	return b - a
}

// rootNode is the tree, read under the lock.
func (t *Tool) rootNode() *node {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.root
}

// htmlPage is the map as a page that opens anywhere, the vector image inline
// so that the file needs nothing else.
func (t *Tool) htmlPage() []byte {
	var b strings.Builder
	title := t.base()
	b.WriteString("<!DOCTYPE html>\n<html>\n<head>\n<meta charset=\"utf-8\">\n")
	fmt.Fprintf(&b, "<title>%s</title>\n", html.EscapeString(title))
	// Not a flex container: a flex item does not shrink below the width of
	// the picture it holds, so a large map ran off the page.
	b.WriteString("<style>html,body{margin:0;background:" + svgBg + "}" +
		"body{padding:24px;box-sizing:border-box}" +
		"svg{display:block;max-width:100%;height:auto;margin:0 auto}</style>\n")
	b.WriteString("</head>\n<body>\n")
	b.Write(t.svg())
	b.WriteString("\n</body>\n</html>\n")
	return []byte(b.String())
}

// outline is the tree as a markdown list, the text of the map without the
// map: something to paste into a document.
func (t *Tool) outline() []byte {
	t.mu.Lock()
	root := t.root
	t.mu.Unlock()
	if root == nil {
		return nil
	}
	var b strings.Builder
	var walk func(n *node, depth int)
	walk = func(n *node, depth int) {
		if strings.TrimSpace(n.text) != "" {
			b.WriteString(strings.Repeat("  ", depth))
			b.WriteString("- ")
			b.WriteString(n.text)
			b.WriteString("\n")
			depth++
		}
		for _, c := range n.children {
			walk(c, depth)
		}
	}
	walk(root, 0)
	return []byte(b.String())
}
