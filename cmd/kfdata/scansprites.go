package main

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/HugoSmits86/nativewebp"

	"github.com/dmikalova/keyforge-data/scan"
	"github.com/dmikalova/keyforge-data/sets"
)

// The sprite geometry, in reference pixels of a 300 x 420 card. A cell is
// one place of the bonus icon column: the icon and its plate. The caps are
// the ends of the enhancement plate above the first place and below the
// last place.
const (
	cellX0      = 6.0
	cellX1      = 68.0
	cellHalf    = 16.0
	capTop      = 26.0
	capBottom   = 28.0
	spriteScale = scan.CropScale
	// labStripScale is the scale of the scan column strips of the lab page.
	labStripScale = 2
)

// The scan column strip of the lab page, in reference pixels.
var stripBox = image.Rect(0, 40, 100, 250)

// spriteLayout is the layout file of the sprites. The browser composer
// reads it. All sizes are in reference pixels of a 300 x 420 card.
type spriteLayout struct {
	Version int        `json:"version"`
	Build   int64      `json:"build"`
	Scale   int        `json:"scale"`
	Card    [2]int     `json:"card"`
	Column  layoutCol  `json:"column"`
	Cell    layoutCell `json:"cell"`
	// Place is the column of the places on a Master Vault card image. The
	// composer draws with Place. Column is the column of the scan checks:
	// its boxes are large, so its values are rounder.
	Place layoutCol `json:"place"`
	// Plate is the enhancement plate, measured on the scans.
	Plate   layoutPlate             `json:"plate"`
	Sprites map[string]layoutSprite `json:"sprites"`
	// BackCircles are the places of the house circles on a card back, for
	// a deck without and with a token creature.
	BackCircles map[string][]layoutCircle `json:"back_circles"`
	Cards       []labCard                 `json:"cards"`
	// Strip is the box and the scale of the scan column strips.
	Strip layoutStrip `json:"strip"`
}

type layoutCol struct {
	X    float64 `json:"x"`
	Y0   float64 `json:"y0"`
	Step float64 `json:"step"`
	Max  int     `json:"max"`
}

type layoutCell struct {
	X0        float64 `json:"x0"`
	X1        float64 `json:"x1"`
	Half      float64 `json:"half"`
	CapTop    float64 `json:"cap_top"`
	CapBottom float64 `json:"cap_bottom"`
}

// layoutPlate is the enhancement plate and its icons. X0 is the left edge
// of the plate and X1 its right edge under the icons. Fill, Dark and Light
// are the plate color, its outline color and the color of its lightning.
// Icon is the size of a bonus icon, and HouseR the radius of a house
// circle.
type layoutPlate struct {
	X0    float64 `json:"x0"`
	X1    float64 `json:"x1"`
	Fill  string  `json:"fill"`
	Dark  string  `json:"dark"`
	Light string  `json:"light"`
	// ScanFill, ScanDark and ScanLight are the same colors, measured on the
	// scans. The print makes them grayer, so the page does not use them.
	ScanX0    float64 `json:"scan_x0"`
	ScanFill  string  `json:"scan_fill"`
	ScanDark  string  `json:"scan_dark"`
	ScanLight string  `json:"scan_light"`
	Icon      float64 `json:"icon"`
	HouseR    float64 `json:"house_r"`
}

// layoutSprite is one sprite file and the number of scans it is made of.
type layoutSprite struct {
	File    string `json:"file"`
	Samples int    `json:"samples"`
	W       int    `json:"w"`
	H       int    `json:"h"`
}

type layoutStrip struct {
	X0    int `json:"x0"`
	Y0    int `json:"y0"`
	X1    int `json:"x1"`
	Y1    int `json:"y1"`
	Scale int `json:"scale"`
}

type layoutCircle struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	R float64 `json:"r"`
}

// labCard is a scanned card for the lab page: the base card image, the
// icons, and the scan column strip.
type labCard struct {
	Row      int      `json:"row"`
	Bed      int      `json:"bed"`
	Slot     int      `json:"slot"`
	Card     string   `json:"card"`
	Deck     string   `json:"deck"`
	House    string   `json:"house"`
	Type     string   `json:"type"`
	Amber    int      `json:"amber"`
	Icons    []string `json:"icons"`
	Image    string   `json:"image"`
	Strip    string   `json:"strip,omitempty"`
	Maverick bool     `json:"maverick,omitempty"`
	Anomaly  bool     `json:"anomaly,omitempty"`
	Special  bool     `json:"special_border,omitempty"`
	Gigantic bool     `json:"gigantic,omitempty"`
}

// The house circles of a card back, in reference pixels of the upright
// back.
var backCircleSets = map[string][]layoutCircle{
	"three": {{X: 64, Y: 68, R: 31}, {X: 150, Y: 46, R: 31}, {X: 236, Y: 68, R: 31}},
	"token": {{X: 246, Y: 50, R: 31}, {X: 168, Y: 102, R: 31}, {X: 246, Y: 152, R: 31}},
}

