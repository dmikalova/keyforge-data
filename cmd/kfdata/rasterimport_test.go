package main

import (
	"image"
	"testing"

	"github.com/dmikalova/keyforge-data/scan"
)

// TestDarkRim checks that the rim darkens the edge of a plate and keeps the
// middle.
func TestDarkRim(t *testing.T) {
	const w, h = 40, 40
	mask := scan.NewGray(w, h)
	for y := range h {
		for x := range w {
			if x >= 5 && x < 35 && y >= 5 && y < 35 {
				mask.Pix[y*w+x] = 1
			}
		}
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	darkRim(img, mask)
	mid, edge := img.Pix[4*(20*w+20)], img.Pix[4*(20*w+5)]
	if mid != 200 {
		t.Errorf("middle = %d, want 200", mid)
	}
	if edge >= 120 {
		t.Errorf("edge = %d, want a dark rim", edge)
	}
	if a := img.Pix[4*(20*w+20)+3]; a != 200 {
		t.Errorf("alpha = %d, want 200", a)
	}
}
