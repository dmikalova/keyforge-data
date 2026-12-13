package enhance

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func TestPlateVariant(t *testing.T) {
	for typ, want := range map[string]string{
		"creature": "creature", "action": "creature", "artifact": "artifact", "upgrade": "artifact",
	} {
		if got := PlateVariant(typ); got != want {
			t.Errorf("%s: %s, want %s", typ, got, want)
		}
	}
}

func TestFitLUT(t *testing.T) {
	// The house color is a curve of the grey luma, not a plain hue shift.
	house := func(l float64) [3]float64 { return [3]float64{l * 0.4, 20 + l*l/400, 200 - l/2} }
	var ss []plateSample
	for i := 60; i < 440; i++ {
		l := float64(i) / 2
		ss = append(ss, plateSample{l, house(l)})
	}
	lut := fitLUT(ss)
	if e := lut.errs(ss); e[len(e)*9/10] > 12 {
		t.Errorf("p90 error %.1f", e[len(e)*9/10])
	}
	// An empty bin takes the line between its neighbors.
	if c := lut[lutBin(5)]; c != lut[lutBin(30)] {
		t.Errorf("low bin %v", c)
	}
}

// testPlate is a grey corner with a dark outline and a gradient, and the
// same plate redrawn at 8 x, shifted, on a clear background.
func testPlate(dx, dy float64) (*image.NRGBA, *image.NRGBA) {
	inside := func(u, v float64) (bool, bool) {
		in := u > 20 && v > 18 && u+v < 110
		edge := in && (u < 22 || v < 20 || u+v > 107)
		return in, edge
	}
	shade := func(u, v float64, edge bool) color.NRGBA {
		if edge {
			return color.NRGBA{30, 30, 30, 255}
		}
		g := uint8(120 + u/2 - v/3)
		return color.NRGBA{g, g, g - 10, 255}
	}
	grey := image.NewNRGBA(image.Rect(0, 0, plateCrop, plateCrop))
	for y := range plateCrop {
		for x := range plateCrop {
			c := color.NRGBA{90, 85, 75, 255}
			if in, edge := inside(float64(x)+0.5, float64(y)+0.5); in {
				c = shade(float64(x)+0.5, float64(y)+0.5, edge)
			}
			grey.SetNRGBA(x, y, c)
		}
	}
	const s = 8
	out := image.NewNRGBA(image.Rect(0, 0, plateCrop*s, plateCrop*s))
	for y := range plateCrop * s {
		for x := range plateCrop * s {
			u, v := (float64(x)+0.5)/s-dx, (float64(y)+0.5)/s-dy
			if in, edge := inside(u, v); in {
				out.SetNRGBA(x, y, shade(u, v, edge))
			}
		}
	}
	return grey, out
}

func TestFitPlate(t *testing.T) {
	grey, out := testPlate(1.5, -1)
	if opaque(out) {
		t.Fatal("the reply is opaque")
	}
	f := fitPlate(grey, out)
	// The reply drew the plate 1.5 px right and 1 px up: the fit moves it back.
	if math.Abs(f.X+1.5) > 0.3 || math.Abs(f.Y-1) > 0.3 || math.Abs(f.K-1) > 0.02 || f.Corr < 0.9 {
		t.Errorf("fit %+v", f)
	}
	m := plateLayer(out, f)
	if m.Bounds().Dx() != LogoBox.Dx()*logoScale {
		t.Fatalf("layer %v", m.Bounds())
	}
	if a := m.NRGBAAt(30*logoScale, 30*logoScale).A; a != 255 {
		t.Errorf("plate alpha %d", a)
	}
	if a := m.NRGBAAt(10*logoScale, 10*logoScale).A; a != 0 {
		t.Errorf("border alpha %d", a)
	}
}