type spriteJob struct {
	log     *slog.Logger
	out     string
	crops   string
	cache   string
	decks   map[string]scanDeck
	samples map[string][]*sample
	layout  spriteLayout
	opaque  map[string]*scan.RGB
}

// sample is one cut of a scan: the colors and the alpha.
type sample struct {
	rgb   *scan.RGB
	alpha *scan.Gray
}

func scanSprites(ctx context.Context, log *slog.Logger, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("scan-sprites", flag.ContinueOnError)
	manifest := fs.String("manifest", "sources/scans/manifest.json", "manifest file")
	crops := fs.String("crops", "tmp/scans/out", "directory of the WebP files of scan-cards")
	cache := fs.String("cache", "tmp/scans", "cache of decks and card images")
	out := fs.String("out", "tmp/scans/sprites", "directory for the sprites")
	upload := fs.String("upload", "", "gs://bucket/prefix for the sprites, for example "+
		"gs://mklv-keyforge-cards-public/images/cardart-overlay/v1")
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
	j := &spriteJob{log: log, out: *out, crops: *crops, cache: *cache,
		decks: map[string]scanDeck{}, samples: map[string][]*sample{},
		opaque: map[string]*scan.RGB{}}
	j.layout = spriteLayout{
		Version: 2,
		Build:   time.Now().Unix(),
		Scale:   spriteScale,
		Card:    [2]int{scan.RefW, scan.RefH},
		Column: layoutCol{X: scan.ColumnX, Y0: scan.ColumnY0, Step: scan.ColumnStep,
			Max: scan.MaxIcons},
		Cell: layoutCell{X0: cellX0, X1: cellX1, Half: cellHalf, CapTop: capTop,
			CapBottom: capBottom},
		Place:       layoutCol{X: placeX, Y0: placeY0, Step: placeStep, Max: scan.MaxIcons},
		Sprites:     map[string]layoutSprite{},
		BackCircles: backCircleSets,
		Strip: layoutStrip{X0: stripBox.Min.X, Y0: stripBox.Min.Y, X1: stripBox.Max.X,
			Y1: stripBox.Max.Y, Scale: labStripScale},
	}
	if err := j.loadCircleRefs(); err != nil {
		return err
	}
	var backs []cardEntry
	for i := range m.Cards {
		e := &m.Cards[i]
		switch {
		case e.Back != nil:
			backs = append(backs, *e)
		case e.Column != nil && e.Row != 0:
			if err := j.front(*e); err != nil {
				return fmt.Errorf("%s slot %d: %w", e.Bed, e.Slot, err)
			}
		}
	}
	if err := j.backs(backs); err != nil {
		return err
	}
	if err := j.writeSprites(); err != nil {
		return err
	}
	if err := j.writeLayouts(); err != nil {
		return err
	}
	if *upload != "" {
		if err := uploadDir(ctx, *upload, j.out, isPublic); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(stdout, "%d sprites, %d cards\n", len(j.layout.Sprites),
		len(j.layout.Cards))
	return err
}

// cropPath is the local path of the clean crop of a manifest card.
func (j *spriteJob) cropPath(e cardEntry) string {
	slug := fmt.Sprintf("%02d-%s", e.Slot, cardSlug(e.Card))
	if e.Back != nil {
		slug = fmt.Sprintf("%02d-back-%s", e.Slot, cardSlug(e.Deck))
	}
	return filepath.Join(j.crops, "cards", bedName(e.Bed), slug+"-clean.webp")
}

func readWebP(path string) (*scan.RGB, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	img, err := nativewebp.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return scan.FromImage(img), nil
}

func readImageFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	img, _, err := image.Decode(f)
	return img, err
}

// deck returns a deck of the cache.
func (j *spriteJob) deck(id string) (scanDeck, error) {
	if d, ok := j.decks[id]; ok {
		return d, nil
	}
	b, err := os.ReadFile(filepath.Join(j.cache, "decks", id+".json"))
	if err != nil {
		return scanDeck{}, err
	}
	var d scanDeck
	if err := json.Unmarshal(b, &d); err != nil {
		return scanDeck{}, err
	}
	j.decks[id] = d
	return d, nil
}

