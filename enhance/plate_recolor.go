package enhance

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"image"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Gemini recolors the grey plate of each variant for each house, from real
// corners of the house. The cut lays each reply on the grey plate and keeps
// the grey plate's alpha, so every house plate has the same shape.

const (
	// recolorIn is the side of the grey plate that Gemini gets.
	recolorIn = 1024
	// maxPlateRefs is the most reference corners a request.
	maxPlateRefs = 3
)

// plateHints tell Gemini the colors that it got wrong from the reference
// corners: by house, and by variant and house.
var plateHints = map[string]string{
	"keyraken": " The plate is a darker grey: the dark pink around it is the card border, " +
		"not the plate.",
	"saurian": " The plate is gold all over: the teal below it is the Æmber holder, " +
		"not the plate.",
	"artifact-keyraken": " The title banner is a deep gold, darker toward its ends, " +
		"as in the other images: not a light yellow.",
	"artifact-ouboros": " The title banner is red, as in the other images: not grey.",
}

// plateHint is the hint of variant v in house h.
func plateHint(v, h string) string { return plateHints[h] + plateHints[v+"-"+h] }

func recolorPrompt(variant, house string, refsFrom int) string {
	what := "corner plate"
	extra := ""
	switch variant {
	case "artifact":
		what = "corner plate and the title banner on it"
		extra = " Color the banner like the title banners in the other images."
	case "upgrade":
		return upgradeRecolorPrompt(house, refsFrom)
	}
	return "Image 1 is a grey " + what + " of a KeyForge card, on a transparent " +
		"background. The other images are the top-left corners of real " + house +
		" cards: their corner plate under the house logo has the " + house + " colors.\n\n" +
		"Recolor image 1 so the plate has exactly the colors of the " + house +
		" plates in the other images: the same hue, saturation and brightness, the same " +
		"color of the dark outline and of the light inner edge line." + extra + " Keep " +
		"everything else of image 1 exactly: the shape, the size, the position in the " +
		"square framing, the shading, the texture and the transparent background. Do " +
		"not add a house logo, text or anything else."
}

// upgradeRecolorPrompt asks for the recolor of the grey upgrade plate (image
// 1) like the recolored artifact plate of the house (image 2). The real
// corners come after image refsFrom.
func upgradeRecolorPrompt(house string, refsFrom int) string {
	return fmt.Sprintf("Image 1 is a grey upgrade plate of a KeyForge card, on a transparent "+
		"background: a strip runs up the left side and turns right into a title banner, "+
		"as one piece. Image 2 is the %[1]s artifact plate: a corner plate with a title "+
		"banner on it. Images %[2]d and on are the top-left corners of real %[1]s cards.\n\n"+
		"Recolor image 1. Give the strip exactly the colors of the corner plate of image "+
		"2, and the title banner exactly the colors of the banner of image 2: the same hue, "+
		"saturation and brightness, the same color of the dark outline and of the light "+
		"inner edge line. Keep everything else of image 1 exactly: the shape, the size, "+
		"the position in the square framing, the shading, the texture and the transparent "+
		"background. Do not add a house logo, text or anything else.", house, refsFrom+1)
}

