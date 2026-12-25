package cardartoverlay

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"image"
	"image/color"
	"log/slog"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// A corner plate is the house colored panel under the house logo. A logo
// swap covers the old logo with the plate of the card house and draws the
// new logo on it. Gemini redraws the grey plate of a houseless card at a
// higher resolution; the publish step recolors it for each house.

const (
	// plateCrop is the side of the corner that Gemini sees, in Master Vault px.
	plateCrop = 96
	// plateIn is the side of each image that Gemini gets.
	plateIn = 768
	// plateTries is the number of replies a variant.
	plateTries = 2
	// minPlateAlpha is the least alpha of a plate pixel that the fits use.
	minPlateAlpha = 200
)

// PlateSource is the input of one plate variant.
type PlateSource struct {
	Variant string   // creature (also actions), artifact or upgrade
	Grey    string   // the Master Vault image of a houseless card
	Details []string // print-and-play pages, relative to the work dir
	// Look is the Master Vault image of a houseless card whose grey plates
	// Gemini copies. With it, Grey is a card with a house that gives only
	// the shape: no houseless card has the frame of the variant.
	Look string
}

// PlateVariant is the plate variant of a card type.
func PlateVariant(cardType string) string {
	if cardType == "artifact" || cardType == "upgrade" {
		return cardType
	}
	return "creature"
}

// PlateLayer is the layer of the plate of a variant in house h.
func PlateLayer(variant, h string) string { return "plate-" + variant + "-" + h }

// PlateRun makes the grey plates: one Gemini batch, then a cut that lays
// each reply on its houseless corner.
type PlateRun struct {
	Dir  string
	Work string // tmp/cardart-overlay
	Src  *Source
	Log  *slog.Logger
}

func (p *PlateRun) path(parts ...string) string {
	return filepath.Join(append([]string{p.Dir}, parts...)...)
}

// corner is the top left corner of a Master Vault image, plateCrop square.
func corner(mv *image.NRGBA) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, plateCrop, plateCrop))
	for y := range plateCrop {
		for x := range plateCrop {
			out.SetNRGBA(x, y, mv.NRGBAAt(mv.Bounds().Min.X+x, mv.Bounds().Min.Y+y))
		}
	}
	return out
}

// pageCorner is the same corner on a print-and-play page.
func pageCorner(page *image.NRGBA) *image.NRGBA {
	w, h := int(math.Round(plateCrop*2.505)), int(math.Round(plateCrop*2.5))
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			out.SetNRGBA(x, y, page.NRGBAAt(x-6, y))
		}
	}
	return out
}

func platePrompt(variant string) string {
	if variant == "upgrade" {
		return upgradePrompt
	}
	what := "the grey corner plate with its dark outline"
	extra := ""
	if variant == "artifact" {
		what = "the grey corner plate and the grey title banner that starts on it, " +
			"with their dark outlines"
		extra = " The banner runs off the right edge of image 1: keep it to that edge."
	}
	return "Image 1 is the top-left corner of a KeyForge card that has no house, " +
		"enlarged from a small scan. It shows the textured grey-brown card border " +
		"along the top and the left, " + what + ", and the card art.\n\n" +
		"Make a clean, sharp, high-resolution redraw of only " + what + ". " +
		"Keep the exact shape, size and position from image 1, in the same square " +
		"framing, so the redraw lies exactly on image 1. Keep the grey color, the " +
		"shading and the texture." + extra + " Everything else must be transparent: " +
		"remove the card border and the card art. Do not add a house logo or anything else.\n\n" +
		"The other images are print-resolution corners of other cards with the same " +
		"frame. Their plates are house colored and carry a house logo. Use them only " +
		"for the line weight, the edge bevel and the fine detail. Do not copy their " +
		"colors, logos, art or text."
}

