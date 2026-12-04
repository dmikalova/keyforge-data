package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"image"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-data/scan"
	"github.com/dmikalova/keyforge-data/sets"
)

// backInfo is what the pipeline reads on a card back.
type backInfo struct {
	// OCR is the text of the name banner, and NameScore the similarity of
	// the best deck name to it, from 0 to 1.
	OCR       string  `json:"ocr"`
	NameScore float64 `json:"name_score"`
	// Ring is the color class of the ring and the glow around the centre
	// sigil, and RingHue its mean hue in degrees.
	Ring    string  `json:"ring"`
	RingHue float64 `json:"ring_hue"`
	// Houses are the houses of the deck, from the deck data.
	Houses []string `json:"houses,omitempty"`
	// Token is the token creature of the deck, from the deck data. A deck
	// with a token creature shows it in a 4th circle on the back.
	Token string `json:"token,omitempty"`
	// Set is the code of the set of the deck.
	Set string `json:"set,omitempty"`
	// Variant is "standard", "evil twin", "menagerie" or "special border".
	Variant string `json:"variant"`
	// BorderColor is the share of strongly colored pixels in the outer
	// border. The standard grey frame is below backBorderColor.
	BorderColor float64 `json:"border_color"`
}

// The back regions, in reference pixels of the upright back (300 x 420):
// the name banner at the bottom, the centre sigil, and the outer border.
var (
	backBanner = image.Rect(30, 330, 270, 410)
	backCentre = image.Pt(148, 240)
)

const (
	backRadius = 90.0
	// backBorderColor is the share of colored border pixels above which a
	// back has a special border. On the first back beds, the standard
	// frames were at 0.03 to 0.06, the Dragonscale border at 0.12 and the
	// border of Arnkatla at 0.15.
	backBorderColor = 0.09
	// minNameScore is the name similarity below which a back is not
	// identified.
	minNameScore = 0.6
)

// back reads a card that can be a card back: it crops the card, reads the
// deck name on the banner, and matches it to the deck names. It fills the
// entry and returns true only if a deck name matches.
func (j *scanJob) back(ctx context.Context, bed *scan.Bed, name string, box scan.Box,
	e *cardEntry,
) (bool, error) {
	up := scan.Crop(bed, box.Upright(90), scan.Fit{Scale: scan.ScaleOf(box)})
	turns := map[int]*scan.RGB{90: up, 270: rotate180(up)}
	best, bestRot, bestText := scanDeck{}, 0, ""
	bestScore := -1.0
	for _, rot := range []int{90, 270} {
		text, err := j.readBanner(ctx, turns[rot])
		if err != nil {
			return false, err
		}
		d, s := j.matchDeckName(text)
		if s > bestScore {
			best, bestRot, bestScore, bestText = d, rot, s, text
		}
	}
	if bestScore < minNameScore {
		return false, nil
	}
	crop := turns[bestRot]
	info := &backInfo{OCR: bestText, NameScore: round(bestScore)}
	info.Ring, info.RingHue = ringColor(crop)
	info.BorderColor = round(borderColor(crop))
	e.Rotation, e.Back = bestRot, info
	j.describeBack(e, best)
	clean, dinfo := scan.Descreen(crop)
	e.Descreen = dinfo
	slug := fmt.Sprintf("%02d-back-%s", box.Slot, cardSlug(e.Deck))
	r, err := j.save(ctx, filepath.Join("cards", name, slug+"-raw.webp"), crop.Image())
	if err != nil {
		return false, err
	}
	c, err := j.save(ctx, filepath.Join("cards", name, slug+"-clean.webp"), clean.Image())
	if err != nil {
		return false, err
	}
	e.Raw, e.Clean = r.object, c.object
	e.RawBytes, e.CleanBytes = r.size, c.size
	if j.preview != "" {
		if err := writeJPEG(filepath.Join(j.preview, name+"-"+slug+".jpg"),
			scan.Shrink(clean, 4).Image()); err != nil {
			return false, err
		}
	}
	j.log.Info("back", "slot", box.Slot, "deck", e.Deck, "score", info.NameScore,
		"ring", info.Ring, "variant", info.Variant, "ocr", info.OCR)
	return true, nil
}

// describeBack fills the deck, its houses, its token creature, its set
// and the back variant.
func (j *scanJob) describeBack(e *cardEntry, d scanDeck) {
	info := e.Back
	e.DeckID, e.Deck, e.Card = d.ID, d.Name, "Card back"
	houses := map[string]bool{}
	sets := map[int]int{}
	for _, c := range d.Cards {
		if strings.EqualFold(c.Type, "token creature") {
			info.Token = c.Title
		}
		if c.House != "" {
			houses[c.House] = true
		}
		sets[c.Expansion]++
	}
	for h := range houses {
		info.Houses = append(info.Houses, h)
	}
	slices.Sort(info.Houses)
	info.Set = deckSet(sets)
	switch {
	case strings.Contains(strings.ToLower(d.Name), "evil twin"):
		info.Variant = "evil twin"
	case info.Set == "Men":
		info.Variant = "menagerie"
	case info.BorderColor > backBorderColor:
		info.Variant = "special border"
	default:
		info.Variant = "standard"
	}
	for _, r := range j.rows {
		if r.DeckID == d.ID && strings.EqualFold(r.Card, "card back") {
			e.Row = r.Num
		}
	}
}

