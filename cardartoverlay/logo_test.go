package cardartoverlay

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// testIcon is an opaque icon with a ring and a gradient, so a fit has one
// best place.
func testIcon() *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			r := math.Hypot(float64(x)-31.5, float64(y)-31.5)
			v := uint8(40 + 3*x)
			if r > 18 && r < 26 {
				v = 250
			}
			m.SetNRGBA(x, y, color.NRGBA{v, v / 2, 255 - v, 255})
		}
	}
	return m
}

func TestBestLogo(t *testing.T) {
	icon := testIcon()
	mv := image.NewNRGBA(image.Rect(0, 0, 120, 120))
	draw.Draw(
		mv,
		mv.Bounds(),
		image.NewUniform(color.NRGBA{90, 80, 70, 255}),
		image.Point{},
		draw.Src,
	)
	want := logoFit{14, 11, 50}
	draw.Draw(mv, image.Rect(14, 11, 64, 61), resize(icon, 50, 50), image.Point{}, draw.Over)

	got, c := bestLogo(mv, icon)
	if c < 0.95 || math.Abs(got.X-want.X) > 0.75 || math.Abs(got.Y-want.Y) > 0.75 ||
		math.Abs(got.W-want.W) > 1 {
		t.Errorf("fit %+v (corr %.3f), want %+v", got, c, want)
	}
}

func TestMedianLogo(t *testing.T) {
	got := medianLogo([]logoFit{{1, 9, 50}, {3, 7, 52}, {2, 8, 90}})
	if got != (logoFit{2, 8, 52}) {
		t.Errorf("median %+v", got)
	}
}

func TestDrawLogo(t *testing.T) {
	m := drawLogo(testIcon(), logoFit{10, 12, 40})
	if m.Bounds().Dx() != LogoBox.Dx()*logoScale {
		t.Fatalf("bounds %v", m.Bounds())
	}
	if a := m.NRGBAAt(10*logoScale+1, 12*logoScale+1).A; a != 255 {
		t.Errorf("inside alpha %d", a)
	}
	if a := m.NRGBAAt(10*logoScale-1, 12*logoScale-1).A; a != 0 {
		t.Errorf("outside alpha %d", a)
	}
	if a := m.NRGBAAt(50*logoScale+1, 52*logoScale+1).A; a != 0 {
		t.Errorf("past the end alpha %d", a)
	}
}

// TestLogoFile checks that an overlay logo wins over the house icon, and
// that LogoHouses lists each house once.
func TestLogoFile(t *testing.T) {
	icons, over := t.TempDir(), t.TempDir()
	for _, p := range []string{
		filepath.Join(icons, "mars.png"),
		filepath.Join(icons, "ironyxrebels.png"),
		filepath.Join(over, "ironyxrebels.png"),
	} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := &Source{LogoDir: icons, LogoOverDir: over}
	if got := s.LogoFile("ironyxrebels"); got != filepath.Join(over, "ironyxrebels.png") {
		t.Errorf("LogoFile(ironyxrebels) = %s", got)
	}
	if got := s.LogoFile("mars"); got != filepath.Join(icons, "mars.png") {
		t.Errorf("LogoFile(mars) = %s", got)
	}
	if got := s.LogoHouses(); !slices.Equal(got, []string{"ironyxrebels", "mars"}) {
		t.Errorf("LogoHouses() = %v", got)
	}
}