// upgradePrompt asks for the grey plate of an upgrade: the shape of a
// card with a house and no Æmber, in the grey of a houseless card. An
// upgrade has no corner plate: its strip turns into the banner.
const upgradePrompt = "Image 1 is the top-left corner of a KeyForge upgrade card, enlarged from " +
	"a small scan. It shows the textured grey-brown card border along the top and the left, " +
	"the house logo, the title banner, and the plain strip that runs down the left side of " +
	"the text box. Image 2 is a card with no house: its plates and banner are grey.\n\n" +
	"Make a clean, sharp, high-resolution redraw of only the title banner and the left " +
	"strip of image 1, with their dark outlines, as they would look on a card with no " +
	"house: in the grey color, shading and texture of image 2, with no logo. Keep the exact " +
	"shape, size and position from image 1, in the same square framing, so the redraw lies " +
	"exactly on image 1. There is no corner plate: under the logo the strip runs on straight " +
	"up the left side, then turns right with a rounded outer corner and runs over into the " +
	"banner, as one piece. Keep the width of the strip around the turn. " +
	"The banner runs off the right edge and the strip off the bottom edge: keep them to " +
	"those edges. The strip is plain all the way down: no Æmber, no gem, no gem holder. " +
	"Everything else must be transparent: remove the card border, the logo, the text box " +
	"and the art. Do not add anything else.\n\n" +
	"The other images are print-resolution corners of other cards. Use them only for the " +
	"line weight, the edge bevel and the fine detail. Do not copy their shapes, colors, " +
	"logos, art or text."

// requests are the Gemini requests: plateTries a variant.
func (p *PlateRun) requests() ([]Request, error) {
	var out []Request
	for _, s := range p.Src.Plates {
		mv, err := loadImage(filepath.Join(p.Src.MVDir, s.Grey))
		if err != nil {
			return nil, err
		}
		first, err := p.saveIn(s.Variant+"-grey.png", resize(corner(mv), plateIn, plateIn))
		if err != nil {
			return nil, err
		}
		imgs := [][]byte{first}
		if s.Look != "" {
			look, err := loadImage(filepath.Join(p.Src.MVDir, s.Look))
			if err != nil {
				return nil, err
			}
			b, err := p.saveIn(s.Variant+"-look.png", resize(corner(look), plateIn, plateIn))
			if err != nil {
				return nil, err
			}
			imgs = append(imgs, b)
		}
		for i, d := range s.Details {
			page, err := loadImage(filepath.Join(p.Work, d))
			if err != nil {
				return nil, err
			}
			b, err := p.saveIn(
				fmt.Sprintf("%s-detail-%d.png", s.Variant, i+1),
				resize(pageCorner(page), plateIn, plateIn),
			)
			if err != nil {
				return nil, err
			}
			imgs = append(imgs, b)
		}
		for n := 1; n <= plateTries; n++ {
			key := fmt.Sprintf("%s-%d", s.Variant, n)
			if _, err := os.Stat(p.path("out", key+".png")); err == nil {
				continue
			}
			out = append(out, Request{
				Key:    key,
				Prompt: platePrompt(s.Variant),
				Images: imgs,
				Aspect: "1:1",
			})
		}
	}
	return out, nil
}

// Generate sends the requests as one batch and saves the replies.
func (p *PlateRun) Generate(ctx context.Context, g *Gemini) error {
	rs, err := p.requests()
	if err != nil {
		return err
	}
	name, err := g.Submit(ctx, "plates-"+filepath.Base(filepath.Dir(p.Dir)), rs)
	if err != nil {
		return err
	}
	p.Log.Info("plates batch", "name", name, "requests", len(rs))
	if err := os.WriteFile(p.path("batch.txt"), []byte(name+"\n"), 0o644); err != nil {
		return err
	}
	return p.wait(ctx, g, name)
}