// front cuts the samples of one scanned card front and adds the card to
// the lab list.
func (j *spriteJob) front(e cardEntry) error {
	d, err := j.deck(e.DeckID)
	if err != nil {
		return err
	}
	idx := slices.IndexFunc(d.Cards, func(c scanCard) bool { return c.ID == e.CardID })
	if idx < 0 {
		return errors.New("card not in deck")
	}
	c := d.Cards[idx]
	crop, err := readWebP(j.cropPath(e))
	if err != nil {
		return err
	}
	refs, _ := filepath.Glob(filepath.Join(j.cache, "ref", e.CardID+".*"))
	if len(refs) == 0 {
		return errors.New("no reference image")
	}
	refImg, err := readImageFile(refs[0])
	if err != nil {
		return err
	}
	ref := scan.FromImage(refImg)
	set, _ := sets.ByExpansion(imageExpansion(c))
	lc := labCard{Row: e.Row, Bed: bedNumber(e.Bed), Slot: e.Slot, Card: e.Card,
		Deck: e.Deck, House: e.House, Type: e.Type, Amber: e.Amber,
		Icons: slices.Clone(e.Icons), Maverick: c.IsMaverick, Anomaly: c.IsAnomaly,
		Special: e.SpecialBorder, Gigantic: isGigantic(e.Card),
		Image: set.Slug + "/" + c.Number + ".webp"}
	if lc.Icons == nil {
		lc.Icons = []string{}
	}
	if len(e.Icons) > 0 {
		lc.Strip = fmt.Sprintf("strips/%02d-%02d.webp", lc.Bed, lc.Slot)
		if err := j.writeStrip(lc.Strip, crop); err != nil {
			return err
		}
	}
	j.layout.Cards = append(j.layout.Cards, lc)
	if c.IsMaverick || c.IsAnomaly || lc.Gigantic {
		return nil
	}
	want := scan.Expected(e.Amber, e.Icons)
	used := 0
	for k, w := range want {
		if w == scan.SlotNone {
			continue
		}
		used = k + 1
		if w == scan.SlotPrinted {
			if len(e.Icons) == 0 && k == 0 {
				j.add("printed/"+houseSlug(e.House), cutCell(crop, ref, k, false))
			}
			continue
		}
		key := "bonus/" + w
		if h, ok := strings.CutPrefix(w, scan.SlotHouse+":"); ok {
			key = "house/" + houseSlug(h)
		}
		// A place over a printed Æmber pip of the base card differs little
		// from it, so its alpha has holes. Use it only for a house icon.
		if k < e.Amber && !strings.HasPrefix(key, "house/") {
			continue
		}
		j.add(key, cutCell(crop, ref, k, true))
		if k == 0 {
			j.add("plate/top", cutCap(crop, ref, k, true))
		}
	}
	// The bottom cap of the plate, when the last place is an enhancement.
	if used > 0 && want[used-1] != scan.SlotPrinted && used > e.Amber {
		j.add("plate/bottom", cutCap(crop, ref, used-1, false))
	}
	return nil
}

func houseSlug(h string) string {
	return strings.ReplaceAll(strings.ToLower(h), " ", "")
}

func (j *spriteJob) add(key string, s *sample) {
	j.samples[key] = append(j.samples[key], s)
}

// slotY is the centre y of a place of the column.
func slotY(k int) float64 { return scan.ColumnY0 + scan.ColumnStep*float64(k) }

// cutCell cuts one place of the column. With withAlpha, the alpha is where
// the scan differs from the base card; else the cut is opaque.
func cutCell(crop, ref *scan.RGB, k int, withAlpha bool) *sample {
	y := slotY(k)
	return cut(crop, ref, cellX0, y-cellHalf, cellX1, y+cellHalf, withAlpha)
}

// cutCap cuts the plate end above (top) or below a place.
func cutCap(crop, ref *scan.RGB, k int, top bool) *sample {
	y := slotY(k)
	if top {
		return cut(crop, ref, cellX0, y-capTop, cellX1, y-cellHalf, true)
	}
	return cut(crop, ref, cellX0, y+cellHalf, cellX1, y+capBottom, true)
}

// cut cuts a box of the crop, in reference pixels.
func cut(crop, ref *scan.RGB, x0, y0, x1, y1 float64, withAlpha bool) *sample {
	k := float64(spriteScale)
	px0, py0 := int(math.Round(x0*k)), int(math.Round(y0*k))
	w, h := int(math.Round((x1-x0)*k)), int(math.Round((y1-y0)*k))
	out := scan.NewRGB(w, h)
	diff := scan.NewGray(w, h)
	chans := [3]*scan.Gray{ref.Channel(0), ref.Channel(1), ref.Channel(2)}
	for y := range h {
		for x := range w {
			cx, cy := min(max(px0+x, 0), crop.W-1), min(max(py0+y, 0), crop.H-1)
			p := 3 * (cy*crop.W + cx)
			q := 3 * (y*w + x)
			copy(out.Pix[q:q+3], crop.Pix[p:p+3])
			if !withAlpha {
				diff.Pix[y*w+x] = 1
				continue
			}
			rv := refAt(chans, (float64(cx)+0.5)/k, (float64(cy)+0.5)/k)
			var dm float32
			for c := range 3 {
				dm = max(dm, float32(math.Abs(float64(crop.Pix[p+c]-rv[c]))))
			}
			diff.Pix[y*w+x] = dm
		}
	}
	if withAlpha {
		diff = alphaOf(diff, px0)
	}
	return &sample{rgb: out, alpha: diff}
}

// refAt samples the reference image bilinearly at a reference point.
func refAt(chans [3]*scan.Gray, x, y float64) [3]float32 {
	var out [3]float32
	for c := range 3 {
		out[c] = chans[c].Bilinear(x-0.5, y-0.5)
	}
	return out
}

// The plate and the icon are between these x, in reference pixels. A
// difference outside them is print noise or the art of another card.
const (
	spriteMinX = 15.0
	spriteMaxX = 58.0
)

