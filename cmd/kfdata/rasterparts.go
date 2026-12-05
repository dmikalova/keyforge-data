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

	xdraw "golang.org/x/image/draw"

	"github.com/dmikalova/keyforge-data/scan"
)

// partScale is the scale of the raster part masters: 4 x the 300 x 420
// card, so 1200 x 1680. The clean scan crops are at scan.CropScale (5 x).
const partScale = 4

// The x range of a part box, in reference pixels. The plate and the ribbon
// are left of the column x (40). The margin keeps the glow of the lightning.
const (
	partX0 = 8
	partX1 = 48
)

// The house color of a ribbon is read in this box, in reference pixels. It
// is a flat part of the ribbon above the first printed Æmber pip.
var ribbonColorBox = image.Rect(19, 63, 24, 68)

// The printed Æmber pip covers a disc of this radius at the first place.
const pipRadius = 17.5

// partSample is one scan cut of a part at partScale.
type partSample struct {
	name   string
	cardID string
	house  string
	icons  []string
	crop   *scan.RGB
	ref    *scan.RGB
	s      *sample
}

// rasterPart is one part master and the data that made it.
type rasterPart struct {
	Name    string          `json:"name"`
	Box     image.Rectangle `json:"box"`
	Samples []string        `json:"samples"`
	master  *image.NRGBA
	mask    *scan.Gray
	cuts    []*partSample
}

// partsJob builds the raster part masters, the Gemini packs and the proof.
type partsJob struct {
	sprites *spriteJob
	out     string
	gemini  string
	assets  string
	pnp     map[string][]string
	keyteki string
}

func rasterParts(log *slog.Logger, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("raster-parts", flag.ContinueOnError)
	manifest := fs.String("manifest", "sources/scans/manifest.json", "manifest file")
	crops := fs.String("crops", "tmp/scans/out", "directory of the WebP files of scan-cards")
	cache := fs.String("cache", "tmp/scans", "cache of decks and card images")
	sprites := fs.String("sprites", "tmp/scans/sprites", "directory of scan-sprites")
	out := fs.String("out", "tmp/raster", "directory for the masters and the proof")
	gemini := fs.String("gemini", "tmp/gemini", "directory for the Gemini packs")
	assets := fs.String("assets", "assets/icons", "directory of the clean icon assets")
	pnpPlate := fs.String("pnp-plate", "", "comma list of print-and-play card JPEGs with a plate")
	pnpRibbon := fs.String(
		"pnp-ribbon",
		"",
		"comma list of print-and-play card JPEGs with a ribbon",
	)
	keyteki := fs.String("keyteki", "", "local Keyteki base-N.png directory, for the proof only")
	painted := fs.String(
		"painted",
		"",
		"directory of imported painted masters (raster-import), for the proof only",
	)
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
	j := &partsJob{
		sprites: &spriteJob{log: log, crops: *crops, cache: *cache, out: *sprites,
			decks: map[string]scanDeck{}},
		out: *out, gemini: *gemini, assets: *assets, keyteki: *keyteki,
		pnp: map[string][]string{"plate": splitList(*pnpPlate), "ribbon": splitList(*pnpRibbon)},
	}
	plate, ribbon, err := j.collect(m.Cards)
	if err != nil {
		return err
	}
	if len(plate.cuts) == 0 || len(ribbon.cuts) == 0 {
		return errors.New("no scan samples for the plate or the ribbon")
	}
	buildPlate(plate, 0, 3)
	buildRibbon(ribbon)
	for _, p := range []*rasterPart{plate, ribbon} {
		if err := j.writeMaster(p); err != nil {
			return err
		}
		if err := j.writePack(p); err != nil {
			return err
		}
	}
	if *painted != "" {
		if err := usePainted(*painted, plate, ribbon); err != nil {
			return err
		}
	}
	sheet, err := j.proof(plate, ribbon)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "plate %d samples, ribbon %d samples\nproof %s\n",
		len(plate.cuts), len(ribbon.cuts), sheet)
	return err
}

