package main

import (
	"fmt"
	"html"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg" // The print-and-play cards are JPEG.
	"math"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"github.com/dmikalova/keyforge-data/scan"
)

// magenta is the key color of the Gemini round trip.
var magenta = color.NRGBA{255, 0, 255, 255}

// The card size at partScale.
const (
	cardW4 = scan.RefW * partScale
	cardH4 = scan.RefH * partScale
)

// writePack writes the Gemini pack of a part: the references, the master,
// the outline mask and the prompt.
func (j *partsJob) writePack(p *rasterPart) error {
	dir := filepath.Join(j.gemini, p.Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	w, h := p.master.Rect.Dx(), p.master.Rect.Dy()
	files := map[string]image.Image{
		"mask.png":            maskPNG(p.mask),
		"master-4x.png":       p.master,
		"master-4x-keyed.png": onColor(p.master, magenta),
	}
	for i, c := range p.cuts[:min(3, len(p.cuts))] {
		files[fmt.Sprintf("scan-%d-%s.png", i+1, c.name)] = c.s.rgb.Image()
	}
	kind, _, _ := strings.Cut(p.Name, "-")
	for i, f := range j.pnp[kind] {
		img, err := pnpCrop(f, p.Box)
		if err != nil {
			return err
		}
		files[fmt.Sprintf("reference-pnp-%d.png", i+1)] = img
	}
	icons := []string{"stat/aember.png"}
	if kind == "plate" {
		icons = []string{"bonus/aember.png", "bonus/capture.png", "bonus/damage.png",
			"bonus/draw.png", "bonus/discard.png", "bonus/power.png"}
	}
	for _, f := range icons {
		img, err := readImageFile(filepath.Join(j.assets, f))
		if err != nil {
			return err
		}
		files["icon-"+strings.ReplaceAll(f, "/", "-")] = img
	}
	for name, img := range files {
		if err := writePNG(filepath.Join(dir, name), img); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(dir, "prompt.md"), []byte(packPrompt(p, kind, w, h)), 0o644)
}

func packPrompt(p *rasterPart, kind string, w, h int) string {
	look := "The part is the house ribbon of a KeyForge card, behind 1 printed Æmber\n" +
		"pip. Paint it in grays only: mid gray (#808080) is the flat ribbon color,\n" +
		"darker gray is shadow and the outline, lighter gray is highlight. We tint\n" +
		"it with the house color later. Match the shape and the bevel of the\n" +
		"reference. Do not paint the Æmber pip. Its round area shows the ribbon.\n"
	if kind == "plate" {
		look = "The part is the enhancement plate of a KeyForge card: a narrow vertical\n" +
			"plate behind 3 bonus icons. Match the print-and-play reference: a bright,\n" +
			"painted blue plate with a dark outline and glowing white-blue lightning\n" +
			"bolts. Do not paint the icons. The round areas where the icons go show\n" +
			"the plate only.\n" +
			"The reference-pnp images show a plate of 2 icons under a house ribbon.\n" +
			"Use only the look of their blue plate.\n"
	}
	return fmt.Sprintf(`# Gemini prompt: %[1]s

Attach these files: mask.png, master-4x-keyed.png, the reference-pnp-*.png
files and the scan-*.png files. Paste the prompt below.

---

Paint one game graphic. The output image must be exactly %[2]d x %[3]d pixels.

%[4]s
Rules:

- Keep the outline of mask.png exactly. White in mask.png is the part.
  Black is outside the part.
- Paint the background, outside the part, solid magenta #FF00FF.
- Paint nothing outside the mask. No text, no letters, no logo, no frame.
- Do not add a glow or a shadow outside the mask.
- master-4x-keyed.png is our rough average of scans. Use it for the
  position of the parts. Use the reference images for the look.
- Return a PNG.

---

Import the result:

    go run ./cmd/kfdata raster-import -part %[1]s -in <result.png>

Samples: %[5]s
`, p.Name, w, h, look, strings.Join(p.Samples, ", "))
}

// maskPNG is the outline mask: white in the part, black outside.
func maskPNG(m *scan.Gray) *image.Gray {
	out := image.NewGray(image.Rect(0, 0, m.W, m.H))
	for i, v := range m.Pix {
		if v >= 0.5 {
			out.Pix[i] = 255
		}
	}
	return out
}

// onColor draws an image over a solid color.
func onColor(img image.Image, c color.Color) *image.NRGBA {
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Rect, &image.Uniform{c}, image.Point{}, draw.Src)
	draw.Draw(out, out.Rect, img, img.Bounds().Min, draw.Over)
	return out
}

