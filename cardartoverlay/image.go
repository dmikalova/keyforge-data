package cardartoverlay

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg" // Gemini returns JPEG or PNG.
	"image/png"
	"math"
	"os"
	"strings"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // Master Vault images.
	xwebp "golang.org/x/image/webp"
)

// Key is the flat background of the sheets: the parts sit on it, and the
// icons are keyed from it.
var Key = color.NRGBA{0, 255, 0, 255}

// Hide marks the part of a reference that the place above covers on a card.
var Hide = color.NRGBA{255, 0, 255, 255}

func loadImage(path string) (*image.NRGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	// The registered WebP decoder gives premultiplied pixels, which loses the
	// color of faint pixels: an accepted layer must load as it was written.
	if strings.HasSuffix(path, ".webp") {
		m, err := xwebp.Decode(f)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return toNRGBA(m), nil
	}
	m, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return toNRGBA(m), nil
}

func toNRGBA(m image.Image) *image.NRGBA {
	if n, ok := m.(*image.NRGBA); ok && n.Bounds().Min == (image.Point{}) {
		return n
	}
	b := m.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), m, b.Min, draw.Src)
	return out
}

func savePNG(path string, m image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, m); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func filled(w, h int, c color.NRGBA) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(m, m.Bounds(), &image.Uniform{c}, image.Point{}, draw.Src)
	return m
}

// bilinear samples m at the point (x, y) in pixel units (pixel centers at
// +0.5), clamped at the edges, as 0..255 floats.
func bilinear(m *image.NRGBA, x, y float64) [4]float64 {
	b := m.Bounds()
	x, y = x-0.5, y-0.5
	x0, y0 := int(math.Floor(x)), int(math.Floor(y))
	fx, fy := x-float64(x0), y-float64(y0)
	var out [4]float64
	for _, s := range [4]struct {
		dx, dy int
		w      float64
	}{{0, 0, (1 - fx) * (1 - fy)}, {1, 0, fx * (1 - fy)}, {0, 1, (1 - fx) * fy}, {1, 1, fx * fy}} {
		px := min(max(x0+s.dx, 0), b.Dx()-1)
		py := min(max(y0+s.dy, 0), b.Dy()-1)
		o := m.PixOffset(px, py)
		for c := range 4 {
			out[c] += float64(m.Pix[o+c]) * s.w
		}
	}
	return out
}

func clamp8(v float64) uint8 {
	return uint8(math.Max(0, math.Min(255, math.Round(v))))
}

// CropCell cuts the cell of place k out of a page image of any size, at
// scale.
func CropCell(page *image.NRGBA, k int) *image.NRGBA { return cropCellAt(page, k, 0, 0) }

// cropCellAt is CropCell with the page shifted by (dx, dy) cell px.
func cropCellAt(page *image.NRGBA, k int, dx, dy float64) *image.NRGBA {
	sx := float64(page.Bounds().Dx()) / pageW
	sy := float64(page.Bounds().Dy()) / pageH
	out := image.NewNRGBA(image.Rect(0, 0, cellW, cellH))
	for j := range cellH {
		for i := range cellW {
			q := pagePoint(k, i, j)
			c := bilinear(page, (q.X+dx/scale)*sx, (q.Y+dy/scale)*sy)
			out.SetNRGBA(i, j, color.NRGBA{clamp8(c[0]), clamp8(c[1]), clamp8(c[2]), 255})
		}
	}
	return out
}

// onKey puts the pixels of m under mask on the key color.
func onKey(m *image.NRGBA, mask *image.Alpha) *image.NRGBA {
	out := filled(cellW, cellH, Key)
	for j := range cellH {
		for i := range cellW {
			a := float64(mask.AlphaAt(i, j).A) / 255
			c := m.NRGBAAt(i, j)
			out.SetNRGBA(i, j, color.NRGBA{
				clamp8(float64(c.R)*a + float64(Key.R)*(1-a)),
				clamp8(float64(c.G)*a + float64(Key.G)*(1-a)),
				clamp8(float64(c.B)*a + float64(Key.B)*(1-a)),
				255,
			})
		}
	}
	return out
}

// withAlpha returns m with its alpha set to mask.
func withAlpha(m *image.NRGBA, mask *image.Alpha) *image.NRGBA {
	out := image.NewNRGBA(m.Bounds())
	copy(out.Pix, m.Pix)
	for j := range cellH {
		for i := range cellW {
			out.Pix[out.PixOffset(i, j)+3] = mask.AlphaAt(i, j).A
		}
	}
	return out
}

// keyed returns m with alpha from the distance to the green key, and the
// green spill taken out of the edge pixels. Use it only on layers with no
// green in them: the Mars ribbon is green.
func keyed(m *image.NRGBA) *image.NRGBA {
	out := image.NewNRGBA(m.Bounds())
	for j := range m.Bounds().Dy() {
		for i := range m.Bounds().Dx() {
			c := m.NRGBAAt(i, j)
			spill := float64(c.G) - math.Max(float64(c.R), float64(c.B))
			a := math.Max(0, math.Min(1, (110-spill)/70))
			if spill > 0 {
				c.G = uint8(math.Max(float64(c.R), float64(c.B)))
			}
			c.A = clamp8(255 * a)
			out.SetNRGBA(i, j, c)
		}
	}
	return out
}