// partBox is the box of a part in reference pixels. A plate of n bonus
// icons under p printed Æmber goes from the top cap of place p to the
// bottom cap of place p+n-1. The ribbon of 1 printed Æmber goes from under
// the house icon to the end of its chevron.
func plateBox(p, n int) image.Rectangle {
	y0 := int(math.Floor(slotY(p) - capTop))
	y1 := int(math.Ceil(slotY(p+n-1) + capBottom))
	return image.Rect(partX0, y0, partX1, y1)
}

var ribbonBox = image.Rect(partX0, 54, partX1, 112)

// collect cuts the scan samples of the 0Æ+3 plate and of the 1Æ ribbon.
func (j *partsJob) collect(cards []cardEntry) (plate, ribbon *rasterPart, err error) {
	plate = &rasterPart{Name: "plate-0-3", Box: plateBox(0, 3)}
	ribbon = &rasterPart{Name: "ribbon-1", Box: ribbonBox}
	for i := range cards {
		e := &cards[i]
		if e.Back != nil || e.Column == nil || e.Row == 0 {
			continue
		}
		var part *rasterPart
		switch {
		case e.Amber == 0 && len(e.Icons) == 3 && !slices.ContainsFunc(e.Icons, scan.IsHouseIcon):
			part = plate
		case e.Amber == 1 && len(e.Icons) == 0:
			part = ribbon
		default:
			continue
		}
		s, ok, err := j.cutSample(*e, part)
		if err != nil {
			return nil, nil, fmt.Errorf("%s slot %d: %w", e.Bed, e.Slot, err)
		}
		if ok {
			part.cuts = append(part.cuts, s)
			part.Samples = append(part.Samples, s.name)
		}
	}
	return plate, ribbon, nil
}

// cutSample cuts the box of a part from the clean crop of one card. It
// skips the cards with another frame: maverick, anomaly and gigantic.
func (j *partsJob) cutSample(e cardEntry, part *rasterPart) (*partSample, bool, error) {
	d, err := j.sprites.deck(e.DeckID)
	if err != nil {
		return nil, false, err
	}
	idx := slices.IndexFunc(d.Cards, func(c scanCard) bool { return c.ID == e.CardID })
	if idx < 0 {
		return nil, false, errors.New("card not in deck")
	}
	if c := d.Cards[idx]; c.IsMaverick || c.IsAnomaly || isGigantic(e.Card) {
		return nil, false, nil
	}
	crop, err := readWebP(j.sprites.cropPath(e))
	if err != nil {
		return nil, false, err
	}
	ref, err := j.refImage(e.CardID)
	if err != nil {
		return nil, false, err
	}
	b := part.Box
	s := cut(crop, ref, float64(b.Min.X), float64(b.Min.Y), float64(b.Max.X), float64(b.Max.Y),
		strings.HasPrefix(part.Name, "plate"))
	for c := range 3 {
		s.rgb.SetChannel(c, scan.GaussianBlur(s.rgb.Channel(c), 1.2))
	}
	w, h := b.Dx()*partScale, b.Dy()*partScale
	s = &sample{rgb: scaleRGB(s.rgb, w, h), alpha: scaleGray(s.alpha, w, h)}
	name := fmt.Sprintf("%02d-%02d-%s", bedNumber(e.Bed), e.Slot, cardSlug(e.Card))
	return &partSample{name: name, cardID: e.CardID, house: houseSlug(e.House), icons: e.Icons,
		crop: crop, ref: ref, s: s}, true, nil
}

func (j *partsJob) refImage(cardID string) (*scan.RGB, error) {
	refs, _ := filepath.Glob(filepath.Join(j.sprites.cache, "ref", cardID+".*"))
	if len(refs) == 0 {
		return nil, errors.New("no reference image")
	}
	img, err := readImageFile(refs[0])
	if err != nil {
		return nil, err
	}
	return scan.FromImage(img), nil
}

// scaleRGB resamples an image with Catmull-Rom.
func scaleRGB(m *scan.RGB, w, h int) *scan.RGB {
	return scan.FromImage(scaleImage(m.Image(), w, h))
}

