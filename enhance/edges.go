package enhance

import (
	"image"
	"image/color"
)

// edgeGrow is how far a sprite reaches past its cut, in cell px: one page
// px, so the sprite covers the border of the printed part under it.
const edgeGrow = scale

// dilate grows a mask by r px with a round brush.
func dilate(m *image.Alpha, r int) *image.Alpha {
	b := m.Bounds()
	out := image.NewAlpha(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			var a uint8
			for dy := -r; dy <= r && a < 255; dy++ {
				for dx := -r; dx <= r; dx++ {
					p := image.Pt(x+dx, y+dy)
					if dx*dx+dy*dy <= r*r && p.In(b) {
						a = max(a, m.AlphaAt(p.X, p.Y).A)
					}
				}
			}
			out.SetAlpha(x, y, color.Alpha{a})
		}
	}
	return out
}

// minus is the part of a that is not in b.
func minus(a, b *image.Alpha) *image.Alpha {
	out := image.NewAlpha(a.Bounds())
	for i := range out.Pix {
		out.Pix[i] = uint8(int(a.Pix[i]) * (255 - int(b.Pix[i])) / 255)
	}
	return out
}

// intersect is the part that a and b share.
func intersect(a, b *image.Alpha) *image.Alpha {
	out := image.NewAlpha(a.Bounds())
	for i := range out.Pix {
		out.Pix[i] = min(a.Pix[i], b.Pix[i])
	}
	return out
}

// grow moves the soft edge of a sprite out by r px. Each pass gives a pixel
// the alpha and the color of its most opaque neighbor, so the edge keeps
// its ramp and the outline color.
func grow(m *image.NRGBA, r int) *image.NRGBA {
	b := m.Bounds()
	cur := m
	for range r {
		next := image.NewNRGBA(b)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				best := cur.NRGBAAt(x, y)
				for _, d := range [4]image.Point{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					p := image.Pt(x+d.X, y+d.Y)
					if c := cur.NRGBAAt(p.X, p.Y); p.In(b) && c.A > best.A {
						best = c
					}
				}
				next.SetNRGBA(x, y, best)
			}
		}
		cur = next
	}
	return cur
}

// keep puts back the read color inside the keep mask, unkeyed: a badge
// with green inside its disc would lose it to the key and the despill.
func keep(cell, read *image.NRGBA, k *image.Alpha) {
	for i := range k.Pix {
		a := int(k.Pix[i])
		if a == 0 {
			continue
		}
		for c := range 3 {
			o, r := int(cell.Pix[4*i+c]), int(read.Pix[4*i+c])
			cell.Pix[4*i+c] = uint8((o*(255-a) + r*a) / 255)
		}
		cell.Pix[4*i+3] = max(cell.Pix[4*i+3], uint8(a))
	}
}

// The gem sits in a recessed socket on the ribbon. The layout draws it, so
// that every place gets the same socket around its own gem shape.
const (
	socketW     = 3 * scale
	socketShade = 0.6
)

// shade darkens a color by the factor f.
func shade(c color.NRGBA, f float64) color.NRGBA {
	return color.NRGBA{
		uint8(float64(c.R) * f), uint8(float64(c.G) * f), uint8(float64(c.B) * f), c.A,
	}
}
