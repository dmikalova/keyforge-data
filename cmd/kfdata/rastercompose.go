package main

import (
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-data/scan"
)

// rasterCompose is the third proof of the raster parts. It learns the plate
// outline, the ribbon end and the printed Æmber pip from the scans, composes
// the enhanced card of each scanned card on its Master Vault image with clean
// icon art, and writes comparison sheets next to the scans.
func rasterCompose(log *slog.Logger, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("raster-compose", flag.ContinueOnError)
	manifest := fs.String("manifest", "sources/scans/manifest.json", "manifest file")
	crops := fs.String("crops", "tmp/scans/out", "directory of the WebP files of scan-cards")
	cache := fs.String("cache", "tmp/scans", "cache of decks and card images")
	sprites := fs.String("sprites", "tmp/scans/sprites", "directory of scan-sprites")
	assets := fs.String("assets", "assets/icons", "directory of the clean icon assets")
	texture := fs.String("texture", "tmp/raster/painted/plate-0-3-surface.png",
		"the painted plate-0-3 master without the dark rim")
	out := fs.String("out", "tmp/raster/compose", "directory for the sheets")
	if err := fs.Parse(args); err != nil {
		return err
	}
	b, err := os.ReadFile(*manifest)
	if err != nil {
		return err
	}
	var m scanManifest
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	j := &composeJob{
		parts: &partsJob{sprites: &spriteJob{log: log, crops: *crops, cache: *cache, out: *sprites,
			decks: map[string]scanDeck{}}},
		assets: *assets, out: *out,
		learn: newLearn(),
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	if err := j.collect(m.Cards); err != nil {
		return err
	}
	if err := j.build(*texture); err != nil {
		return err
	}
	files, err := j.sheets()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, strings.Join(files, "\n"))
	return err
}

// composeJob holds the learned parts and the cards to compare.
type composeJob struct {
	parts  *partsJob
	assets string
	out    string
	learn  *learnSet
	cards  []*composeCard

	plateTop0, plateTop1, plateMid, plateBot *scan.Gray
	ribbonGray, ribbonMask                   *scan.Gray
	pipTarget                                *scan.Gray
	texture                                  *image.NRGBA
	pip                                      *iconArt
	icons                                    map[string]*iconArt
}

// composeCard is one scanned card with bonus icons to compose.
type composeCard struct {
	e    cardEntry
	slug string
}

// A window is a box in reference pixels around an anchor place: x is
// absolute, y is relative to the y of the anchor place. Windows are kept
// at scan.CropScale.
type window struct{ x0, y0, x1, y1 float64 }

var (
	winPlateTop = window{8, -34, 48, 0}
	winPlateMid = window{8, 0, 48, scan.ColumnStep}
	winPlateBot = window{8, 0, 48, capBottom + 6}
	winRibbon   = window{8, -cellHalf - 6, 48, 36}
	winPip      = window{16, -22, 64, 22}
)

func (w window) size() (int, int) {
	k := float64(spriteScale)
	return int(math.Round((w.x1 - w.x0) * k)), int(math.Round((w.y1 - w.y0) * k))
}

// at samples a window image at a reference point relative to the anchor.
func (w window) at(g *scan.Gray, rx, dy float64) float32 {
	if g == nil || rx < w.x0 || rx >= w.x1 || dy < w.y0 || dy >= w.y1 {
		return 0
	}
	k := float64(spriteScale)
	return g.Bilinear((rx-w.x0)*k-0.5, (dy-w.y0)*k-0.5)
}

// learnSet holds the window samples of all scans.
type learnSet struct {
	top0, top1, mid, bot, ribbon, pip []*scan.Gray
}

func newLearn() *learnSet { return &learnSet{} }

// hasHouseIcon reports a house bonus icon: such a card moves the printed
// Æmber down, so it has another layout.
func hasHouseIcon(icons []string) bool { return slices.ContainsFunc(icons, scan.IsHouseIcon) }

// collect reads each usable scan once and cuts its windows.
func (j *composeJob) collect(cards []cardEntry) error {
	for i := range cards {
		e := cards[i]
		if e.Back != nil || e.Column == nil || e.Row == 0 || hasHouseIcon(e.Icons) {
			continue
		}
		n, p := len(e.Icons), e.Amber
		if n == 0 && p == 0 {
			continue
		}
		ok, err := j.usable(e)
		if err != nil || !ok {
			continue
		}
		crop, err := readWebP(j.parts.sprites.cropPath(e))
		if err != nil {
			return err
		}
		ref, err := j.parts.refImage(e.CardID)
		if err != nil {
			continue
		}
		j.cutPlate(crop, ref, p, n)
		if p > 0 && n == 0 {
			j.learn.ribbon = append(j.learn.ribbon, ribbonShade(crop, p-1))
		}
		for k := range p {
			j.learn.pip = append(j.learn.pip, pipSilhouette(ref, k))
		}
		if n > 0 {
			j.cards = append(j.cards, &composeCard{e: e, slug: cardSlug(e.Card)})
		}
	}
	if len(j.learn.top0) == 0 || len(j.learn.mid) == 0 || len(j.learn.ribbon) == 0 {
		return errors.New("not enough scans to learn the parts")
	}
	return nil
}

func (j *composeJob) usable(e cardEntry) (bool, error) {
	d, err := j.parts.sprites.deck(e.DeckID)
	if err != nil {
		return false, err
	}
	idx := slices.IndexFunc(d.Cards, func(c scanCard) bool { return c.ID == e.CardID })
	if idx < 0 {
		return false, nil
	}
	c := d.Cards[idx]
	return !c.IsMaverick && !c.IsAnomaly && !isGigantic(e.Card), nil
}

