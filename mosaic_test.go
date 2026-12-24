package main

import (
	"image"
	"image/color"
	"testing"
)

// TestMosaicMakesBlocksUniform checks the mask: every block of the rectangle
// turns one colour, and what is outside the rectangle is left alone.
func TestMosaicMakesBlocksUniform(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			if (x+y)%2 == 0 {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
			}
		}
	}
	out := mosaicImage(img, []image.Rectangle{image.Rect(0, 0, 32, 32)}, 8)
	// Inside: each 8x8 block is one colour, the average of a checkerboard.
	for by := 0; by < 32; by += 8 {
		for bx := 0; bx < 32; bx += 8 {
			want := out.NRGBAAt(bx, by)
			for y := by; y < by+8; y++ {
				for x := bx; x < bx+8; x++ {
					if out.NRGBAAt(x, y) != want {
						t.Fatalf("block at %d,%d is not uniform", bx, by)
					}
				}
			}
		}
	}
	// Outside: the checkerboard is untouched.
	if out.NRGBAAt(40, 40).R == out.NRGBAAt(41, 40).R {
		t.Fatal("the mask leaked outside its rectangle")
	}
}

// TestMosaicRects checks the two specs: the named corner and x,y,w,h.
func TestMosaicRects(t *testing.T) {
	rs := mosaicRects("host", 1280, 840)
	if len(rs) != 1 {
		t.Fatalf("host = %v", rs)
	}
	r := rs[0]
	if r.Min.X != 12 || r.Min.Y != 785 || r.Max.X != 192 || r.Max.Y != 840 {
		t.Fatalf("host rect = %v", r)
	}
	// The same spec on a 2x capture covers the same share of it.
	r2 := mosaicRects("host", 2560, 1680)[0]
	if r2.Min.X != 25 || r2.Min.Y != 1570 || r2.Max.X != 384 || r2.Max.Y != 1680 {
		t.Fatalf("host rect at 2x = %v", r2)
	}
	rs = mosaicRects("10,20,30,40; 1,2,3,4", 100, 100)
	if len(rs) != 2 || rs[0] != image.Rect(10, 20, 40, 60) || rs[1] != image.Rect(1, 2, 4, 6) {
		t.Fatalf("rects = %v", rs)
	}
	rs = mosaicRects("0.1,0.2,0.3,0.4", 200, 100)
	if len(rs) != 1 || rs[0] != image.Rect(20, 20, 80, 60) {
		t.Fatalf("fraction rect = %v", rs)
	}
	if len(mosaicRects("nonsense", 100, 100)) != 0 {
		t.Fatal("nonsense parsed into a rectangle")
	}
}
