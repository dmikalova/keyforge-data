package enhance

import "image"

// maxGain caps the color correction of one ribbon layer, per channel.
const maxGain = 0.15

// harmonize evens the color of the ribbon layers of each house across the
// places: each place is its own sheet, and Gemini drifts in hue between them.
// Every layer is scaled per channel to the house color: the mean of the median colors of
// the flat plate face, away from the outline and the socket.
func harmonize(layers map[string]*image.NRGBA, src *Source, houses []string) {
	for _, h := range houses {
		means := map[int][3]float64{}
		var target [3]float64
		for k := 1; k <= Places; k++ {
			m, ok := layers[RibbonLayer(h, k)]
			if !ok {
				continue
			}
			if med, n := plateMedian(m, flatPart(src, k)); n > 0 {
				means[k] = med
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

// flatPart is the flat face of the plate of place k: inside the outline and
// away from the gem socket.
func flatPart(src *Source, k int) *image.Alpha {
	plate := src.Plate[k].Mask(k)
	edge := dilate(minus(filledAlpha(plate.Rect), plate), 2*outlineW)
	return minus(minus(plate, edge), dilate(src.Gem[k].Mask(k), 2*socketW))
}

// plateMedian is the median color of the opaque pixels in the part, and
// their count.
func plateMedian(m *image.NRGBA, part *image.Alpha) ([3]float64, int) {
	var hist [3][256]int
	n := 0
	for i := range part.Pix {
		if part.Pix[i] < 200 || m.Pix[4*i+3] < 200 {
			continue
		}
		for c := range 3 {
			hist[c][m.Pix[4*i+c]]++
		}
		n++
	}
	var med [3]float64
	for c := range 3 {
		for v, seen := 0, 0; v < 256; v++ {
			if seen += hist[c][v]; 2*seen >= n {
				med[c] = float64(v)
				break
			}
		}
	}
	return med, n
}

// filledAlpha is a fully opaque mask.
func filledAlpha(r image.Rectangle) *image.Alpha {
	m := image.NewAlpha(r)
	for i := range m.Pix {
		m.Pix[i] = 255
	}
	return m
}
