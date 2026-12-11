package enhance

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Run is one pass of the pipeline in its own dir:
//
//	in/<sheet>.png, in/<sheet>-alt.png, in/<sheet>.txt   the requests
//	out/<sheet>.png, out/results.json                    the Gemini replies
//	layers/<layer>.png, layers/fits.json                 the cut layers
//	stacks/<name>.png, cards/<card>-{ours,scan}.png      the composites
type Run struct {
	Dir    string
	Src    *Source
	Houses []string // the ribbon houses; empty: all
	Log    *slog.Logger

	// Reuse is an earlier run dir. Generate copies its replies for every
	// sheet that is not in Only, and sends only the sheets in Only.
	Reuse string
	Only  []string
}

func (r *Run) path(parts ...string) string {
	return filepath.Join(append([]string{r.Dir}, parts...)...)
}

func (r *Run) houses() []string {
	if len(r.Houses) > 0 {
		return r.Houses
	}
	var hs []string
	for _, h := range r.Src.Houses {
		hs = append(hs, h.Slug)
	}
	return hs
}

// Prepare writes the request sheets and briefs.
func (r *Run) Prepare() error {
	sheets, err := Plan(r.Src, r.houses())
	if err != nil {
		return err
	}
	if err := os.MkdirAll(r.path("in"), 0o755); err != nil {
		return err
	}
	for _, s := range sheets {
		in, alt := s.Images()
		if err := savePNG(r.path("in", s.Name+".png"), in); err != nil {
			return err
		}
		if alt != nil {
			if err := savePNG(r.path("in", s.Name+"-alt.png"), alt); err != nil {
				return err
			}
		}
		if err := os.WriteFile(
			r.path("in", s.Name+".txt"),
			[]byte(s.prompt(alt != nil)+"\n"),
			0o644,
		); err != nil {
			return err
		}
		var notes []map[string]any
		for _, c := range s.Cells {
			notes = append(notes, map[string]any{"layer": c.Layer, "place": c.Place, "ref": c.Note})
		}
		if err := writeJSON(r.path("in", s.Name+".json"), notes); err != nil {
			return err
		}
	}
	r.Log.Info("prepared", "dir", r.Dir, "sheets", len(sheets))
	return nil
}

// requests reads the prepared sheets back as requests.
func (r *Run) requests() ([]Request, error) {
	files, err := filepath.Glob(r.path("in", "*.txt"))
	if err != nil {
		return nil, err
	}
	var rs []Request
	for _, f := range files {
		name := filepath.Base(f[:len(f)-len(".txt")])
		p, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		req := Request{Key: name, Prompt: string(p)}
		for _, img := range []string{name + ".png", name + "-alt.png"} {
			b, err := os.ReadFile(r.path("in", img))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			req.Images = append(req.Images, b)
		}
		rs = append(rs, req)
	}
	if len(rs) == 0 {
		return nil, fmt.Errorf("%s: no prepared sheets", r.path("in"))
	}
	return rs, nil
}

// Generate sends every sheet to Gemini, as one batch or one call each, and
// saves the replies. It refuses a run that has replies: a new pass is a new
// run, so no reply is ever reused.
func (r *Run) Generate(ctx context.Context, g *Gemini, batch bool) error {
	if _, err := os.Stat(r.path("out")); err == nil {
		return fmt.Errorf("%s exists: start a new run", r.path("out"))
	}
	rs, err := r.requests()
	if err != nil {
		return err
	}
	rs, reused, err := r.reuse(rs)
	if err != nil {
		return err
	}
	res := reused
	if len(rs) == 0 {
		return r.saveResults(res)
	}
	if batch {
		name, err := g.Submit(ctx, "enhance-"+filepath.Base(r.Dir), rs)
		if err != nil {
			return err
		}
		r.Log.Info("batch submitted", "batch", name, "requests", len(rs))
		if err := os.WriteFile(r.path("batch.txt"), []byte(name+"\n"), 0o644); err != nil {
			return err
		}
		got, err := r.wait(ctx, g, name)
		if err != nil {
			return err
		}
		res = append(res, got...)
	} else {
		for _, q := range rs {
			x, err := g.Generate(ctx, q)
			if err != nil {
				x = Result{Key: q.Key, Err: err.Error()}
			}
			r.Log.Info("reply", "sheet", q.Key, "images", len(x.Images), "err", x.Err)
			res = append(res, x)
		}
	}
	return r.saveResults(res)
}

