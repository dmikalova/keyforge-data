package cardartoverlay

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"slices"
	"strings"
)

// The gems of the print-and-play pages sit a little off the Master Vault
// prints below place 1: the Master Vault column leans right. fitGemShift
// finds, for each place, the shift of the gem layer that matches the
// printed gems of the Master Vault images best.

// gemShift is a shift in Master Vault px and a scale about the gem center.
type gemShift struct{ X, Y, K float64 }

const (
	// maxShift is the largest shift that the fit tries, in Master Vault px.
	maxShift = 1.5
	// shiftStep is the step of the shifts that the fit tries.
	shiftStep = 1.0 / 6
	// minScale, maxScale and scaleStep are the gem scales that the fit tries.
	minScale, maxScale, scaleStep = 0.9, 1.04, 0.01
	// minShiftCorr is the least correlation of a gem and a print that counts.
	minShiftCorr = 0.8
)

// fitGemShift returns the shift of the gem of each place, 1 to Places. A
// place with no Master Vault print takes the shift of the place above it.
func (r *Run) fitGemShift(l Layers) ([Places]gemShift, error) {
	found := map[int][]gemShift{}
	for _, ref := range r.Src.Refs {
		f, ok := r.Src.MV[ref.Card]
		n := leadingPrinted(ref.At)
		if !ok || n == 0 {
			continue
		}
		mv, err := loadImage(filepath.Join(r.Src.MVDir, f))
		if err != nil {
			return [Places]gemShift{}, err
		}
		for k := 1; k <= n; k++ {
			g, ok := l[GemLayer(k)]
			if !ok {
				continue
			}
			if s, c := bestShift(mv, bake(GemLayer(k), g), k); c >= minShiftCorr {
				found[k] = append(found[k], s)
			}
		}
	}
	var out [Places]gemShift
	for k := 1; k <= Places; k++ {
		out[k-1].K = 1
		switch s := found[k]; {
		case len(s) > 0:
			out[k-1] = medianShift(s)
		case k > 1:
			out[k-1] = out[k-2]
		}
	}
	return out, nil
}

// leadingPrinted is the number of printed Æmber from place 1 down. The
// Master Vault image shows them at their own places only when no house
// icon comes first.
func leadingPrinted(at []string) int {
	n := 0
	for n < len(at) && at[n] == Printed {
		n++
	}
	return n
}

// bestShift tries each shift of the gem g at place k on the Master Vault
// image and returns the one with the best luma correlation.
func bestShift(mv, g *image.NRGBA, k int) (gemShift, float64) {
	o := CellOrigin(k)
	x0, y0 := (o.X+pageShiftX)*mvPerPage, o.Y*mvPerPage
	type px struct{ u, v, luma float64 }
	var pts []px
	var cu, cv float64
	// Sample the opaque gem every half Master Vault px.
	step := int(spritePerMV / 2)
	for v := 0; v < cellH; v += step {
		for u := 0; u < cellW; u += step {
			c := g.NRGBAAt(u, v)
			if c.A < 250 {
				continue
			}
			pts = append(
				pts,
				px{float64(u), float64(v), luma(float64(c.R), float64(c.G), float64(c.B))},
			)
			cu += float64(u)
			cv += float64(v)
		}
	}
	if len(pts) < 2 {
		return gemShift{K: 1}, -2
	}
	cu /= float64(len(pts))
	cv /= float64(len(pts))
	corrAt := func(s gemShift) float64 {
		var n, sx, sy, sxx, syy, sxy float64
		for _, p := range pts {
			u := cu + (p.u-cu)*s.K
			v := cv + (p.v-cv)*s.K
			m := bilinear(mv, x0+u/spritePerMV+s.X, y0+v/spritePerMV+s.Y)
			y := luma(m[0], m[1], m[2])
			n++
			sx += p.luma
			sy += y
			sxx += p.luma * p.luma
			syy += y * y
			sxy += p.luma * y
		}
		d := math.Sqrt((n*sxx - sx*sx) * (n*syy - sy*sy))
		if d == 0 {
			return -2
		}
		return (n*sxy - sx*sy) / d
	}
	best, bestC := gemShift{K: 1}, -2.0
	try := func(s gemShift) {
		if c := corrAt(s); c > bestC {
			best, bestC = s, c
		}
	}
	// Find the shift at full size first, then the scale and a fine shift
	// around it.
	steps := int(maxShift / shiftStep)
	for iy := -steps; iy <= steps; iy++ {
		for ix := -steps; ix <= steps; ix++ {
			try(gemShift{float64(ix) * shiftStep, float64(iy) * shiftStep, 1})
		}
	}
	at := best
	for k := minScale; k <= maxScale+1e-9; k += scaleStep {
		for iy := -2; iy <= 2; iy++ {
			for ix := -2; ix <= 2; ix++ {
				try(gemShift{at.X + float64(ix)*shiftStep/2, at.Y + float64(iy)*shiftStep/2, k})
			}
		}
	}
	return best, bestC
}

func luma(r, g, b float64) float64 { return 0.299*r + 0.587*g + 0.114*b }

func medianShift(s []gemShift) gemShift {
	med := func(f func(gemShift) float64) float64 {
		v := make([]float64, len(s))
		for i, x := range s {
			v[i] = f(x)
		}
		slices.Sort(v)
		return v[len(v)/2]
	}
	return gemShift{
		med(func(g gemShift) float64 { return g.X }),
		med(func(g gemShift) float64 { return g.Y }),
		med(func(g gemShift) float64 { return g.K }),
	}
}

