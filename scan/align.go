package scan

import (
	"image"
	"math"
)

// RefW and RefH are the size of a Master Vault card image. The aligned
// crops use the same coordinates, at Scale times the size.
const (
	RefW = 300
	RefH = 420
)

// IconColumn is the box of the bonus icon column in a reference image. The
// match leaves it out, because the copy on the bed can have icons that the
// reference image does not have.
var IconColumn = image.Rect(8, 55, 74, 236)

// Inner is the part of a reference image that the match uses. The outer
// 10 pixels (about 2 mm) can be cut off on a miscut card, and the bed then
// shows the white paper there.
var Inner = image.Rect(10, 10, RefW-10, RefH-10)

// Ref is a reference card image in gray, with the mask of the pixels that
// the match uses.
type Ref struct {
	G    *Gray
	Mask []bool
}

// NewRef makes a reference from a card image. It leaves out the
// transparent pixels and the icon column.
func NewRef(img image.Image) *Ref {
	rgb := FromImage(img)
	a := Alpha(img)
	g := rgb.Gray()
	if g.W != RefW || g.H != RefH {
		g = resize(g, RefW, RefH)
		a = resize(a, RefW, RefH)
	}
	m := make([]bool, len(g.Pix))
	for i := range m {
		x, y := i%RefW, i/RefW
		p := image.Pt(x, y)
		m[i] = a.Pix[i] > 0.99 && p.In(Inner) && !p.In(IconColumn)
	}
	return &Ref{G: g, Mask: m}
}

// half returns the reference at half the size. A pixel is in the mask when
// its 4 pixels are.
func (r *Ref) half() *Ref {
	h := r.G.Half()
	m := make([]bool, len(h.Pix))
	for i := range m {
		x, y := 2*(i%h.W), 2*(i/h.W)
		w := r.G.W
		m[i] = r.Mask[y*w+x] && r.Mask[y*w+x+1] && r.Mask[(y+1)*w+x] && r.Mask[(y+1)*w+x+1]
	}
	return &Ref{G: h, Mask: m}
}

// resize scales an image with bilinear samples of box averages. It is for
// small changes of size only.
func resize(g *Gray, w, h int) *Gray {
	out := NewGray(w, h)
	sx, sy := float64(g.W)/float64(w), float64(g.H)/float64(h)
	for j := range h {
		for i := range w {
			out.Pix[j*w+i] = g.Bilinear((float64(i)+0.5)*sx-0.5, (float64(j)+0.5)*sy-0.5)
		}
	}
	return out
}

// Fit maps reference coordinates to the upright card. A reference point
// (r, s) is at the upright point p = Scale * Rot(Delta) * (r - 150, s - 210)
// + (OX, OY), in bed pixels from the centre of the card box. OX and OY are
// the offset of the print from the cut of the card.
type Fit struct {
	Delta float64 `json:"delta"`
	Scale float64 `json:"scale"`
	OX    float64 `json:"ox"`
	OY    float64 `json:"oy"`
	Score float64 `json:"score"`
}

// Map returns the upright point of a reference point.
func (f Fit) Map(r, s float64) (u, v float64) {
	t := f.Delta * math.Pi / 180
	c, sn := math.Cos(t), math.Sin(t)
	x, y := r-RefW/2, s-RefH/2
	return f.Scale*(c*x-sn*y) + f.OX, f.Scale*(sn*x+c*y) + f.OY
}

// level is an upright card image at a step of bed pixels for each pixel.
type level struct {
	g    *Gray
	step float64
}

func (l level) at(u, v float64) float32 {
	return l.g.Bilinear(u/l.step+float64(l.g.W-1)/2, v/l.step+float64(l.g.H-1)/2)
}

// score is the normalized cross-correlation of the reference and the
// card under a fit.
func score(ref *Ref, k float64, l level, f Fit) float64 {
	var n, sa, sb, saa, sbb, sab float64
	w := ref.G.W
	for i, on := range ref.Mask {
		if !on {
			continue
		}
		r := (float64(i%w) + 0.5) * k
		s := (float64(i/w) + 0.5) * k
		u, v := f.Map(r, s)
		a := float64(ref.G.Pix[i])
		b := float64(l.at(u, v))
		n++
		sa += a
		sb += b
		saa += a * a
		sbb += b * b
		sab += a * b
	}
	return ncc(n, sa, sb, saa, sbb, sab)
}

func ncc(n, sa, sb, saa, sbb, sab float64) float64 {
	if n == 0 {
		return 0
	}
	va := saa - sa*sa/n
	vb := sbb - sb*sb/n
	if va <= 0 || vb <= 0 {
		return 0
	}
	return (sab - sa*sb/n) / math.Sqrt(va*vb)
}

