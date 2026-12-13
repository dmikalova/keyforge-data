package enhance

import "image"

// maxGain caps the color correction of one ribbon layer, per channel.
const maxGain = 0.15

// harmonize evens the color of the ribbon layers of each house across the
// places: each place is its own sheet, and Gemini drifts in hue between them.
// Every layer is scaled per channel to the mean color of the house.
func harmonize(layers map[string]*image.NRGBA, src *Source, houses []string) {
	for _, h := range houses {
		means := map[int][3]float64{}
		var target [3]float64
		for k := 1; k <= Places; k++ {
			if m, ok := layers[RibbonLayer(h, k)]; ok {
				means[k] = plateMean(m, src.Gem[k].Mask(k))
				for c := range 3 {
					target[c] += means[k][c]
				}
			}
		}
		if len(means) < 2 {
			continue
		}
		for k, mean := range means {
			var gain [3]float64
			for c := range 3 {
				g := target[c] / float64(len(means)) / max(mean[c], 1)
				gain[c] = min(max(g, 1-maxGain), 1+maxGain)
			}
			m := layers[RibbonLayer(h, k)]
			for i := 0; i < len(m.Pix); i += 4 {
				for c := range 3 {
					m.Pix[i+c] = clamp8(float64(m.Pix[i+c]) * gain[c])
				}
			}
		}
	}
}

// plateMean is the mean color of the opaque plate, outside the gem.
func plateMean(m *image.NRGBA, gem *image.Alpha) [3]float64 {
	var sum [3]float64
	n := 0.0
	for i := range gem.Pix {
		if m.Pix[4*i+3] < 200 || gem.Pix[i] > 127 {
			continue
		}
		for c := range 3 {
			sum[c] += float64(m.Pix[4*i+c])
		}
		n++
	}
	for c := range 3 {
		sum[c] /= max(n, 1)
	}
	return sum
}