// shiftLayer scales the cell image m by s.K about the center of its opaque
// pixels and moves it by s, in Master Vault px.
func shiftLayer(m *image.NRGBA, s gemShift) *image.NRGBA {
	b := m.Bounds()
	var cu, cv, n float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if m.NRGBAAt(x, y).A >= 250 {
				cu += float64(x) + 0.5
				cv += float64(y) + 0.5
				n++
			}
		}
	}
	if n == 0 {
		return m
	}
	cu /= n
	cv /= n
	dx, dy := s.X*spritePerMV, s.Y*spritePerMV
	out := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			u := cu + (float64(x)+0.5-dx-cu)/s.K
			v := cv + (float64(y)+0.5-dy-cv)/s.K
			out.SetNRGBA(x, y, samplePremul(m, u, v))
		}
	}
	return out
}

// samplePremul is the bilinear color of m at (u, v), with the colors
// weighted by alpha, so a clear pixel does not darken an edge.
func samplePremul(m *image.NRGBA, u, v float64) color.NRGBA {
	u, v = u-0.5, v-0.5
	x0, y0 := int(math.Floor(u)), int(math.Floor(v))
	fx, fy := u-float64(x0), v-float64(y0)
	var acc [4]float64
	for j := range 2 {
		for i := range 2 {
			w := (1 - math.Abs(float64(i)-fx)) * (1 - math.Abs(float64(j)-fy))
			p := image.Pt(x0+i, y0+j)
			if w == 0 || !p.In(m.Bounds()) {
				continue
			}
			c := m.NRGBAAt(p.X, p.Y)
			a := float64(c.A) * w
			acc[0] += float64(c.R) * a
			acc[1] += float64(c.G) * a
			acc[2] += float64(c.B) * a
			acc[3] += a
		}
	}
	if acc[3] == 0 {
		return color.NRGBA{}
	}
	return color.NRGBA{
		clamp8(acc[0] / acc[3]),
		clamp8(acc[1] / acc[3]),
		clamp8(acc[2] / acc[3]),
		clamp8(acc[3]),
	}
}

// socketGrow is how far past the gem outline the gem art of a plate reaches,
// in cell px.
const socketGrow = 3

// socketMask is the gem art of the plates under gem: the opaque gem grown by
// socketGrow.
func socketMask(gem *image.NRGBA) *image.Alpha {
	b := gem.Bounds()
	out := image.NewAlpha(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if gem.NRGBAAt(x, y).A <= 16 {
				continue
			}
			for dy := -socketGrow; dy <= socketGrow; dy++ {
				for dx := -socketGrow; dx <= socketGrow; dx++ {
					out.SetAlpha(x+dx, y+dy, color.Alpha{255})
				}
			}
		}
	}
	return out
}

// fillSocket paints the gem art that the plate p holds in its socket with
// the colors of the socket rim around it. The gem moved off the gem art of
// the plate, and that art showed at the edge of the moved gem.
func fillSocket(p *image.NRGBA, socket *image.Alpha) *image.NRGBA {
	b := p.Bounds()
	in := func(x, y int) bool { return socket.AlphaAt(x, y).A > 0 }
	out := image.NewNRGBA(b)
	copy(out.Pix, p.Pix)
	var todo []image.Point
	known := make([]bool, b.Dx()*b.Dy())
	at := func(x, y int) int { return (y-b.Min.Y)*b.Dx() + x - b.Min.X }
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			switch {
			case p.NRGBAAt(x, y).A == 0:
			case in(x, y):
				todo = append(todo, image.Pt(x, y))
			default:
				known[at(x, y)] = true
			}
		}
	}
	// Grow the rim inward one ring at a time: each pixel takes the mean of
	// its known neighbors.
	for len(todo) > 0 {
		var next []image.Point
		var done []image.Point
		var colors []color.NRGBA
		for _, q := range todo {
			var acc [3]float64
			n := 0
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					r := q.Add(image.Pt(dx, dy))
					if r.In(b) && known[at(r.X, r.Y)] {
						c := out.NRGBAAt(r.X, r.Y)
						acc[0] += float64(c.R)
						acc[1] += float64(c.G)
						acc[2] += float64(c.B)
						n++
					}
				}
			}
			if n == 0 {
				next = append(next, q)
				continue
			}
			a := out.NRGBAAt(q.X, q.Y).A
			done = append(done, q)
			colors = append(colors, color.NRGBA{
				clamp8(
					acc[0] / float64(n),
				),
				clamp8(acc[1] / float64(n)),
				clamp8(acc[2] / float64(n)),
				a,
			})
		}
		if len(done) == 0 {
			break
		}
		for i, q := range done {
			out.SetNRGBA(q.X, q.Y, colors[i])
			known[at(q.X, q.Y)] = true
		}
		todo = next
	}
	return out
}

// socketLayer reports whether the layer is a plate of place k that holds a
// gem in its socket.
func socketLayer(name string, k int) bool {
	suffix := fmt.Sprintf("-%d", k)
	return strings.HasSuffix(name, suffix) &&
		(strings.HasPrefix(name, "ribbon-") || name == LightningKindLayer("amber", k))
}
