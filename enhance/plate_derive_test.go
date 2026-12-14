package enhance

import (
	"image"
	"image/color"
	"testing"
)

func TestDerivedPlate(t *testing.T) {
	// A 64 px plate: the plain plate in the left half, the banner in the
	// right half. The house colors the plate red and the banner blue.
	const n = 64
	fill := func(f func(x, y int) color.NRGBA) *image.NRGBA {
		m := image.NewNRGBA(image.Rect(0, 0, n, n))
		for y := range n {
			for x := range n {
				m.SetNRGBA(x, y, f(x, y))
			}
		}
		return m
	}
	grey := func(x, _ int) color.NRGBA {
		v := uint8(90 + x%4*20)
		return color.NRGBA{v, v, v, 255}
	}
	sg := fill(grey)
	c := fill(func(x, y int) color.NRGBA {
		if x < n/2 {
			return grey(x, y)
		}
		return color.NRGBA{}
	})
	src := fill(func(x, y int) color.NRGBA {
		v := grey(x, y).R
		if x < n/2 {
			return color.NRGBA{v, 20, 20, 255}
		}
		return color.NRGBA{20, 20, v, 255}
	})
	csrc := fill(func(x, y int) color.NRGBA {
		v := grey(x, y).R
		return color.NRGBA{v, 20, 20, 255}
	})
	m := derivedPlate(sg, sg, c, src, csrc)
	if p := m.NRGBAAt(n/4, n/2); p.R < 2*p.B {
		t.Errorf("plain plate %v, want red", p)
	}
	if p := m.NRGBAAt(3*n/4, n/2); p.B < 2*p.R {
		t.Errorf("banner %v, want blue", p)
	}
}