// alphaOf turns a difference map into a soft mask. It blurs the map, so
// the halftone dots do not count. A difference above 0.1 between
// spriteMinX and spriteMaxX is the sprite. The mask fills small holes and
// smooths the edge. px0 is the x of the map in crop pixels.
func alphaOf(diff *scan.Gray, px0 int) *scan.Gray {
	diff = boxBlur(diff, 5)
	m := scan.NewGray(diff.W, diff.H)
	k := float64(spriteScale)
	for i, v := range diff.Pix {
		x := (float64(px0+i%diff.W) + 0.5) / k
		if v > 0.1 && x >= spriteMinX && x <= spriteMaxX {
			m.Pix[i] = 1
		}
	}
	m = boxBlur(m, 4)
	for i, v := range m.Pix {
		m.Pix[i] = float32(smoothstep(0.3, 0.6, float64(v)))
	}
	return m
}

func smoothstep(a, b, x float64) float64 {
	t := min(max((x-a)/(b-a), 0), 1)
	return t * t * (3 - 2*t)
}

// boxBlur is a box blur of radius r.
func boxBlur(g *scan.Gray, r int) *scan.Gray {
	tmp := scan.NewGray(g.W, g.H)
	out := scan.NewGray(g.W, g.H)
	for y := range g.H {
		for x := range g.W {
			var s float32
			n := 0
			for dx := -r; dx <= r; dx++ {
				if xx := x + dx; xx >= 0 && xx < g.W {
					s += g.Pix[y*g.W+xx]
					n++
				}
			}
			tmp.Pix[y*g.W+x] = s / float32(n)
		}
	}
	for y := range g.H {
		for x := range g.W {
			var s float32
			n := 0
			for dy := -r; dy <= r; dy++ {
				if yy := y + dy; yy >= 0 && yy < g.H {
					s += tmp.Pix[yy*g.W+x]
					n++
				}
			}
			out.Pix[y*g.W+x] = s / float32(n)
		}
	}
	return out
}

// median makes one image of the samples: the median of each channel.
func median(ss []*sample) *image.NRGBA {
	w, h := ss[0].rgb.W, ss[0].rgb.H
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	vals := make([]float32, len(ss))
	for i := range w * h {
		for c := range 4 {
			for n, s := range ss {
				if c == 3 {
					vals[n] = s.alpha.Pix[i]
				} else {
					vals[n] = s.rgb.Pix[3*i+c]
				}
			}
			slices.Sort(vals)
			out.Pix[4*i+c] = uint8(min(max(vals[len(vals)/2]*255+0.5, 0), 255))
		}
	}
	return out
}

// writeSprites writes one PNG for each sprite key. The house and bonus
// icons get the cell mask as their alpha (see cellMask).
func (j *spriteJob) writeSprites() error {
	keys := make([]string, 0, len(j.samples))
	for k := range j.samples {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	mask := j.cellMask()
	if mask != nil {
		if err := writePNG(filepath.Join(j.out, cellMaskKey+".png"), maskImage(mask)); err != nil {
			return err
		}
		j.layout.Sprites[cellMaskKey] = layoutSprite{File: cellMaskKey + ".png",
			Samples: mask.n, W: mask.W, H: mask.H}
		j.layout.Plate = j.measurePlate(mask.Gray)
	}
	for _, key := range keys {
		img := median(j.samples[key])
		if mask != nil && isCellKey(key) {
			setAlpha(img, iconMask(key, mask.Gray))
		}
		if strings.HasPrefix(key, "plate/") {
			capMask(img)
		}
		file := key + ".png"
		if err := writePNG(filepath.Join(j.out, file), img); err != nil {
			return err
		}
		j.layout.Sprites[key] = layoutSprite{File: file, Samples: len(j.samples[key]),
			W: img.Rect.Dx(), H: img.Rect.Dy()}
	}
	for key, img := range j.opaque {
		file := key + ".png"
		if err := writePNG(filepath.Join(j.out, file), img.Image()); err != nil {
			return err
		}
		j.layout.Sprites[key] = layoutSprite{File: file, Samples: 1, W: img.W, H: img.H}
	}
	return nil
}

func writePNG(path string, img image.Image) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return writeFile(path, buf.Bytes())
}

// writeStrip writes the scan column strip of a card for the lab page.
func (j *spriteJob) writeStrip(file string, crop *scan.RGB) error {
	k := spriteScale
	r := image.Rect(stripBox.Min.X*k, stripBox.Min.Y*k, stripBox.Max.X*k, stripBox.Max.Y*k)
	img := scaleTo(
		crop.Image().SubImage(r),
		stripBox.Dx()*labStripScale,
		stripBox.Dy()*labStripScale,
	)
	var buf bytes.Buffer
	if err := nativewebp.Encode(&buf, img, nil); err != nil {
		return err
	}
	return writeFile(filepath.Join(j.out, file), buf.Bytes())
}

