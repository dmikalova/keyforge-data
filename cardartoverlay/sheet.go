package cardartoverlay

import (
	"image"
	"image/color"
	"image/draw"
	"math"
)

// A sheet is a 3 x 2 grid of cells on the key color, padded to 4:3, the
// Gemini aspect ratio closest to the grid. Gemini returns the sheet at its
// own size; Read scales it back and registers each cell.
const (
	sheetCols, sheetRows = 3, 2
	sheetMargin, cellGap = 24, 24
	sheetW               = 2*sheetMargin + sheetCols*cellW + (sheetCols-1)*cellGap
	sheetH               = sheetW * 3 / 4
	sheetAspect          = "4:3"
)

// Cell is one layer in a sheet.
type Cell struct {
	Layer string       // the layer it makes, for example gem-3
	Place int          // the place of the cell window
	Input *image.NRGBA // the reference, on the key outside the part
	Alt   *image.NRGBA // another reference of the same part, or nil
	Mask  *image.Alpha // the cut of the layer; nil: key the color
	Keyed bool         // with a Mask: key the color too, for layers with no green
	Keep  *image.Alpha // with Keyed: the part that is never keyed, or nil
	Green bool         // with Keyed: the part is green, so key only the pure key color
	Note  string       // where the reference comes from
}

// Sheet is one Gemini request: the cells and the brief.
type Sheet struct {
	Name  string
	Brief string
	Cells []Cell
	// Context is the whole column of a real card, in the spare cell after
	// the cells, or nil.
	Context     *image.NRGBA
	ContextNote string
}

// cellAt is the top left of cell i in a sheet.
func cellAt(i int) image.Point {
	return image.Pt(
		sheetMargin+(i%sheetCols)*(cellW+cellGap),
		sheetMargin+(i/sheetCols)*(cellH+cellGap),
	)
}

// Images returns the input sheet, and the sheet of other references or nil.
func (s *Sheet) Images() (in, alt *image.NRGBA) {
	in = filled(sheetW, sheetH, Key)
	if s.Context != nil && len(s.Cells) < sheetCols*sheetRows {
		p := cellAt(len(s.Cells))
		draw.Draw(
			in,
			image.Rectangle{p, p.Add(image.Pt(cellW, cellH))},
			s.Context,
			image.Point{},
			draw.Src,
		)
	}
	for i, c := range s.Cells {
		p := cellAt(i)
		draw.Draw(
			in,
			image.Rectangle{p, p.Add(image.Pt(cellW, cellH))},
			c.Input,
			image.Point{},
			draw.Src,
		)
		if c.Alt != nil && alt == nil {
			alt = filled(sheetW, sheetH, color.NRGBA{40, 40, 40, 255})
		}
	}
	if alt == nil {
		return in, nil
	}
	for i, c := range s.Cells {
		if c.Alt != nil {
			p := cellAt(i)
			draw.Draw(
				alt,
				image.Rectangle{p, p.Add(image.Pt(cellW, cellH))},
				c.Alt,
				image.Point{},
				draw.Src,
			)
		}
	}
	return in, alt
}

// Fit is where a cell of the input sits in the output, scaled to the sheet
// size: the cell point (u, v) is at output (X + S*u, Y + S*v).
type Fit struct {
	X, Y, S float64
	Score   float64
}

// Read cuts the cells out of a Gemini output sheet. It returns each cell
// image (cellW x cellH, alpha from the cut or the key) and its fit.
func (s *Sheet) Read(out *image.NRGBA) ([]*image.NRGBA, []Fit) {
	sized := resize(out, sheetW, sheetH)
	// A transparent reply is registered on the key color, as the inputs are.
	clearReply := hasClear(sized)
	reg := sized
	if clearReply {
		reg = filled(sheetW, sheetH, Key)
		over(reg, sized)
	}
	cells := make([]*image.NRGBA, len(s.Cells))
	fits := make([]Fit, len(s.Cells))
	for i, c := range s.Cells {
		p := cellAt(i)
		f := register(reg, c.Input, float64(p.X), float64(p.Y))
		fits[i] = f
		if clearReply {
			cells[i] = readClear(sized, f, c.Mask)
			continue
		}
		m := image.NewNRGBA(image.Rect(0, 0, cellW, cellH))
		for v := range cellH {
			for u := range cellW {
				px := bilinear(sized, f.X+f.S*(float64(u)+0.5), f.Y+f.S*(float64(v)+0.5))
				m.SetNRGBA(u, v, color.NRGBA{clamp8(px[0]), clamp8(px[1]), clamp8(px[2]), 255})
			}
		}
		switch {
		case c.Mask != nil && c.Keyed:
			k := keyed(m)
			if c.Green {
				k = keyedPure(m)
			}
			cells[i] = withAlpha(k, minAlpha(c.Mask, alphaOf(k)))
			if c.Keep != nil {
				keep(cells[i], m, c.Keep)
			}
		case c.Mask != nil:
			cells[i] = withAlpha(m, c.Mask)
		default:
			cells[i] = keyed(m)
		}
	}
	return cells, fits
}