// cutWin cuts the plate feature of a window at an anchor place: where the
// scan differs from the Master Vault image after a color match. The parts
// of the card that the plate goes under (the house badge, the ribbon) are
// the same on both, so they drop out.
func cutWin(crop, ref *scan.RGB, w window, place int) *scan.Gray {
	cm := colorMatch(crop, ref)
	y := slotY(place)
	s := cut(crop, crop, w.x0, y+w.y0, w.x1, y+w.y1, false).rgb
	chans := [3]*scan.Gray{ref.Channel(0), ref.Channel(1), ref.Channel(2)}
	k := float64(spriteScale)
	g := scan.NewGray(s.W, s.H)
	for i := range g.Pix {
		rx := w.x0 + (float64(i%s.W)+0.5)/k
		ry := y + w.y0 + (float64(i/s.W)+0.5)/k
		rv := refAt(chans, rx, ry)
		var d float64
		for c := range 3 {
			v := cm[c][0]*float64(s.Pix[3*i+c]) + cm[c][1]
			d = max(d, math.Abs(v-float64(rv[c])))
		}
		g.Pix[i] = float32(d)
	}
	g = boxBlur(g, spriteScale)
	for i, v := range g.Pix {
		g.Pix[i] = float32(smoothstep(plateDiffLo, plateDiffHi, float64(v)))
	}
	return g
}

// colorMatch fits a gain and an offset for each channel from the scan to
// the Master Vault image, on the art right of the column.
func colorMatch(crop, ref *scan.RGB) [3][2]float64 {
	chans := [3]*scan.Gray{crop.Channel(0), crop.Channel(1), crop.Channel(2)}
	k := float64(spriteScale)
	var out [3][2]float64
	for c := range 3 {
		var n, sx, sy, sxx, sxy float64
		for y := 60; y < 200; y += 2 {
			for x := 70; x < 240; x += 2 {
				s := float64(chans[c].Bilinear((float64(x)+0.5)*k-0.5, (float64(y)+0.5)*k-0.5))
				r := float64(ref.Pix[3*(y*ref.W+x)+c])
				n, sx, sy, sxx, sxy = n+1, sx+s, sy+r, sxx+s*s, sxy+s*r
			}
		}
		a := (n*sxy - sx*sy) / max(n*sxx-sx*sx, 1e-9)
		out[c] = [2]float64{a, (sy - a*sx) / n}
	}
	return out
}

// The difference range of the plate feature.
const (
	plateDiffLo = 0.1
	plateDiffHi = 0.22
)

func (j *composeJob) cutPlate(crop, ref *scan.RGB, p, n int) {
	if n == 0 {
		return
	}
	first, last := p, p+n-1
	top := cutWin(crop, ref, winPlateTop, first)
	if p == 0 {
		j.learn.top0 = append(j.learn.top0, top)
	} else {
		j.learn.top1 = append(j.learn.top1, top)
	}
	for k := first; k < last; k++ {
		j.learn.mid = append(j.learn.mid, cutWin(crop, ref, winPlateMid, k))
	}
	j.learn.bot = append(j.learn.bot, cutWin(crop, ref, winPlateBot, last))
}

// ribbonShade turns the ribbon end window of a scan into shades of its own
// house color (the inverse of overlay).
func ribbonShade(crop *scan.RGB, place int) *scan.Gray {
	t := boxColor(crop, ribbonColorBox, spriteScale)
	tl := luma(t[0], t[1], t[2])
	y := slotY(place)
	s := cut(crop, crop, winRibbon.x0, y+winRibbon.y0, winRibbon.x1, y+winRibbon.y1, false).rgb
	g := scan.NewGray(s.W, s.H)
	for i := range g.Pix {
		px := s.Pix[3*i : 3*i+3]
		g.Pix[i] = float32(shadeOf(luma(float64(px[0]), float64(px[1]), float64(px[2])), tl))
	}
	return g
}

// pipSilhouette is the printed Æmber pip of a Master Vault image at a place:
// the gold of the gem that connects to the place, with the holes filled and
// grown by the width of the dark outline.
func pipSilhouette(ref *scan.RGB, place int) *scan.Gray {
	w, h := winPip.size()
	k := float64(spriteScale)
	chans := [3]*scan.Gray{ref.Channel(0), ref.Channel(1), ref.Channel(2)}
	gold := make([]bool, w*h)
	y0 := mvSlotY(place) + winPip.y0
	for y := range h {
		for x := range w {
			c := refAt(chans, winPip.x0+(float64(x)+0.5)/k, y0+(float64(y)+0.5)/k)
			// Gold, or the light highlight of the gem.
			gold[y*w+x] = (c[0] > 0.43 && c[0]-c[2] > 0.2) ||
				(c[0] > 0.8 && c[1] > 0.7 && c[0] >= c[2])
		}
	}
	cx := int((placeX - winPip.x0) * k)
	cy := int(-winPip.y0 * k)
	seeds := []int{}
	for dy := -10; dy <= 10; dy++ {
		for dx := -10; dx <= 10; dx++ {
			if i := (cy+dy)*w + cx + dx; gold[i] {
				seeds = append(seeds, i)
			}
		}
	}
	in := flood(gold, w, h, seeds)
	g := scan.NewGray(w, h)
	for i, v := range in {
		if v {
			g.Pix[i] = 1
		}
	}
	// Fill the holes, then grow by the outline (about 1.2 reference pixels).
	bin := make([]bool, w*h)
	for i, v := range cleanMask(in, w, h).Pix {
		bin[i] = v >= 0.5
	}
	g = scan.NewGray(w, h)
	for i, v := range fillHoles(bin, w, h) {
		if v {
			g.Pix[i] = 1
		}
	}
	return threshold(boxBlur(g, int(pipOutline*k)), 0.02)
}