// Resume waits for the saved batch again.
func (p *PlateRun) Resume(ctx context.Context, g *Gemini) error {
	b, err := os.ReadFile(p.path("batch.txt"))
	if err != nil {
		return err
	}
	return p.wait(ctx, g, string(bytes.TrimSpace(b)))
}

func (p *PlateRun) wait(ctx context.Context, g *Gemini, name string) error {
	res, err := g.Wait(
		ctx,
		name,
		30*time.Second,
		func(s string) { p.Log.Info("plates batch", "state", s) },
	)
	if err != nil {
		return err
	}
	for _, x := range res {
		if x.Err != "" || len(x.Images) == 0 {
			p.Log.Warn("plate reply", "key", x.Key, "err", x.Err, "text", x.Text)
			continue
		}
		if err := os.WriteFile(p.path("out", x.Key+".png"), x.Images[0], 0o644); err != nil {
			return err
		}
		p.Log.Info("plate reply", "key", x.Key, "usage", string(x.Usage))
	}
	return nil
}

// plateFit maps a reply onto its Master Vault corner: Master Vault px
// u = X + K * x / plateCrop * side, where x is a reply px. Gain and Off map
// the reply color to the corner color: c' = Gain * c + Off.
type plateFit struct{ X, Y, K, Corr, Gain, Off float64 }

// Cut lays each reply on its houseless corner and writes the grey plate
// layer of LogoBox: cut/<variant>-<n>.png, with the fits in cut.json.
func (p *PlateRun) Cut() error {
	fits := map[string]plateFit{}
	for _, s := range p.Src.Plates {
		mv, err := loadImage(filepath.Join(p.Src.MVDir, s.Grey))
		if err != nil {
			return err
		}
		grey := corner(mv)
		for n := 1; n <= plateTries; n++ {
			key := fmt.Sprintf("%s-%d", s.Variant, n)
			out, err := loadImage(p.path("out", key+".png"))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			if opaque(out) {
				p.Log.Warn("plate reply has no transparency", "key", key)
				continue
			}
			f := fitPlate(grey, out)
			f.Gain, f.Off = 1, 0
			if s.Look == "" {
				f.Gain, f.Off = plateTone(grey, out, f)
			}
			fits[key] = f
			p.Log.Info("plate cut", "key", key, "fit", f)
			if err := savePNG(p.path("cut", key+".png"), plateLayer(out, f)); err != nil {
				return err
			}
		}
	}
	return writeJSON(p.path("cut.json"), fits)
}

// opaque reports whether the image has no clear pixel.
func opaque(m *image.NRGBA) bool {
	for i := 3; i < len(m.Pix); i += 4 {
		if m.Pix[i] < 128 {
			return false
		}
	}
	return true
}

// fitPlate finds the shift and the scale of a reply that match the luma of
// the plate pixels to the grey corner best: a coarse search, then a fine one.
func fitPlate(grey, out *image.NRGBA) plateFit {
	small := resize(out, plateCrop*4, plateCrop*4)
	at := func(f plateFit) float64 {
		var n, sx, sy, sxx, syy, sxy float64
		for v := range plateCrop {
			for u := range plateCrop {
				x := (float64(u) + 0.5 - f.X) / f.K * 4
				y := (float64(v) + 0.5 - f.Y) / f.K * 4
				c := samplePremul(small, x, y)
				if c.A < minPlateAlpha {
					continue
				}
				a := luma(float64(c.R), float64(c.G), float64(c.B))
				g := grey.NRGBAAt(u, v)
				b := luma(float64(g.R), float64(g.G), float64(g.B))
				n++
				sx += a
				sy += b
				sxx += a * a
				syy += b * b
				sxy += a * b
			}
		}
		d := math.Sqrt((n*sxx - sx*sx) * (n*syy - sy*sy))
		if n < 50 || d == 0 {
			return -2
		}
		return (n*sxy - sx*sy) / d
	}
	best := plateFit{K: 1, Corr: -2}
	try := func(f plateFit) {
		if f.Corr = at(f); f.Corr > best.Corr {
			best = f
		}
	}
	for k := 0.94; k <= 1.061; k += 0.02 {
		for y := -4.0; y <= 4; y++ {
			for x := -4.0; x <= 4; x++ {
				try(plateFit{X: x, Y: y, K: k})
			}
		}
	}
	for _, step := range []float64{0.25, 0.125} {
		c := best
		for dk := -2.0; dk <= 2; dk++ {
			for dy := -2.0; dy <= 2; dy++ {
				for dx := -2.0; dx <= 2; dx++ {
					try(plateFit{X: c.X + dx*step, Y: c.Y + dy*step, K: c.K + dk*step/50})
				}
			}
		}
	}
	return best
}

