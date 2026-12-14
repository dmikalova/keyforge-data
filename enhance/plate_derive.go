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
// strip) each take a table from the grey luma to the src color. c is the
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
	luts := [2]plateLUT{fitLUT(parts[0]), fitLUT(parts[1])}
	out := image.NewNRGBA(b)
	for i := range w * h {
		p := g.Pix[i*4 : i*4+4]
		col := luts[part(banner[i])].at(luma(float64(p[0]), float64(p[1]), float64(p[2])))
		out.Pix[i*4], out.Pix[i*4+1], out.Pix[i*4+2] = clamp8(
			col[0],
		), clamp8(
			col[1],
		), clamp8(
			col[2],
		)
		out.Pix[i*4+3] = p[3]
	}
	return outlined(out)
}

// darkLuma is the luma under which a pixel has no sure hue.
const darkLuma = 60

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