// uploadDir uploads every file of a directory to a gs:// prefix. The images
// are immutable, the layout file has no cache, and other files keep one
// hour.
func uploadDir(ctx context.Context, url, dir string, keep func(rel string) bool) error {
	up, err := newScanUploader(ctx, url)
	if err != nil {
		return err
	}
	return filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if !keep(filepath.ToSlash(rel)) {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// The layout names the build, and the page asks for each sprite
		// with it, so a sprite is immutable. Only the layout must not stay
		// in a cache.
		cache := "public, max-age=3600"
		switch {
		case rel == layoutFile:
			cache = "no-cache"
		case strings.HasPrefix(contentType(path), "image/"):
			cache = cacheImmutable
		}
		_, err = up.putTyped(ctx, filepath.ToSlash(rel), b, contentType(path), cache)
		return err
	})
}

func contentType(path string) string {
	switch filepath.Ext(path) {
	case ".png":
		return "image/png"
	case ".json":
		return "application/json"
	default:
		return "image/webp"
	}
}

// loadCircleRefs reads the round house badges of the public bucket, which
// name the house circles of the backs.
func (j *spriteJob) loadCircleRefs() error {
	files, _ := filepath.Glob(filepath.Join(j.cache, "housecircle", "*.webp"))
	if len(files) == 0 {
		return errors.New("no house circles in " + filepath.Join(j.cache, "housecircle") +
			": copy gs://mklv-keyforge-cards-public/images/icons/house-circle/ there")
	}
	return nil
}

// circleRef returns the house badge of a house at a size, on a dark ground.
func (j *spriteJob) circleRef(house string, size int) (*scan.RGB, error) {
	img, err := readWebPImage(filepath.Join(j.cache, "housecircle", houseSlug(house)+".webp"))
	if err != nil {
		return nil, err
	}
	return scan.FromImage(scaleTo(img, size, size)), nil
}

func readWebPImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return nativewebp.Decode(f)
}

// backs cuts the house circles of the backs and makes one clean back for
// each ring color.
func (j *spriteJob) backs(backs []cardEntry) error {
	byRing := map[string][]*scan.RGB{}
	circleSamples := map[string][]*sample{}
	for i := range backs {
		e := &backs[i]
		img, err := readWebP(j.cropPath(*e))
		if err != nil {
			return err
		}
		if e.Back.Variant == "standard" {
			key := e.Back.Ring
			if e.Back.Token != "" {
				key += "-token"
			}
			byRing[key] = append(byRing[key], img)
		} else {
			j.opaque["back/"+cardSlug(e.Deck)] = scan.Shrink(img, 2)
		}
		layout := "three"
		if e.Back.Token != "" {
			layout = "token"
		}
		got, err := j.assignCircles(img, backCircleSets[layout], e.Back.Houses)
		if err != nil {
			return err
		}
		for house, s := range got {
			circleSamples["circle/"+houseSlug(house)] = append(
				circleSamples["circle/"+houseSlug(house)], s)
		}
		j.log.Info("back circles", "deck", e.Deck, "layout", layout, "houses", len(got))
	}
	maps.Copy(j.samples, circleSamples)
	for ring, imgs := range byRing {
		centre := image.Pt(150, 216)
		if strings.HasSuffix(ring, "-token") {
			centre = image.Pt(148, 240)
		}
		j.opaque["back/"+ring] = cleanBack(imgs, centre)
	}
	return nil
}

// assignCircles cuts the circles of a back and names each with a house of
// the deck: the assignment with the best total match to the house badges.
func (j *spriteJob) assignCircles(
	img *scan.RGB, circles []layoutCircle, houses []string,
) (map[string]*sample, error) {
	if len(houses) == 0 {
		return nil, nil
	}
	small := scan.Shrink(img, scan.CropScale)
	type hit struct {
		score float64
		at    layoutCircle
	}
	hits := make([][]hit, len(circles))
	for i, c := range circles {
		hits[i] = make([]hit, len(houses))
		for h, house := range houses {
			ref, err := j.circleRef(house, int(math.Round(2*c.R)))
			if err != nil {
				hits[i][h] = hit{score: -1, at: c}
				continue
			}
			hits[i][h] = hit{score: -2}
			for dy := -circleSearchY; dy <= circleSearchY; dy++ {
				for dx := -circleSearchX; dx <= circleSearchX; dx++ {
					at := layoutCircle{X: c.X + float64(dx), Y: c.Y + float64(dy), R: c.R}
					if s := circleScoreAt(small, at, ref); s > hits[i][h].score {
						hits[i][h] = hit{score: s, at: at}
					}
				}
			}
		}
	}
	best, bestPerm := math.Inf(-1), []int(nil)
	for _, perm := range permutations(len(houses)) {
		s := 0.0
		for i := range min(len(circles), len(perm)) {
			s += hits[i][perm[i]].score
		}
		if s > best {
			best, bestPerm = s, perm
		}
	}
	out := map[string]*sample{}
	for i := range min(len(circles), len(bestPerm)) {
		h := hits[i][bestPerm[i]]
		out[houses[bestPerm[i]]] = cutCircle(img, h.at)
	}
	return out, nil
}

// The search range in reference pixels around the place of a house circle.
const (
	circleSearchX = 26
	circleSearchY = 16
)

