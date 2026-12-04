package scan

// CropScale is the size of an aligned crop in pixels for each reference
// pixel: a crop is 1500 x 2100.
const CropScale = 5

// Crop samples the aligned card from the bed. Pixel (i, j) of the crop is
// the reference point ((i + 0.5) / CropScale, (j + 0.5) / CropScale).
func Crop(bed *Bed, frame Frame, fit Fit) *RGB {
	w, h := RefW*CropScale, RefH*CropScale
	out := NewRGB(w, h)
	for j := range h {
		for i := range w {
			u, v := fit.Map((float64(i)+0.5)/CropScale, (float64(j)+0.5)/CropScale)
			c := bed.sample(frame.Point(u, v))
			copy(out.Pix[3*(j*w+i):], c[:])
		}
	}
	return out
}

// Shrink returns the image at 1/k of the size, with k x k box averages.
func Shrink(m *RGB, k int) *RGB {
	out := NewRGB(m.W/k, m.H/k)
	n := float32(k * k)
	for j := range out.H {
		for i := range out.W {
			var acc [3]float32
			for dy := range k {
				row := (j*k + dy) * m.W
				for dx := range k {
					p := 3 * (row + i*k + dx)
					acc[0] += m.Pix[p]
					acc[1] += m.Pix[p+1]
					acc[2] += m.Pix[p+2]
				}
			}
			q := 3 * (j*out.W + i)
			out.Pix[q], out.Pix[q+1], out.Pix[q+2] = acc[0]/n, acc[1]/n, acc[2]/n
		}
	}
	return out
}
