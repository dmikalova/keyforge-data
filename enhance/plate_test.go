package enhance

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestPlateVariant(t *testing.T) {
	for typ, want := range map[string]string{
		"creature": "creature", "action": "creature", "artifact": "artifact", "upgrade": "upgrade",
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
		ss = append(ss, plateSample{l: l, c: house(l)})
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

func TestFitAlign(t *testing.T) {
	_, ref := testPlate(0, 0)
	_, out := testPlate(2, -1.5)
	a := fitAlign(ref, out)
	// The recolor drew the plate 2 px right and 1.5 px up of the grey reply.
	if math.Abs(a.X+2) > 0.3 || math.Abs(a.Y-1.5) > 0.3 || math.Abs(a.K-1) > 0.02 {
		t.Errorf("align %+v", a)
	}
}

func TestPlateTone(t *testing.T) {
	grey, out := testPlate(0, 0)
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2] = out.Pix[i]+30, out.Pix[i+1]+30, out.Pix[i+2]+30
	}
	gain, off := plateTone(grey, out, plateFit{K: 1})
	if math.Abs(gain-1) > 1e-9 || math.Abs(off+30) > 3 {
		t.Errorf("gain %.2f, offset %.1f", gain, off)
	}
}

func TestShapedLike(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 4, 1))
	m.SetNRGBA(0, 0, color.NRGBA{200, 10, 10, 255})
	shape := image.NewNRGBA(m.Bounds())
	shape.SetNRGBA(2, 0, color.NRGBA{A: 128})
	out := shapedLike(m, shape)
	// The pixel that the recolor missed takes the nearest recolored color.
	if c := out.NRGBAAt(2, 0); c != (color.NRGBA{200, 10, 10, 128}) {
		t.Errorf("pixel 2 %v", c)
	}
	if a := out.NRGBAAt(0, 0).A; a != 0 {
		t.Errorf("pixel 0 alpha %d", a)
	}
}

func TestOutlined(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	for y := 10; y < 40; y++ {
		for x := 10; x < 40; x++ {
			c := color.NRGBA{200, 200, 200, 255}
			if x < 12 || y < 12 {
				c = color.NRGBA{20, 20, 20, 255}
			}
			m.SetNRGBA(x, y, c)
		}
	}
	out := outlined(m)
	// The plate grows plateGrow px out, and its outer plateOutline px take
	// the outline color; the box edge is no outer edge.
	if a := out.NRGBAAt(10-plateGrow, 20).A; a != 255 {
		t.Errorf("grown alpha %d", a)
	}
	if c := out.NRGBAAt(10-plateGrow+plateOutline-1, 20); c.R != 20 {
		t.Errorf("outline %v", c)
	}
	if c := out.NRGBAAt(30, 39); c.R != 200 {
		t.Errorf("box edge %v", c)
	}
}

func TestBorderMask(t *testing.T) {
	// A plate band from the top edge to the left edge splits the border
	// (top left) from the art (bottom right).
	m := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	for i := range 10 {
		m.SetNRGBA(9-i, i, color.NRGBA{A: 255})
	}
	in := borderMask(m, 10, 10, 10)
	if !in[0] || in[9*10+9] || in[5*10+4] {
		t.Errorf("top left %v, bottom right %v, plate %v", in[0], in[99], in[54])
	}
	// A plate band that stops short of the box edges leaves a way around its
	// tips: the reach keeps the border on its own side.
	short := image.NewNRGBA(image.Rect(0, 0, 12, 12))
	for i := range 10 {
		short.SetNRGBA(10-i, 1+i, color.NRGBA{A: 255})
	}
	if in := borderMask(short, 12, 12, 10); !in[0] || in[11*12+11] || in[9*12+9] {
		t.Errorf("short band: top left %v, bottom right %v, inner %v", in[0], in[143], in[117])
	}
	if in := borderMask(short, 12, 12, 12); !in[11*12+11] {
		t.Error("short band without reach: the border should reach the art")
	}
}

func TestPlateKeysPickAndBest(t *testing.T) {
	dir := t.TempDir()
	cut := `{"artifact-1":{"Corr":0.9},"artifact-2":{"Corr":0.8},"upgrade-1":{"Corr":0.5},"upgrade-2":{"Corr":0.7}}`
	if err := os.WriteFile(filepath.Join(dir, "cut.json"), []byte(cut), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(dir, "pick.json"),
		[]byte(`{"artifact":"artifact-2"}`),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	got, err := plateKeys(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got["artifact"] != "artifact-2" || got["upgrade"] != "upgrade-2" {
		t.Errorf("keys %v", got)
	}
}
