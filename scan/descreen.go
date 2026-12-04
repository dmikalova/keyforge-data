package scan

import (
	"math"
	"math/bits"
	"slices"
	"sync"
)

// The descreen works on tiles of tileN x tileN pixels with half a tile of
// overlap. A square-root Hann window before and after the filter makes the
// overlapped tiles sum to the input.
const tileN = 256

// Notch settings: a peak bin is at least peakRatio times the median power of
// its neighbourhood, and at least minRadius bins from the centre of the
// spectrum. Lower frequencies are image content.
const (
	peakRatio = 4.0
	minRadius = 16
	medianR   = 4
)

// DescreenInfo describes the notch filter of one image.
type DescreenInfo struct {
	// Bins is the number of frequency bins that the filter lowers.
	Bins int `json:"bins"`
	// Peaks are the strongest peaks as periods in pixels, for the report.
	Peaks []float64 `json:"peaks,omitempty"`
}

// fft runs an in-place radix-2 FFT. The length must be a power of 2.
func fft(re, im []float64, inverse bool) {
	n := len(re)
	shift := 64 - bits.TrailingZeros(uint(n))
	for i := range n {
		j := int(bits.Reverse64(uint64(i)) >> shift)
		if j > i {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	sign := -1.0
	if inverse {
		sign = 1
	}
	for size := 2; size <= n; size <<= 1 {
		ang := sign * 2 * math.Pi / float64(size)
		wr, wi := math.Cos(ang), math.Sin(ang)
		for start := 0; start < n; start += size {
			cr, ci := 1.0, 0.0
			for k := range size / 2 {
				a, b := start+k, start+k+size/2
				tr := re[b]*cr - im[b]*ci
				ti := re[b]*ci + im[b]*cr
				re[b], im[b] = re[a]-tr, im[a]-ti
				re[a], im[a] = re[a]+tr, im[a]+ti
				cr, ci = cr*wr-ci*wi, cr*wi+ci*wr
			}
		}
	}
	if inverse {
		for i := range n {
			re[i] /= float64(n)
			im[i] /= float64(n)
		}
	}
}

// fft2 runs a 2D FFT on an n x n array in rows.
func fft2(re, im []float64, n int, inverse bool) {
	for r := range n {
		fft(re[r*n:(r+1)*n], im[r*n:(r+1)*n], inverse)
	}
	cr, ci := make([]float64, n), make([]float64, n)
	for c := range n {
		for r := range n {
			cr[r], ci[r] = re[r*n+c], im[r*n+c]
		}
		fft(cr, ci, inverse)
		for r := range n {
			re[r*n+c], im[r*n+c] = cr[r], ci[r]
		}
	}
}

// sqrtHann is the square root of a periodic Hann window.
func sqrtHann(n int) []float64 {
	w := make([]float64, n)
	for i := range n {
		w[i] = math.Sqrt(0.5 * (1 - math.Cos(2*math.Pi*float64(i)/float64(n))))
	}
	return w
}

// tiles calls fn with the top-left corner of each tile. The corners start
// half a tile outside the image, so each pixel is under 4 tiles.
func tiles(w, h int, fn func(x0, y0 int)) {
	for y0 := -tileN / 2; y0 < h; y0 += tileN / 2 {
		for x0 := -tileN / 2; x0 < w; x0 += tileN / 2 {
			fn(x0, y0)
		}
	}
}

// reflect maps an index outside 0..n-1 back into the image by mirroring.
func reflect(i, n int) int {
	for i < 0 || i >= n {
		if i < 0 {
			i = -i - 1
		}
		if i >= n {
			i = 2*n - i - 1
		}
	}
	return i
}

// load fills a windowed tile from an image.
func load(g *Gray, x0, y0 int, win, re, im []float64) {
	for j := range tileN {
		y := reflect(y0+j, g.H)
		for i := range tileN {
			x := reflect(x0+i, g.W)
			re[j*tileN+i] = float64(g.Pix[y*g.W+x]) * win[i] * win[j]
			im[j*tileN+i] = 0
		}
	}
}

// NotchGain finds the peaks of the print dot pattern in the mean power
// spectrum of the luma, and returns the gain of each frequency bin.
func NotchGain(g *Gray) ([]float64, DescreenInfo) {
	win := sqrtHann(tileN)
	power := make([]float64, tileN*tileN)
	re, im := make([]float64, tileN*tileN), make([]float64, tileN*tileN)
	tiles(g.W, g.H, func(x0, y0 int) {
		load(g, x0, y0, win, re, im)
		fft2(re, im, tileN, false)
		for i := range power {
			power[i] += re[i]*re[i] + im[i]*im[i]
		}
	})
	base := medianFilter(power, tileN, medianR)
	gain := make([]float64, len(power))
	var info DescreenInfo
	type peak struct {
		ratio, period float64
	}
	var peaks []peak
	for i := range gain {
		gain[i] = 1
		fx, fy := freq(i%tileN), freq(i/tileN)
		r := math.Hypot(float64(fx), float64(fy))
		if r < minRadius || base[i] <= 0 {
			continue
		}
		ratio := power[i] / base[i]
		if ratio < peakRatio {
			continue
		}
		info.Bins++
		peaks = append(peaks, peak{ratio: ratio, period: tileN / r})
		// Spread the notch to the neighbours within 2 bins, which hold the
		// leakage of the peak.
		for dy := -2; dy <= 2; dy++ {
			for dx := -2; dx <= 2; dx++ {
				j := ((i/tileN+dy+tileN)%tileN)*tileN + (i%tileN+dx+tileN)%tileN
				gain[j] = min(gain[j], math.Sqrt(base[j]/power[j]))
			}
		}
	}
	slices.SortFunc(peaks, func(a, b peak) int { return cmpFloat(b.ratio, a.ratio) })
	for i := 0; i < len(peaks) && len(info.Peaks) < 8; i += 2 {
		// Each peak has a mirror peak, so take every second one.
		info.Peaks = append(info.Peaks, math.Round(peaks[i].period*100)/100)
	}
	return gain, info
}

// freq returns the signed frequency of an FFT index.
func freq(i int) int {
	if i >= tileN/2 {
		return i - tileN
	}
	return i
}

// medianFilter returns the median of each (2r+1)^2 neighbourhood, with wrap
// around, as the spectrum is periodic.
func medianFilter(p []float64, n, r int) []float64 {
	out := make([]float64, len(p))
	buf := make([]float64, 0, (2*r+1)*(2*r+1))
	for y := range n {
		for x := range n {
			buf = buf[:0]
			for dy := -r; dy <= r; dy++ {
				for dx := -r; dx <= r; dx++ {
					buf = append(buf, p[((y+dy+n)%n)*n+(x+dx+n)%n])
				}
			}
			slices.Sort(buf)
			out[y*n+x] = buf[len(buf)/2]
		}
	}
	return out
}

// ApplyGain filters an image with a gain for each frequency bin, tile by
// tile.
func ApplyGain(g *Gray, gain []float64) *Gray {
	win := sqrtHann(tileN)
	acc := make([]float64, g.W*g.H)
	re, im := make([]float64, tileN*tileN), make([]float64, tileN*tileN)
	tiles(g.W, g.H, func(x0, y0 int) {
		load(g, x0, y0, win, re, im)
		fft2(re, im, tileN, false)
		for i := range gain {
			re[i] *= gain[i]
			im[i] *= gain[i]
		}
		fft2(re, im, tileN, true)
		for j := range tileN {
			y := y0 + j
			if y < 0 || y >= g.H {
				continue
			}
			for i := range tileN {
				x := x0 + i
				if x < 0 || x >= g.W {
					continue
				}
				acc[y*g.W+x] += re[j*tileN+i] * win[i] * win[j]
			}
		}
	})
	out := NewGray(g.W, g.H)
	for i, v := range acc {
		out.Pix[i] = float32(v)
	}
	return out
}

// Descreen removes the print dot pattern with a notch filter. It finds the
// peaks on the luma and filters each channel with the same gain.
func Descreen(m *RGB) (*RGB, DescreenInfo) {
	gain, info := NotchGain(m.Gray())
	out := NewRGB(m.W, m.H)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for c := range 3 {
		wg.Go(func() {
			f := ApplyGain(m.Channel(c), gain)
			mu.Lock()
			out.SetChannel(c, f)
			mu.Unlock()
		})
	}
	wg.Wait()
	return out, info
}

// GaussianBlur blurs an image with a separable Gaussian. It is the
// fallback descreen: a low-pass before the image is scaled down.
func GaussianBlur(g *Gray, sigma float64) *Gray {
	r := int(math.Ceil(3 * sigma))
	k := make([]float32, 2*r+1)
	var sum float32
	for i := range k {
		x := float64(i - r)
		k[i] = float32(math.Exp(-x * x / (2 * sigma * sigma)))
		sum += k[i]
	}
	for i := range k {
		k[i] /= sum
	}
	tmp := NewGray(g.W, g.H)
	for y := range g.H {
		for x := range g.W {
			var acc float32
			for i, w := range k {
				acc += w * g.At(x+i-r, y)
			}
			tmp.Pix[y*g.W+x] = acc
		}
	}
	out := NewGray(g.W, g.H)
	for y := range g.H {
		for x := range g.W {
			var acc float32
			for i, w := range k {
				acc += w * tmp.At(x, y+i-r)
			}
			out.Pix[y*g.W+x] = acc
		}
	}
	return out
}