// pctl is the per-pixel percentile of window samples.
func pctl(ss []*scan.Gray, q float64) *scan.Gray {
	if len(ss) == 0 {
		return nil
	}
	out := scan.NewGray(ss[0].W, ss[0].H)
	vals := make([]float32, len(ss))
	for i := range out.Pix {
		for n, s := range ss {
			vals[n] = s.Pix[i]
		}
		slices.Sort(vals)
		out.Pix[i] = vals[min(int(q*float64(len(vals))), len(vals)-1)]
	}
	return out
}

// build makes the parts from the window samples.
func (j *composeJob) build(texture string) error {
	l := j.learn
	j.plateTop0 = pctl(l.top0, 0.5)
	j.plateTop1 = pctl(l.top1, 0.5)
	if j.plateTop1 == nil {
		j.plateTop1 = j.plateTop0
	}
	j.plateMid = pctl(l.mid, 0.5)
	j.plateBot = pctl(l.bot, 0.5)
	j.buildRibbonEnd()
	j.pipTarget = pctl(l.pip, 0.5)
	img, err := readImageFile(texture)
	if err != nil {
		return err
	}
	j.texture = prepTexture(scan.ToNRGBA(img))
	if j.pip, err = j.fitPip(); err != nil {
		return err
	}
	j.icons = map[string]*iconArt{}
	for _, kind := range []string{"amber", "capture", "damage", "discard", "draw", "power"} {
		a, err := j.fitIcon(kind)
		if err != nil {
			return err
		}
		j.icons[kind] = a
	}
	return nil
}

// buildRibbonEnd makes the gray ribbon end: the median of the shades, and
// the mask of the pixels where the shades agree that connect to the ribbon.
func (j *composeJob) buildRibbonEnd() {
	ss := j.learn.ribbon
	w, h := ss[0].W, ss[0].H
	gray := pctl(ss, 0.5)
	cand := make([]bool, w*h)
	k := float64(spriteScale)
	vals := make([]float64, len(ss))
	for y := range h {
		for x := range w {
			i := y*w + x
			for n, s := range ss {
				vals[n] = math.Abs(float64(s.Pix[i] - gray.Pix[i]))
			}
			rx := winRibbon.x0 + (float64(x)+0.5)/k
			dy := winRibbon.y0 + (float64(y)+0.5)/k
			pip := math.Hypot(rx-scan.ColumnX, dy) < pipRadius
			cand[i] = (medianOf(vals) < ribbonMAD || pip) && rx >= 16 && rx <= scan.ColumnX
		}
	}
	seed := int((-8-winRibbon.y0)*k)*w + int((20-winRibbon.x0)*k)
	in := flood(cand, w, h, []int{seed})
	mask := cleanMask(in, w, h)
	bin := make([]bool, w*h)
	for i, v := range mask.Pix {
		bin[i] = v >= 0.5
	}
	mask = cleanMask(flood(bin, w, h, []int{seed}), w, h)
	for y := range h {
		for x := range w {
			rx := winRibbon.x0 + (float64(x)+0.5)/k
			mask.Pix[y*w+x] *= float32(leftOfColumn(rx))
		}
	}
	j.ribbonGray, j.ribbonMask = gray, mask
}

// prepTexture fills the icon discs of the painted plate with the dark body
// color (the icons cover most of them), and extends the paint into the transparent
// pixels, so that any outline can sample it.
// discColor is the plate color behind the icons.
var discColor = [3]uint8{12, 20, 48}

func prepTexture(src *image.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(src.Rect)
	copy(img.Pix, src.Pix)
	w, h := img.Rect.Dx(), img.Rect.Dy()
	box := image.Rect(partX0, 54, partX1, 173)
	for y := range h {
		for x := range w {
			rx, ry := refPoint(box, x, y)
			for k := range 3 {
				d := math.Hypot(rx-scan.ColumnX, ry-slotY(k))
				t := smoothstep(bonusIconRadius+0.5, bonusIconRadius-1, d)
				if t <= 0 {
					continue
				}
				o := img.PixOffset(x, y)
				for c := range 3 {
					img.Pix[o+c] = uint8(
						float64(img.Pix[o+c])*(1-t) + float64(discColor[c])*t + 0.5,
					)
				}
				img.Pix[o+3] = max(img.Pix[o+3], uint8(t*255+0.5))
			}
		}
	}
	// Extend along each row, then along each column.
	for y := range h {
		extendLine(img, w, func(i int) int { return img.PixOffset(i, y) })
	}
	for x := range w {
		extendLine(img, h, func(i int) int { return img.PixOffset(x, i) })
	}
	return img
}

// extendLine copies the nearest opaque pixel into the transparent pixels
// of one line.
func extendLine(img *image.NRGBA, n int, at func(int) int) {
	last := -1
	for i := range n {
		if img.Pix[at(i)+3] >= 200 {
			last = i
			continue
		}
		if last >= 0 {
			copy(img.Pix[at(i):at(i)+4], img.Pix[at(last):at(last)+4])
		}
	}
	last = -1
	for i := n - 1; i >= 0; i-- {
		if img.Pix[at(i)+3] >= 200 {
			last = i
			continue
		}
		if last >= 0 {
			copy(img.Pix[at(i):at(i)+4], img.Pix[at(last):at(last)+4])
		}
	}
}

// iconArt is a clean icon asset and its place: the scale from asset pixels
// to partScale pixels, and the offset of its centre from the column point
// of the place, in reference pixels.
type iconArt struct {
	img    *image.NRGBA
	k      float64
	dx, dy float64
	err    float64
	// ky is the y scale, if it differs from k.
	ky float64
	// mv places the art on the column of the Master Vault image.
	mv bool
}

// scaled is the art at partScale.
func (a *iconArt) scaled() *image.NRGBA {
	b := a.img.Rect
	ky := a.ky
	if ky == 0 {
		ky = a.k
	}
	return scaleImage(
		a.img,
		int(math.Round(float64(b.Dx())*a.k)),
		int(math.Round(float64(b.Dy())*ky)),
	)
}

