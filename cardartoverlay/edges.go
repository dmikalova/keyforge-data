package cardartoverlay

import (
	"image"
	"image/color"
	"math"
)

// edgeGrow is how far each layer reaches past its cut, in cell px: one page
// px, so the sprite covers the border of the printed part under it.
const edgeGrow = scale

// upRightGrow is how much more a layer reaches up and to the right, in cell
// px: the printed parts sit about one page px up and right of the cuts.
const upRightGrow = scale

// dilate grows a mask by r px with a round brush. Only the edge pixels stamp
// the brush: an inner pixel adds nothing that its edge does not.
func dilate(m *image.Alpha, r int) *image.Alpha {
	b := m.Bounds()
	out := image.NewAlpha(b)
	copy(out.Pix, m.Pix)
	at := func(x, y int) uint8 {
		if !image.Pt(x, y).In(b) {
			return 0
		}
		return m.Pix[m.PixOffset(x, y)]
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			a := at(x, y)
			if a == 0 ||
				(at(x-1, y) >= a && at(x+1, y) >= a && at(x, y-1) >= a && at(x, y+1) >= a) {
				continue
			}
			for dy := -r; dy <= r; dy++ {
				for dx := -r; dx <= r; dx++ {
					p := image.Pt(x+dx, y+dy)
					if dx*dx+dy*dy <= r*r && p.In(b) {
						i := out.PixOffset(p.X, p.Y)
						out.Pix[i] = max(out.Pix[i], a)
					}
				}
			}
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

// stretch scales a layer so that its box reaches the given px further on
// each side. The layer keeps its own soft edge and colors.
func stretch(m *image.NRGBA, left, top, right, bottom int) *image.NRGBA {
	box := opaqueBox(m)
	if box.Empty() {
		return m
	}
	to := image.Rect(box.Min.X-left, box.Min.Y-top, box.Max.X+right, box.Max.Y+bottom)
	sx := float64(box.Dx()) / float64(to.Dx())
	sy := float64(box.Dy()) / float64(to.Dy())
	out := image.NewNRGBA(m.Bounds())
	for y := max(to.Min.Y, 0); y < min(to.Max.Y, m.Rect.Max.Y); y++ {
		for x := max(to.Min.X, 0); x < min(to.Max.X, m.Rect.Max.X); x++ {
			u := float64(box.Min.X) + (float64(x-to.Min.X)+0.5)*sx - 0.5
			v := float64(box.Min.Y) + (float64(y-to.Min.Y)+0.5)*sy - 0.5
			out.SetNRGBA(x, y, premulBilinear(m, u, v))
		}
	}
	return out
}

// opaqueBox is the box of the pixels with any alpha.
func opaqueBox(m *image.NRGBA) image.Rectangle {
	var r image.Rectangle
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if m.NRGBAAt(x, y).A > 0 {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

// premulBilinear samples with premultiplied alpha, so the clear pixels
// around a part do not darken its edge.
func premulBilinear(m *image.NRGBA, u, v float64) color.NRGBA {
	x0, y0 := int(math.Floor(u)), int(math.Floor(v))
	fx, fy := u-float64(x0), v-float64(y0)
	var sum [4]float64
	for _, s := range [4]struct {
		dx, dy int
		w      float64
	}{{0, 0, (1 - fx) * (1 - fy)}, {1, 0, fx * (1 - fy)}, {0, 1, (1 - fx) * fy}, {1, 1, fx * fy}} {
		p := image.Pt(x0+s.dx, y0+s.dy)
		if !p.In(m.Rect) {
			continue
		}
		c := m.NRGBAAt(p.X, p.Y)
		a := float64(c.A) * s.w
		sum[0] += float64(c.R) * a
		sum[1] += float64(c.G) * a
		sum[2] += float64(c.B) * a
		sum[3] += a
	}
	if sum[3] == 0 {
		return color.NRGBA{}
	}
	return color.NRGBA{
		clamp8(sum[0] / sum[3]), clamp8(sum[1] / sum[3]), clamp8(sum[2] / sum[3]), clamp8(sum[3]),
	}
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
	socketW     = 4 * scale
	socketShade = 0.6
)

// shade darkens a color by the factor f.
func shade(c color.NRGBA, f float64) color.NRGBA {
	return color.NRGBA{
		uint8(float64(c.R) * f), uint8(float64(c.G) * f), uint8(float64(c.B) * f), c.A,
	}
}

// keyedPure keys only the near-pure key color, for green parts. The spill
// of a green plate stays well under pureLo, so the plate keeps its color.
func keyedPure(m *image.NRGBA) *image.NRGBA {
	const pureLo, pureHi, greenSpill = 150.0, 210.0, 90.0
	out := image.NewNRGBA(m.Bounds())
	for i := 0; i < len(m.Pix); i += 4 {
		r, g, b := float64(m.Pix[i]), float64(m.Pix[i+1]), float64(m.Pix[i+2])
		spill := g - max(r, b)
		out.Pix[i], out.Pix[i+1], out.Pix[i+2] = m.Pix[i], m.Pix[i+1], m.Pix[i+2]
		if spill > pureLo {
			out.Pix[i+1] = clamp8(max(r, b) + greenSpill)
		}
		out.Pix[i+3] = clamp8(255 * min(1, max(0, (pureHi-spill)/(pureHi-pureLo))))
	}
	return out
}

// The raised rim of a lightning plate around its icon, drawn in the layout.
var rimColor = color.NRGBA{20, 26, 44, 255}

// rimW is the rim width of a kind: the Æmber rim of the print is wider.
func rimW(kind string) int {
	if kind == Amber {
		return 7 * scale
	}
	return 5 * scale
}

// rimLight is the lit outer edge of the rim, drawn so the rim reads as raised.
var rimLight = color.NRGBA{70, 92, 130, 255}

const rimLightW = scale

// clearOutline takes away the dark outline of a counter: the dark pixels
// that touch the clear outside, and the dark pixels joined to those. The
// printed power counter ends at its white edge, with no dark ring around it.
func clearOutline(m *image.NRGBA) {
	const clearA, dark = 32, 150
	b := m.Bounds()
	seen := make([]bool, b.Dx()*b.Dy())
	var queue []image.Point
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if m.NRGBAAt(x, y).A < clearA {
				seen[(y-b.Min.Y)*b.Dx()+x-b.Min.X] = true
				queue = append(queue, image.Pt(x, y))
			}
		}
	}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		for _, d := range [4]image.Point{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			q := p.Add(d)
			if !q.In(b) || seen[(q.Y-b.Min.Y)*b.Dx()+q.X-b.Min.X] {
				continue
			}
			if c := m.NRGBAAt(q.X, q.Y); max(c.R, c.G, c.B) >= dark {
				continue
			}
			seen[(q.Y-b.Min.Y)*b.Dx()+q.X-b.Min.X] = true
			m.SetNRGBA(q.X, q.Y, color.NRGBA{})
			queue = append(queue, q)
		}
	}
}
