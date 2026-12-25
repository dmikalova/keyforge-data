package cardartoverlay

import (
	"image"
	"math"
	"path/filepath"
	"strconv"
	"strings"
)

// affine maps one color channel: v' = A*v + B.
type affine struct{ A, B float64 }

// toneFit maps each channel of a part to the Master Vault print.
type toneFit [3]affine

// mvTone is the fit of the printed parts to the Master Vault prints: one
// for the gems, one for the ribbons of each house, and one for all the
// ribbons, for a house with no Master Vault card in the references.
type mvTone struct {
	gem, ribbon toneFit
	house       map[string]toneFit
	// gemAt keeps the gem slopes with the offsets of one place. The gems of
	// each place differ in tint.
	gemAt map[int]toneFit
}

// minSamples is the least number of Master Vault pixels for a fit.
const minSamples = 500

// minGemSamples is the least number of gem pixels for the fit of one place:
// only Fertility Chant prints a gem at place 4.
const minGemSamples = 150

// fitSums are the least-squares sums of one channel.
type fitSums struct{ n, x, y, xx, xy float64 }

func (s *fitSums) add(x, y float64) {
	s.n++
	s.x += x
	s.y += y
	s.xx += x * x
	s.xy += x * y
}

// fit is the least-squares line through the samples. The slope stays in
// 0.6 to 1.4, so a few odd pixels cannot flip a channel.
func (s fitSums) fit() affine {
	d := s.n*s.xx - s.x*s.x
	if s.n == 0 || d == 0 {
		return affine{A: 1}
	}
	a := math.Max(0.6, math.Min(1.4, (s.n*s.xy-s.x*s.y)/d))
	return affine{A: a, B: (s.y - a*s.x) / s.n}
}

type channelSums [3]fitSums

// offsets keeps the slopes of all the ribbons and moves each channel so its
// mean meets the print. One house has too narrow a color range for a
// slope of its own: the texture noise pushes it to the limits.
func (c channelSums) offsets(all toneFit) toneFit {
	var out toneFit
	for i, s := range c {
		out[i] = affine{A: all[i].A, B: (s.y - all[i].A*s.x) / s.n}
	}
	return out
}

func (c channelSums) fit() toneFit {
	return toneFit{c[0].fit(), c[1].fit(), c[2].fit()}
}

// fitTone fits the gems and the ribbons of l to the printed Æmber of each
// reference card with a Master Vault image. A sample is one Master Vault
// pixel that the part covers whole.
func (r *Run) fitTone(l Layers) (mvTone, error) {
	var gem, ribbon channelSums
	var gemAt [Places + 1]channelSums
	house := map[string]*channelSums{}
	for _, ref := range r.Src.Refs {
		f, ok := r.Src.MV[ref.Card]
		n := count(ref.At, Printed)
		if !ok || n == 0 {
			continue
		}
		mv, err := loadImage(filepath.Join(r.Src.MVDir, f))
		if err != nil {
			return mvTone{}, err
		}
		if house[ref.House] == nil {
			house[ref.House] = &channelSums{}
		}
		for k := 1; k <= min(n, Places); k++ {
			for _, s := range placeSamples(l, mv, ref.House, k) {
				for i := range 3 {
					if s.gem {
						gem[i].add(s.ours[i], s.mv[i])
						gemAt[k][i].add(s.ours[i], s.mv[i])
						continue
					}
					ribbon[i].add(s.ours[i], s.mv[i])
					house[ref.House][i].add(s.ours[i], s.mv[i])
				}
			}
		}
	}
	t := mvTone{
		gem:    gem.fit(),
		ribbon: ribbon.fit(),
		house:  map[string]toneFit{},
		gemAt:  map[int]toneFit{},
	}
	for k, s := range gemAt {
		if s[0].n >= minGemSamples {
			t.gemAt[k] = s.offsets(t.gem)
		}
	}
	for h, s := range house {
		if s[0].n >= minSamples {
			t.house[h] = s.offsets(t.ribbon)
		}
	}
	return t, nil
}

// toneSample is one Master Vault pixel of a part: our color and the print.
type toneSample struct {
	ours, mv [3]float64
	gem      bool
}

// minToneCorr is the least correlation of our luma and the print luma at a
// place that the fit uses.
const minToneCorr = 0.6

