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
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/HugoSmits86/nativewebp"
	xdraw "golang.org/x/image/draw"

	"github.com/dmikalova/keyforge-data/scan"
)

// scanManifest is the record of the processed beds and their cards.
type scanManifest struct {
	Beds  []bedEntry  `json:"beds"`
	Cards []cardEntry `json:"cards"`
}

// bedEntry is one bed scan.
type bedEntry struct {
	File      string `json:"file"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Cards     int    `json:"cards"`
	Object    string `json:"object,omitempty"`
	PNGBytes  int64  `json:"png_bytes"`
	WebPBytes int64  `json:"webp_bytes,omitempty"`
}

// cardEntry is one card of a bed.
type cardEntry struct {
	Bed           string             `json:"bed"`
	Slot          int                `json:"slot"`
	Row           int                `json:"row,omitempty"`
	CardID        string             `json:"card_id,omitempty"`
	Card          string             `json:"card,omitempty"`
	House         string             `json:"house,omitempty"`
	Type          string             `json:"type,omitempty"`
	Amber         int                `json:"amber"`
	DeckID        string             `json:"deck_id,omitempty"`
	Deck          string             `json:"deck,omitempty"`
	OtherDecks    []string           `json:"other_decks,omitempty"`
	Icons         []string           `json:"icons,omitempty"`
	Rotation      int                `json:"rotation"`
	Box           scan.Box           `json:"box"`
	Match         float64            `json:"match"`
	Second        float64            `json:"match_second"`
	Flipped       float64            `json:"match_flipped"`
	Badge         float64            `json:"badge"`
	BadgeHouse    string             `json:"badge_house,omitempty"`
	BadgeBest     float64            `json:"badge_best"`
	SpecialBorder bool               `json:"special_border,omitempty"`
	Copies        [][]string         `json:"copies,omitempty"`
	RawBytes      int64              `json:"raw_bytes,omitempty"`
	CleanBytes    int64              `json:"clean_bytes,omitempty"`
	Fit           scan.Fit           `json:"fit"`
	Descreen      scan.DescreenInfo  `json:"descreen"`
	Color         scan.ColorMap      `json:"color_map"`
	ColorErr      [2]float64         `json:"color_err"`
	Column        *scan.ColumnResult `json:"column,omitempty"`
	Raw           string             `json:"raw,omitempty"`
	Clean         string             `json:"clean,omitempty"`
	Back          *backInfo          `json:"back,omitempty"`
	Unknown       *unknownInfo       `json:"unknown,omitempty"`
	Problem       string             `json:"problem,omitempty"`
}

// The match score below which a card counts as not identified. On the 12
// beds of 2026-12-04 the fronts scored 0.89 or more, and the backs 0.77 or less.
const minMatch = 0.8

// minGap is the gap to the second card below which a card counts as not
// identified. The fronts of the first 12 beds had a gap of 0.038 or more.
// The cards of Certain Darkness, which Master Vault does not have, had a
// gap of 0.017 or less.
const minGap = 0.025

// A card with a match score below backMatch, or a gap to the second card
// below backGap, can be a card back. On beds 1 to 3 the fronts scored 0.91
// or more with a gap of 0.06 or more. The backs scored 0.6 to 0.73 with a
// gap below 0.01.
const (
	backMatch = 0.85
	backGap   = 0.03
)

type scanJob struct {
	log      *slog.Logger
	out      string
	preview  string
	decks    map[string]scanDeck
	rows     []scanRow
	cands    []*candidate
	byKey    map[string]*candidate
	uploader *scanUploader
	overlay  *cropMean
	blur     float64
	ocr      string
	bedNum   int
}

func scanCards(ctx context.Context, log *slog.Logger, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("scan-cards", flag.ContinueOnError)
	list := fs.String("list", "docs/research/enhanced-card-images.md",
		"file with the scan list table and the deck IDs")
	root := fs.String("root", "raw", "directory of the pacer state")
	cache := fs.String("cache", "tmp/scans", "cache of decks and card images")
	out := fs.String("out", "tmp/scans/out", "directory for the WebP files")
	preview := fs.String("preview", "", "directory for JPEG previews")
	manifest := fs.String("manifest", "sources/scans/manifest.json", "manifest file")
	report := fs.String("report", "docs/research/card-scan-checks.md", "report file")
	blur := fs.Float64(
		"blur",
		0,
		"sigma in pixels of a Gaussian low-pass after the notch filter, 0 for none",
	)
	ocr := fs.String(
		"ocr",
		"tmp/textocr",
		"textocr binary for the deck name on a card back (swiftc -O tools/textocr/main.swift -o tmp/textocr)",
	)
	reportOnly := fs.Bool(
		"report-only",
		false,
		"write the report from the manifest, without scan files",
	)
	upload := fs.String("upload", "", "gs://bucket/prefix for the WebP files, for example "+
		"gs://mklv-keyforge-cards/scans")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 && !*reportOnly {
		return errors.New("scan-cards: give the scan files")
	}
	job, err := newScanJob(ctx, log, *list, *root, *cache)
	if err != nil {
		return err
	}
	if *reportOnly {
		return rewriteReport(*manifest, *report, job)
	}
	job.out, job.preview = *out, *preview
	job.blur = *blur
	job.ocr = *ocr
	if *upload != "" {
		if job.uploader, err = newScanUploader(ctx, *upload); err != nil {
			return err
		}
	}
	var m scanManifest
	for _, file := range fs.Args() {
		bed, cards, err := job.bed(ctx, file)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		m.Beds = append(m.Beds, bed)
		m.Cards = append(m.Cards, cards...)
	}
	b, err := json.Marshal(m, jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	if err := writeFile(*manifest, append(b, '\n')); err != nil {
		return err
	}
	if err := writeFile(*report, []byte(scanReport(m, job))); err != nil {
		return err
	}
	if job.preview != "" {
		if err := job.overlay.write(job.preview); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(stdout, "%d beds, %d cards\n", len(m.Beds), len(m.Cards))
	return err
}

func newScanJob(ctx context.Context, log *slog.Logger, list, root, cache string) (*scanJob, error) {
	ids, err := deckIDs(list)
	if err != nil {
		return nil, err
	}
	rows, err := scanRows(list)
	if err != nil {
		return nil, err
	}
	decks, err := loadScanDecks(ctx, log, root, cache, ids)
	if err != nil {
		return nil, err
	}
	cands, err := scanCandidates(ctx, cache, decks)
	if err != nil {
		return nil, err
	}
	job := &scanJob{log: log, rows: rows, cands: cands, overlay: &cropMean{},
		decks: map[string]scanDeck{}, byKey: map[string]*candidate{}}
	for _, d := range decks {
		job.decks[d.ID] = d
	}
	for _, c := range cands {
		job.byKey[c.C.Key] = c
	}
	log.Info("scan candidates", "decks", len(decks), "cards", len(cands), "rows", len(rows))
	return job, nil
}

// bedName is the bed file name as a slug: "Scan 1.png" is "scan-1".
func bedName(file string) string {
	base := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	return strings.ToLower(strings.Join(strings.Fields(base), "-"))
}

func (j *scanJob) bed(ctx context.Context, file string) (bedEntry, []cardEntry, error) {
	st, err := os.Stat(file)
	if err != nil {
		return bedEntry{}, nil, err
	}
	f, err := os.Open(file)
	if err != nil {
		return bedEntry{}, nil, err
	}
	img, _, err := image.Decode(f)
	_ = f.Close()
	if err != nil {
		return bedEntry{}, nil, err
	}
	bed := scan.NewBed(img)
	boxes := scan.Detect(bed)
	name := bedName(file)
	j.bedNum = bedNumber(file)
	j.log.Info("bed", "file", file, "cards", len(boxes))
	entry := bedEntry{File: filepath.Base(file), Width: bed.W, Height: bed.H,
		Cards: len(boxes), PNGBytes: st.Size()}
	var cards []cardEntry
	for _, box := range boxes {
		c, err := j.card(ctx, bed, name, box)
		if err != nil {
			return entry, nil, err
		}
		c.Bed = entry.File
		cards = append(cards, c)
	}
	webp, err := j.save(ctx, filepath.Join("raw", name+".webp"), bed.Image())
	if err != nil {
		return entry, nil, err
	}
	entry.WebPBytes = webp.size
	entry.Object = webp.object
	return entry, cards, nil
}

// card processes one card of a bed.
func (j *scanJob) card(
	ctx context.Context,
	bed *scan.Bed,
	name string,
	box scan.Box,
) (cardEntry, error) {
	e := cardEntry{Slot: box.Slot, Box: box}
	m := scan.Identify(bed, box, candidatesOf(j.cands))
	e.Rotation, e.Match = m.Rotation, round(m.Score)
	e.Second, e.Flipped = round(m.Second), round(m.Flipped)
	if m.Candidate == nil || m.Score < backMatch || m.Score-m.Second < backGap {
		if ok, err := j.back(ctx, bed, name, box, &e); err != nil || ok {
			return e, err
		}
	}
	if m.Candidate == nil || m.Score < minMatch || m.Score-m.Second < minGap {
		return e, j.unknown(ctx, bed, name, box, &e)
	}
	cand := j.describe(&e, j.byKey[m.Candidate.Key])
	frame := box.Upright(m.Rotation)
	fit, special := scan.AlignCard(cand.C.Ref, bed, frame, box)
	fit.Score = round(fit.Score)
	e.Fit, e.SpecialBorder = fit, special
	rawCrop := scan.Crop(bed, frame, fit)
	clean, info := scan.Descreen(rawCrop)
	if j.blur > 0 {
		for c := range 3 {
			clean.SetChannel(c, scan.GaussianBlur(clean.Channel(c), j.blur))
		}
	}
	e.Descreen = info
	ref := scan.FromImage(cand.Img)
	alpha := scan.Alpha(cand.Img)
	small := scan.Shrink(clean, scan.CropScale)
	cm := scan.FitColor(small, ref, alpha, scan.ArtBox)
	clean = cm.Apply(clean)
	e.Color = cm
	fixed := cm.Apply(small)
	e.ColorErr = [2]float64{
		round(scan.MeanAbsDiff(small, ref, scan.ArtBox)),
		round(scan.MeanAbsDiff(fixed, ref, scan.ArtBox)),
	}
	col := scan.ReadColumn(fixed, ref, e.Amber, e.Icons)
	for _, icons := range e.Copies {
		if c := scan.ReadColumn(fixed, ref, e.Amber, icons); c.Score() > col.Score() {
			col, e.Icons = c, icons
		}
	}
	e.Column = &col
	badge := scan.Badge(fixed)
	e.Badge = round(scan.BadgeScore(badge, scan.Badge(ref)))
	e.BadgeHouse, e.BadgeBest = j.badgeHouse(badge)
	slug := fmt.Sprintf("%02d-%s", box.Slot, cardSlug(e.Card))
	r, err := j.save(ctx, filepath.Join("cards", name, slug+"-raw.webp"), rawCrop.Image())
	if err != nil {
		return e, err
	}
	c, err := j.save(ctx, filepath.Join("cards", name, slug+"-clean.webp"), clean.Image())
	if err != nil {
		return e, err
	}
	e.Raw, e.Clean = r.object, c.object
	e.RawBytes, e.CleanBytes = r.size, c.size
	if j.preview != "" {
		j.overlay.add(rawCrop)
		if err := j.previews(name, slug, rawCrop, clean, ref); err != nil {
			return e, err
		}
	}
	j.log.Info("card", "slot", box.Slot, "card", e.Card, "deck", e.Deck, "rot", e.Rotation,
		"match", e.Match, "second", e.Second, "fit", fmt.Sprintf("%+v", fit), "notch", info.Bins)
	return e, nil
}

func candidatesOf(cs []*candidate) []*scan.Candidate {
	out := make([]*scan.Candidate, len(cs))
	for i, c := range cs {
		out[i] = c.C
	}
	return out
}

// describe fills the card, the deck and the expected icons of a match, and
// returns the candidate that it uses. The cards with the same title share
// an image, so it takes the one with a scan list row: the row gives the
// deck.
func (j *scanJob) describe(e *cardEntry, cand *candidate) *candidate {
	deck := cand.Decks[0]
	place := fmt.Sprintf("%d/%d", j.bedNum, e.Slot)
	rows := slices.Clone(j.rows)
	// The row of this bed and slot comes first: two copies of a card from
	// two decks then get their own decks.
	slices.SortStableFunc(rows, func(a, b scanRow) int {
		return boolRank(b.Bed == place) - boolRank(a.Bed == place)
	})
	for _, r := range rows {
		if foldTitle(r.Card) != cand.C.Group {
			continue
		}
		// The matched image itself comes first: the two halves of a
		// gigantic card have one title and two images.
		others := append([]*candidate{cand}, j.cands...)
		for _, other := range others {
			if other.C.Group == cand.C.Group && contains(other.Decks, r.DeckID) {
				cand, deck, e.Row = other, r.DeckID, r.Num
				break
			}
		}
		if e.Row != 0 {
			break
		}
	}
	if len(cand.Decks) > 1 && e.Row == 0 {
		e.OtherDecks = cand.Decks[1:]
	}
	c := cand.Card
	e.CardID, e.Card, e.House, e.Type, e.Amber = c.ID, c.Title, c.House, c.Type, c.Amber
	d := j.decks[deck]
	e.DeckID, e.Deck = d.ID, d.Name
	e.Copies = deckCopies(d, c.Title)
	if len(e.Copies) > 0 {
		e.Icons = e.Copies[0]
	}
	return cand
}

// deckCopies returns the bonus icons of each copy of a card in a deck, the
// copies with the most icons first. Master Vault gives an enhanced copy its
// own card ID, so the copies are the card IDs with the same title. A card ID
// without bonus icons is a copy without icons.
func deckCopies(d scanDeck, title string) [][]string {
	var out [][]string
	for _, c := range d.Cards {
		if c.Title != title {
			continue
		}
		found := false
		for _, b := range d.Bonus {
			if b.CardID == c.ID {
				out = append(out, b.Icons)
				found = true
			}
		}
		if !found {
			out = append(out, nil)
		}
	}
	slices.SortStableFunc(out, func(a, b []string) int { return len(b) - len(a) })
	return out
}

func contains(s []string, v string) bool {
	return slices.Contains(s, v)
}

func cardSlug(title string) string {
	if title == "" {
		return "unknown"
	}
	var sb strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			sb.WriteRune(r)
			dash = false
		case r == 'æ':
			sb.WriteString("ae")
			dash = false
		default:
			if !dash && sb.Len() > 0 {
				sb.WriteByte('-')
				dash = true
			}
		}
	}
	return strings.TrimSuffix(sb.String(), "-")
}

func round(v float64) float64 {
	return float64(int64(v*10000+0.5)) / 10000
}

// saved is a written WebP file.
type saved struct {
	object string
	size   int64
}

// save encodes an image as lossless WebP, writes it under the output
// directory, and uploads it when the job has an uploader.
func (j *scanJob) save(ctx context.Context, rel string, img image.Image) (saved, error) {
	var buf bytes.Buffer
	if err := nativewebp.Encode(&buf, img, nil); err != nil {
		return saved{}, err
	}
	path := filepath.Join(j.out, rel)
	if err := writeFile(path, buf.Bytes()); err != nil {
		return saved{}, err
	}
	s := saved{object: path, size: int64(buf.Len())}
	if j.uploader != nil {
		obj, err := j.uploader.put(ctx, filepath.ToSlash(rel), buf.Bytes())
		if err != nil {
			return s, err
		}
		s.object = obj
	}
	return s, nil
}

// previews writes small JPEG files to check the crops by eye: the raw crop,
// the clean crop and the reference side by side, and a detail of the icon
// column before and after the descreen.
func (j *scanJob) previews(name, slug string, rawCrop, clean, ref *scan.RGB) error {
	side := sideBySide(scan.Shrink(rawCrop, 2).Image(), scan.Shrink(clean, 2).Image(),
		scaleTo(ref.Image(), scan.RefW*scan.CropScale/2, scan.RefH*scan.CropScale/2))
	if err := writeJPEG(filepath.Join(j.preview, name+"-"+slug+".jpg"), side); err != nil {
		return err
	}
	col := image.Rect(0, 0, 90*scan.CropScale, 250*scan.CropScale)
	detail := sideBySide(rawCrop.Image().SubImage(col), clean.Image().SubImage(col))
	return writeJPEG(filepath.Join(j.preview, name+"-"+slug+"-column.jpg"), detail)
}

func sideBySide(imgs ...image.Image) *image.NRGBA {
	w, h := 0, 0
	for _, m := range imgs {
		w += m.Bounds().Dx()
		h = max(h, m.Bounds().Dy())
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	x := 0
	for _, m := range imgs {
		b := m.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for xx := b.Min.X; xx < b.Max.X; xx++ {
				out.Set(x+xx-b.Min.X, y-b.Min.Y, m.At(xx, y))
			}
		}
		x += b.Dx()
	}
	return out
}

func scaleTo(img image.Image, w, h int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(out, out.Rect, img, img.Bounds(), xdraw.Src, nil)
	return out
}

func writeJPEG(path string, img image.Image) error {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		return err
	}
	return writeFile(path, buf.Bytes())
}

func encodePNG(w io.Writer, img image.Image) error {
	return png.Encode(w, img)
}

// cropMean is the mean of the aligned crops, to check the alignment by eye:
// the frame, the house badge and the icon column must be sharp.
type cropMean struct {
	sum *scan.RGB
	n   int
}

func (o *cropMean) add(crop *scan.RGB) {
	if o.sum == nil {
		o.sum = scan.NewRGB(crop.W, crop.H)
	}
	for i, v := range crop.Pix {
		o.sum.Pix[i] += v
	}
	o.n++
}

// write writes the mean of the whole card at half size, and the top left
// corner at full size.
func (o *cropMean) write(dir string) error {
	if o.n == 0 {
		return nil
	}
	mean := scan.NewRGB(o.sum.W, o.sum.H)
	for i, v := range o.sum.Pix {
		mean.Pix[i] = v / float32(o.n)
	}
	if err := writeJPEG(
		filepath.Join(dir, "overlay.jpg"),
		scan.Shrink(mean, 2).Image(),
	); err != nil {
		return err
	}
	corner := image.Rect(0, 0, 120*scan.CropScale, 250*scan.CropScale)
	return writeJPEG(filepath.Join(dir, "overlay-corner.jpg"), mean.Image().SubImage(corner))
}

// badgeHouse returns the house of the reference badge that matches a badge
// best, and its score. It leaves out mavericks and anomalies, which have
// another badge.
func (j *scanJob) badgeHouse(badge *scan.RGB) (string, float64) {
	house, best := "", -1.0
	for _, c := range j.cands {
		if c.Badge == nil || c.Card.IsMaverick || c.Card.IsAnomaly {
			continue
		}
		if s := scan.BadgeScore(badge, c.Badge); s > best {
			house, best = c.Card.House, s
		}
	}
	return house, round(best)
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// bedNumber returns the bed number of a bed file: "Scan.png" is bed 1 and
// "Scan 3.png" is bed 4. Other names get 0.
func bedNumber(file string) int {
	base := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	if base == "Scan" {
		return 1
	}
	var n int
	if _, err := fmt.Sscanf(base, "Scan %d", &n); err != nil {
		return 0
	}
	return n + 1
}
