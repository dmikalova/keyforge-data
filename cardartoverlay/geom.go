// Package cardartoverlay makes the card art overlay: the layers that the deck
// page draws on a Master Vault card image. The layers are the bonus icon
// sprites, the maverick markers and the house logo swaps.
//
// The column of bonus icons has five places. Each sprite is a stack of
// layers, and each layer belongs to one place or to all places:
//
//   - a plate at the place: the lightning plate, or the ribbon of a house;
//   - the Æmber gem of the place;
//   - an icon (capture, damage, draw, discard, power) or the badge of a
//     house (a bonus house icon), the same art at every place.
//
// Gemini restores the layers from scans, one sheet a group of layers. The
// code cuts the layers with fixed paths and stacks them at fixed places.
package cardartoverlay

import (
	"bufio"
	"fmt"
	"image"
	"math"
	"os"
	"strconv"
	"strings"
)

// Places is the number of places in the column.
const Places = 5

// Offs is the y offset of each place from place 1, in page px.
var Offs = [Places + 1]int{0, 0, 78, 156, 233, 311}

// The page is the 738 x 1048 card scan. A cell is the page window of one
// place, at scale page px a page px.
const (
	pageW, pageH   = 738, 1048
	cellX0, cellY0 = 28, 143 // the top left of the cell of place 1 (page px)
	cellPW, cellPH = 122, 129
	scale          = 4
	cellW, cellH   = cellPW * scale, cellPH * scale
)

// Pt is a page point.
type Pt struct{ X, Y float64 }

// CellOrigin is the page point of the top left of the cell of place k.
func CellOrigin(k int) Pt {
	return Pt{cellX0, float64(cellY0 + Offs[k])}
}

// pagePoint is the page point at the center of cell pixel (i, j) of place k.
func pagePoint(k, i, j int) Pt {
	o := CellOrigin(k)
	return Pt{o.X + (float64(i)+0.5)/scale, o.Y + (float64(j)+0.5)/scale}
}

// Poly is a closed polygon in page px.
type Poly []Pt

// ReadPoly reads a cut file: one "x y" vertex a line, # comments.
func ReadPoly(path string) (Poly, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var p Poly
	s := bufio.NewScanner(f)
	for s.Scan() {
		t := strings.Fields(s.Text())
		if len(t) == 0 || strings.HasPrefix(t[0], "#") {
			continue
		}
		if len(t) != 2 {
			return nil, fmt.Errorf("%s: bad vertex %q", path, s.Text())
		}
		x, err1 := strconv.ParseFloat(t[0], 64)
		y, err2 := strconv.ParseFloat(t[1], 64)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("%s: bad vertex %q", path, s.Text())
		}
		p = append(p, Pt{x, y})
	}
	if len(p) < 3 {
		return nil, fmt.Errorf("%s: %d vertices", path, len(p))
	}
	return p, s.Err()
}

// Inside reports whether page point q is inside p (even-odd rule).
func (p Poly) Inside(q Pt) bool {
	in := false
	for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
		a, b := p[i], p[j]
		if (a.Y > q.Y) != (b.Y > q.Y) && q.X < (b.X-a.X)*(q.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}

// Centroid is the area centroid of p.
func (p Poly) Centroid() Pt {
	var a, cx, cy float64
	for i := range p {
		u, v := p[i], p[(i+1)%len(p)]
		c := u.X*v.Y - v.X*u.Y
		a += c
		cx += (u.X + v.X) * c
		cy += (u.Y + v.Y) * c
	}
	return Pt{cx / (3 * a), cy / (3 * a)}
}

// Mask is the coverage of p in the cell of place k, 4 x 4 supersampled.
func (p Poly) Mask(k int) *image.Alpha {
	m := image.NewAlpha(image.Rect(0, 0, cellW, cellH))
	const ss = 4
	o := CellOrigin(k)
	for j := range cellH {
		for i := range cellW {
			n := 0
			for sj := range ss {
				for si := range ss {
					q := Pt{
						o.X + (float64(i)+(float64(si)+0.5)/ss)/scale,
						o.Y + (float64(j)+(float64(sj)+0.5)/ss)/scale,
					}
					if p.Inside(q) {
						n++
					}
				}
			}
			m.Pix[j*m.Stride+i] = uint8(math.Round(255 * float64(n) / ss / ss))
		}
	}
	return m
}

// Disc is the mask of a disc in the cell of place 1 (page px).
func Disc(c Pt, r float64) *image.Alpha {
	m := image.NewAlpha(image.Rect(0, 0, cellW, cellH))
	for j := range cellH {
		for i := range cellW {
			q := pagePoint(1, i, j)
			d := r - math.Hypot(q.X-c.X, q.Y-c.Y)
			m.Pix[j*m.Stride+i] = uint8(255 * math.Max(0, math.Min(1, d*scale+0.5)))
		}
	}
	return m
}