// plateLayer draws a reply at its fit in a layer of LogoBox at logoScale.
func plateLayer(out *image.NRGBA, f plateFit) *image.NRGBA {
	const s = 8
	big := resize(out, plateCrop*s, plateCrop*s)
	m := image.NewNRGBA(image.Rect(0, 0, LogoBox.Dx()*logoScale, LogoBox.Dy()*logoScale))
	for j := range m.Bounds().Dy() {
		for i := range m.Bounds().Dx() {
			u := float64(LogoBox.Min.X) + (float64(i)+0.5)/logoScale
			v := float64(LogoBox.Min.Y) + (float64(j)+0.5)/logoScale
			c := samplePremul(big, (u-f.X)/f.K*s, (v-f.Y)/f.K*s)
			if f.Gain != 0 {
				c.R, c.G, c.B = toned(c.R, f), toned(c.G, f), toned(c.B, f)
			}
			m.SetNRGBA(i, j, c)
		}
	}
	return m
}

// plateTone is the gain and the offset that give the reply the mean luma of
// the corner, over the plate core at fit f. The gain stays 1: the scan is
// softer than the reply, so a matched spread would flatten its detail.
func plateTone(grey, out *image.NRGBA, f plateFit) (gain, off float64) {
	small := resize(out, plateCrop*4, plateCrop*4)
	var n, sx, sy float64
	for v := range plateCrop {
		for u := range plateCrop {
			c := samplePremul(small, (float64(u)+0.5-f.X)/f.K*4, (float64(v)+0.5-f.Y)/f.K*4)
			if c.A < minPlateAlpha || !plateCore(u-LogoBox.Min.X, v-LogoBox.Min.Y) {
				continue
			}
			g := grey.NRGBAAt(u, v)
			n++
			sx += luma(float64(c.R), float64(c.G), float64(c.B))
			sy += luma(float64(g.R), float64(g.G), float64(g.B))
		}
	}
	if n < 50 {
		return 1, 0
	}
	return 1, (sy - sx) / n
}

func toned(c uint8, f plateFit) uint8 { return clamp8(f.Gain*float64(c) + f.Off) }

// plateKeys is the reply of each variant of a plate run: the one in
// pick.json, else the one with the best fit.
func plateKeys(dir string) (map[string]string, error) {
	var pick map[string]string
	b, err := os.ReadFile(filepath.Join(dir, "pick.json"))
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &pick); err != nil {
			return nil, err
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}
	var fits map[string]plateFit
	if b, err = os.ReadFile(filepath.Join(dir, "cut.json")); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &fits); err != nil {
		return nil, err
	}
	best := map[string]string{}
	for _, key := range slices.Sorted(maps.Keys(fits)) {
		v := key[:strings.LastIndex(key, "-")]
		if b, ok := best[v]; !ok || fits[key].Corr > fits[b].Corr {
			best[v] = key
		}
	}
	maps.Copy(best, pick)
	return best, nil
}

// PlateGreys loads the grey plate of each variant from a plate run.
func PlateGreys(dir string) (map[string]*image.NRGBA, error) {
	keys, err := plateKeys(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]*image.NRGBA{}
	for v, key := range keys {
		m, err := loadNamed(filepath.Join(dir, "cut"), key)
		if err != nil {
			return nil, err
		}
		out[v] = m
	}
	return out, nil
}

