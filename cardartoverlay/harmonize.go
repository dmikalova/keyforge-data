package cardartoverlay

import (
	"image"
	"math"
)

// maxGain caps the change of the mean of one ribbon layer, per channel, and
// maxSpread the change of its contrast.
const (
	maxGain   = 0.15
	maxSpread = 0.25
)

// harmonize evens the ribbon layers of each house across the places. Every
// layer is mapped per channel to the house mean and contrast: the average of
// the means and of the spreads of the flat plate faces, away from the
// outline and the socket. A dull place gets its contrast back.
func harmonize(layers map[string]*image.NRGBA, src *Source, houses []string) {
	for _, h := range houses {
		st := map[int]stats{}
		var target stats
		for k := 1; k <= Places; k++ {
			m, ok := layers[RibbonLayer(h, k)]
			if !ok {
				continue
			}
			if s := plateStats(m, flatPart(src, k)); s.n > 0 {
				st[k] = s
				for c := range 3 {
					target.mean[c] += s.mean[c]
					target.sd[c] += s.sd[c]
				}
			}
		}
		if len(st) < 2 {
			continue
		}
		for c := range 3 {
			target.mean[c] /= float64(len(st))
			target.sd[c] /= float64(len(st))
		}
		for k, s := range st {
			var mean, spread [3]float64
			for c := range 3 {
				mean[c] = min(max(target.mean[c], s.mean[c]*(1-maxGain)), s.mean[c]*(1+maxGain))
				spread[c] = min(max(target.sd[c]/max(s.sd[c], 1), 1-maxSpread), 1+maxSpread)
			}
			m := layers[RibbonLayer(h, k)]
			for i := 0; i < len(m.Pix); i += 4 {
				for c := range 3 {
					v := float64(m.Pix[i+c])
					m.Pix[i+c] = clamp8((v-s.mean[c])*spread[c] + mean[c])
				}
			}
		}
	}
}

// stats are the per-channel mean and standard deviation of n pixels.
type stats struct {
	mean, sd [3]float64
	n        int
}

// plateStats are the stats of the opaque pixels in the part.
func plateStats(m *image.NRGBA, part *image.Alpha) stats {
	var s stats
	var sum, sq [3]float64
	for i := range part.Pix {
		if part.Pix[i] < 200 || m.Pix[4*i+3] < 200 {
			continue
		}
		for c := range 3 {
			v := float64(m.Pix[4*i+c])
			sum[c] += v
			sq[c] += v * v
		}
		s.n++
	}
	if s.n == 0 {
		return s
	}
	n := float64(s.n)
	for c := range 3 {
		s.mean[c] = sum[c] / n
		s.sd[c] = math.Sqrt(max(0, sq[c]/n-s.mean[c]*s.mean[c]))
	}
	return s
}

// flatPart is the flat face of the plate of place k: inside the outline and
// away from the gem socket.
func flatPart(src *Source, k int) *image.Alpha {
	plate := src.Plate[k].Mask(k)
	edge := dilate(minus(filledAlpha(plate.Rect), plate), 2*outlineW)
	return minus(minus(plate, edge), dilate(src.Gem[k].Mask(k), 2*socketW))
}

// filledAlpha is a fully opaque mask.
func filledAlpha(r image.Rectangle) *image.Alpha {
	m := image.NewAlpha(r)
	for i := range m.Pix {
		m.Pix[i] = 255
	}
	return m
}
