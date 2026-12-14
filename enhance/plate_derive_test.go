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

func TestFitLine(t *testing.T) {
	var ss []plateSample
	for l := 40.0; l <= 200; l += 8 {
		c := [3]float64{10 + 0.5*l, 200 - l/2, 90}
		for range 5 {
			ss = append(ss, plateSample{l: l, c: c})
		}
		// A stray pixel in each bin must not move the line.
		ss = append(ss, plateSample{l: l, c: [3]float64{255, 0, 255}})
	}
	f := fitLine(ss)
	got := f.at(100)
	want := [3]float64{60, 150, 90}
	for k := range 3 {
		if d := got[k] - want[k]; d > 0.5 || d < -0.5 {
			t.Errorf("channel %d: %.2f, want %.2f", k, got[k], want[k])
		}
	}
	var one []plateSample
	for range 6 {
		one = append(one, plateSample{l: 80, c: [3]float64{1, 2, 3}})
	}
	if flat := fitLine(one); flat.at(10) != [3]float64{1, 2, 3} {
		t.Errorf("flat %v", flat.at(10))
	}
}
