package cardartoverlay

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func TestLeadingPrinted(t *testing.T) {
	for _, tc := range []struct {
		at   []string
		want int
	}{
		{[]string{Printed, Printed, "draw", None, None}, 2},
		{[]string{"house:brobnar", Printed, Printed, None, None}, 0},
		{[]string{Printed, Printed, Printed, Printed, Printed}, 5},
	} {
		if got := leadingPrinted(tc.at); got != tc.want {
			t.Errorf("%v: %d, want %d", tc.at, got, tc.want)
		}
	}
}

func TestMedianShift(t *testing.T) {
	got := medianShift([]gemShift{{1, 0, 0.9}, {0, 2, 1}, {3, 1, 0.95}})
	if got != (gemShift{1, 1, 0.95}) {
		t.Errorf("median %+v", got)
	}
}

// TestShiftLayer checks that a shift of 1 Master Vault px moves a layer by
// spritePerMV cell px, and that a scale keeps the center.
func TestShiftLayer(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	for y := 40; y < 60; y++ {
		for x := 40; x < 60; x++ {
			m.SetNRGBA(x, y, color.NRGBA{255, 0, 0, 255})
		}
	}
	box := func(m *image.NRGBA) (cx, cy, w float64) {
		b := opaqueBox(m)
		return float64(b.Min.X+b.Max.X) / 2, float64(b.Min.Y+b.Max.Y) / 2, float64(b.Dx())
	}

	cx, cy, _ := box(shiftLayer(m, gemShift{1, -1, 1}))
	if math.Abs(cx-50-spritePerMV) > 1 || math.Abs(cy-50+spritePerMV) > 1 {
		t.Errorf("shifted center %v,%v", cx, cy)
	}

	cx, cy, w := box(shiftLayer(m, gemShift{0, 0, 0.5}))
	if math.Abs(cx-50) > 1 || math.Abs(cy-50) > 1 || math.Abs(w-10) > 2 {
		t.Errorf("scaled center %v,%v width %v", cx, cy, w)
	}
}

func TestFillSocket(t *testing.T) {
	rim := color.NRGBA{40, 60, 90, 255}
	gemArt := color.NRGBA{250, 140, 20, 255}
	plate := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	gem := image.NewNRGBA(plate.Bounds())
	for y := range 40 {
		for x := range 40 {
			plate.SetNRGBA(x, y, rim)
			if math.Hypot(float64(x)-19.5, float64(y)-19.5) < 10 {
				plate.SetNRGBA(x, y, gemArt)
				gem.SetNRGBA(x, y, gemArt)
			}
		}
	}
	out := fillSocket(plate, socketMask(gem))
	for _, p := range []image.Point{{20, 20}, {11, 20}, {20, 28}} {
		if c := out.NRGBAAt(p.X, p.Y); c != rim {
			t.Errorf("%v = %v, want the rim %v", p, c, rim)
		}
	}
	if c := out.NRGBAAt(2, 2); c != rim {
		t.Errorf("rim changed: %v", c)
	}
	if !socketLayer("ribbon-dis-3", 3) || !socketLayer("lightning-amber-3", 3) ||
		socketLayer("lightning-capture-3", 3) || socketLayer("ribbon-dis-3", 2) {
		t.Error("socketLayer")
	}
}