// circleScoreAt is the correlation of the colors of a back at reference
// size and a house badge, in the inner part of a circle.
func circleScoreAt(small *scan.RGB, c layoutCircle, ref *scan.RGB) float64 {
	var sa, sb, saa, sbb, sab, n float64
	size := ref.W
	x0, y0 := int(math.Round(c.X-c.R)), int(math.Round(c.Y-c.R))
	for y := range size {
		for x := range size {
			d := math.Hypot(float64(x)+0.5-float64(size)/2, float64(y)+0.5-float64(size)/2)
			sx, sy := x0+x, y0+y
			if d > float64(size)*0.4 || sx < 0 || sy < 0 || sx >= small.W || sy >= small.H {
				continue
			}
			for ch := range 3 {
				a := float64(small.Pix[3*(sy*small.W+sx)+ch])
				b := float64(ref.Pix[3*(y*size+x)+ch])
				sa += a
				sb += b
				saa += a * a
				sbb += b * b
				sab += a * b
				n++
			}
		}
	}
	if n == 0 {
		return 0
	}
	va, vb := saa-sa*sa/n, sbb-sb*sb/n
	if va <= 0 || vb <= 0 {
		return 0
	}
	return (sab - sa*sb/n) / math.Sqrt(va*vb)
}

func permutations(n int) [][]int {
	if n == 0 {
		return [][]int{{}}
	}
	var out [][]int
	for _, p := range permutations(n - 1) {
		for i := 0; i <= len(p); i++ {
			q := slices.Insert(slices.Clone(p), i, n-1)
			out = append(out, q)
		}
	}
	return out
}

// circleSize is the size in pixels of a house circle sprite.
const circleSize = 320

// cutCircle cuts a circle of a back with a round alpha, at circleSize.
func cutCircle(img *scan.RGB, c layoutCircle) *sample {
	k := float64(scan.CropScale)
	size := circleSize
	step := 2 * c.R * k / circleSize
	x0, y0 := (c.X-c.R)*k, (c.Y-c.R)*k
	out := scan.NewRGB(size, size)
	alpha := scan.NewGray(size, size)
	for y := range size {
		for x := range size {
			sx := min(max(int(x0+(float64(x)+0.5)*step), 0), img.W-1)
			sy := min(max(int(y0+(float64(y)+0.5)*step), 0), img.H-1)
			copy(out.Pix[3*(y*size+x):], img.Pix[3*(sy*img.W+sx):3*(sy*img.W+sx)+3])
			d := math.Hypot(float64(x)+0.5-float64(size)/2, float64(y)+0.5-float64(size)/2)
			alpha.Pix[y*size+x] = float32(1 - smoothstep(float64(size)/2-3, float64(size)/2, d))
		}
	}
	return &sample{rgb: out, alpha: alpha}
}

// The back parts of the generic back, in reference pixels: the plate of
// the name banner, and the radius of the glow in the centre circle.
var backPlate = image.Rect(62, 348, 238, 398)

const backGlow = 92.0

// cleanBack makes a generic back of the backs of one ring color. It takes
// the median of each pixel. In the centre circle it takes the brightest
// back, which drops the dark archon sigils into the glow. On the name
// plate it paints the light letters with the plate color of the row. The
// result is at half size.
func cleanBack(imgs []*scan.RGB, centre image.Point) *scan.RGB {
	w, h := imgs[0].W, imgs[0].H
	out := scan.NewRGB(w, h)
	k := float64(scan.CropScale)
	vals := make([]float32, len(imgs))
	for y := range h {
		for x := range w {
			i := y*w + x
			d := math.Hypot(
				(float64(x)+0.5)/k-float64(centre.X),
				(float64(y)+0.5)/k-float64(centre.Y),
			)
			if d < backGlow {
				best, lum := 0, float32(-1)
				for n, m := range imgs {
					if l := m.Pix[3*i] + m.Pix[3*i+1] + m.Pix[3*i+2]; l > lum {
						best, lum = n, l
					}
				}
				copy(out.Pix[3*i:3*i+3], imgs[best].Pix[3*i:3*i+3])
				continue
			}
			for c := range 3 {
				for n, m := range imgs {
					vals[n] = m.Pix[3*i+c]
				}
				slices.Sort(vals)
				out.Pix[3*i+c] = vals[len(vals)/2]
			}
		}
	}
	paintPlate(out)
	return scan.Shrink(out, 2)
}

// paintPlate paints the light pixels of the name plate with the median
// color of their row.
func paintPlate(m *scan.RGB) {
	k := scan.CropScale
	for y := backPlate.Min.Y * k; y < backPlate.Max.Y*k; y++ {
		var lums []float32
		for x := backPlate.Min.X * k; x < backPlate.Max.X*k; x++ {
			p := 3 * (y*m.W + x)
			lums = append(lums, m.Pix[p]+m.Pix[p+1]+m.Pix[p+2])
		}
		sorted := slices.Clone(lums)
		slices.Sort(sorted)
		med := sorted[len(sorted)/3]
		var fill [3]float32
		n := float32(0)
		for x := backPlate.Min.X * k; x < backPlate.Max.X*k; x++ {
			p := 3 * (y*m.W + x)
			if l := m.Pix[p] + m.Pix[p+1] + m.Pix[p+2]; l <= med {
				fill[0], fill[1], fill[2] = fill[0]+m.Pix[p], fill[1]+m.Pix[p+1], fill[2]+m.Pix[p+2]
				n++
			}
		}
		if n == 0 {
			continue
		}
		for x := backPlate.Min.X * k; x < backPlate.Max.X*k; x++ {
			p := 3 * (y*m.W + x)
			if lums[x-backPlate.Min.X*k] > med+0.12 {
				m.Pix[p], m.Pix[p+1], m.Pix[p+2] = fill[0]/n, fill[1]/n, fill[2]/n
			}
		}
	}
}