// over draws src over dst (both cells).
func over(dst, src *image.NRGBA) {
	draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Over)
}

// resize scales m to w x h.
func resize(m image.Image, w, h int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(out, out.Bounds(), m, m.Bounds(), xdraw.Src, nil)
	return out
}

func alphaOf(m *image.NRGBA) *image.Alpha {
	out := image.NewAlpha(m.Bounds())
	for i := range out.Pix {
		out.Pix[i] = m.Pix[4*i+3]
	}
	return out
}

func minAlpha(a, b *image.Alpha) *image.Alpha {
	out := image.NewAlpha(a.Bounds())
	for i := range out.Pix {
		out.Pix[i] = min(a.Pix[i], b.Pix[i])
	}
	return out
}

// greenish reports whether a house color is green enough that keying would
// cut into it.
func greenish(c color.NRGBA) bool {
	return int(c.G) > max(int(c.R), int(c.B))
}

// The page rectangle of the whole bonus-icon column, in page px.
var columnRect = struct{ X0, Y0, X1, Y1 float64 }{22, 138, 156, 590}

// columnCell scales the whole column of a page image into a cell, centered
// on the key, as context for a sheet.
func columnCell(page *image.NRGBA) *image.NRGBA {
	sx := float64(page.Bounds().Dx()) / pageW
	sy := float64(page.Bounds().Dy()) / pageH
	r := image.Rect(
		int(columnRect.X0*sx), int(columnRect.Y0*sy),
		int(columnRect.X1*sx), int(columnRect.Y1*sy),
	)
	w, h := columnRect.X1-columnRect.X0, columnRect.Y1-columnRect.Y0
	s := min(cellW/w, cellH/h)
	dw, dh := int(w*s), int(h*s)
	out := filled(cellW, cellH, Key)
	x0, y0 := (cellW-dw)/2, (cellH-dh)/2
	draw.Draw(
		out,
		image.Rect(x0, y0, x0+dw, y0+dh),
		resize(page.SubImage(r), dw, dh),
		image.Point{},
		draw.Src,
	)
	return out
}

// meanColor is the mean color of the opaque pixels of m.
func meanColor(m *image.NRGBA) color.NRGBA {
	var r, g, b, n float64
	for i := 0; i+3 < len(m.Pix); i += 4 {
		if m.Pix[i+3] > 128 {
			r += float64(m.Pix[i])
			g += float64(m.Pix[i+1])
			b += float64(m.Pix[i+2])
			n++
		}
	}
	if n == 0 {
		return color.NRGBA{}
	}
	return color.NRGBA{clamp8(r / n), clamp8(g / n), clamp8(b / n), 255}
}

// outline paints c on the pixels of m inside mask that are within
// outlineW px of its edge.
const outlineW = 5

func outline(m *image.NRGBA, mask *image.Alpha, c color.NRGBA) {
	in := func(x, y int) bool {
		return image.Pt(x, y).In(mask.Rect) && mask.AlphaAt(x, y).A > 127
	}
	for y := range cellH {
		for x := range cellW {
			if !in(x, y) {
				continue
			}
		edge:
			for dy := -outlineW; dy <= outlineW; dy++ {
				for dx := -outlineW; dx <= outlineW; dx++ {
					if dx*dx+dy*dy <= outlineW*outlineW && !in(x+dx, y+dy) {
						m.SetNRGBA(x, y, c)
						break edge
					}
				}
			}
		}
	}
}

// mvW and mvH are the size of a Master Vault card image.
const (
	mvW = 300
	mvH = 420
)

// mvOnPage draws a Master Vault image on the page frame: page point (x, y)
// is Master Vault point ((x+6)*0.4, y*0.4) at mvW.
func mvOnPage(mv *image.NRGBA) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, pageW, pageH))
	k := float64(pageToCanvas) / canvasScale * float64(mv.Bounds().Dx()) / mvW
	for y := range pageH {
		for x := range pageW {
			c := bilinear(mv, (float64(x)+0.5+pageShiftX)*k, (float64(y)+0.5)*k)
			out.SetNRGBA(x, y, color.NRGBA{clamp8(c[0]), clamp8(c[1]), clamp8(c[2]), 255})
		}
	}
	return out
}

// minLookCorr is the least luminance correlation between a Master Vault
// crop and the scan of the same card for the Master Vault crop to serve.
const minLookCorr = 0.6

// corr is the correlation of the luminance of a and b where mask is set.
func corr(a, b *image.NRGBA, mask *image.Alpha) float64 {
	var sa, sb, sab, saa, sbb, n float64
	for y := 0; y < cellH; y += 2 {
		for x := 0; x < cellW; x += 2 {
			if mask.AlphaAt(x, y).A < 128 {
				continue
			}
			ca, cb := a.NRGBAAt(x, y), b.NRGBAAt(x, y)
			la := lum(float64(ca.R), float64(ca.G), float64(ca.B))
			lb := lum(float64(cb.R), float64(cb.G), float64(cb.B))
			sa += la
			sb += lb
			sab += la * lb
			saa += la * la
			sbb += lb * lb
			n++
		}
	}
	va, vb := saa-sa*sa/n, sbb-sb*sb/n
	if n == 0 || va <= 0 || vb <= 0 {
		return 0
	}
	return (sab - sa*sb/n) / math.Sqrt(va*vb)
}