// Align finds the fit of a reference on an upright card: the turn, the
// scale and the offset of the print. It searches a coarse grid at a
// quarter of the reference size, then refines at the full size. scale0 is
// the expected scale, from the size of the card box.
func Align(ref *Ref, bed *Bed, frame Frame, box Box, scale0 float64) Fit {
	// The fine level has about 1.25 pixels for each reference pixel.
	step := scale0 * 0.8
	w := int(box.H/step) + 40
	h := int(box.W/step) + 40
	fine := level{g: frame.Gray(bed, w, h, step), step: step}
	coarse := level{g: fine.g.Half().Half(), step: 4 * step}
	r2 := ref.half().half()
	best := Fit{Score: math.Inf(-1)}
	for ds := -0.08; ds <= 0.0801; ds += 0.04 {
		for dl := -0.8; dl <= 0.801; dl += 0.4 {
			for ox := -96.0; ox <= 96; ox += 12 {
				for oy := -96.0; oy <= 96; oy += 12 {
					f := Fit{Delta: dl, Scale: scale0 + ds, OX: ox, OY: oy}
					if s := score(r2, 4, coarse, f); s > best.Score {
						f.Score = s
						best = f
					}
				}
			}
		}
	}
	mid := level{g: fine.g.Half(), step: 2 * step}
	best = refine(ref.half(), 2, mid, best, [4]float64{0.2, 0.02, 6, 6}, 3)
	return refine(ref, 1, fine, best, [4]float64{0.05, 0.005, 1.5, 1.5}, 4)
}

// refine improves a fit by a pattern search: it tries a step up and down
// on each parameter and halves the steps when no try is better.
func refine(ref *Ref, k float64, l level, f Fit, steps [4]float64, rounds int) Fit {
	f.Score = score(ref, k, l, f)
	for range rounds {
		for {
			improved := false
			for p := range 4 {
				for _, sign := range []float64{-1, 1} {
					g := f
					switch p {
					case 0:
						g.Delta += sign * steps[0]
					case 1:
						g.Scale += sign * steps[1]
					case 2:
						g.OX += sign * steps[2]
					case 3:
						g.OY += sign * steps[3]
					}
					if s := score(ref, k, l, g); s > f.Score {
						g.Score = s
						f = g
						improved = true
					}
				}
			}
			if !improved {
				break
			}
		}
		for p := range steps {
			steps[p] /= 2
		}
	}
	return f
}

// Thumb is a small gray image for the identification.
const (
	ThumbW = 60
	ThumbH = 84
)

// RefThumb returns the thumbnail of a reference and its mask.
func RefThumb(ref *Ref) (*Gray, []bool) {
	k := RefW / ThumbW
	out := NewGray(ThumbW, ThumbH)
	m := make([]bool, ThumbW*ThumbH)
	for j := range ThumbH {
		for i := range ThumbW {
			var acc float32
			all := true
			for dy := range k {
				for dx := range k {
					p := (j*k+dy)*RefW + i*k + dx
					acc += ref.G.Pix[p]
					all = all && ref.Mask[p]
				}
			}
			out.Pix[j*ThumbW+i] = acc / float32(k*k)
			m[j*ThumbW+i] = all
		}
	}
	return out, m
}

// CardThumb returns the thumbnail of an upright card at a scale, without a
// fit: the print centre at the box centre.
func CardThumb(bed *Bed, frame Frame, scale float64) *Gray {
	return frame.Gray(bed, ThumbW, ThumbH, scale*RefW/ThumbW)
}

// ThumbScore is the best normalized cross-correlation of a reference
// thumbnail and a card thumbnail over small shifts.
func ThumbScore(ref *Gray, mask []bool, card *Gray) float64 {
	const shift = 2
	best := math.Inf(-1)
	for dy := -shift; dy <= shift; dy++ {
		for dx := -shift; dx <= shift; dx++ {
			var n, sa, sb, saa, sbb, sab float64
			for j := range ThumbH {
				for i := range ThumbW {
					p := j*ThumbW + i
					if !mask[p] {
						continue
					}
					a := float64(ref.Pix[p])
					b := float64(card.At(i+dx, j+dy))
					n++
					sa += a
					sb += b
					saa += a * a
					sbb += b * b
					sab += a * b
				}
			}
			best = max(best, ncc(n, sa, sb, saa, sbb, sab))
		}
	}
	return best
}

// BorderScore is the fit score below which a card counts as a card with a
// special border, for example the Dragonscale border of some Dark Matter
// decks. On the first 3 beds the normal cards had a fit score of 0.93 or
// more.
const BorderScore = 0.85

// Anchors are the boxes of the fallback fit: the house badge and the art.
// The frame and the text box are left out, because a special border
// changes them.
var Anchors = []image.Rectangle{image.Rect(10, 8, 62, 60), ArtBox}

// Only returns the reference with the mask cut to some boxes.
func (r *Ref) Only(boxes ...image.Rectangle) *Ref {
	m := make([]bool, len(r.Mask))
	for i, on := range r.Mask {
		p := image.Pt(i%r.G.W, i/r.G.W)
		for _, b := range boxes {
			if on && p.In(b) {
				m[i] = true
			}
		}
	}
	return &Ref{G: r.G, Mask: m}
}

// AlignCard aligns a card on the full reference. If the fit is poor, it
// aligns again on the anchors only, and reports a special border.
func AlignCard(ref *Ref, bed *Bed, frame Frame, box Box) (Fit, bool) {
	fit := Align(ref, bed, frame, box, ScaleOf(box))
	if fit.Score >= BorderScore {
		return fit, false
	}
	anchor := Align(ref.Only(Anchors...), bed, frame, box, ScaleOf(box))
	return anchor, true
}
