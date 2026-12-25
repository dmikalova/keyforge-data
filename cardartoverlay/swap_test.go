package cardartoverlay

import (
	"image"
	"image/color"
	"testing"
)

// square is a layer of LogoBox with an opaque square of side s px at the
// top left.
func square(s int) *image.NRGBA {
	w := LogoBox.Dx() * swapPx
	m := image.NewNRGBA(image.Rect(0, 0, w, w))
	for y := range s {
		for x := range s {
			m.SetNRGBA(x, y, color.NRGBA{200, 100, 50, 255})
		}
	}
	return m
}

func TestSwapLayers(t *testing.T) {
	r := &Run{Src: &Source{Cuts: map[string]Poly{
		"logo-dis":     {{0, 0}, {10, 0}, {10, 10}, {0, 10}},
		"art-artifact": {{20, 20}, {96, 20}, {96, 96}, {20, 96}},
	}}}
	layers := map[string]*image.NRGBA{
		"logo-dis":            square(40),
		"logo-mars":           square(40),
		"plate-creature-dis":  square(120),
		"plate-artifact-dis":  square(120),
		"plate-creature-mars": square(120),
		"border-creature":     square(8),
	}
	greys := map[string]*image.NRGBA{"creature": square(120), "artifact": square(120)}
	out := r.swapLayers(layers, greys)
	for _, name := range []string{
		"swap-creature-dis", "swapmask-creature-dis",
		"swap-artifact-dis-mars", "swapmask-artifact-dis-mars",
		"swap-creature-mars", "swapmask-creature-mars",
		"swap-creature-none", "swap-artifact-none-dis",
	} {
		if out[name] == nil {
			t.Errorf("no layer %s", name)
		}
	}
	if out["swap-artifact-mars-dis"] != nil {
		t.Error("a swap with no artifact plate of mars")
	}

	m := out["swapmask-creature-dis"]
	// Page px (5, 5) is in the old logo cut: delete it, in the border.
	if c := m.NRGBAAt(5*swapPx, 5*swapPx); c.R != 255 || c.G != 0 || c.B != 128+64+32 {
		t.Errorf("logo px = %v", c)
	}
	if c := m.NRGBAAt(1, 1); c.G != 255 {
		t.Errorf("border px = %v", c)
	}
	// A creature has no art window: every px is art.
	if c := m.NRGBAAt(50*swapPx, 50*swapPx); c.R != 0 || c.B != 128+64 {
		t.Errorf("art px = %v", c)
	}
	// A houseless print has no logo to delete.
	h := out["swapmask-creature-none"]
	for i := 0; i < len(h.Pix); i += 4 {
		if h.Pix[i] != 0 {
			t.Fatalf("houseless px %d deleted", i/4)
		}
	}
	if out["logo-none"] != nil || out["plate-creature-none"] != nil {
		t.Error("a houseless layer of its own")
	}
	a := out["swapmask-artifact-dis-mars"]
	if c := a.NRGBAAt(15*swapPx, 15*swapPx); c.B&128 != 0 {
		t.Errorf("px out of the art window = %v", c)
	}
}

func TestSwapKey(t *testing.T) {
	if k := SwapKey("creature", "dis", "mars"); k != "creature-dis" {
		t.Error(k)
	}
	if k := SwapKey("upgrade", "dis", "mars"); k != "upgrade-dis-mars" {
		t.Error(k)
	}
}

func TestLosslessRoundTrip(t *testing.T) {
	m := square(4)
	m.SetNRGBA(1, 1, color.NRGBA{201, 37, 99, 3})
	p := t.TempDir() + "/m.webp"
	if err := writeLossless(p, m); err != nil {
		t.Fatal(err)
	}
	got, err := loadImage(p)
	if err != nil {
		t.Fatal(err)
	}
	if c := got.NRGBAAt(1, 1); c != (color.NRGBA{201, 37, 99, 3}) {
		t.Errorf("faint px = %v", c)
	}
}