// draw draws the art at a place of a card at partScale.
func (a *iconArt) draw(dst *image.NRGBA, place int) {
	s := a.scaled()
	x, y := float64(scan.ColumnX), slotY(place)
	if a.mv {
		x, y = placeX, mvSlotY(place)
	}
	cx := (x + a.dx) * partScale
	cy := (y + a.dy) * partScale
	paste(dst, s, image.Pt(int(math.Round(cx-float64(s.Rect.Dx())/2)),
		int(math.Round(cy-float64(s.Rect.Dy())/2))))
}

var assetName = map[string]string{"amber": "aember"}

// fitIcon fits the clean asset of a bonus kind on the scanned icon (the
// scan sprite): it composes the asset over the plate color and keeps the
// scale and offset with the least difference inside the icon disc.
func (j *composeJob) fitIcon(kind string) (*iconArt, error) {
	sp, err := readImageFile(filepath.Join(j.parts.sprites.out, "bonus", kind+".png"))
	if err != nil {
		return nil, err
	}
	name := kind
	if n, ok := assetName[kind]; ok {
		name = n
	}
	dir := "bonus"
	if kind == "amber" {
		// The printed bonus Æmber has the gem art of the printed Æmber.
		dir = "stat"
	}
	asset, err := readImageFile(filepath.Join(j.assets, dir, name+".png"))
	if err != nil {
		return nil, err
	}
	a := scan.ToNRGBA(asset)
	if kind == "capture" {
		if a, err = j.captureArt(a); err != nil {
			return nil, err
		}
	}
	k := float64(spriteScale)
	cell := scan.ToNRGBA(sp)
	plate := spriteColor(cell, image.Rect(int(16*k), int(4*k), int(21*k), int(28*k)))
	cell = onColor(cell, plate)
	cx, cy := (scan.ColumnX-cellX0)*k, cellHalf*k
	r := 15.0 * k
	ab := alphaBox(a)
	s0 := plateIcon * k / float64(max(ab.Dx(), ab.Dy()))
	best := &iconArt{img: a, err: math.Inf(1)}
	for ds := -16; ds <= 16; ds += 2 {
		s := s0 * (1 + float64(ds)/100)
		img := onColor(scaleImage(a, int(math.Round(float64(a.Rect.Dx())*s)),
			int(math.Round(float64(a.Rect.Dy())*s))), color.Transparent)
		for oy := -6; oy <= 6; oy++ {
			for ox := -6; ox <= 6; ox++ {
				at := image.Pt(int(cx)+ox-img.Rect.Dx()/2, int(cy)+oy-img.Rect.Dy()/2)
				e := discErr(cell, img, at, plate, cx, cy, r)
				if e < best.err {
					best.err, best.k = e, s
					best.dx = (float64(at.X)+float64(img.Rect.Dx())/2)/k + cellX0 - scan.ColumnX
					best.dy = (float64(at.Y)+float64(img.Rect.Dy())/2)/k - cellHalf
				}
			}
		}
	}
	best.k = best.k * partScale / k
	return best, nil
}

// spriteColor is the median color of a box of an image.
func spriteColor(img *image.NRGBA, box image.Rectangle) color.NRGBA {
	var vals [3][]uint8
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			vals[0], vals[1], vals[2] = append(
				vals[0],
				c.R,
			), append(
				vals[1],
				c.G,
			), append(
				vals[2],
				c.B,
			)
		}
	}
	var out [3]uint8
	for c := range 3 {
		slices.Sort(vals[c])
		out[c] = vals[c][len(vals[c])/2]
	}
	return color.NRGBA{out[0], out[1], out[2], 255}
}

// discErr is the mean absolute difference inside a disc between a cell and
// an icon drawn over a plate color at a point.
func discErr(cell, img *image.NRGBA, at image.Point, plate color.NRGBA, cx, cy, r float64) float64 {
	var sum float64
	n := 0
	pc := [3]float64{float64(plate.R), float64(plate.G), float64(plate.B)}
	for y := int(cy - r); y < int(cy+r); y += 2 {
		for x := int(cx - r); x < int(cx+r); x += 2 {
			if math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) > r {
				continue
			}
			c := pc
			ix, iy := x-at.X, y-at.Y
			if ix >= 0 && iy >= 0 && ix < img.Rect.Dx() && iy < img.Rect.Dy() {
				q := img.PixOffset(ix, iy)
				a := float64(img.Pix[q+3]) / 255
				for ch := range 3 {
					c[ch] = float64(img.Pix[q+ch])*a + pc[ch]*(1-a)
				}
			}
			p := cell.PixOffset(x, y)
			for ch := range 3 {
				sum += math.Abs(float64(cell.Pix[p+ch]) - c[ch])
			}
			n += 3
		}
	}
	return sum / float64(n) / 255
}

// pipOutline is the width of the dark outline of the printed pip, in
// reference pixels, and its color.
const pipOutline = 1.0

var pipOutlineColor = color.NRGBA{28, 16, 8, 255}

// withOutline adds a dark outline of w asset pixels around an asset.
func withOutline(a *image.NRGBA, w int) *image.NRGBA {
	pad := w + 2
	out := image.NewNRGBA(image.Rect(0, 0, a.Rect.Dx()+2*pad, a.Rect.Dy()+2*pad))
	g := scan.NewGray(out.Rect.Dx(), out.Rect.Dy())
	for y := range a.Rect.Dy() {
		for x := range a.Rect.Dx() {
			g.Pix[(y+pad)*g.W+x+pad] = float32(a.Pix[a.PixOffset(x, y)+3]) / 255
		}
	}
	g = threshold(g, 0.5)
	g = boxBlur(g, w)
	for i, v := range g.Pix {
		c := pipOutlineColor
		c.A = uint8(smoothstep(0.0, 0.15, float64(v)) * 255)
		out.SetNRGBA(i%g.W, i/g.W, c)
	}
	paste(out, a, image.Pt(pad, pad))
	return out
}

