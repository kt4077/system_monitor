package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strconv"
	"strings"
)

// mosaicRects reads the spec of a mask: "host" is the sidebar's foot, where
// the machine name and model sit — the one thing a screenshot of this app
// must not carry. Rectangles are "x,y,w,h" separated by ';': whole numbers
// are pixels, fractions with a point are shares of the image's width and
// height, so that the same spec masks a 1x and a 2x capture alike.
func mosaicRects(spec string, w, h int) []image.Rectangle {
	var out []image.Rectangle
	for _, part := range strings.Split(spec, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if part == "host" {
			out = append(out, image.Rect(
				int(float64(w)*0.01), int(float64(h)*0.935),
				int(float64(w)*0.15), h))
			continue
		}
		f := strings.Split(part, ",")
		if len(f) != 4 {
			continue
		}
		frac := strings.Contains(part, ".")
		v := [4]float64{}
		ok := true
		for i := range f {
			n, err := strconv.ParseFloat(strings.TrimSpace(f[i]), 64)
			if err != nil {
				ok = false
				break
			}
			v[i] = n
		}
		if !ok {
			continue
		}
		var r image.Rectangle
		if frac {
			r = image.Rect(
				int(v[0]*float64(w)), int(v[1]*float64(h)),
				int((v[0]+v[2])*float64(w)), int((v[1]+v[3])*float64(h)))
		} else {
			r = image.Rect(int(v[0]), int(v[1]), int(v[0]+v[2]), int(v[1]+v[3]))
		}
		if r.Dx() > 0 && r.Dy() > 0 {
			out = append(out, r)
		}
	}
	return out
}

// mosaicImage pixelates the rectangles of an image: every block of side
// block takes the average colour of the pixels it covers, so the text under
// it cannot be read while the page still looks like a page.
func mosaicImage(img image.Image, rects []image.Rectangle, block int) *image.NRGBA {
	b := img.Bounds()
	out := image.NewNRGBA(b)
	draw.Draw(out, b, img, b.Min, draw.Src)
	if block < 2 {
		block = 2
	}
	for _, r := range rects {
		r = r.Intersect(b)
		for y := r.Min.Y; y < r.Max.Y; y += block {
			for x := r.Min.X; x < r.Max.X; x += block {
				x1, y1 := x+block, y+block
				if x1 > r.Max.X {
					x1 = r.Max.X
				}
				if y1 > r.Max.Y {
					y1 = r.Max.Y
				}
				var sr, sg, sb, n int
				for yy := y; yy < y1; yy++ {
					for xx := x; xx < x1; xx++ {
						c := out.NRGBAAt(xx, yy)
						sr += int(c.R)
						sg += int(c.G)
						sb += int(c.B)
						n++
					}
				}
				avg := [4]uint8{uint8(sr / n), uint8(sg / n), uint8(sb / n), 255}
				for yy := y; yy < y1; yy++ {
					for xx := x; xx < x1; xx++ {
						out.SetNRGBA(xx, yy, color.NRGBA{R: avg[0], G: avg[1], B: avg[2], A: 255})
					}
				}
			}
		}
	}
	return out
}

// applyMosaic takes a PNG and the spec of what to mask, and returns the PNG
// with those rectangles pixelated.
func applyMosaic(pngData []byte, spec string) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	rects := mosaicRects(spec, b.Dx(), b.Dy())
	if len(rects) == 0 {
		return nil, errors.New("mosaic: no rectangle in " + strconv.Quote(spec))
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, mosaicImage(img, rects, 8)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