func scaleGray(g *scan.Gray, w, h int) *scan.Gray {
	return scan.FromImage(scaleImage(scan.ToGrayImage(g), w, h)).Channel(0)
}

func scaleImage(img image.Image, w, h int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(out, out.Rect, img, img.Bounds(), xdraw.Src, nil)
	return out
}

// refPoint is the reference point of a pixel of a part.
func refPoint(box image.Rectangle, x, y int) (float64, float64) {
	return float64(box.Min.X) + (float64(x)+0.5)/partScale,
		float64(box.Min.Y) + (float64(y)+0.5)/partScale
}

// leftOfColumn is 1 left of the column x and 0 right of it. Right of the
// column, the art of the card shows between the icons.
func leftOfColumn(rx float64) float64 {
	return smoothstep(scan.ColumnX+1, scan.ColumnX-2, rx)
}

// buildPlate makes the plate master: the median of the aligned samples.
// The icons are the same on few samples, so the median keeps them. The
// master fills the icon discs with the plate color instead: the composer
// draws the icons over them.
func buildPlate(p *rasterPart, printed, n int) {
	ss := make([]*sample, len(p.cuts))
	for i, c := range p.cuts {
		ss[i] = c.s
	}
	med := median(ss)
	w, h := med.Rect.Dx(), med.Rect.Dy()
	disc := scan.NewGray(w, h)
	for y := range h {
		for x := range w {
			rx, ry := refPoint(p.Box, x, y)
			var v float64
			for k := printed; k < printed+n; k++ {
				d := math.Hypot(rx-scan.ColumnX, ry-slotY(k))
				v = max(v, smoothstep(bonusIconRadius+1, bonusIconRadius-1, d))
			}
			disc.Pix[y*w+x] = float32(v)
		}
	}
	fill := plateBodyColor(med, disc)
	bin := make([]bool, w*h)
	for y := range h {
		for x := range w {
			i := y*w + x
			rx, ry := refPoint(p.Box, x, y)
			dv := float64(disc.Pix[i])
			for c := range 3 {
				med.Pix[4*i+c] = uint8(float64(med.Pix[4*i+c])*(1-dv) + float64(fill[c])*dv + 0.5)
			}
			a := max(float64(med.Pix[4*i+3])/255, dv*smoothstep(spriteMinX-1, spriteMinX+1, rx))
			a *= leftOfColumn(rx)
			a *= smoothstep(slotY(printed)-capTop+5, slotY(printed)-capTop+7, ry)
			a *= smoothstep(slotY(printed+n-1)+capBottom-2, slotY(printed+n-1)+capBottom-4, ry)
			bin[i] = a >= 0.5
		}
	}
	p.mask = cleanMask(bin, w, h)
	for i, a := range p.mask.Pix {
		med.Pix[4*i+3] = uint8(a*255 + 0.5)
	}
	p.master = med
}

// plateBodyColor is the median color of the dark plate body outside the icons.
func plateBodyColor(med *image.NRGBA, disc *scan.Gray) [3]uint8 {
	var vals [3][]uint8
	for i, d := range disc.Pix {
		px := med.Pix[4*i : 4*i+4]
		lum := 0.299*float64(px[0]) + 0.587*float64(px[1]) + 0.114*float64(px[2])
		if d == 0 && px[3] > 230 && lum < 90 {
			for c := range 3 {
				vals[c] = append(vals[c], px[c])
			}
		}
	}
	var out [3]uint8
	for c := range 3 {
		if len(vals[c]) == 0 {
			continue
		}
		slices.Sort(vals[c])
		out[c] = vals[c][len(vals[c])/2]
	}
	return out
}

// luma is the Rec. 601 luma of a color.
func luma(r, g, b float64) float64 { return 0.299*r + 0.587*g + 0.114*b }

// shadeOf is the inverse of overlay: the gray that gives the luma l when
// it tints the house color of luma t. 0.5 is the flat house color.
func shadeOf(l, t float64) float64 {
	t = min(max(t, 0.02), 0.98)
	if l <= t {
		return 0.5 * l / t
	}
	return min(0.5+0.5*(l-t)/(1-t), 1)
}