// plateLUT maps the luma of the grey plate to a house color: the median
// color of each luma bin.
type plateLUT [plateBins][3]float64

const plateBins = 32

func lutBin(l float64) int { return min(plateBins-1, max(0, int(l)*plateBins/256)) }

// plateSample is one Master Vault pixel of a house plate: the grey luma
// there and the print color.
type plateSample struct {
	l    float64
	c    [3]float64
	x, y int
}

func fitLUT(ss []plateSample) plateLUT {
	var lut plateLUT
	var have [plateBins]bool
	var bins [plateBins][3][]float64
	for _, s := range ss {
		b := lutBin(s.l)
		for ch := range 3 {
			bins[b][ch] = append(bins[b][ch], s.c[ch])
		}
	}
	for b := range plateBins {
		if len(bins[b][0]) < 5 {
			continue
		}
		for ch := range 3 {
			slices.Sort(bins[b][ch])
			lut[b][ch] = bins[b][ch][len(bins[b][ch])/2]
		}
		have[b] = true
	}
	// A bin with no samples takes the line between the nearest bins.
	for b := range plateBins {
		if have[b] {
			continue
		}
		lo, hi := b-1, b+1
		for lo >= 0 && !have[lo] {
			lo--
		}
		for hi < plateBins && !have[hi] {
			hi++
		}
		switch {
		case lo >= 0 && hi < plateBins:
			t := float64(b-lo) / float64(hi-lo)
			for ch := range 3 {
				lut[b][ch] = lut[lo][ch]*(1-t) + lut[hi][ch]*t
			}
		case lo >= 0:
			lut[b] = lut[lo]
		case hi < plateBins:
			lut[b] = lut[hi]
		}
	}
	return lut
}

// at is the color of luma l: the line between the two nearest bin centers, so
// a gradient does not break into bands.
func (t plateLUT) at(l float64) [3]float64 {
	p := l*plateBins/256 - 0.5
	b0 := min(plateBins-1, max(0, int(math.Floor(p))))
	b1 := min(plateBins-1, b0+1)
	f := min(1, max(0, p-float64(b0)))
	var out [3]float64
	for ch := range 3 {
		out[ch] = t[b0][ch]*(1-f) + t[b1][ch]*f
	}
	return out
}

func (t plateLUT) apply(m *image.NRGBA) *image.NRGBA {
	out := image.NewNRGBA(m.Bounds())
	for i := 0; i < len(m.Pix); i += 4 {
		l := t.at(luma(float64(m.Pix[i]), float64(m.Pix[i+1]), float64(m.Pix[i+2])))
		out.Pix[i], out.Pix[i+1], out.Pix[i+2] = clamp8(l[0]), clamp8(l[1]), clamp8(l[2])
		out.Pix[i+3] = m.Pix[i+3]
	}
	return out
}

// errs is the color distance of each sample to the table.
func (t plateLUT) errs(ss []plateSample) []float64 {
	out := make([]float64, len(ss))
	for i, s := range ss {
		l := t.at(s.l)
		out[i] = math.Sqrt(sq(l[0]-s.c[0]) + sq(l[1]-s.c[1]) + sq(l[2]-s.c[2]))
	}
	slices.Sort(out)
	return out
}

func sq(v float64) float64 { return v * v }

