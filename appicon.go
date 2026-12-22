package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"

	"github.com/egoist/mygo/ui"
)

// iconSource shrinks an icon to 64×64 for the lists, averaging premultiplied
// pixels so edges stay clean, and wraps it for ui.Image.
func iconSource(img image.Image) ui.ImageSource {
	if img == nil {
		return nil
	}
	const n = 64
	b := img.Bounds()
	if b.Dx() <= n && b.Dy() <= n {
		return ui.NewBitmap(img)
	}
	dst := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		y0 := b.Min.Y + y*b.Dy()/n
		y1 := b.Min.Y + (y+1)*b.Dy()/n
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < n; x++ {
			x0 := b.Min.X + x*b.Dx()/n
			x1 := b.Min.X + (x+1)*b.Dx()/n
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, bl, a uint64
			var count uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, ca := img.At(sx, sy).RGBA()
					r += uint64(cr) * uint64(ca)
					g += uint64(cg) * uint64(ca)
					bl += uint64(cb) * uint64(ca)
					a += uint64(ca)
					count++
				}
			}
			if a == 0 || count == 0 {
				continue
			}
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8((r / a) >> 8),
				G: uint8((g / a) >> 8),
				B: uint8((bl / a) >> 8),
				A: uint8((a / count) >> 8),
			})
		}
	}
	return ui.NewBitmap(dst)
}

// iconFromFile reads a PNG or SVG icon, as Linux desktop entries name them.
func iconFromFile(path string) ui.ImageSource {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	head := data
	if len(head) > 512 {
		head = head[:512]
	}
	if strings.HasSuffix(strings.ToLower(path), ".svg") || bytes.Contains(head, []byte("<svg")) {
		if svg, err := ui.ParseSVG(data); err == nil {
			return svg
		}
	}
	if img, err := png.Decode(bytes.NewReader(data)); err == nil {
		return iconSource(img)
	}
	if src, err := ui.DecodeImage(data); err == nil {
		return src
	}
	return nil
}

// isBlankIcon reports icons that are fully transparent or a flat white
// template, which some system apps ship in their .icns while the real icon
// lives in Assets.car. The lists show an initial tile instead.
func isBlankIcon(img image.Image) bool {
	if img == nil {
		return true
	}
	b := img.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 {
		return true
	}
	const n = 16
	var maxA, minL, maxL uint32
	minL = 255
	opaque := 0
	for y := 0; y < n; y++ {
		sy := b.Min.Y + y*b.Dy()/n
		for x := 0; x < n; x++ {
			sx := b.Min.X + x*b.Dx()/n
			r, g, bl, a := img.At(sx, sy).RGBA()
			av := uint32(a >> 8)
			if av > maxA {
				maxA = av
			}
			if av < 128 {
				continue
			}
			lum := uint32((uint64(r)*299 + uint64(g)*587 + uint64(bl)*114) / 1000 >> 8)
			if lum < minL {
				minL = lum
			}
			if lum > maxL {
				maxL = lum
			}
			opaque++
		}
	}
	if maxA < 16 {
		return true
	}
	return opaque > 0 && maxL-minL < 10 && minL > 230
}