// fitPip scales the clean printed Æmber art (with a dark outline) so that
// it covers the printed pip of the Master Vault images (pipTarget) with the
// least size.
func (j *composeJob) fitPip() (*iconArt, error) {
	asset, err := readImageFile(filepath.Join(j.assets, "stat", "aember.png"))
	if err != nil {
		return nil, err
	}
	a := scan.ToNRGBA(asset)
	ab := alphaBox(a)
	k := float64(spriteScale)
	t := j.pipTarget
	var pts []image.Point
	tb := image.Rectangle{}
	for y := range t.H {
		for x := range t.W {
			if t.Pix[y*t.W+x] >= 0.5 {
				pts = append(pts, image.Pt(x, y))
				tb = tb.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if len(pts) == 0 {
		return nil, errors.New("no printed pip in the Master Vault images")
	}
	tc := tb.Min.Add(tb.Size().Div(2))
	art := withOutline(a, int(math.Round(pipOutline*k*float64(ab.Dx())/float64(tb.Dx()))))
	ob := alphaBox(art)
	sx0, sy0 := float64(tb.Dx())/float64(ob.Dx()), float64(tb.Dy())/float64(ob.Dy())
	sub := pts[:0:0]
	for i := 0; i < len(pts); i += 3 {
		sub = append(sub, pts[i])
	}
	var best *iconArt
	bestArea := math.Inf(1)
	for dx := -6; dx <= 16; dx++ {
		for dy := -6; dy <= 16; dy++ {
			sx, sy := sx0*(1+float64(dx)/100), sy0*(1+float64(dy)/100)
			if sx*sy >= bestArea {
				continue
			}
			img := scaleImage(art, int(math.Round(float64(art.Rect.Dx())*sx)),
				int(math.Round(float64(art.Rect.Dy())*sy)))
			for oy := -5; oy <= 5; oy++ {
				for ox := -5; ox <= 5; ox++ {
					at := tc.Add(image.Pt(ox-img.Rect.Dx()/2, oy-img.Rect.Dy()/2))
					if coverage(img, at, sub) < pipCover || coverage(img, at, pts) < pipCover {
						continue
					}
					bestArea = sx * sy
					best = &iconArt{
						img: art, k: sx * partScale / k, ky: sy * partScale / k, mv: true,
						err: 1 - coverage(img, at, pts),
						dx:  winPip.x0 + (float64(at.X)+float64(img.Rect.Dx())/2)/k - placeX,
						dy:  winPip.y0 + (float64(at.Y)+float64(img.Rect.Dy())/2)/k,
					}
					ox, oy = 6, 6
				}
			}
		}
	}
	if best == nil {
		return nil, errors.New("the pip art does not cover the printed pip")
	}
	return best, nil
}

// pipCover is the share of the printed pip that the drawn pip must cover.
const pipCover = 0.998

// coverage is the share of the points that an image drawn at a point
// covers with an alpha of 0.5 or more.
func coverage(img *image.NRGBA, at image.Point, pts []image.Point) float64 {
	n := 0
	for _, p := range pts {
		x, y := p.X-at.X, p.Y-at.Y
		if x >= 0 && y >= 0 && x < img.Rect.Dx() && y < img.Rect.Dy() &&
			img.Pix[img.PixOffset(x, y)+3] >= 128 {
			n++
		}
	}
	return float64(n) / float64(len(pts))
}

// plateAlpha is the learned plate outline of a plate from place p of n
// places. With full, the top of a plate under printed Æmber is the full
// top (the drawn ribbon covers it); else it is the visible top.
func (j *composeJob) plateAlpha(rx, ry float64, p, n int, full bool) float32 {
	first, last := p, p+n-1
	switch {
	case ry < slotY(first):
		top := j.plateTop1
		if p == 0 || full {
			top = j.plateTop0
		}
		return winPlateTop.at(top, rx, ry-slotY(first))
	case ry < slotY(last):
		k := first + int((ry-slotY(first))/scan.ColumnStep)
		return winPlateMid.at(j.plateMid, rx, ry-slotY(k))
	default:
		return winPlateBot.at(j.plateBot, rx, ry-slotY(last))
	}
}

// texY maps a reference y of a plate from place p of n places to the y of
// the painted plate of 3 places.
func texY(ry float64, p, n int) float64 {
	first, last := p, p+n-1
	switch {
	case ry < slotY(first):
		return slotY(0) + ry - slotY(first)
	case ry < slotY(last):
		k := int((ry - slotY(first)) / scan.ColumnStep)
		return slotY(k%2) + ry - slotY(first+k)
	default:
		return slotY(2) + ry - slotY(last)
	}
}

// plateLayer draws the plate from place p of n places: the learned outline,
// filled with the painted plate, with the dark rim and the bevel. It
// returns the layer and its top left at partScale.
func (j *composeJob) plateLayer(p, n int, full bool) (*image.NRGBA, image.Point, *scan.Gray) {
	y0 := math.Floor((slotY(p) + winPlateTop.y0) * partScale)
	y1 := math.Ceil((slotY(p+n-1) + winPlateBot.y1) * partScale)
	at := image.Pt(partX0*partScale, int(y0))
	w, h := (partX1-partX0)*partScale, int(y1-y0)
	box := image.Rect(partX0, 0, partX1, 0)
	bin := make([]bool, w*h)
	for y := range h {
		for x := range w {
			rx, _ := refPoint(box, x, 0)
			ry := (y0 + float64(y) + 0.5) / partScale
			disc := false
			for k := p; k < p+n; k++ {
				disc = disc || math.Hypot(rx-scan.ColumnX, ry-slotY(k)) < bonusIconRadius
			}
			bin[y*w+x] = disc || j.plateAlpha(rx, ry, p, n, full) >= 0.5
		}
	}
	seed := int((slotY(p)-y0/partScale)*partScale)*w + int((19-partX0)*partScale)
	mask := cleanMask(flood(bin, w, h, []int{seed}), w, h)
	tex := scan.FromImage(j.texture)
	chans := [3]*scan.Gray{tex.Channel(0), tex.Channel(1), tex.Channel(2)}
	layer := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			i := y*w + x
			rx, _ := refPoint(box, x, 0)
			ry := (y0 + float64(y) + 0.5) / partScale
			mask.Pix[i] *= float32(leftOfColumn(rx))
			tx := (rx-partX0)*partScale - 0.5
			ty := (texY(ry, p, n)-54)*partScale - 0.5
			for c := range 3 {
				layer.Pix[4*i+c] = uint8(min(max(chans[c].Bilinear(tx, ty), 0), 1)*255 + 0.5)
			}
		}
	}
	darkRim(layer, mask)
	bevel(layer, mask)
	for i, v := range mask.Pix {
		layer.Pix[4*i+3] = uint8(v*255 + 0.5)
	}
	return layer, at, mask
}

// The bevel of the plate: the radius of the band at partScale, and the
// strength of the light (top left) and of the shade (bottom right).
const (
	bevelRadius = 6
	bevelLight  = 0.65
	bevelDark   = 0.55
)

var bevelColor = [3]float64{200, 232, 255}

// bevel lights the inner edge of the plate that faces the top left and
// darkens the edge that faces the bottom right.
func bevel(img *image.NRGBA, mask *scan.Gray) {
	s := boxBlur(mask, bevelRadius)
	w, h := s.W, s.H
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			i := y*w + x
			gx := float64(s.Pix[i+1] - s.Pix[i-1])
			gy := float64(s.Pix[i+w] - s.Pix[i-w])
			g := math.Hypot(gx, gy)
			if g < 1e-4 {
				continue
			}
			v := float64(s.Pix[i])
			band := smoothstep(0.5, 0.68, v) * (1 - smoothstep(0.8, 0.97, v)) * float64(mask.Pix[i])
			d := (gx*0.6 + gy*0.8) / g
			lit, shade := max(d, 0)*band, max(-d, 0)*band
			for c := range 3 {
				pv := float64(img.Pix[4*i+c])
				pv += (bevelColor[c] - pv) * bevelLight * lit
				pv *= 1 - bevelDark*shade
				img.Pix[4*i+c] = uint8(min(max(pv, 0), 255) + 0.5)
			}
		}
	}
}