// atMV is the layer of LogoBox at Master Vault px: the mean of each block.
func atMV(m *image.NRGBA) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, LogoBox.Dx(), LogoBox.Dy()))
	for y := range LogoBox.Dy() {
		for x := range LogoBox.Dx() {
			var acc [4]float64
			for j := range logoScale {
				for i := range logoScale {
					c := m.NRGBAAt(x*logoScale+i, y*logoScale+j)
					a := float64(c.A)
					acc[0] += float64(c.R) * a
					acc[1] += float64(c.G) * a
					acc[2] += float64(c.B) * a
					acc[3] += a
				}
			}
			if acc[3] == 0 {
				continue
			}
			out.SetNRGBA(x, y, color.NRGBA{
				clamp8(acc[0] / acc[3]), clamp8(acc[1] / acc[3]), clamp8(acc[2] / acc[3]),
				clamp8(acc[3] / (logoScale * logoScale)),
			})
		}
	}
	return out
}

// PlateFit is the report of the recolor of one house.
type PlateFit struct {
	Cards, Samples int
	// Median and P90 are the color distances of held-out samples: the table
	// fits the even cards and is tested on the odd cards.
	Median, P90 float64
	// GeminiMedian and GeminiP90 are the color distances of all samples to
	// the Gemini recolor of the creature plate.
	GeminiMedian, GeminiP90 float64
}

// plateLayers makes the plates of each house with a logo layer: the Gemini
// recolor of the plate run, else a table that maps the grey luma to the
// house color. The table of a house comes from the plate pixels of its
// reference cards that its logo does not cover.
func (r *Run) plateLayers(
	greys map[string]*image.NRGBA,
	logos map[string]*image.NRGBA,
) (map[string]*image.NRGBA, map[string]PlateFit, error) {
	recolors, err := PlateRecolors(r.Plates)
	if err != nil {
		return nil, nil, err
	}
	plate := atMV(greys["creature"])
	out := map[string]*image.NRGBA{}
	report := map[string]PlateFit{}
	for _, h := range r.Src.LogoHouses() {
		logo, ok := logos[LogoLayer(h)]
		if !ok {
			continue
		}
		cards, err := r.plateSamples(h, plate, grownAlpha(atMV(logo), 1))
		if err != nil {
			return nil, nil, err
		}
		rep, all := plateReport(cards)
		lut := fitLUT(all)
		for v, g := range greys {
			name := PlateLayer(v, h)
			if m, ok := recolors[name]; ok {
				out[name] = m
				if v == "creature" {
					rep.GeminiMedian, rep.GeminiP90 = layerErrs(atMV(m), all)
				}
				continue
			}
			if len(all) >= minSamples/5 {
				out[name] = lut.apply(g)
			}
		}
		report[h] = rep
		r.Log.Info("plate", "house", h, "fit", rep)
	}
	for name, m := range out {
		for v := range plateNudge {
			if strings.HasPrefix(name, PlateLayer(v, "")) {
				out[name] = nudgePlate(v, m)
			}
		}
	}
	return out, report, nil
}

// nudgePlate is the plate m of variant v moved by its plateNudge.
func nudgePlate(v string, m *image.NRGBA) *image.NRGBA {
	if d, ok := plateNudge[v]; ok {
		return translate(m, d)
	}
	return m
}

// plateNudge moves the plates of a variant, in Master Vault px. On the
// upgrade prints the strip edge is at x 20.5 and the banner top at y 18.75
// (median of 47 cards); the plate shape has them at 20.25 and 18.25.
var plateNudge = map[string]Pt{"upgrade": {0.5, 0.5}}

// translate moves the layer m of the logo box by d Master Vault px, rounded
// to whole layer px.
func translate(m *image.NRGBA, d Pt) *image.NRGBA {
	b := m.Bounds()
	k := float64(b.Dx()) / float64(LogoBox.Dx())
	dx, dy := int(math.Round(d.X*k)), int(math.Round(d.Y*k))
	out := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if p := image.Pt(x-dx, y-dy); p.In(b) {
				out.SetNRGBA(x, y, m.NRGBAAt(p.X, p.Y))
			}
		}
	}
	return out
}

