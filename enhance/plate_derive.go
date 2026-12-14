package enhance

import (
	"image"
	"slices"
)

// plateFrom is the variant whose house plates color a variant. The Gemini
// recolor of the upgrade plate misses the plate color of the strip for some
// houses, so each upgrade plate takes the colors of the artifact plate of
// its house, which has the same corner and banner.
var plateFrom = map[string]string{"upgrade": "artifact"}

// derivedPlate colors the grey plate g like src, the house plate of the
// grey plate sg. The title banner and the rest (the corner, and on g the
// strip) each take a straight line from the grey luma to the src color: a
// table of luma bins would turn the plate texture into splotches. g first
// takes the mean banner luma of sg. c is the
// plain grey plate and csrc its house plate: the banner is the part of src
// closer to the banner color (src outside c) than to the plain plate color,
// by chromaticity, so the dark outline of a light plate stays plate. A
// near black pixel has no sure hue: it is banner where src is outside c.
func derivedPlate(g, sg, c, src, csrc *image.NRGBA) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	d := edgeDist(src, w, h)
	core := func(m *image.NRGBA, i int) bool { return m.Pix[i*4+3] >= minPlateAlpha }
	var bc, pc [3][]float64
	cd := edgeDist(csrc, w, h)
	for i := range w * h {
		if d[i] > plateOutline+1 && core(src, i) && c.Pix[i*4+3] < 128 {
			ch := chroma(src, i)
			for k := range 3 {
				bc[k] = append(bc[k], ch[k])
			}
		}
		if cd[i] > plateOutline+1 && core(csrc, i) {
			ch := chroma(csrc, i)
			for k := range 3 {
				pc[k] = append(pc[k], ch[k])
			}
		}
	}
	bannerC, plainC := medians(bc), medians(pc)
	raw := make([]bool, w*h)
	for i := range w * h {
		if !core(src, i) {
			continue
		}
		q := src.Pix[i*4 : i*4+3]
		if luma(float64(q[0]), float64(q[1]), float64(q[2])) < darkLuma {
			raw[i] = c.Pix[i*4+3] < 128
			continue
		}
		var db, dp float64
		ch := chroma(src, i)
		for k := range 3 {
			db += sq(ch[k] - bannerC[k])
			dp += sq(ch[k] - plainC[k])
		}
		raw[i] = db < dp
	}
	banner := majority(raw, w, h, 3)
	// The src outline is painted over the plate edge, and the banner casts
	// its shadow on the corner: keep both out of the tables.
	near := nearMask(func(i int) bool { return banner[i] }, w, h, plateOutline+1)
	var parts [2][]plateSample
	for i := range w * h {
		if d[i] <= plateOutline+1 || near[i] || !core(sg, i) || !core(src, i) {
			continue
		}
		p := sg.Pix[i*4 : i*4+3]
		q := src.Pix[i*4 : i*4+3]
		parts[part(banner[i])] = append(parts[part(banner[i])], plateSample{
			l: luma(float64(p[0]), float64(p[1]), float64(p[2])),
			c: [3]float64{float64(q[0]), float64(q[1]), float64(q[2])},
		})
	}
	fits := [2]lumaLine{fitLine(parts[0]), fitLine(parts[1])}
	off := bannerLuma(sg, banner, near) - bannerLuma(g, banner, near)
	// The lines leave the outline out, so a dark grey line takes the src
	// outline color: the lines would give it a pale plate color.
	ink := outlineColor(src, d)
	out := image.NewNRGBA(b)
	for i := range w * h {
		p := g.Pix[i*4 : i*4+4]
		gl := luma(float64(p[0]), float64(p[1]), float64(p[2]))
		col := fits[part(banner[i])].at(gl + off)
		t := min(1, max(0, (inkLuma-gl)/inkLuma))
		for k := range 3 {
			out.Pix[i*4+k] = clamp8(col[k]*(1-t) + ink[k]*t)
		}
		out.Pix[i*4+3] = p[3]
	}
	return outlinedInk(out, ink)
}

// inkLuma is the grey luma under which a pixel blends toward the outline
// color, fully at 0.
const inkLuma = 60

// darkLuma is the luma under which a pixel has no sure hue.
const darkLuma = 35