// anomalyImages is the expansion with the anomaly images: Worlds Collide,
// where the anomalies first came out.
const anomalyImages = 452

// imageExpansion is the expansion of the card image path. The images of
// the anomalies are in the Worlds Collide folder, not in the folder of the
// anomaly expansion.
func imageExpansion(c scanCard) int {
	if c.IsAnomaly {
		return anomalyImages
	}
	return c.Expansion
}

// giganticTitles is the gigantic creatures on the scan beds. Each half of
// a gigantic card turns the card on its side, so the column is not at the
// place of a normal card. The Master Vault card object does not say if a
// card is gigantic.
var giganticTitles = []string{"Bawretchadontius", "Zomok"}

func isGigantic(title string) bool {
	return slices.ContainsFunc(
		giganticTitles,
		func(g string) bool { return strings.Contains(title, g) },
	)
}

// cellMaskKey is the sprite of the cell mask. The lab page also uses it to
// cut the printed Æmber that it moves down.
const cellMaskKey = "mask/cell"

// sharedMask is a mask and the count of the samples that made it.
type sharedMask struct {
	*scan.Gray
	n int
}

func isCellKey(key string) bool {
	return strings.HasPrefix(key, "house/") || strings.HasPrefix(key, "bonus/")
}

// cellMask is the mean alpha of all the house and bonus icon samples. The
// plate has the same shape at each place, but the alpha of one sample
// also catches the art of its card where the scan is not aligned well. The
// mean keeps only the plate. It is nil if there are no samples.
func (j *spriteJob) cellMask() *sharedMask {
	var sum *scan.Gray
	n := 0
	for key, ss := range j.samples {
		if !isCellKey(key) {
			continue
		}
		for _, s := range ss {
			if sum == nil {
				sum = scan.NewGray(s.alpha.W, s.alpha.H)
			}
			if s.alpha.W != sum.W || s.alpha.H != sum.H {
				continue
			}
			for i, v := range s.alpha.Pix {
				sum.Pix[i] += v
			}
			n++
		}
	}
	if n == 0 {
		return nil
	}
	for i, v := range sum.Pix {
		sum.Pix[i] = float32(smoothstep(0.4, 0.7, float64(v)/float64(n)))
	}
	return &sharedMask{Gray: sum, n: n}
}

// setAlpha puts a mask in the alpha channel of an image.
func setAlpha(img *image.NRGBA, m *scan.Gray) {
	for i, v := range m.Pix {
		img.Pix[4*i+3] = uint8(min(max(v*255+0.5, 0), 255))
	}
}

// maskImage is a white image with a mask as its alpha.
func maskImage(m *sharedMask) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, m.W, m.H))
	for i := range m.Pix {
		img.Pix[4*i], img.Pix[4*i+1], img.Pix[4*i+2] = 255, 255, 255
	}
	setAlpha(img, m.Gray)
	return img
}

// layoutFile is the name of the sprite layout.
const layoutFile = "layout.json"

// The radius of the icon shape of a house icon (its house circle) and of
// the other bonus icons, in reference pixels.
const (
	houseIconRadius = 14.5
	bonusIconRadius = 16.5
)

// iconMask is the alpha of one house or bonus icon sprite. Left of the
// column x, it is the cell mask: the plate. Right of it, the art of the
// card shows between the icons, so the mask is a disc around the icon. The
// alpha of the samples is not used there: the scan and the base card differ
// a little everywhere, so it catches the art too.
func iconMask(key string, cell *scan.Gray) *scan.Gray {
	w, h := cell.W, cell.H
	k := float64(spriteScale)
	cx := (scan.ColumnX - cellX0) * k
	cy := float64(h) / 2
	r := bonusIconRadius * k
	if strings.HasPrefix(key, "house/") {
		r = houseIconRadius * k
	}
	out := scan.NewGray(w, h)
	for y := range h {
		for x := range w {
			i := y*w + x
			left := float32(smoothstep(cx+2*k, cx-2*k, float64(x)))
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			icon := float32(smoothstep(r+k, r-k, d))
			out.Pix[i] = max(cell.Pix[i]*left, icon*(1-left), min(cell.Pix[i], icon))
		}
	}
	return out
}