// reuse splits rs into the requests to send and the replies of r.Reuse for
// the other sheets. With no r.Reuse it sends all of rs.
func (r *Run) reuse(rs []Request) ([]Request, []Result, error) {
	if r.Reuse == "" {
		if len(r.Only) > 0 {
			return nil, nil, errors.New("only sheets need a run to reuse")
		}
		return rs, nil, nil
	}
	if len(r.Only) == 0 {
		return nil, nil, errors.New("reuse needs the sheets to generate again")
	}
	var send []Request
	var got []Result
	known := map[string]bool{}
	for _, q := range rs {
		known[q.Key] = true
		if slices.Contains(r.Only, q.Key) {
			send = append(send, q)
			continue
		}
		b, err := os.ReadFile(filepath.Join(r.Reuse, "out", q.Key+".png"))
		if err != nil {
			return nil, nil, fmt.Errorf("reuse %s: %w", q.Key, err)
		}
		got = append(got, Result{Key: q.Key, Images: [][]byte{b}, Text: "reused from " + r.Reuse})
	}
	for _, s := range r.Only {
		if !known[s] {
			return nil, nil, fmt.Errorf("unknown sheet %q", s)
		}
	}
	r.Log.Info("reuse", "from", r.Reuse, "send", len(send), "reused", len(got))
	return send, got, nil
}

// Resume waits for the batch of the run (batch.txt) and saves the replies.
func (r *Run) Resume(ctx context.Context, g *Gemini) error {
	b, err := os.ReadFile(r.path("batch.txt"))
	if err != nil {
		return err
	}
	rs, err := r.requests()
	if err != nil {
		return err
	}
	_, res, err := r.reuse(rs)
	if err != nil {
		return err
	}
	got, err := r.wait(ctx, g, string(bytes.TrimSpace(b)))
	if err != nil {
		return err
	}
	return r.saveResults(append(res, got...))
}

func (r *Run) wait(ctx context.Context, g *Gemini, name string) ([]Result, error) {
	return g.Wait(ctx, name, time.Minute, func(state string) {
		r.Log.Info("batch", "batch", name, "state", state)
	})
}

func (r *Run) saveResults(res []Result) error {
	if err := os.MkdirAll(r.path("out"), 0o755); err != nil {
		return err
	}
	type summary struct {
		Sheet string
		Err   string `json:",omitempty"`
		Text  string `json:",omitempty"`
		Usage any    `json:",omitempty"`
	}
	var sums []summary
	for _, x := range res {
		s := summary{Sheet: x.Key, Err: x.Err, Text: x.Text}
		if len(x.Usage) > 0 {
			s.Usage = x.Usage
		}
		sums = append(sums, s)
		if len(x.Images) == 0 {
			r.Log.Warn("no image", "sheet", x.Key, "err", x.Err)
			continue
		}
		// Gemini sends JPEG or PNG; keep PNG.
		m, _, err := image.Decode(bytes.NewReader(x.Images[0]))
		if err != nil {
			return fmt.Errorf("%s: %w", x.Key, err)
		}
		if err := savePNG(r.path("out", x.Key+".png"), m); err != nil {
			return err
		}
	}
	return writeJSON(r.path("out", "results.json"), sums)
}

// Cut registers each reply against its sheet and cuts the layers.
func (r *Run) Cut() error {
	sheets, err := Plan(r.Src, r.houses())
	if err != nil {
		return err
	}
	if err := os.MkdirAll(r.path("layers"), 0o755); err != nil {
		return err
	}
	fits := map[string]Fit{}
	for _, s := range sheets {
		out, err := loadImage(r.path("out", s.Name+".png"))
		if errors.Is(err, os.ErrNotExist) {
			r.Log.Warn("no reply", "sheet", s.Name)
			continue
		}
		if err != nil {
			return err
		}
		cells, fs := s.Read(out)
		for i, c := range s.Cells {
			fits[c.Layer] = fs[i]
			if fs[i].Score < 0.5 {
				r.Log.Warn("weak fit", "layer", c.Layer, "score", fs[i].Score)
			}
			if err := savePNG(r.path("layers", c.Layer+".png"), cells[i]); err != nil {
				return err
			}
		}
	}
	return writeJSON(r.path("layers", "fits.json"), fits)
}

// LoadLayers reads the cut layers of the run.
func (r *Run) LoadLayers() (Layers, error) {
	files, err := filepath.Glob(r.path("layers", "*.png"))
	if err != nil {
		return nil, err
	}
	l := Layers{}
	for _, f := range files {
		m, err := loadImage(f)
		if err != nil {
			return nil, err
		}
		l[filepath.Base(f[:len(f)-len(".png")])] = m
	}
	return l, nil
}