// pnpCrop cuts a box of reference pixels from a print-and-play card at
// partScale.
func pnpCrop(file string, box image.Rectangle) (image.Image, error) {
	img, err := readImageFile(file)
	if err != nil {
		return nil, err
	}
	k := float64(img.Bounds().Dx()) / scan.RefW
	src := image.Rect(int(float64(box.Min.X)*k), int(float64(box.Min.Y)*k),
		int(float64(box.Max.X)*k), int(float64(box.Max.Y)*k))
	sub := scan.ToNRGBA(img).SubImage(src)
	return scaleImage(sub, box.Dx()*partScale, box.Dy()*partScale), nil
}

// panel is one image of the proof sheet.
type panel struct {
	label string
	img   image.Image
}

// proof writes the comparison sheet (PNG) and a local HTML page.
func (j *partsJob) proof(plate, ribbon *rasterPart) (string, error) {
	dir := filepath.Join(j.out, "proof")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	rows, err := j.plateRows(plate)
	if err != nil {
		return "", err
	}
	cardRow, err := j.plateCardRow(plate)
	if err != nil {
		return "", err
	}
	rows = append(rows, cardRow)
	fit, aemberRow, err := j.aemberRow()
	if err != nil {
		return "", err
	}
	ribRows, err := j.ribbonRows(ribbon, fit)
	if err != nil {
		return "", err
	}
	rows = append(rows, ribRows...)
	rows = append(rows, aemberRow)
	sheet := filepath.Join(dir, "sheet.png")
	if err := writePNG(sheet, drawSheet(rows)); err != nil {
		return "", err
	}
	return sheet, writeHTML(dir, rows)
}

// paste draws src over dst with the top left of src at p.
func paste(dst draw.Image, src image.Image, p image.Point) {
	r := image.Rectangle{Min: p, Max: p.Add(src.Bounds().Size())}
	draw.Draw(dst, r, src, src.Bounds().Min, draw.Over)
}

// down scales an image at partScale to the scale s (1 is 300 x 420).
func down(img image.Image, s int) *image.NRGBA {
	b := img.Bounds()
	return scaleImage(img, b.Dx()*s/partScale, b.Dy()*s/partScale)
}

// background is the color behind a part on the proof sheet.
var background = color.NRGBA{60, 60, 60, 255}

// iconLayer draws the scanned bonus icons (scan-sprites) at the places from
// first on a transparent card. Each icon keeps only its disc, so the plate
// of the scan does not cover the plate master.
func (j *partsJob) iconLayer(icons []string, first int) (*image.NRGBA, error) {
	out := image.NewNRGBA(image.Rect(0, 0, cardW4, cardH4))
	for k, kind := range icons {
		img, err := readImageFile(filepath.Join(j.sprites.out, "bonus", kind+".png"))
		if err != nil {
			return nil, err
		}
		b := img.Bounds()
		s := scaleImage(img, b.Dx()*partScale/spriteScale, b.Dy()*partScale/spriteScale)
		cx, cy := (scan.ColumnX-cellX0)*partScale, float64(s.Rect.Dy())/2
		r := bonusIconRadius * partScale
		for y := range s.Rect.Dy() {
			for x := range s.Rect.Dx() {
				d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
				a := smoothstep(r+2, r-2, d)
				i := s.PixOffset(x, y) + 3
				s.Pix[i] = uint8(float64(s.Pix[i])*a + 0.5)
			}
		}
		paste(out, s, image.Pt(cellX0*partScale, int((slotY(first+k)-cellHalf)*partScale)))
	}
	return out, nil
}

// plateCard picks the plate sample to compose: Sacro-Alien if it is there.
func plateCard(p *rasterPart) *partSample {
	for _, c := range p.cuts {
		if strings.Contains(c.name, "sacro-alien") {
			return c
		}
	}
	return p.cuts[0]
}