// register finds the fit of the reference cell ref in out near (x0, y0):
// the shift and scale with the best normalized cross-correlation of
// luminance, on a coarse grid of shifts first, then at 1 px.
func register(out, ref *image.NRGBA, x0, y0 float64) Fit {
	const step = 4 // sample every step-th cell pixel
	type sample struct{ u, v, l float64 }
	var pts []sample
	var mean float64
	for v := step / 2; v < cellH; v += step {
		for u := step / 2; u < cellW; u += step {
			c := ref.NRGBAAt(u, v)
			l := lum(float64(c.R), float64(c.G), float64(c.B))
			pts = append(pts, sample{float64(u) + 0.5, float64(v) + 0.5, l})
			mean += l
		}
	}
	mean /= float64(len(pts))
	var sd float64
	for i := range pts {
		pts[i].l -= mean
		sd += pts[i].l * pts[i].l
	}
	score := func(x, y, sc float64) float64 {
		var sum, sx, sxx float64
		for _, p := range pts {
			c := bilinear(out, x+sc*p.u, y+sc*p.v)
			l := lum(c[0], c[1], c[2])
			sum += l * p.l
			sx += l
			sxx += l * l
		}
		n := float64(len(pts))
		v := sxx - sx*sx/n
		if v <= 0 || sd <= 0 {
			return -1
		}
		return sum / math.Sqrt(v*sd)
	}
	best := Fit{X: x0, Y: y0, S: 1, Score: score(x0, y0, 1)}
	try := func(x, y, sc float64) {
		if v := score(x, y, sc); v > best.Score {
			best = Fit{X: x, Y: y, S: sc, Score: v}
		}
	}
	for _, sc := range []float64{0.96, 0.98, 1, 1.02, 1.04} {
		// Keep the cell center in place while the scale changes.
		cx, cy := x0+cellW*(1-sc)/2, y0+cellH*(1-sc)/2
		for dy := -24.0; dy <= 24; dy += 4 {
			for dx := -24.0; dx <= 24; dx += 4 {
				try(cx+dx, cy+dy, sc)
			}
		}
	}
	c := best
	for _, ds := range []float64{-0.01, 0, 0.01} {
		for dy := -3.0; dy <= 3; dy++ {
			for dx := -3.0; dx <= 3; dx++ {
				try(c.X+dx, c.Y+dy, c.S+ds)
			}
		}
	}
	return best
}

func lum(r, g, b float64) float64 { return 0.299*r + 0.587*g + 0.114*b }

// hasClear tells if a reply has a transparent background.
func hasClear(m *image.NRGBA) bool {
	n := 0
	for i := 3; i < len(m.Pix); i += 4 {
		if m.Pix[i] < 128 {
			n++
		}
	}
	return n > len(m.Pix)/4/10
}

// readClear cuts a cell from a transparent reply: its own alpha, within the
// mask if there is one. No key color to take away, so no despill.
func readClear(sized *image.NRGBA, f Fit, mask *image.Alpha) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, cellW, cellH))
	for v := range cellH {
		for u := range cellW {
			x := f.X + f.S*(float64(u)+0.5) - 0.5
			y := f.Y + f.S*(float64(v)+0.5) - 0.5
			m.SetNRGBA(u, v, premulBilinear(sized, x, y))
		}
	}
	if mask == nil {
		return m
	}
	return withAlpha(m, minAlpha(mask, alphaOf(m)))
}