// guidePlate is the recolored plate of variant from for house h, as the
// guide image of the recolor of variant v, or nil if it is not cut yet.
func (p *PlateRun) guidePlate(v, from, h string) ([]byte, error) {
	m, err := loadImage(p.recolorPath("cut", from+"-"+h+".png"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return p.saveIn(v+"-guide-"+h+".png", resize(m, recolorIn, recolorIn))
}

func (p *PlateRun) recolorPath(parts ...string) string {
	return p.path(append([]string{"recolor"}, parts...)...)
}

// recolorRequests are one request for each variant and house with
// reference cards.
func (p *PlateRun) recolorRequests() ([]Request, error) {
	keys, err := plateKeys(p.Dir)
	if err != nil {
		return nil, err
	}
	fits, err := p.cutFits()
	if err != nil {
		return nil, err
	}
	var out []Request
	for _, v := range slices.Sorted(maps.Keys(keys)) {
		grey, err := p.tonedReply(keys[v], fits[keys[v]])
		if err != nil {
			return nil, err
		}
		first, err := p.saveIn(v+"-toned.png", resize(grey, recolorIn, recolorIn))
		if err != nil {
			return nil, err
		}
		for _, h := range p.refHouses() {
			r, err := p.recolorRequest(v, h, first)
			if err != nil {
				return nil, err
			}
			if r != nil {
				out = append(out, *r)
			}
		}
	}
	return out, nil
}

// recolorRequest is the recolor request of variant v for house h, from the
// grey plate first, or nil if the house has no reference cards, the reply
// is there, or the guide plate is not cut yet.
func (p *PlateRun) recolorRequest(v, h string, first []byte) (*Request, error) {
	cards := p.plateRefs(v, h)
	if len(cards) == 0 {
		return nil, nil
	}
	if _, err := os.Stat(p.recolorPath("out", v+"-"+h+".png")); err == nil {
		return nil, nil
	}
	imgs := [][]byte{first}
	if from, ok := plateFrom[v]; ok {
		guide, err := p.guidePlate(v, from, h)
		if err != nil {
			return nil, err
		}
		if guide == nil {
			p.Log.Info("recolor waits for the guide plate", "key", v+"-"+h, "from", from)
			return nil, nil
		}
		imgs = append(imgs, guide)
	}
	for _, c := range cards {
		b, err := p.refCorner(c)
		if err != nil {
			return nil, err
		}
		imgs = append(imgs, b)
	}
	name := h
	if hs, ok := p.Src.House(h); ok {
		name = hs.Name
	}
	return &Request{
		Key:    v + "-" + h,
		Prompt: recolorPrompt(v, name, len(imgs)-len(cards)) + plateHint(v, h),
		Images: imgs,
		Aspect: "1:1",
	}, nil
}

// refHouses are the houses with reference cards of any variant.
func (p *PlateRun) refHouses() []string {
	var out []string
	for _, hs := range p.Src.PlateRefs {
		for h := range hs {
			if !slices.Contains(out, h) {
				out = append(out, h)
			}
		}
	}
	slices.Sort(out)
	return out
}

// plateRefs are the reference cards of variant v in house h: its own, then
// one of the other variant, at most maxPlateRefs.
func (p *PlateRun) plateRefs(v, h string) []string {
	other := "artifact"
	if v == other {
		other = "creature"
	}
	own := p.Src.PlateRefs[v][h]
	n := min(len(own), maxPlateRefs-1)
	out := slices.Clone(own[:n])
	if o := p.Src.PlateRefs[other][h]; len(o) > 0 {
		out = append(out, o[0])
	}
	for _, c := range own[n:] {
		if len(out) >= maxPlateRefs {
			break
		}
		out = append(out, c)
	}
	// A guided recolor takes its banner colors from the guide plate, so the
	// plain corners of the house are enough.
	if _, ok := plateFrom[v]; ok && len(out) == 0 {
		c := p.Src.PlateRefs["creature"][h]
		out = slices.Clone(c[:min(len(c), maxPlateRefs-1)])
	}
	return out
}

// refCorner is the corner of a reference card, enlarged, as PNG bytes.
func (p *PlateRun) refCorner(card string) ([]byte, error) {
	mv, err := loadImage(filepath.Join(p.Src.MVDir, card))
	if err != nil {
		return nil, err
	}
	return p.saveIn("ref-"+strings.TrimSuffix(card, filepath.Ext(card))+".png",
		resize(corner(mv), plateIn, plateIn))
}

func (p *PlateRun) cutFits() (map[string]plateFit, error) {
	var fits map[string]plateFit
	b, err := os.ReadFile(p.path("cut.json"))
	if err != nil {
		return nil, err
	}
	return fits, json.Unmarshal(b, &fits)
}

// tonedReply is the grey reply with the color of its corner.
func (p *PlateRun) tonedReply(key string, f plateFit) (*image.NRGBA, error) {
	m, err := loadImage(p.path("out", key+".png"))
	if err != nil {
		return nil, err
	}
	if f.Gain == 0 {
		return m, nil
	}
	for i := 0; i < len(m.Pix); i += 4 {
		m.Pix[i], m.Pix[i+1], m.Pix[i+2] = toned(
			m.Pix[i],
			f,
		), toned(
			m.Pix[i+1],
			f,
		), toned(
			m.Pix[i+2],
			f,
		)
	}
	return m, nil
}

// Recolor sends the recolor requests as one batch and saves the replies.
func (p *PlateRun) Recolor(ctx context.Context, g *Gemini) error {
	rs, err := p.recolorRequests()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(p.recolorPath("out"), 0o755); err != nil {
		return err
	}
	name, err := g.Submit(ctx, "plate-recolor-"+filepath.Base(filepath.Dir(p.Dir)), rs)
	if err != nil {
		return err
	}
	p.Log.Info("recolor batch", "name", name, "requests", len(rs))
	if err := os.WriteFile(p.recolorPath("batch.txt"), []byte(name+"\n"), 0o644); err != nil {
		return err
	}
	return p.recolorWait(ctx, g, name)
}

// RecolorResume waits for the saved recolor batch again.
func (p *PlateRun) RecolorResume(ctx context.Context, g *Gemini) error {
	b, err := os.ReadFile(p.recolorPath("batch.txt"))
	if err != nil {
		return err
	}
	return p.recolorWait(ctx, g, string(bytes.TrimSpace(b)))
}

func (p *PlateRun) recolorWait(ctx context.Context, g *Gemini, name string) error {
	res, err := g.Wait(
		ctx,
		name,
		30*time.Second,
		func(s string) { p.Log.Info("recolor batch", "state", s) },
	)
	if err != nil {
		return err
	}
	for _, x := range res {
		if x.Err != "" || len(x.Images) == 0 {
			p.Log.Warn("recolor reply", "key", x.Key, "err", x.Err, "text", x.Text)
			continue
		}
		if err := os.WriteFile(p.recolorPath("out", x.Key+".png"), x.Images[0], 0o644); err != nil {
			return err
		}
	}
	return nil
}

// RecolorCut lays each recolor reply on the grey reply of its variant and
// writes the house plate layer: recolor/cut/<variant>-<house>.png.
func (p *PlateRun) RecolorCut() error {
	keys, err := plateKeys(p.Dir)
	if err != nil {
		return err
	}
	fits, err := p.cutFits()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(p.recolorPath("cut"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(p.recolorPath("raw"), 0o755); err != nil {
		return err
	}
	aligns := map[string]plateFit{}
	for v, key := range keys {
		grey, err := loadImage(p.path("out", key+".png"))
		if err != nil {
			return err
		}
		layer, err := loadImage(p.path("cut", key+".png"))
		if err != nil {
			return err
		}
		for _, h := range p.refHouses() {
			out, err := loadImage(p.recolorPath("out", v+"-"+h+".png"))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			a := fitAlign(grey, out)
			aligns[v+"-"+h] = a
			fg := fits[key]
			f := plateFit{X: fg.X + fg.K*a.X, Y: fg.Y + fg.K*a.Y, K: fg.K * a.K}
			raw := shapedLike(plateLayer(out, f), layer)
			// The review page draws its own outline on the raw layer.
			if err := savePNG(p.recolorPath("raw", v+"-"+h+".png"), raw); err != nil {
				return err
			}
			if err := savePNG(p.recolorPath("cut", v+"-"+h+".png"), outlined(raw)); err != nil {
				return err
			}
			p.Log.Info("recolor cut", "key", v+"-"+h, "align", a)
		}
	}
	return writeJSON(p.recolorPath("cut.json"), aligns)
}

// fitAlign finds the shift and the scale that lay reply out on reply ref
// best, by the correlation of their alpha: ref px x = X + K * x of out, in
// plateCrop units.
func fitAlign(ref, out *image.NRGBA) plateFit {
	r := resize(ref, plateCrop, plateCrop)
	o := resize(out, plateCrop*2, plateCrop*2)
	at := func(f plateFit) float64 {
		var n, sx, sy, sxx, syy, sxy float64
		for v := range plateCrop {
			for u := range plateCrop {
				x := (float64(u) + 0.5 - f.X) / f.K * 2
				y := (float64(v) + 0.5 - f.Y) / f.K * 2
				a := float64(samplePremul(o, x, y).A)
				b := float64(r.NRGBAAt(u, v).A)
				n++
				sx += a
				sy += b
				sxx += a * a
				syy += b * b
				sxy += a * b
			}
		}
		d := math.Sqrt((n*sxx - sx*sx) * (n*syy - sy*sy))
		if d == 0 {
			return -2
		}
		return (n*sxy - sx*sy) / d
	}
	best := plateFit{K: 1, Corr: at(plateFit{K: 1})}
	for _, step := range []float64{1, 0.5, 0.25, 0.125} {
		c := best
		for dk := -3.0; dk <= 3; dk++ {
			for dy := -3.0; dy <= 3; dy++ {
				for dx := -3.0; dx <= 3; dx++ {
					f := plateFit{X: c.X + dx*step, Y: c.Y + dy*step, K: c.K + dk*step/50}
					if f.Corr = at(f); f.Corr > best.Corr {
						best = f
					}
				}
			}
		}
	}
	return best
}

// shapedLike is the color of m with the alpha of shape. A pixel of shape
// that m leaves clear takes the color of the nearest pixel that m covers.
func shapedLike(m, shape *image.NRGBA) *image.NRGBA {
	b := m.Bounds()
	out := image.NewNRGBA(b)
	known := make([]bool, b.Dx()*b.Dy())
	for i := range known {
		if m.Pix[i*4+3] >= 128 {
			known[i] = true
			copy(out.Pix[i*4:i*4+3], m.Pix[i*4:i*4+3])
		}
	}
	for range b.Dx() {
		next := slices.Clone(known)
		grew := false
		for y := range b.Dy() {
			for x := range b.Dx() {
				i := y*b.Dx() + x
				if known[i] {
					continue
				}
				for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					nx, ny := x+d[0], y+d[1]
					if nx < 0 || ny < 0 || nx >= b.Dx() || ny >= b.Dy() || !known[ny*b.Dx()+nx] {
						continue
					}
					j := ny*b.Dx() + nx
					copy(out.Pix[i*4:i*4+3], out.Pix[j*4:j*4+3])
					next[i], grew = true, true
					break
				}
			}
		}
		known = next
		if !grew {
			break
		}
	}
	for i := 3; i < len(out.Pix); i += 4 {
		out.Pix[i] = shape.Pix[i]
	}
	return out
}

// PlateRecolors loads the house plate layers of a plate run, by layer name.
func PlateRecolors(dir string) (map[string]*image.NRGBA, error) {
	files, err := filepath.Glob(filepath.Join(dir, "recolor", "cut", "*.png"))
	if err != nil {
		return nil, err
	}
	out := map[string]*image.NRGBA{}
	for _, f := range files {
		m, err := loadImage(f)
		if err != nil {
			return nil, err
		}
		v, h, ok := strings.Cut(strings.TrimSuffix(filepath.Base(f), ".png"), "-")
		if !ok {
			return nil, fmt.Errorf("%s: no variant", f)
		}
		out[PlateLayer(v, h)] = m
	}
	return out, nil
}

const (
	// plateGrow is how far a plate grows past the Gemini edge, in layer px.
	// The grown px take the outline color: the Gemini edge has its own
	// outline, so a thicker painted one reads too heavy on the swaps.
	plateGrow = 1
	// plateOutline is the width of the outline painted inside the grown
	// edge, in layer px. The px after it take half the outline color.
	plateOutline = 0
)

// outlined grows the plate m by plateGrow px in the color of its own
// outline and paints its outer plateOutline px with that color. The box edge is not an
// outer edge: the plate runs on past it.
func outlined(m *image.NRGBA) *image.NRGBA {
	b := m.Bounds()
	return outlinedInk(m, outlineColor(m, edgeDist(m, b.Dx(), b.Dy())))
}

// outlinedInk is outlined with the outline color ink.
func outlinedInk(m *image.NRGBA, ink [3]float64) *image.NRGBA {
	b := m.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewNRGBA(b)
	copy(out.Pix, m.Pix)
	for y := range h {
		for x := range w {
			var a uint8
			for dy := -plateGrow; dy <= plateGrow; dy++ {
				for dx := -plateGrow; dx <= plateGrow; dx++ {
					if u, v := x+dx, y+dy; u >= 0 && v >= 0 && u < w && v < h {
						a = max(a, m.Pix[(v*w+u)*4+3])
					}
				}
			}
			i := (y*w + x) * 4
			out.Pix[i+3] = a
			if m.Pix[i+3] < 128 {
				for ch := range 3 {
					out.Pix[i+ch] = clamp8(ink[ch])
				}
			}
		}
	}
	d := edgeDist(out, w, h)
	for i, di := range d {
		var t float64
		switch {
		case di <= plateOutline:
			t = 1
		case di == plateOutline+1:
			t = 0.5
		default:
			continue
		}
		for ch := range 3 {
			p := &out.Pix[i*4+ch]
			*p = clamp8(float64(*p)*(1-t) + ink[ch]*t)
		}
	}
	return out
}

// edgeDist is the chessboard distance of each pixel to the nearest pixel
// with alpha under 128: 0 there.
func edgeDist(m *image.NRGBA, w, h int) []int {
	const far = 1 << 20
	d := make([]int, w*h)
	for i := range d {
		if m.Pix[i*4+3] >= 128 {
			d[i] = far
		}
	}
	at := func(x, y int) int {
		if x < 0 || y < 0 || x >= w || y >= h {
			return far
		}
		return d[y*w+x]
	}
	for y := range h {
		for x := range w {
			i := y*w + x
			d[i] = min(d[i], at(x-1, y)+1, at(x, y-1)+1, at(x-1, y-1)+1, at(x+1, y-1)+1)
		}
	}
	for y := h - 1; y >= 0; y-- {
		for x := w - 1; x >= 0; x-- {
			i := y*w + x
			d[i] = min(d[i], at(x+1, y)+1, at(x, y+1)+1, at(x+1, y+1)+1, at(x-1, y+1)+1)
		}
	}
	return d
}

// outlineColor is the median color of the pixels 1 or 2 px inside the edge.
func outlineColor(m *image.NRGBA, d []int) [3]float64 {
	var cs [3][]float64
	for i, di := range d {
		if di < 1 || di > 2 {
			continue
		}
		for ch := range 3 {
			cs[ch] = append(cs[ch], float64(m.Pix[i*4+ch]))
		}
	}
	var out [3]float64
	for ch := range 3 {
		if len(cs[ch]) > 0 {
			slices.Sort(cs[ch])
			out[ch] = cs[ch][len(cs[ch])/2]
		}
	}
	return out
}