// overlayBlend tints a house color channel t with a shade g. Overlay keeps the
// house color at 0.5, goes to black at 0 and to white at 1.
func overlayBlend(g, t float64) float64 {
	if g < 0.5 {
		return 2 * g * t
	}
	return 1 - 2*(1-g)*(1-t)
}

// boxColor is the median color of a box of reference pixels in an image of
// the given scale.
func boxColor(m *scan.RGB, box image.Rectangle, scale float64) [3]float64 {
	var vals [3][]float64
	for y := int(float64(box.Min.Y) * scale); y < int(float64(box.Max.Y)*scale); y++ {
		for x := int(float64(box.Min.X) * scale); x < int(float64(box.Max.X)*scale); x++ {
			for c := range 3 {
				vals[c] = append(vals[c], float64(m.Pix[3*(y*m.W+x)+c]))
			}
		}
	}
	var out [3]float64
	for c := range 3 {
		slices.Sort(vals[c])
		out[c] = vals[c][len(vals[c])/2]
	}
	return out
}

// The ribbon mask keeps the pixels where the shade of the samples agrees:
// the median absolute deviation is below ribbonMAD. The art of the cards
// differs, so it drops out.
const ribbonMAD = 0.1

// ribbonSeed is a point inside the ribbon, in reference pixels.
var ribbonSeed = image.Pt(20, 72)

// ribbonBounds holds the ribbon of 1 printed Æmber, in reference pixels:
// right of the card frame, under the house icon, above the end of the
// chevron.
var ribbonBounds = image.Rect(16, 58, 41, 104)

// buildRibbon makes the gray ribbon master. Each sample is turned into
// shades of its own house color, then the median of the shades is the
// master. The composer tints it with overlay.
func buildRibbon(p *rasterPart) {
	w, h := p.Box.Dx()*partScale, p.Box.Dy()*partScale
	shades := make([][]float64, len(p.cuts))
	local := ribbonColorBox.Sub(p.Box.Min)
	for i, c := range p.cuts {
		t := boxColor(c.s.rgb, local, partScale)
		tl := luma(t[0], t[1], t[2])
		shades[i] = make([]float64, w*h)
		for k := range w * h {
			px := c.s.rgb.Pix[3*k : 3*k+3]
			shades[i][k] = shadeOf(luma(float64(px[0]), float64(px[1]), float64(px[2])), tl)
		}
	}
	gray := scan.NewGray(w, h)
	stable := scan.NewGray(w, h)
	vals := make([]float64, len(shades))
	for k := range w * h {
		for i := range shades {
			vals[i] = shades[i][k]
		}
		m := medianOf(vals)
		for i := range vals {
			vals[i] = math.Abs(vals[i] - m)
		}
		gray.Pix[k] = float32(m)
		if medianOf(vals) < ribbonMAD {
			stable.Pix[k] = 1
		}
	}
	stable = ribbonRegion(p.Box, stable)
	p.mask = scan.NewGray(w, h)
	p.master = image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			k := y*w + x
			rx, ry := refPoint(p.Box, x, y)
			pip := smoothstep(pipRadius+1, pipRadius-1, math.Hypot(rx-scan.ColumnX, ry-slotY(0)))
			a := float64(stable.Pix[k]) * leftOfColumn(rx)
			g := float64(gray.Pix[k])*(1-pip) + 0.5*pip
			v := uint8(g*255 + 0.5)
			p.master.SetNRGBA(x, y, color.NRGBA{v, v, v, uint8(a*255 + 0.5)})
			p.mask.Pix[k] = float32(a)
		}
	}
}

func medianOf(v []float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	return s[len(s)/2]
}

// tintRibbon tints the gray ribbon master with a house color.
func tintRibbon(master *image.NRGBA, t [3]float64) *image.NRGBA {
	out := image.NewNRGBA(master.Rect)
	for i := 0; i < len(master.Pix); i += 4 {
		g := float64(master.Pix[i]) / 255
		for c := range 3 {
			out.Pix[i+c] = uint8(min(max(overlayBlend(g, t[c]), 0), 1)*255 + 0.5)
		}
		out.Pix[i+3] = master.Pix[i+3]
	}
	return out
}

