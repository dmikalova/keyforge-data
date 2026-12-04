// Package scan finds, turns, identifies and aligns the cards on a flatbed
// scan of card beds. It also removes the print dot pattern, matches the
// color to the Master Vault image, and reads the bonus icon column.
package scan

import (
	"image"
	"image/draw"
	"math"
)

// Gray is a grayscale image with float32 samples from 0 to 1.
type Gray struct {
	W, H int
	Pix  []float32
}

// NewGray returns a black image.
func NewGray(w, h int) *Gray {
	return &Gray{W: w, H: h, Pix: make([]float32, w*h)}
}

// At returns the sample at a pixel, clamped to the image.
func (g *Gray) At(x, y int) float32 {
	x = min(max(x, 0), g.W-1)
	y = min(max(y, 0), g.H-1)
	return g.Pix[y*g.W+x]
}

// Bilinear returns the sample at a point, with bilinear interpolation. The
// centre of pixel (0, 0) is the point (0, 0).
func (g *Gray) Bilinear(x, y float64) float32 {
	x0, y0 := math.Floor(x), math.Floor(y)
	fx, fy := float32(x-x0), float32(y-y0)
	ix, iy := int(x0), int(y0)
	a := g.At(ix, iy)*(1-fx) + g.At(ix+1, iy)*fx
	b := g.At(ix, iy+1)*(1-fx) + g.At(ix+1, iy+1)*fx
	return a*(1-fy) + b*fy
}

// Half returns the image at half the size, with 2 x 2 box averages.
func (g *Gray) Half() *Gray {
	out := NewGray(g.W/2, g.H/2)
	for y := range out.H {
		for x := range out.W {
			out.Pix[y*out.W+x] = (g.At(2*x, 2*y) + g.At(2*x+1, 2*y) +
				g.At(2*x, 2*y+1) + g.At(2*x+1, 2*y+1)) / 4
		}
	}
	return out
}

// Rotate180 returns the image turned by 180 degrees.
func (g *Gray) Rotate180() *Gray {
	out := NewGray(g.W, g.H)
	n := len(g.Pix)
	for i, v := range g.Pix {
		out.Pix[n-1-i] = v
	}
	return out
}

// RGB is a color image with float32 samples from 0 to 1, 3 for each pixel.
type RGB struct {
	W, H int
	Pix  []float32
}

// NewRGB returns a black image.
func NewRGB(w, h int) *RGB {
	return &RGB{W: w, H: h, Pix: make([]float32, 3*w*h)}
}

// Gray returns the luma of the image (Rec. 601 weights).
func (m *RGB) Gray() *Gray {
	g := NewGray(m.W, m.H)
	for i := range g.Pix {
		p := m.Pix[3*i : 3*i+3]
		g.Pix[i] = 0.299*p[0] + 0.587*p[1] + 0.114*p[2]
	}
	return g
}

// Channel returns one channel of the image.
func (m *RGB) Channel(c int) *Gray {
	g := NewGray(m.W, m.H)
	for i := range g.Pix {
		g.Pix[i] = m.Pix[3*i+c]
	}
	return g
}

// SetChannel replaces one channel of the image.
func (m *RGB) SetChannel(c int, g *Gray) {
	for i, v := range g.Pix {
		m.Pix[3*i+c] = v
	}
}

// Image returns the image as 8-bit NRGBA.
func (m *RGB) Image() *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, m.W, m.H))
	for i := range m.W * m.H {
		for c := range 3 {
			out.Pix[4*i+c] = to8(m.Pix[3*i+c])
		}
		out.Pix[4*i+3] = 255
	}
	return out
}

func to8(v float32) uint8 {
	return uint8(min(max(v*255+0.5, 0), 255))
}

// FromImage converts an image to RGB. Transparent pixels become white.
func FromImage(img image.Image) *RGB {
	n := ToNRGBA(img)
	b := n.Bounds()
	out := NewRGB(b.Dx(), b.Dy())
	for i := range out.W * out.H {
		a := float32(n.Pix[4*i+3]) / 255
		for c := range 3 {
			out.Pix[3*i+c] = float32(n.Pix[4*i+c])/255*a + (1 - a)
		}
	}
	return out
}

// Alpha returns the alpha channel of an image, from 0 to 1.
func Alpha(img image.Image) *Gray {
	n := ToNRGBA(img)
	b := n.Bounds()
	out := NewGray(b.Dx(), b.Dy())
	for i := range out.Pix {
		out.Pix[i] = float32(n.Pix[4*i+3]) / 255
	}
	return out
}

// ToNRGBA returns the image as NRGBA with its origin at (0, 0).
func ToNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok && n.Rect.Min == (image.Point{}) {
		return n
	}
	b := img.Bounds()
	n := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(n, n.Rect, img, b.Min, draw.Src)
	return n
}

// Bed is a scan of one scanner bed.
type Bed struct {
	img  *image.NRGBA
	W, H int
}

// NewBed wraps a decoded scan.
func NewBed(img image.Image) *Bed {
	n := ToNRGBA(img)
	return &Bed{img: n, W: n.Rect.Dx(), H: n.Rect.Dy()}
}

// Image returns the scan.
func (b *Bed) Image() *image.NRGBA { return b.img }

// rgb returns the color of a pixel, clamped to the bed.
func (b *Bed) rgb(x, y int) (r, g, bl float32) {
	x = min(max(x, 0), b.W-1)
	y = min(max(y, 0), b.H-1)
	i := y*b.img.Stride + 4*x
	p := b.img.Pix[i : i+3 : i+3]
	return float32(p[0]) / 255, float32(p[1]) / 255, float32(p[2]) / 255
}

// sample returns the color at a point, with bilinear interpolation.
func (b *Bed) sample(x, y float64) [3]float32 {
	x0, y0 := math.Floor(x), math.Floor(y)
	fx, fy := float32(x-x0), float32(y-y0)
	ix, iy := int(x0), int(y0)
	r00, g00, b00 := b.rgb(ix, iy)
	r10, g10, b10 := b.rgb(ix+1, iy)
	r01, g01, b01 := b.rgb(ix, iy+1)
	r11, g11, b11 := b.rgb(ix+1, iy+1)
	w00, w10, w01, w11 := (1-fx)*(1-fy), fx*(1-fy), (1-fx)*fy, fx*fy
	return [3]float32{
		r00*w00 + r10*w10 + r01*w01 + r11*w11,
		g00*w00 + g10*w10 + g01*w01 + g11*w11,
		b00*w00 + b10*w10 + b01*w01 + b11*w11,
	}
}

// ToGrayImage returns a Gray as an 8-bit image, for previews and tests.
func ToGrayImage(g *Gray) *image.Gray {
	out := image.NewGray(image.Rect(0, 0, g.W, g.H))
	for i, v := range g.Pix {
		out.Pix[i] = to8(v)
	}
	return out
}