// drawRibbonEnd draws the gray ribbon end, tinted with a house color, at
// the place of the last printed Æmber. Its top fades into the ribbon of
// the card.
func (j *composeJob) drawRibbonEnd(dst *image.NRGBA, t [3]float64, place int) {
	y, sx := mvSlotY(place), placeX-scan.ColumnX
	x0, x1 := int((winRibbon.x0+sx)*partScale), int((winRibbon.x1+sx)*partScale)
	ya, yb := int((y+winRibbon.y0)*partScale), int((y+winRibbon.y1)*partScale)
	for py := ya; py < yb; py++ {
		for px := x0; px < x1; px++ {
			rx, ry := (float64(px)+0.5)/partScale-sx, (float64(py)+0.5)/partScale
			dy := ry - y
			a := float64(winRibbon.at(j.ribbonMask, rx, dy)) *
				smoothstep(winRibbon.y0+2, winRibbon.y0+8, dy)
			if a <= 0 {
				continue
			}
			g := float64(winRibbon.at(j.ribbonGray, rx, dy))
			o := dst.PixOffset(px, py)
			for c := range 3 {
				v := min(max(overlayBlend(g, t[c]), 0), 1) * 255
				dst.Pix[o+c] = uint8(float64(dst.Pix[o+c])*(1-a) + v*a + 0.5)
			}
		}
	}
}

// compose draws the enhanced card at partScale. Variant 'A' draws the full
// plate, then the ribbon end and the printed Æmber pip over it. Variant
// 'B' draws only the visible part of the plate and keeps the ribbon and
// the pip of the Master Vault image.
func (j *composeJob) compose(c *composeCard, ref *scan.RGB, variant byte) *image.NRGBA {
	out := onColor(scaleImage(ref.Image(), cardW4, cardH4), color.Black)
	p, n := c.e.Amber, len(c.e.Icons)
	layer, at, _ := j.plateLayer(p, n, variant == 'A')
	paste(out, layer, at)
	if variant == 'A' && p > 0 {
		j.drawRibbonEnd(out, boxColor(ref, ribbonColorBox, 1), p-1)
		j.pip.draw(out, p-1)
	}
	for k, ic := range c.e.Icons {
		if a := j.icons[strings.ToLower(ic)]; a != nil {
			a.draw(out, p+k)
		}
	}
	return out
}

// The column view of the comparison sheets, in reference pixels, its
// scale, and the number of cards in a row.
var composeView = image.Rect(0, 44, 80, 236)

const (
	viewScale   = 3
	cardsPerRow = 2
	perGroup    = 4
)