func (j *partsJob) writeMaster(p *rasterPart) error {
	dir := filepath.Join(j.out, "masters")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := writePNG(filepath.Join(dir, p.Name+".png"), p.master); err != nil {
		return err
	}
	b, err := json.Marshal(p, json.Deterministic(true))
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, p.Name+".json"), b, 0o644)
}

// ribbonRegion is the ribbon shape: the stable pixels and the pip disc that
// connect to the ribbon seed, with the holes filled and a soft edge.
func ribbonRegion(box image.Rectangle, stable *scan.Gray) *scan.Gray {
	w, h := stable.W, stable.H
	cand := make([]bool, w*h)
	for y := range h {
		for x := range w {
			rx, ry := refPoint(box, x, y)
			pip := math.Hypot(rx-scan.ColumnX, ry-slotY(0)) < pipRadius
			cand[y*w+x] = (stable.Pix[y*w+x] > 0 || pip) && ribbonBounds.Min.X <= int(rx) &&
				rx <= scan.ColumnX &&
				ribbonBounds.Min.Y <= int(ry) &&
				int(ry) < ribbonBounds.Max.Y
		}
	}
	seed := ribbonSeed.Sub(box.Min).Mul(partScale)
	in := flood(cand, w, h, []int{seed.Y*w + seed.X})
	return cleanMask(in, w, h)
}

// cleanMask fills the holes of a binary mask, removes thin parts (an
// opening of radius 3) and makes a soft edge.
func cleanMask(in []bool, w, h int) *scan.Gray {
	// The holes are the pixels that the outside does not reach.
	var edge []int
	notIn := make([]bool, len(in))
	for i, v := range in {
		notIn[i] = !v
		if x, y := i%w, i/w; !v && (x == 0 || y == 0 || x == w-1 || y == h-1) {
			edge = append(edge, i)
		}
	}
	outside := flood(notIn, w, h, edge)
	g := scan.NewGray(w, h)
	for i := range g.Pix {
		if !outside[i] {
			g.Pix[i] = 1
		}
	}
	g = threshold(boxBlur(g, 3), 0.95)
	g = threshold(boxBlur(g, 3), 0.05)
	g = boxBlur(g, 2)
	for i, v := range g.Pix {
		g.Pix[i] = float32(smoothstep(0.2, 0.8, float64(v)))
	}
	return g
}

func threshold(g *scan.Gray, t float32) *scan.Gray {
	for i, v := range g.Pix {
		g.Pix[i] = 0
		if v >= t {
			g.Pix[i] = 1
		}
	}
	return g
}

// flood returns the pixels of ok that connect to the seeds (4-neighbours).
func flood(ok []bool, w, h int, seeds []int) []bool {
	seen := make([]bool, len(ok))
	stack := make([]int, 0, len(seeds))
	for _, s := range seeds {
		if ok[s] && !seen[s] {
			seen[s] = true
			stack = append(stack, s)
		}
	}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		x, y := i%w, i/w
		for _, n := range [4][2]int{{x - 1, y}, {x + 1, y}, {x, y - 1}, {x, y + 1}} {
			if n[0] < 0 || n[1] < 0 || n[0] >= w || n[1] >= h {
				continue
			}
			if j := n[1]*w + n[0]; ok[j] && !seen[j] {
				seen[j] = true
				stack = append(stack, j)
			}
		}
	}
	return seen
}

// usePainted replaces the masters with the painted masters of a directory,
// so that the proof composes the painted parts. A part without a painted
// master keeps the scan master.
func usePainted(dir string, parts ...*rasterPart) error {
	for _, p := range parts {
		img, err := readImageFile(filepath.Join(dir, p.Name+".png"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if img.Bounds().Size() != p.master.Rect.Size() {
			return fmt.Errorf("%s: painted size %v, master size %v", p.Name, img.Bounds().Size(),
				p.master.Rect.Size())
		}
		p.master = scan.ToNRGBA(img)
	}
	return nil
}