// plateRows are the plate panels at 1 x and 2 x: our master, the Keyteki
// base, the composed cards and the scan.
func (j *partsJob) plateRows(p *rasterPart) ([][]panel, error) {
	c := plateCard(p)
	base := scaleImage(c.ref.Image(), cardW4, cardH4)
	icons, err := j.iconLayer(c.icons, 0)
	if err != nil {
		return nil, err
	}
	ours := onColor(base, color.Black)
	paste(ours, p.master, p.Box.Min.Mul(partScale))
	paste(ours, icons, image.Point{})
	scanned := scaleImage(c.crop.Image(), cardW4, cardH4)
	var kt, ktCard *image.NRGBA
	if j.keyteki != "" {
		img, err := readImageFile(filepath.Join(j.keyteki, "base-3.png"))
		if err != nil {
			return nil, err
		}
		h := int((slotY(2) + capBottom - slotY(0) + capTop) * partScale)
		b := img.Bounds()
		kt = scaleImage(img, b.Dx()*h/b.Dy(), h)
		ktCard = onColor(base, color.Black)
		paste(
			ktCard,
			kt,
			image.Pt(int(math.Round(plateX0*partScale)), int((slotY(0)-capTop)*partScale)),
		)
		paste(ktCard, icons, image.Point{})
	}
	var rows [][]panel
	for _, s := range []int{1, 2} {
		row := []panel{
			{fmt.Sprintf("plate 0+3 master %dx", s), down(onColor(p.master, background), s)},
		}
		if kt != nil {
			row = append(
				row,
				panel{fmt.Sprintf("Keyteki base-3 %dx", s), down(onColor(kt, background), s)},
			)
		}
		row = append(row, panel{fmt.Sprintf("ours on %s %dx", c.name, s), down(ours, s)})
		if ktCard != nil {
			row = append(row, panel{fmt.Sprintf("Keyteki on card %dx", s), down(ktCard, s)})
		}
		row = append(row, panel{fmt.Sprintf("scan %dx", s), down(scanned, s)})
		rows = append(rows, row)
	}
	return rows, nil
}

// plateCardRow composes the plate master on the Master Vault image of each
// plate sample, at 2 x, next to the scan of the card.
func (j *partsJob) plateCardRow(p *rasterPart) ([]panel, error) {
	var row []panel
	for _, c := range p.cuts {
		icons, err := j.iconLayer(c.icons, 0)
		if err != nil {
			return nil, err
		}
		ours := onColor(scaleImage(c.ref.Image(), cardW4, cardH4), color.Black)
		paste(ours, p.master, p.Box.Min.Mul(partScale))
		paste(ours, icons, image.Point{})
		row = append(row,
			panel{"composed " + c.name + " 2x", down(ours, 2)},
			panel{"scan 2x", down(scaleImage(c.crop.Image(), cardW4, cardH4), 2)},
		)
	}
	return row, nil
}

// pipFit is the place of the printed Æmber asset that matches the scan:
// its scale from asset pixels to partScale pixels and its centre offset
// from the column point of the place, in reference pixels.
type pipFit struct {
	k, dx, dy, err float64
	asset          image.Image
}

// goldBox is the box of the gold pixels of an image.
func goldBox(img *image.NRGBA) image.Rectangle {
	var r image.Rectangle
	b := img.Rect
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			if c.R > 110 && int(c.R)-int(c.B) > 50 {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

// aemberRow fits stat/aember.png on the scanned bonus Æmber (scan-sprites
// bonus/amber.png, at scan.CropScale) and shows the overlay.
func (j *partsJob) aemberRow() (pipFit, []panel, error) {
	sp, err := readImageFile(filepath.Join(j.sprites.out, "bonus", "amber.png"))
	if err != nil {
		return pipFit{}, nil, err
	}
	asset, err := readImageFile(filepath.Join(j.assets, "stat", "aember.png"))
	if err != nil {
		return pipFit{}, nil, err
	}
	cell := onColor(sp, color.White)
	a := scan.ToNRGBA(asset)
	ic := image.Pt(int((scan.ColumnX-cellX0)*spriteScale), cell.Rect.Dy()/2)
	r := int(math.Round(bonusIconRadius * spriteScale * 0.9))
	disc, _ := cell.SubImage(image.Rect(ic.X-r, ic.Y-r, ic.X+r, ic.Y+r)).(*image.NRGBA)
	sb, ab := goldBox(disc), alphaBox(a)
	s0 := (float64(sb.Dx())/float64(ab.Dx()) + float64(sb.Dy())/float64(ab.Dy())) / 2
	best := pipFit{err: math.Inf(1)}
	var bestImg *image.NRGBA
	var bestAt image.Point
	for ds := -24; ds <= 8; ds += 2 {
		s := s0 * (1 + float64(ds)/100)
		img := scaleImage(
			a,
			int(math.Round(float64(a.Rect.Dx())*s)),
			int(math.Round(float64(a.Rect.Dy())*s)),
		)
		g := alphaBox(img)
		c0 := sb.Min.Add(sb.Size().Div(2)).Sub(g.Min.Add(g.Size().Div(2)))
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				at := c0.Add(image.Pt(dx, dy))
				if e := overlayErr(cell, img, at); e < best.err {
					best.err, best.k, bestImg, bestAt = e, s, img, at
				}
			}
		}
	}
	k := float64(spriteScale)
	ctr := bestAt.Add(bestImg.Rect.Size().Div(2))
	best.dx = cellX0 + float64(ctr.X)/k - scan.ColumnX
	best.dy = float64(ctr.Y)/k - cellHalf
	best.k = best.k * partScale / k
	best.asset = a
	fitted := onColor(cell, color.White)
	paste(fitted, bestImg, bestAt)
	blend := image.NewNRGBA(cell.Rect)
	diff := image.NewNRGBA(cell.Rect)
	for i := 0; i < len(cell.Pix); i += 4 {
		for c := range 3 {
			p, q := int(cell.Pix[i+c]), int(fitted.Pix[i+c])
			blend.Pix[i+c] = uint8((p + q) / 2)
			diff.Pix[i+c] = uint8(min(4*abs(p-q), 255))
		}
		blend.Pix[i+3], diff.Pix[i+3] = 255, 255
	}
	label := fmt.Sprintf("asset w %.1f ref px, offset %+.1f %+.1f, err %.3f",
		float64(a.Rect.Dx())*best.k/partScale, best.dx, best.dy, best.err)
	row := []panel{{"scanned bonus Æmber 5x", cell}, {"stat/aember.png fitted", fitted},
		{"50% blend", blend}, {"diff x4: " + label, diff}}
	return best, row, nil
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// overlayErr is the mean absolute difference between a cell and an image
// drawn at a point, over the opaque pixels of the image.
func overlayErr(cell, img *image.NRGBA, at image.Point) float64 {
	var sum float64
	n := 0
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			q := img.PixOffset(x, y)
			if img.Pix[q+3] < 230 {
				continue
			}
			px, py := x+at.X, y+at.Y
			if px < 0 || py < 0 || px >= cell.Rect.Dx() || py >= cell.Rect.Dy() {
				continue
			}
			p := cell.PixOffset(px, py)
			for c := range 3 {
				sum += math.Abs(float64(cell.Pix[p+c]) - float64(img.Pix[q+c]))
			}
			n += 3
		}
	}
	if n == 0 {
		return math.Inf(1)
	}
	return sum / float64(n) / 255
}

