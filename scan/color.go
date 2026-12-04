package scan

import (
	"image"
	"math"
	"slices"
)

// ArtBox is the art area of a reference image, without the icon column.
// The color match uses it.
var ArtBox = image.Rect(80, 24, 288, 200)

// ColorMap is an affine color transform: out_c = M[c][0]*r + M[c][1]*g +
// M[c][2]*b + M[c][3].
type ColorMap [3][4]float64

// Identity is the color map that changes nothing.
var Identity = ColorMap{{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}}

// FitColor fits the color map that takes the card colors to the reference
// colors in a box, with least squares. Both images have the reference size.
// It fits twice and leaves out the 10% worst pixels the second time, for
// example a scratch or a mark that the reference does not have.
func FitColor(card, ref *RGB, refAlpha *Gray, box image.Rectangle) ColorMap {
	var idx []int
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if refAlpha.Pix[y*ref.W+x] > 0.99 {
				idx = append(idx, y*ref.W+x)
			}
		}
	}
	m := solveColor(card, ref, idx)
	res := make([]float64, len(idx))
	for k, i := range idx {
		res[k] = colorErr(m, card, ref, i)
	}
	cut := quantile(res, 0.9)
	keep := idx[:0:0]
	for k, i := range idx {
		if res[k] <= cut {
			keep = append(keep, i)
		}
	}
	return solveColor(card, ref, keep)
}

func colorErr(m ColorMap, card, ref *RGB, i int) float64 {
	p := card.Pix[3*i : 3*i+3]
	var e float64
	for c := range 3 {
		v := m[c][0]*float64(p[0]) + m[c][1]*float64(p[1]) + m[c][2]*float64(p[2]) + m[c][3]
		d := v - float64(ref.Pix[3*i+c])
		e += d * d
	}
	return e
}

func quantile(v []float64, q float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := slices.Clone(v)
	slices.Sort(s)
	return s[min(int(q*float64(len(s))), len(s)-1)]
}

// solveColor solves the normal equations of the least squares fit.
func solveColor(card, ref *RGB, idx []int) ColorMap {
	if len(idx) < 16 {
		return Identity
	}
	var ata [4][4]float64
	var atb [4][3]float64
	for _, i := range idx {
		x := [4]float64{
			float64(card.Pix[3*i]),
			float64(card.Pix[3*i+1]),
			float64(card.Pix[3*i+2]),
			1,
		}
		for a := range 4 {
			for b := range 4 {
				ata[a][b] += x[a] * x[b]
			}
			for c := range 3 {
				atb[a][c] += x[a] * float64(ref.Pix[3*i+c])
			}
		}
	}
	// A small ridge keeps the fit near the identity when a box has few
	// colors.
	const ridge = 1e-3
	n := float64(len(idx))
	var m ColorMap
	for c := range 3 {
		var a [4][5]float64
		for r := range 4 {
			for k := range 4 {
				a[r][k] = ata[r][k]
			}
			a[r][4] = atb[r][c]
			if r < 3 {
				a[r][r] += ridge * n
				a[r][4] += ridge * n * Identity[c][r]
			}
		}
		sol, ok := gauss(a)
		if !ok {
			return Identity
		}
		m[c] = sol
	}
	return m
}

// gauss solves a 4 x 4 linear system with partial pivots.
func gauss(a [4][5]float64) ([4]float64, bool) {
	for col := range 4 {
		p := col
		for r := col + 1; r < 4; r++ {
			if math.Abs(a[r][col]) > math.Abs(a[p][col]) {
				p = r
			}
		}
		if math.Abs(a[p][col]) < 1e-12 {
			return [4]float64{}, false
		}
		a[col], a[p] = a[p], a[col]
		for r := range 4 {
			if r == col {
				continue
			}
			f := a[r][col] / a[col][col]
			for k := col; k < 5; k++ {
				a[r][k] -= f * a[col][k]
			}
		}
	}
	var x [4]float64
	for r := range 4 {
		x[r] = a[r][4] / a[r][r]
	}
	return x, true
}

// Apply returns the image with the color map.
func (m ColorMap) Apply(img *RGB) *RGB {
	out := NewRGB(img.W, img.H)
	for i := 0; i < len(img.Pix); i += 3 {
		r, g, b := float64(img.Pix[i]), float64(img.Pix[i+1]), float64(img.Pix[i+2])
		for c := range 3 {
			v := m[c][0]*r + m[c][1]*g + m[c][2]*b + m[c][3]
			out.Pix[i+c] = float32(min(max(v, 0), 1))
		}
	}
	return out
}

// MeanAbsDiff is the mean absolute difference of two images of the same
// size in a box, from 0 to 1. The report uses it to show the color match.
func MeanAbsDiff(a, b *RGB, box image.Rectangle) float64 {
	var sum float64
	n := 0
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			i := 3 * (y*a.W + x)
			for c := range 3 {
				sum += math.Abs(float64(a.Pix[i+c] - b.Pix[i+c]))
				n++
			}
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}