// picks chooses up to perGroup cards of each (printed Æmber, bonus icons)
// group, with other houses first.
func (j *composeJob) picks() [][]*composeCard {
	groups := map[[2]int][]*composeCard{}
	var keys [][2]int
	for _, c := range j.cards {
		k := [2]int{c.e.Amber, len(c.e.Icons)}
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], c)
	}
	slices.SortFunc(keys, func(a, b [2]int) int {
		if a[0] != b[0] {
			return a[0] - b[0]
		}
		return a[1] - b[1]
	})
	var out [][]*composeCard
	for _, k := range keys {
		var pick []*composeCard
		seen := map[string]bool{}
		for _, pass := range []bool{true, false} {
			for _, c := range groups[k] {
				if len(pick) == perGroup || slices.Contains(pick, c) || (pass && seen[c.e.House]) {
					continue
				}
				seen[c.e.House] = true
				pick = append(pick, c)
			}
		}
		out = append(out, pick)
	}
	return out
}

// cardImages composes a card and loads its scan, at partScale.
func (j *composeJob) cardImages(c *composeCard) (mv, a, b, sc *image.NRGBA, err error) {
	crop, err := readWebP(j.parts.sprites.cropPath(c.e))
	if err != nil {
		return nil, nil, nil, nil, err
	}
	ref, err := j.parts.refImage(c.e.CardID)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	mv = onColor(scaleImage(ref.Image(), cardW4, cardH4), color.Black)
	return mv, j.compose(
			c,
			ref,
			'A',
		), j.compose(
			c,
			ref,
			'B',
		), scaleImage(
			crop.Image(),
			cardW4,
			cardH4,
		),
		nil
}

func view(img *image.NRGBA) image.Image {
	r := image.Rectangle{Min: composeView.Min.Mul(partScale), Max: composeView.Max.Mul(partScale)}
	return down(img.SubImage(r), viewScale)
}

func label(c *composeCard) string {
	return fmt.Sprintf("%dA+%d %s (%s)", c.e.Amber, len(c.e.Icons), c.slug, houseSlug(c.e.House))
}

// sheetSet collects the rows of the sheets.
type sheetSet struct {
	byAmber    map[int][][]panel
	full, zoom [][]panel
	row        []panel
}

// add adds the panels of one card. first is the first card of its group,
// last the last one.
func (s *sheetSet) add(c *composeCard, mv, a, b, sc *image.NRGBA, first, last bool) {
	p := c.e.Amber
	s.row = append(s.row, panel{label(c), view(mv)})
	if p == 0 {
		s.row = append(s.row, panel{"proof", view(a)})
	} else {
		s.row = append(s.row, panel{"A: drawn ribbon+pip", view(a)},
			panel{"B: card ribbon kept", view(b)})
	}
	s.row = append(s.row, panel{"scan", view(sc)})
	perCard := 4
	if p == 0 {
		perCard = 3
	}
	if len(s.row) >= cardsPerRow*perCard || last {
		s.byAmber[min(p, 2)] = append(s.byAmber[min(p, 2)], s.row)
		s.row = nil
	}
	if slices.Contains(zoomCards, c.slug) {
		s.zoom = append(s.zoom, zoomRow(c, mv, a, b, sc))
	}
	if first {
		fr := []panel{{label(c) + " proof A", scaleImage(a, 450, 630)}}
		if p > 0 {
			fr = append(fr, panel{"proof B", scaleImage(b, 450, 630)})
		}
		s.full = append(s.full, append(fr, panel{"scan", scaleImage(sc, 450, 630)}))
	}
}

// sheets writes the comparison sheets, the full card sheets, the zoom
// sheet and the parts sheet.
func (j *composeJob) sheets() ([]string, error) {
	s := &sheetSet{byAmber: map[int][][]panel{}}
	for _, group := range j.picks() {
		for i, c := range group {
			mv, a, b, sc, err := j.cardImages(c)
			if err != nil {
				return nil, err
			}
			s.add(c, mv, a, b, sc, i == 0, i == len(group)-1)
		}
	}
	var out []namedSheet
	names := []string{"compare-0-printed.png", "compare-1-printed.png", "compare-2-4-printed.png"}
	for p, name := range names {
		out = append(out, namedSheet{name, s.byAmber[p]})
	}
	for i := 0; i < len(s.full); i += 4 {
		out = append(
			out,
			namedSheet{fmt.Sprintf("cards-%d.png", i/4+1), s.full[i:min(i+4, len(s.full))]},
		)
	}
	out = append(out, namedSheet{"zoom.png", s.zoom}, namedSheet{"parts.png", j.partRows()})
	var files []string
	for _, n := range out {
		if len(n.rows) == 0 {
			continue
		}
		f := filepath.Join(j.out, n.name)
		if err := writePNG(f, drawSheet(n.rows)); err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

// namedSheet is a sheet and its file name.
type namedSheet struct {
	name string
	rows [][]panel
}

func grayImg(g *scan.Gray) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, g.W, g.H))
	for i, v := range g.Pix {
		u := uint8(min(max(v, 0), 1)*255 + 0.5)
		out.Pix[4*i], out.Pix[4*i+1], out.Pix[4*i+2], out.Pix[4*i+3] = u, u, u, 255
	}
	return out
}