// drawPip draws the printed Æmber asset at a place of a card at partScale.
func drawPip(dst draw.Image, f pipFit, place int) {
	b := f.asset.Bounds()
	img := scaleImage(
		f.asset,
		int(math.Round(float64(b.Dx())*f.k)),
		int(math.Round(float64(b.Dy())*f.k)),
	)
	cx := (scan.ColumnX + f.dx) * partScale
	cy := (slotY(place) + f.dy) * partScale
	paste(dst, img, image.Pt(int(cx)-img.Rect.Dx()/2, int(cy)-img.Rect.Dy()/2))
}

// The column view of the tint test, in reference pixels.
var tintView = image.Rect(0, 40, 100, 140)

// ribbonRows tint the gray ribbon with the house color of the Master Vault
// image of each scanned ribbon card, and compare the result with that
// image and with the scan.
func (j *partsJob) ribbonRows(p *rasterPart, fit pipFit) ([][]panel, error) {
	rows := [][]panel{{
		{"ribbon gray master 1x", down(onColor(p.master, background), 1)},
		{"ribbon gray master 2x", down(onColor(p.master, background), 2)},
	}}
	seen := map[string]bool{}
	var row []panel
	var report strings.Builder
	view := image.Rectangle{Min: tintView.Min.Mul(partScale), Max: tintView.Max.Mul(partScale)}
	for _, c := range p.cuts {
		if seen[c.house] {
			continue
		}
		seen[c.house] = true
		base := scaleImage(c.ref.Image(), cardW4, cardH4)
		t := boxColor(c.ref, ribbonColorBox, 1)
		comp := onColor(base, color.Black)
		paste(comp, tintRibbon(p.master, t), p.Box.Min.Mul(partScale))
		drawPip(comp, fit, 0)
		scanned := scaleImage(c.crop.Image(), cardW4, cardH4)
		mv, sc := ribbonErr(p, comp, base), ribbonErr(p, comp, scanned)
		fmt.Fprintf(&report, "%-14s %-36s tint #%02x%02x%02x  vs MV %.3f  vs scan %.3f\n",
			c.house, c.name, int(t[0]*255), int(t[1]*255), int(t[2]*255), mv, sc)
		if len(rows) == 1 {
			rows = append(rows, []panel{
				{"ribbon on " + c.name + " 1x", down(comp, 1)},
				{
					"scan 1x",
					down(scanned, 1),
				},
				{"ribbon 2x", down(comp, 2)},
				{"scan 2x", down(scanned, 2)},
			})
		}
		row = append(
			row,
			panel{fmt.Sprintf("%s ours %.2f/%.2f", c.house, mv, sc), down(comp.SubImage(view), 2)},
			panel{
				"MV",
				down(base.SubImage(view), 2),
			},
			panel{"scan", down(scanned.SubImage(view), 2)},
		)
		if len(row) == 9 {
			rows = append(rows, row)
			row = nil
		}
	}
	if row != nil {
		rows = append(rows, row)
	}
	err := os.WriteFile(
		filepath.Join(j.out, "proof", "ribbon-tint.txt"),
		[]byte(report.String()),
		0o644,
	)
	return rows, err
}