// capMask keeps the alpha of a plate end only left of the column x. The
// plate ends in a point at the left. Right of the column x, the samples
// show the art of their cards, and the median of that art is a gray box.
func capMask(img *image.NRGBA) {
	w := img.Rect.Dx()
	k := float64(spriteScale)
	cx := (scan.ColumnX - cellX0) * k
	for i := 3; i < len(img.Pix); i += 4 {
		x := float64((i / 4) % w)
		left := smoothstep(cx+k, cx-3*k, x)
		img.Pix[i] = uint8(float64(img.Pix[i])*left + 0.5)
	}
}

// The column of the places on a Master Vault card image: the center of
// the first printed Æmber and the step to the next one, measured on the
// images of the cards with 1 to 4 printed Æmber. plateX0 is the left edge
// of the plate, on the print-and-play card images.
const (
	placeX    = 39.0
	placeY0   = 81.5
	placeStep = 31.2
	plateX0   = 14.2
)

// The plate colors, measured on the print-and-play card images of Mass
// Mutation. Those are digital images, so their colors are true. The scans
// give the shape and the places.
const (
	plateFill  = "#243b67"
	plateDark  = "#07070b"
	plateLight = "#fafdfb"
)

// The size of a bonus icon and the radius of a house circle on the plate,
// in reference pixels, measured on the scans.
const (
	plateIcon   = 27.0
	plateHouseR = 13.5
)

// measurePlate measures the enhancement plate on the bonus icon samples.
// The left edge is where the cell mask starts in the middle row. The
// colors are from the plate between its left edge and the icons: the
// median for the fill, the darkest 10 % for the outline, and the lightest
// 2 % for the lightning.
func (j *spriteJob) measurePlate(mask *scan.Gray) layoutPlate {
	k := float64(spriteScale)
	p := layoutPlate{X0: plateX0, X1: placeX, Icon: plateIcon, HouseR: plateHouseR,
		Fill: plateFill, Dark: plateDark, Light: plateLight}
	mid := mask.H / 2
	for x := range mask.W {
		if mask.Pix[mid*mask.W+x] > 0.5 {
			p.ScanX0 = math.Round((cellX0+float64(x)/k)*2) / 2
			break
		}
	}
	type px struct{ r, g, b, l float32 }
	var all []px
	x0 := int((p.X0 + 3 - cellX0) * k)
	x1 := int((scan.ColumnX - 7 - cellX0) * k)
	for key, ss := range j.samples {
		if !strings.HasPrefix(key, "bonus/") {
			continue
		}
		for _, s := range ss {
			for y := range s.rgb.H {
				for x := x0; x < x1 && x < s.rgb.W; x++ {
					q := 3 * (y*s.rgb.W + x)
					r, g, b := s.rgb.Pix[q], s.rgb.Pix[q+1], s.rgb.Pix[q+2]
					all = append(all, px{r, g, b, 0.3*r + 0.59*g + 0.11*b})
				}
			}
		}
	}
	if len(all) == 0 {
		return p
	}
	slices.SortFunc(all, func(a, b px) int { return cmpFloat(a.l, b.l) })
	// hex is the mean color of the pixels from rank a to rank b.
	hex := func(a, b float64) string {
		var r, g, bl float32
		i0, i1 := int(
			a*float64(len(all)),
		), max(
			int(b*float64(len(all))),
			int(a*float64(len(all)))+1,
		)
		for _, c := range all[i0:min(i1, len(all))] {
			r, g, bl = r+c.r, g+c.g, bl+c.b
		}
		n := float32(min(i1, len(all)) - i0)
		return fmt.Sprintf("#%02x%02x%02x", to8(r/n), to8(g/n), to8(bl/n))
	}
	p.ScanDark, p.ScanFill, p.ScanLight = hex(0, 0.1), hex(0.3, 0.7), hex(0.98, 1)
	return p
}

func cmpFloat(a, b float32) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func to8(v float32) uint8 { return uint8(min(max(v*255+0.5, 0), 255)) }

// fullLayoutFile is the layout with all the sprites. It stays local: the
// sprites cut from the scans are reference material, not for the page.
const fullLayoutFile = "layout-full.json"

// publicPrefixes are the sprites that go to the public bucket: the house
// circles of the card backs. The page draws all the other parts itself.
var publicPrefixes = []string{"circle/"}

// isPublic tells if a file of the sprite directory goes to the bucket.
func isPublic(rel string) bool {
	if rel == layoutFile {
		return true
	}
	return slices.ContainsFunc(publicPrefixes, func(p string) bool {
		return strings.HasPrefix(rel, p)
	})
}

// writeLayouts writes the full layout and the public layout. The public
// layout names only the public sprites.
func (j *spriteJob) writeLayouts() error {
	if err := writeLayout(filepath.Join(j.out, fullLayoutFile), j.layout); err != nil {
		return err
	}
	pub := j.layout
	pub.Sprites = map[string]layoutSprite{}
	for key, s := range j.layout.Sprites {
		if isPublic(s.File) {
			pub.Sprites[key] = s
		}
	}
	return writeLayout(filepath.Join(j.out, layoutFile), pub)
}

func writeLayout(path string, v spriteLayout) error {
	b, err := json.Marshal(v, jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	return writeFile(path, append(b, '\n'))
}