// layerErrs are the median and the 90th percentile color distance of the
// samples to the plate m at Master Vault px.
func layerErrs(m *image.NRGBA, ss []plateSample) (median, p90 float64) {
	var e []float64
	for _, s := range ss {
		c := m.NRGBAAt(s.x, s.y)
		if c.A < minPlateAlpha {
			continue
		}
		e = append(e, math.Sqrt(
			sq(float64(c.R)-s.c[0])+sq(float64(c.G)-s.c[1])+sq(float64(c.B)-s.c[2])))
	}
	if len(e) == 0 {
		return 0, 0
	}
	slices.Sort(e)
	return e[len(e)/2], e[len(e)*9/10]
}

// plateSamples are the plate samples of each reference card of house h: the
// pixels of the plate core that the logo (cover) leaves clear.
func (r *Run) plateSamples(
	h string,
	plate *image.NRGBA,
	cover *image.Alpha,
) ([][]plateSample, error) {
	var cards [][]plateSample
	seen := map[string]bool{}
	for _, ref := range r.Src.Refs {
		f, ok := r.Src.MV[ref.Card]
		if !ok || ref.House != h || seen[f] {
			continue
		}
		seen[f] = true
		mv, err := loadImage(filepath.Join(r.Src.MVDir, f))
		if err != nil {
			return nil, err
		}
		var ss []plateSample
		for y := range LogoBox.Dy() {
			for x := range LogoBox.Dx() {
				g := plate.NRGBAAt(x, y)
				if g.A < minPlateAlpha || cover.AlphaAt(x, y).A > 0 || !plateCore(x, y) {
					continue
				}
				c := mv.NRGBAAt(LogoBox.Min.X+x, LogoBox.Min.Y+y)
				ss = append(ss, plateSample{
					luma(float64(g.R), float64(g.G), float64(g.B)),
					[3]float64{float64(c.R), float64(c.G), float64(c.B)},
					x, y,
				})
			}
		}
		cards = append(cards, ss)
	}
	return cards, nil
}

// plateReport tests the table of the even cards on the odd cards, and
// returns the report and all the samples.
func plateReport(cards [][]plateSample) (PlateFit, []plateSample) {
	var all, even, odd []plateSample
	for i, ss := range cards {
		all = append(all, ss...)
		if i%2 == 0 {
			even = append(even, ss...)
		} else {
			odd = append(odd, ss...)
		}
	}
	rep := PlateFit{Cards: len(cards), Samples: len(all)}
	test := odd
	if len(test) == 0 {
		test = even
	}
	if e := fitLUT(even).errs(test); len(e) > 0 {
		rep.Median, rep.P90 = e[len(e)/2], e[len(e)*9/10]
	}
	return rep, all
}

// grownAlpha is the mask of the pixels with any alpha, grown by g px.
func grownAlpha(m *image.NRGBA, g int) *image.Alpha {
	b := m.Bounds()
	out := image.NewAlpha(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if m.NRGBAAt(x, y).A == 0 {
				continue
			}
			for dy := -g; dy <= g; dy++ {
				for dx := -g; dx <= g; dx++ {
					out.SetAlpha(x+dx, y+dy, color.Alpha{255})
				}
			}
		}
	}
	return out
}

// saveIn saves an input image of the batch and returns its PNG bytes.
func (p *PlateRun) saveIn(name string, m image.Image) ([]byte, error) {
	path := p.path("in", name)
	if err := savePNG(path, m); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

// Prepare makes the folders of the run.
func (p *PlateRun) Prepare() error {
	for _, d := range []string{"in", "out", "cut"} {
		if err := os.MkdirAll(p.path(d), 0o755); err != nil {
			return err
		}
	}
	return nil
}

// plateCore reports whether a pixel of LogoBox is on the left or the top
// strip of the plate. Every card type has its plate there; right of it an
// artifact has its title banner, and below it the printed Æmber sits.
func plateCore(x, y int) bool { return (x < 34 && y < 55) || (y < 27 && x < 56) }
