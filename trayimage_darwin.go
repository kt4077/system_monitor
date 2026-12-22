//go:build darwin

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"sync"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

type trayCol struct{ value, label string }

var trayFaces struct {
	once         sync.Once
	value, label font.Face
}

func loadTrayFaces() {
	trayFaces.once.Do(func() {
		f, err := opentype.Parse(gomono.TTF)
		if err != nil {
			return
		}
		trayFaces.value, _ = opentype.NewFace(f, &opentype.FaceOptions{Size: 20, DPI: 72, Hinting: font.HintingFull})
		trayFaces.label, _ = opentype.NewFace(f, &opentype.FaceOptions{Size: 13, DPI: 72, Hinting: font.HintingFull})
	})
}

func (a *app) trayColumns() []trayCol {
	s := a.snap
	var cols []trayCol
	for _, m := range a.settings.TrayMetrics {
		switch m {
		case "cpu":
			cols = append(cols, trayCol{pct(s.CPU.Total) + "%", "CPU"})
		case "memory":
			cols = append(cols, trayCol{pct(float64(s.Mem.Used)/float64(max(s.Mem.Total, 1))*100) + "%", "MEM"})
		case "gpu":
			cols = append(cols, trayCol{pct(s.GPU.Util) + "%", "GPU"})
		case "disk":
			if len(s.Disk.Volumes) > 0 {
				v := s.Disk.Volumes[0]
				cols = append(cols, trayCol{pct(float64(v.Total-v.Free)/float64(max(v.Total, 1))*100) + "%", "SSD"})
			}
		case "battery":
			if s.Battery.Present {
				cols = append(cols, trayCol{pct(s.Battery.Percent) + "%", "BAT"})
			}
		case "network":
			cols = append(cols, trayCol{strings.TrimSuffix(compactRate(s.Net.UpBps), "/s"), "UP"},
				trayCol{strings.TrimSuffix(compactRate(s.Net.DownBps), "/s"), "DOWN"})
		}
	}
	return cols
}

// trayImage draws the selected metrics as two-line columns, as the menu bar
// apps do: the value above its label, upload and download side by side.
func (a *app) trayImage() []byte {
	loadTrayFaces()
	if trayFaces.value == nil {
		return nil
	}
	cols := a.trayColumns()
	if len(cols) == 0 {
		return nil
	}
	var key strings.Builder
	for _, c := range cols {
		key.WriteString(c.value)
		key.WriteByte(0)
		key.WriteString(c.label)
		key.WriteByte(0)
	}
	if key.String() == a.trayImgKey && len(a.trayImg) > 0 {
		return a.trayImg
	}
	measure := func(f font.Face, s string) int { return int(font.MeasureString(f, s).Ceil()) }
	const (
		pad    = 8
		logoW  = 20
		gap    = 12
		sepGap = 9
		// The menu bar draws the image at 18 points: 36 pixels on a Retina
		// display, so the image is drawn at exactly that size and no scaling
		// thins the glyphs.
		height = 36
	)
	widths := make([]int, len(cols))
	total := pad*2 + logoW + gap
	for i, c := range cols {
		w := measure(trayFaces.value, c.value)
		if lw := measure(trayFaces.label, c.label); lw > w {
			w = lw
		}
		widths[i] = w
		total += w
		if i > 0 {
			total += sepGap*2 + 1
		}
	}
	white := image.NewUniform(color.White)
	img := image.NewRGBA(image.Rect(0, 0, total, height))
	logoRect := image.Rect(pad, (height-logoW)/2, pad+logoW, (height-logoW)/2+logoW)
	if logo, err := png.Decode(bytes.NewReader(trayPNG)); err == nil {
		dst := image.NewRGBA(image.Rect(0, 0, logoW, logoW))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), logo, logo.Bounds(), xdraw.Src, nil)
		// The mark is drawn as a template, so only its alpha counts: paint it
		// white and let the menu bar show it as it is.
		draw.DrawMask(img, logoRect, white, image.Point{}, dst, dst.Bounds().Min, draw.Over)
	}
	x := pad + logoW + gap
	for i, c := range cols {
		if i > 0 {
			x += sepGap
			for y := 7; y < height-7; y++ {
				img.SetRGBA(x, y, color.RGBA{110, 110, 110, 110})
			}
			x += 1 + sepGap
		}
		vw := measure(trayFaces.value, c.value)
		vd := font.Drawer{Dst: img, Src: white, Face: trayFaces.value, Dot: fixed.P(x+(widths[i]-vw)/2, 17)}
		vd.DrawString(c.value)
		lw := measure(trayFaces.label, c.label)
		ld := font.Drawer{Dst: img, Src: white, Face: trayFaces.label, Dot: fixed.P(x+(widths[i]-lw)/2, 33)}
		ld.DrawString(c.label)
		x += widths[i]
	}
	// The menu bar scales the image down to 18 points, which thins the glyph
	// strokes and leaves them grey instead of the white they are drawn in.
	// Push every channel up by the same factor: RGBA is premultiplied, so
	// raising the alpha alone would tint the thin strokes instead.
	for i := range img.Pix {
		if v := uint32(img.Pix[i]) * 7 / 5; v > 255 {
			img.Pix[i] = 255
		} else {
			img.Pix[i] = uint8(v)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	a.trayImgKey = key.String()
	a.trayImg = buf.Bytes()
	return a.trayImg
}

func trayImagePNG(a *app) []byte { return a.trayImage() }