// lumaCorr is the Pearson correlation of our luma and the print luma.
func lumaCorr(ss []toneSample) float64 {
	luma := func(c [3]float64) float64 { return 0.299*c[0] + 0.587*c[1] + 0.114*c[2] }
	var n, sx, sy, sxx, syy, sxy float64
	for _, s := range ss {
		x, y := luma(s.ours), luma(s.mv)
		n++
		sx += x
		sy += y
		sxx += x * x
		syy += y * y
		sxy += x * y
	}
	d := math.Sqrt((n*sxx - sx*sx) * (n*syy - sy*sy))
	if n < 2 || d == 0 {
		return 0
	}
	return (n*sxy - sx*sy) / d
}

// placeSamples are the samples of the printed Æmber of house h at place k
// of a Master Vault image, or none if the image does not show it there.
func placeSamples(l Layers, mv *image.NRGBA, h string, k int) []toneSample {
	rib, ok1 := l[RibbonLayer(h, k)]
	g, ok2 := l[GemLayer(k)]
	if !ok1 || !ok2 {
		return nil
	}
	var out []toneSample
	sampleCell(
		mv,
		bake(RibbonLayer(h, k), rib),
		bake(GemLayer(k), g),
		k,
		func(c [3]float64, inGem bool, m [3]float64) {
			out = append(out, toneSample{c, m, inGem})
		},
	)
	// A scan can show printed Æmber that the Master Vault image does not
	// (Primordial Vault): use a place only where the print matches.
	if lumaCorr(out) < minToneCorr {
		return nil
	}
	return out
}

// spritePerMV is the cell px a Master Vault px.
const spritePerMV = scale / mvPerPage

// sampleCell calls f with each Master Vault pixel of place k that the
// ribbon or the gem covers whole: the mean color of the part there, whether
// it is the gem, and the Master Vault color.
func sampleCell(mv, rib, gem *image.NRGBA, k int, f func(c [3]float64, inGem bool, m [3]float64)) {
	o := CellOrigin(k)
	x0, y0 := (o.X+pageShiftX)*mvPerPage, o.Y*mvPerPage
	half := int(spritePerMV / 2)
	for my := int(math.Ceil(y0)); float64(my+1) < y0+cellPH*mvPerPage; my++ {
		for mx := int(math.Ceil(x0)); float64(mx+1) < x0+cellPW*mvPerPage; mx++ {
			u := int((float64(mx) + 0.5 - x0) * spritePerMV)
			v := int((float64(my) + 0.5 - y0) * spritePerMV)
			var sum [3]float64
			gemPx, n := 0, 0
			whole := true
			for dy := -half; dy < half && whole; dy++ {
				for dx := -half; dx < half; dx++ {
					g := gem.NRGBAAt(u+dx, v+dy)
					c := g
					if g.A < 250 {
						c = rib.NRGBAAt(u+dx, v+dy)
					} else {
						gemPx++
					}
					// A pixel at the edge of the gem mixes the gem and the
					// ribbon on the print: leave it out.
					if c.A < 250 || (g.A > 0 && g.A < 250) {
						whole = false
						break
					}
					sum[0] += float64(c.R)
					sum[1] += float64(c.G)
					sum[2] += float64(c.B)
					n++
				}
			}
			if !whole || (gemPx > 0 && gemPx < n) {
				continue
			}
			p := mv.NRGBAAt(mx, my)
			f(
				[3]float64{sum[0] / float64(n), sum[1] / float64(n), sum[2] / float64(n)},
				gemPx == n,
				[3]float64{float64(p.R), float64(p.G), float64(p.B)},
			)
		}
	}
}

// apply maps the colors of m with the fit, in place.
func (t toneFit) apply(m *image.NRGBA) *image.NRGBA {
	for i := 0; i < len(m.Pix); i += 4 {
		for c := range 3 {
			m.Pix[i+c] = clamp8(t[c].A*float64(m.Pix[i+c]) + t[c].B)
		}
	}
	return m
}

// toneLayer maps a published layer to the Master Vault print: a ribbon or a
// gem with its fit, any other layer with the scan tone.
func (t mvTone) toneLayer(name string, m *image.NRGBA) *image.NRGBA {
	switch {
	case strings.HasPrefix(name, "gem-"):
		k, _ := strconv.Atoi(strings.TrimPrefix(name, "gem-"))
		if f, ok := t.gemAt[k]; ok {
			return f.apply(m)
		}
		return t.gem.apply(m)
	case strings.HasPrefix(name, "ribbon-"):
		h := strings.TrimPrefix(name[:strings.LastIndex(name, "-")], "ribbon-")
		if f, ok := t.house[h]; ok {
			return f.apply(m)
		}
		return t.ribbon.apply(m)
	}
	return tone(m)
}