func part(banner bool) int {
	if banner {
		return 1
	}
	return 0
}

func medians(v [3][]float64) [3]float64 {
	var out [3]float64
	for k := range 3 {
		if len(v[k]) == 0 {
			continue
		}
		slices.Sort(v[k])
		out[k] = v[k][len(v[k])/2]
	}
	return out
}

// majority sets each pixel to the majority of the mask within r px, so the
// texture of the plate does not speckle the mask.
func majority(in []bool, w, h, r int) []bool {
	out := make([]bool, w*h)
	for y := range h {
		for x := range w {
			n, t := 0, 0
			for dy := -r; dy <= r; dy++ {
				for dx := -r; dx <= r; dx++ {
					u, v := x+dx, y+dy
					if u < 0 || v < 0 || u >= w || v >= h {
						continue
					}
					n++
					if in[v*w+u] {
						t++
					}
				}
			}
			out[y*w+x] = 2*t > n
		}
	}
	return out
}

// nearMask marks the pixels within r px (chessboard) of a boundary of in.
func nearMask(in func(int) bool, w, h, r int) []bool {
	out := make([]bool, w*h)
	for y := range h {
		for x := range w {
			i := y*w + x
			for dy := -r; dy <= r && !out[i]; dy++ {
				for dx := -r; dx <= r; dx++ {
					u, v := x+dx, y+dy
					if u >= 0 && v >= 0 && u < w && v < h && in(v*w+u) != in(i) {
						out[i] = true
						break
					}
				}
			}
		}
	}
	return out
}

// chroma is the color of pixel i over its luma: the same for a color and
// its shades.
func chroma(m *image.NRGBA, i int) [3]float64 {
	r, g, b := float64(m.Pix[i*4]), float64(m.Pix[i*4+1]), float64(m.Pix[i*4+2])
	l := luma(r, g, b) + 8
	return [3]float64{100 * r / l, 100 * g / l, 100 * b / l}
}

// lumaLine maps a grey luma l to a color: a[k] + b[k] * l.
type lumaLine struct{ a, b [3]float64 }

func (f lumaLine) at(l float64) [3]float64 {
	var out [3]float64
	for k := range 3 {
		out[k] = f.a[k] + f.b[k]*l
	}
	return out
}

// fitLine is the line through the median color of each luma bin, each bin
// weighted by its sample count: the medians drop stray pixels (outline,
// mask edge), and the line keeps the plate texture smooth. With one bin it
// is that bin color.
func fitLine(ss []plateSample) lumaLine {
	var f lumaLine
	var bins [plateBins][3][]float64
	var lsum [plateBins]float64
	for _, s := range ss {
		b := lutBin(s.l)
		lsum[b] += s.l
		for k := range 3 {
			bins[b][k] = append(bins[b][k], s.c[k])
		}
	}
	var n, sl, sll float64
	var sc, slc [3]float64
	for b := range plateBins {
		m := float64(len(bins[b][0]))
		if m < 5 {
			continue
		}
		l := lsum[b] / m
		n += m
		sl += m * l
		sll += m * l * l
		for k := range 3 {
			slices.Sort(bins[b][k])
			c := bins[b][k][len(bins[b][k])/2]
			sc[k] += m * c
			slc[k] += m * l * c
		}
	}
	if n == 0 {
		return f
	}
	d := n*sll - sl*sl
	for k := range 3 {
		if d < 1e-6*n*n {
			f.a[k] = sc[k] / n
			continue
		}
		f.b[k] = (n*slc[k] - sl*sc[k]) / d
		f.a[k] = (sc[k] - f.b[k]*sl) / n
	}
	return f
}

// bannerLuma is the mean luma of the banner core of m.
func bannerLuma(m *image.NRGBA, banner, near []bool) float64 {
	var sum, n float64
	for i := range banner {
		if !banner[i] || near[i] || m.Pix[i*4+3] < minPlateAlpha {
			continue
		}
		sum += luma(float64(m.Pix[i*4]), float64(m.Pix[i*4+1]), float64(m.Pix[i*4+2]))
		n++
	}
	if n == 0 {
		return 0
	}
	return sum / n
}