// Stack is one composite of the review: items on a Master Vault image,
// with the scan of the same card if there is one.
type Stack struct {
	Name  string
	Card  string
	MV    string
	Items []Item
	Scan  string // a reference page, or ""
}

// Stacks lists the composites: for each house the five printed Æmber and
// a bonus column on a card of that house, each lightning kind at all five
// places, and each reference card with its own column.
func (r *Run) Stacks() []Stack {
	var out []Stack
	five := func(it Item) []Item { return []Item{it, it, it, it, it} }
	for _, h := range r.houses() {
		c := r.houseCard(h)
		out = append(
			out,
			Stack{
				Name:  "printed-" + h,
				Card:  c,
				MV:    r.Src.MV[c],
				Items: five(Item{Kind: Printed, House: h}),
			},
			Stack{Name: "bonus-" + h, Card: c, MV: r.Src.MV[c], Items: []Item{
				{
					Kind:  Bonus,
					House: h,
				},
				{Kind: "draw"},
				{Kind: "damage"},
				{Kind: "capture"},
				{Kind: "discard"},
			}},
		)
	}
	lc := r.lightningCard()
	for _, kind := range append([]string{Amber}, IconKinds...) {
		out = append(
			out,
			Stack{
				Name:  "lightning-" + kind,
				Card:  lc,
				MV:    r.Src.MV[lc],
				Items: five(Item{Kind: kind}),
			},
		)
	}
	for _, ref := range r.Src.Refs {
		mv, ok := r.Src.MV[ref.Card]
		if !ok {
			continue
		}
		var items []Item
		for _, at := range ref.At {
			it, _ := ParseItem(at, ref.House)
			items = append(items, it)
		}
		for len(items) > 0 && items[len(items)-1].Kind == "" {
			items = items[:len(items)-1]
		}
		if len(items) == 0 {
			continue
		}
		name := "card-" + slug(ref.Page)
		out = append(out, Stack{Name: name, Card: ref.Card, MV: mv, Items: items, Scan: ref.Page})
	}
	return out
}

// houseCard is a reference card of house h with a Master Vault image, the
// one with the most printed Æmber; else the shape card.
func (r *Run) houseCard(h string) string {
	best, n := "", -1
	for _, ref := range r.Src.Refs {
		if ref.House != h || r.Src.MV[ref.Card] == "" || slices.Contains(ref.Roles, "shape") {
			continue
		}
		if c := count(ref.At, Printed); c > n {
			best, n = ref.Card, c
		}
	}
	if best == "" {
		s, _ := r.Src.RefWithRole("shape")
		best = s.Card
	}
	return best
}

// lightningCard is the reference card with the most lightning icons.
func (r *Run) lightningCard() string {
	best, n := "", -1
	for _, ref := range r.Src.Refs {
		if r.Src.MV[ref.Card] == "" {
			continue
		}
		c := 0
		for _, at := range ref.At {
			if isLightning(at) {
				c++
			}
		}
		if c > n {
			best, n = ref.Card, c
		}
	}
	return best
}

// Compose writes the composites of the run.
func (r *Run) Compose() error {
	l, err := r.LoadLayers()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(r.path("stacks"), 0o755); err != nil {
		return err
	}
	for _, s := range r.Stacks() {
		mv, err := loadImage(filepath.Join(r.Src.MVDir, s.MV))
		if err != nil {
			return err
		}
		c, err := l.Compose(mv, s.Items)
		if err != nil {
			r.Log.Warn("compose", "stack", s.Name, "err", err)
			continue
		}
		if err := savePNG(r.path("stacks", s.Name+".png"), c.SubImage(Strip)); err != nil {
			return err
		}
		if s.Scan == "" {
			continue
		}
		pg, err := loadImage(filepath.Join(r.Src.RefDir, s.Scan))
		if err != nil {
			return err
		}
		scan := PageOnCanvas(pg, c.Bounds().Dx(), c.Bounds().Dy())
		if err := savePNG(r.path("stacks", s.Name+"-scan.png"), scan.SubImage(Strip)); err != nil {
			return err
		}
	}
	return nil
}

func count(xs []string, v string) int {
	n := 0
	for _, x := range xs {
		if x == v {
			n++
		}
	}
	return n
}

func slug(s string) string {
	b := []byte{}
	for _, c := range []byte(s) {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			b = append(b, c)
		case c >= 'A' && c <= 'Z':
			b = append(b, c+'a'-'A')
		case len(b) > 0 && b[len(b)-1] != '-':
			b = append(b, '-')
		}
	}
	return string(bytes.TrimRight(b, "-"))
}

func writeJSON(path string, v any) error {
	b, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}