// ribbonErr is the mean absolute difference between two cards at
// partScale, over the ribbon mask outside the pip.
func ribbonErr(p *rasterPart, a, b *image.NRGBA) float64 {
	var sum float64
	n := 0
	for y := range p.mask.H {
		for x := range p.mask.W {
			rx, ry := refPoint(p.Box, x, y)
			if p.mask.Pix[y*p.mask.W+x] < 0.9 ||
				math.Hypot(rx-scan.ColumnX, ry-slotY(0)) < pipRadius+1 {
				continue
			}
			pa := a.PixOffset(x+p.Box.Min.X*partScale, y+p.Box.Min.Y*partScale)
			pb := b.PixOffset(x+p.Box.Min.X*partScale, y+p.Box.Min.Y*partScale)
			for c := range 3 {
				sum += math.Abs(float64(a.Pix[pa+c]) - float64(b.Pix[pb+c]))
			}
			n += 3
		}
	}
	return sum / float64(max(n, 1)) / 255
}

// The proof sheet layout, in pixels.
const (
	sheetPad   = 12
	sheetLabel = 18
)

// drawSheet lays out the rows of panels with their labels.
func drawSheet(rows [][]panel) *image.NRGBA {
	w, h := 0, sheetPad
	for _, row := range rows {
		rw, rh := sheetPad, 0
		for _, p := range row {
			b := p.img.Bounds()
			rw += max(b.Dx(), 7*len(p.label)) + sheetPad
			rh = max(rh, b.Dy())
		}
		w = max(w, rw)
		h += sheetLabel + rh + sheetPad
	}
	out := onColor(image.NewNRGBA(image.Rect(0, 0, w, h)), color.NRGBA{34, 34, 34, 255})
	d := font.Drawer{Dst: out, Src: image.White, Face: basicfont.Face7x13}
	y := sheetPad
	for _, row := range rows {
		x, rh := sheetPad, 0
		for _, p := range row {
			b := p.img.Bounds()
			d.Dot = fixed.P(x, y+13)
			d.DrawString(p.label)
			paste(out, p.img, image.Pt(x, y+sheetLabel))
			x += max(b.Dx(), 7*len(p.label)) + sheetPad
			rh = max(rh, b.Dy())
		}
		y += sheetLabel + rh + sheetPad
	}
	return out
}

// writeHTML writes each panel as a PNG and a page that shows them at
// their pixel size.
func writeHTML(dir string, rows [][]panel) error {
	var b strings.Builder
	b.WriteString(
		"<!DOCTYPE html>\n<html><head><meta charset=\"utf-8\"><title>Raster parts proof</title>\n" +
			"<style>body{background:#222;color:#eee;font:13px sans-serif}" +
			".row{display:flex;gap:12px;align-items:flex-start;margin:12px}" +
			"figure{margin:0}figcaption{margin-bottom:4px}</style></head><body>\n" +
			"<h1>Raster parts proof</h1><p>Private. Do not publish.</p>\n",
	)
	for r, row := range rows {
		b.WriteString("<div class=\"row\">\n")
		for i, p := range row {
			name := fmt.Sprintf("p%02d-%02d.png", r, i)
			if err := writePNG(filepath.Join(dir, name), p.img); err != nil {
				return err
			}
			fmt.Fprintf(&b, "<figure><figcaption>%s</figcaption><img src=\"%s\"></figure>\n",
				html.EscapeString(p.label), name)
		}
		b.WriteString("</div>\n")
	}
	b.WriteString("</body></html>\n")
	return os.WriteFile(filepath.Join(dir, "index.html"), []byte(b.String()), 0o644)
}

// alphaBox is the box of the opaque pixels of an image.
func alphaBox(img *image.NRGBA) image.Rectangle {
	var r image.Rectangle
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			if img.Pix[img.PixOffset(x, y)+3] > 128 {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}