// deckSet returns the code of the set with the most cards of a deck.
func deckSet(counts map[int]int) string {
	best, n := 0, -1
	for id, c := range counts {
		if c > n || (c == n && id < best) {
			best, n = id, c
		}
	}
	if s, ok := sets.ByExpansion(best); ok {
		return s.Code
	}
	return ""
}

// readBanner runs the OCR tool on the name banner of an upright back and
// returns its text as one line.
func (j *scanJob) readBanner(ctx context.Context, back *scan.RGB) (string, error) {
	if j.ocr == "" {
		return "", nil
	}
	k := scan.CropScale
	r := image.Rect(backBanner.Min.X*k, backBanner.Min.Y*k, backBanner.Max.X*k, backBanner.Max.Y*k)
	lines, err := j.readText(ctx, back.Image().SubImage(r))
	return strings.Join(lines, " "), err
}

// readText runs the OCR tool on an image and returns the text lines, top
// to bottom.
func (j *scanJob) readText(ctx context.Context, img image.Image) ([]string, error) {
	var buf bytes.Buffer
	if err := encodePNG(&buf, img); err != nil {
		return nil, err
	}
	f, err := os.CreateTemp("", "scan-banner-*.png")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	if _, err := f.Write(buf.Bytes()); err != nil {
		_ = f.Close()
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, j.ocr)
	cmd.Stdin = strings.NewReader(f.Name() + "\n")
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ocr: %w", err)
	}
	var res struct {
		Lines []struct {
			Text string `json:"text"`
		} `json:"lines"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(out), &res); err != nil {
		return nil, fmt.Errorf("ocr: %w", err)
	}
	var lines []string
	for _, l := range res.Lines {
		lines = append(lines, l.Text)
	}
	return lines, nil
}

// matchDeckName returns the deck whose name is most like a text, and the
// similarity.
func (j *scanJob) matchDeckName(text string) (scanDeck, float64) {
	t := foldName(text)
	var best scanDeck
	bestScore := 0.0
	if t == "" {
		return best, 0
	}
	ids := make([]string, 0, len(j.decks))
	for id := range j.decks {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		d := j.decks[id]
		n := foldName(d.Name)
		s := 1 - float64(levenshtein(t, n))/float64(max(len(t), len(n)))
		if s > bestScore {
			best, bestScore = d, s
		}
	}
	return best, bestScore
}

// foldName folds a deck name for a loose match: lower case, letters and
// digits only. It keeps the letters with a mark as they are.
func foldName(s string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			sb.WriteRune(r)
		case r > 127 && r != '“' && r != '”' && r != '’' && r != '‘':
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for i := range prev {
		prev[i] = i
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for k := 1; k <= len(rb); k++ {
			cost := 1
			if ra[i-1] == rb[k-1] {
				cost = 0
			}
			cur[k] = min(prev[k]+1, cur[k-1]+1, prev[k-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

// ringColor returns the color class of a back, and its mean hue. It reads
// the glow in the centre circle. A glow without much color is "white",
// unless the band around the circle has a color: the evil twin back has a
// black and white centre in a red band.
func ringColor(back *scan.RGB) (string, float64) {
	share, hue := hueShare(back, 0, backRadius, 0.5)
	if share >= 0.25 {
		return hueClass(hue), round(hue)
	}
	bandShare, bandHue := hueShare(back, backRadius+12, backRadius+30, 0.2)
	if bandShare >= 0.3 {
		return hueClass(bandHue), round(bandHue)
	}
	return "white", round(hue)
}

// hueShare returns the share of colored pixels in a ring around the back
// centre, from r0 to r1 reference pixels, and their mean hue. It counts
// only pixels brighter than minV.
func hueShare(back *scan.RGB, r0, r1, minV float64) (float64, float64) {
	k := float64(scan.CropScale)
	cx, cy := float64(backCentre.X)*k, float64(backCentre.Y)*k
	var sx, sy float64
	n, colored := 0, 0
	for y := int(cy - r1*k); y < int(cy+r1*k); y += 4 {
		for x := int(cx - r1*k); x < int(cx+r1*k); x += 4 {
			d := math.Hypot(float64(x)-cx, float64(y)-cy) / k
			if x < 0 || y < 0 || x >= back.W || y >= back.H || d < r0 || d > r1 {
				continue
			}
			p := 3 * (y*back.W + x)
			h, _, v := hsvOf(back.Pix[p], back.Pix[p+1], back.Pix[p+2])
			if v < minV {
				continue
			}
			n++
			if chroma(back.Pix[p:p+3]) < 0.25 {
				continue
			}
			colored++
			sx += math.Cos(h * math.Pi / 180)
			sy += math.Sin(h * math.Pi / 180)
		}
	}
	if n == 0 {
		return 0, 0
	}
	return float64(colored) / float64(n), math.Mod(math.Atan2(sy, sx)*180/math.Pi+360, 360)
}

// hueClass names a hue in degrees.
func hueClass(h float64) string {
	switch {
	case h < 20 || h >= 330:
		return "red"
	case h < 42:
		return "orange"
	case h < 75:
		return "yellow"
	case h < 165:
		return "green"
	case h < 250:
		return "blue"
	default:
		return "purple"
	}
}

// borderColor returns the share of colored pixels in the outer border of a
// card, 4 to 10 reference pixels from the edge.
func borderColor(m *scan.RGB) float64 {
	k := scan.CropScale
	var sum float64
	n := 0
	for y := 0; y < m.H; y += 3 {
		for x := 0; x < m.W; x += 3 {
			d := min(x, y, m.W-1-x, m.H-1-y)
			if d < 4*k || d >= 10*k {
				continue
			}
			p := 3 * (y*m.W + x)
			if chroma(m.Pix[p:p+3]) > 0.3 {
				sum++
			}
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

func hsvOf(r, g, b float32) (h, s, v float64) {
	mx := float64(max(r, g, b))
	mn := float64(min(r, g, b))
	v = mx
	if mx <= 0 {
		return 0, 0, 0
	}
	s = (mx - mn) / mx
	d := mx - mn
	if d == 0 {
		return 0, s, v
	}
	switch {
	case r >= g && r >= b:
		h = math.Mod((float64(g)-float64(b))/d, 6)
	case g >= b:
		h = (float64(b)-float64(r))/d + 2
	default:
		h = (float64(r)-float64(g))/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return h, s, v
}

func rotate180(m *scan.RGB) *scan.RGB {
	out := scan.NewRGB(m.W, m.H)
	n := m.W * m.H
	for i := range n {
		copy(out.Pix[3*(n-1-i):3*(n-i)], m.Pix[3*i:3*i+3])
	}
	return out
}

// chroma is the difference of the largest and the smallest channel.
func chroma(p []float32) float64 {
	return float64(max(p[0], p[1], p[2]) - min(p[0], p[1], p[2]))
}

// unknownInfo is what the pipeline reads on a card that matches no card
// image and no deck name, for example a card of a set that Master Vault
// does not have yet.
type unknownInfo struct {
	// Text is the OCR text of the card, top to bottom.
	Text []string `json:"text"`
	// Set is the set name that the text gives, if any.
	Set string `json:"set,omitempty"`
}

// knownSets are set names that a card prints and that Master Vault does
// not have.
var knownSets = []string{"Certain Darkness"}

// unknown reads the text of a card that the pipeline cannot identify, in
// both turns, and keeps the turn with more text. It saves the crops.
func (j *scanJob) unknown(ctx context.Context, bed *scan.Bed, name string, box scan.Box,
	e *cardEntry,
) error {
	up := scan.Crop(bed, box.Upright(90), scan.Fit{Scale: scan.ScaleOf(box)})
	turns := map[int]*scan.RGB{90: up, 270: rotate180(up)}
	best, bestRot, bestLen := []string(nil), 90, -1
	for _, rot := range []int{90, 270} {
		lines, err := j.readText(ctx, scan.Shrink(turns[rot], 2).Image())
		if err != nil {
			return err
		}
		n := len(strings.Join(lines, ""))
		if n > bestLen {
			best, bestRot, bestLen = lines, rot, n
		}
	}
	info := &unknownInfo{Text: best}
	all := strings.ToLower(strings.Join(best, " "))
	for _, s := range knownSets {
		if strings.Contains(all, strings.ToLower(s)) {
			info.Set = s
		}
	}
	e.Rotation, e.Unknown = bestRot, info
	e.Card = guessTitle(best)
	e.Problem = "not identified: no Master Vault image matches"
	crop := turns[bestRot]
	clean, dinfo := scan.Descreen(crop)
	e.Descreen = dinfo
	slug := fmt.Sprintf("%02d-unknown-%s", box.Slot, cardSlug(e.Card))
	r, err := j.save(ctx, filepath.Join("cards", name, slug+"-raw.webp"), crop.Image())
	if err != nil {
		return err
	}
	c, err := j.save(ctx, filepath.Join("cards", name, slug+"-clean.webp"), clean.Image())
	if err != nil {
		return err
	}
	e.Raw, e.Clean = r.object, c.object
	e.RawBytes, e.CleanBytes = r.size, c.size
	if j.preview != "" {
		if err := writeJPEG(filepath.Join(j.preview, name+"-"+slug+".jpg"),
			scan.Shrink(clean, 4).Image()); err != nil {
			return err
		}
	}
	j.log.Info("unknown", "slot", box.Slot, "title", e.Card, "set", info.Set)
	return nil
}

// cardTypes are the type lines of a card front, which are not a title.
var cardTypes = map[string]bool{"action": true, "artifact": true, "creature": true,
	"upgrade": true, "nothing": true}

// guessTitle takes the first text line that looks like a card title: two
// or more letters, no digits, and not a type line.
func guessTitle(lines []string) string {
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if len(t) < 4 || cardTypes[strings.ToLower(t)] || strings.ContainsAny(t, "0123456789©:.") {
			continue
		}
		return t
	}
	return ""
}