// partRows show the learned parts at the master scale.
func (j *composeJob) partRows() [][]panel {
	l := j.learn
	rows := [][]panel{{
		{fmt.Sprintf("top, 0A (%d)", len(l.top0)), grayImg(j.plateTop0)},
		{fmt.Sprintf("top, under Æ (%d)", len(l.top1)), grayImg(j.plateTop1)},
		{fmt.Sprintf("middle (%d)", len(l.mid)), grayImg(j.plateMid)},
		{fmt.Sprintf("bottom (%d)", len(l.bot)), grayImg(j.plateBot)},
		{fmt.Sprintf("ribbon end gray (%d)", len(l.ribbon)), grayImg(j.ribbonGray)},
		{"ribbon end mask", grayImg(j.ribbonMask)},
		{fmt.Sprintf("pip target (%d)", len(l.pip)), grayImg(j.pipTarget)},
		{"texture", j.texture},
	}}
	var plates []panel
	for n := 1; n <= 4; n++ {
		layer, _, _ := j.plateLayer(0, n, false)
		plates = append(plates, panel{fmt.Sprintf("plate 0A+%d", n), onColor(layer, background)})
	}
	layer, _, _ := j.plateLayer(1, 2, false)
	plates = append(plates, panel{"plate 1A+2 (B)", onColor(layer, background)})
	rows = append(rows, plates)
	// The pip fit: the target in red, the art in green.
	t := j.pipTarget
	fit := image.NewNRGBA(image.Rect(0, 0, t.W, t.H))
	k := float64(spriteScale)
	pa := j.pip.scaled()
	s := scaleImage(pa, pa.Rect.Dx()*spriteScale/partScale, pa.Rect.Dy()*spriteScale/partScale)
	ox := int((scan.ColumnX+j.pip.dx-winPip.x0)*k) - s.Rect.Dx()/2
	oy := int((j.pip.dy-winPip.y0)*k) - s.Rect.Dy()/2
	for y := range t.H {
		for x := range t.W {
			var g uint8
			if sx, sy := x-ox, y-oy; sx >= 0 && sy >= 0 && sx < s.Rect.Dx() && sy < s.Rect.Dy() {
				g = s.Pix[s.PixOffset(sx, sy)+3]
			}
			fit.SetNRGBA(x, y, color.NRGBA{uint8(t.Pix[y*t.W+x] * 255), g, 0, 255})
		}
	}
	pipRow := []panel{{fmt.Sprintf("pip: target red, art green, miss %.2f%%", 100*j.pip.err), fit}}
	for _, kind := range []string{"amber", "capture", "damage", "discard", "draw", "power"} {
		a := j.icons[kind]
		pipRow = append(
			pipRow,
			panel{fmt.Sprintf("%s k%.2f %+.1f,%+.1f e%.3f", kind, a.k, a.dx, a.dy,
				a.err), onColor(a.scaled(), background)},
		)
	}
	return append(rows, pipRow)
}

// mvSlotY is the y of a place on a Master Vault card image.
func mvSlotY(k int) float64 { return placeY0 + placeStep*float64(k) }

// fillHoles sets the pixels that the border does not reach.
func fillHoles(in []bool, w, h int) []bool {
	notIn := make([]bool, len(in))
	var edge []int
	for i, v := range in {
		notIn[i] = !v
		if x, y := i%w, i/w; !v && (x == 0 || y == 0 || x == w-1 || y == h-1) {
			edge = append(edge, i)
		}
	}
	outside := flood(notIn, w, h, edge)
	out := make([]bool, len(in))
	for i := range out {
		out[i] = !outside[i]
	}
	return out
}

// captureArt draws the printed Æmber gem art under the gray bar of the
// capture icon, as on the print: the flat capture icon has a flat gem.
func (j *composeJob) captureArt(flat *image.NRGBA) (*image.NRGBA, error) {
	gemImg, err := readImageFile(filepath.Join(j.assets, "stat", "aember.png"))
	if err != nil {
		return nil, err
	}
	gem := scan.ToNRGBA(gemImg)
	w, h := flat.Rect.Dx(), flat.Rect.Dy()
	var orange image.Rectangle
	gray := scan.NewGray(w, h)
	for y := range h {
		for x := range w {
			c := flat.NRGBAAt(x, y)
			if c.A < 128 {
				continue
			}
			mx, mn := max(c.R, c.G, c.B), min(c.R, c.G, c.B)
			l := luma(float64(c.R), float64(c.G), float64(c.B))
			if c.R > 180 && c.B < 120 && c.R > c.G {
				orange = orange.Union(image.Rect(x, y, x+1, y+1))
			}
			if mx-mn < 30 && l > 90 {
				gray.Pix[y*w+x] = 1
			}
		}
	}
	if orange.Empty() {
		return nil, errors.New("capture icon: no gem color")
	}
	// The bar and its dark outline: the gray pixels, grown over the dark
	// pixels next to them.
	near := boxBlur(gray, w/40)
	out := image.NewNRGBA(flat.Rect)
	gb := alphaBox(gem)
	g := scaleImage(gem.SubImage(gb.Add(gem.Rect.Min)), orange.Dx()*105/100, orange.Dy()*105/100)
	paste(out, g, orange.Min.Sub(image.Pt(orange.Dx()/40, orange.Dy()/40)))
	for y := range h {
		for x := range w {
			c := flat.NRGBAAt(x, y)
			l := luma(float64(c.R), float64(c.G), float64(c.B))
			bar := gray.Pix[y*w+x] > 0 || (near.Pix[y*w+x] > 0.05 && l < 70 && c.A > 128)
			if bar {
				out.SetNRGBA(x, y, c)
			}
		}
	}
	return out, nil
}

// zoomCards are the cards of the zoom sheet.
var zoomCards = []string{"sacro-alien", "cpo-zytar", "scout-chief-kori-jir", "mating-season",
	"a-gift-of-aember", "fertility-chant", "pax-sauriana"}

const zoomScale = 6

// zoomRow shows the plate of a card at 6 x: the Master Vault image, the
// proofs and the scan.
func zoomRow(c *composeCard, mv, a, b, sc *image.NRGBA) []panel {
	p, n := c.e.Amber, len(c.e.Icons)
	r := image.Rect(6*partScale, int((slotY(p)-40)*partScale), 60*partScale,
		int((slotY(p+n-1)+36)*partScale))
	v := func(img *image.NRGBA) image.Image { return down(img.SubImage(r), zoomScale) }
	row := []panel{{label(c), v(mv)}, {"A", v(a)}}
	if p > 0 {
		row = append(row, panel{"B", v(b)})
	}
	return append(row, panel{"scan", v(sc)})
}
