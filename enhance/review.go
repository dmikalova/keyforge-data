package enhance

import (
	"encoding/json/v2"
	"html/template"
	"os"
	"path/filepath"
)

// ReviewSheet is one request on the review page.
type ReviewSheet struct {
	Name, Prompt string
	Alt          bool
	Cells        []map[string]any
	Layers       []ReviewLayer
}

// ReviewLayer is one cut layer and its fit.
type ReviewLayer struct {
	Name  string
	Score float64
}

type reviewPage struct {
	Run, Prev string
	Houses    []string
	Stacks    []Stack
	Sheets    []ReviewSheet
}

// Review writes the one review page of the run to file, with links
// relative to it. prev is the dir of an earlier run for the click-to-flip
// compare, or "".
func (r *Run) Review(file, prev string) error {
	rel := func(dir string) string {
		p, err := filepath.Rel(filepath.Dir(file), dir)
		if err != nil {
			return dir
		}
		return filepath.ToSlash(p)
	}
	page := reviewPage{Run: rel(r.Dir), Houses: r.houses(), Stacks: r.Stacks()}
	if prev != "" {
		page.Prev = rel(prev)
	}
	var fits map[string]Fit
	if b, err := os.ReadFile(r.path("layers", "fits.json")); err == nil {
		if err := json.Unmarshal(b, &fits); err != nil {
			return err
		}
	}
	files, err := filepath.Glob(r.path("in", "*.txt"))
	if err != nil {
		return err
	}
	for _, f := range files {
		name := filepath.Base(f[:len(f)-len(".txt")])
		p, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		s := ReviewSheet{Name: name, Prompt: string(p)}
		if _, err := os.Stat(r.path("in", name+"-alt.png")); err == nil {
			s.Alt = true
		}
		if b, err := os.ReadFile(r.path("in", name+".json")); err == nil {
			if err := json.Unmarshal(b, &s.Cells); err != nil {
				return err
			}
		}
		for _, c := range s.Cells {
			l, _ := c["layer"].(string)
			s.Layers = append(s.Layers, ReviewLayer{Name: l, Score: fits[l].Score})
		}
		page.Sheets = append(page.Sheets, s)
	}
	w, err := os.Create(file)
	if err != nil {
		return err
	}
	if err := reviewTmpl.Execute(w, page); err != nil {
		_ = w.Close()
		return err
	}
	return w.Close()
}

var reviewTmpl = template.Must(template.New("review").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Enhance review {{.Run}}</title>
<style>
body{background:#1b1b1f;color:#ddd;font:14px system-ui,sans-serif;margin:16px}
h2{margin:28px 0 8px;border-bottom:1px solid #444}
.row{display:flex;flex-wrap:wrap;gap:10px;align-items:flex-start}
figure{margin:0;text-align:center}
figcaption{font-size:12px;color:#aaa;max-width:240px}
.stack img{width:176px;cursor:pointer}
.flip{outline:2px solid #e0a030}
.sheet img{width:520px;background:#333}
.layer img{width:122px;background:repeating-conic-gradient(#555 0 25%,#333 0 50%) 0 0/16px 16px}
pre{white-space:pre-wrap;background:#26262c;padding:8px;max-width:1100px;font-size:12px}
.bad{color:#f66}
</style></head><body>
<h1>Enhance review: run {{.Run}}{{if .Prev}}, click a stack to flip to {{.Prev}}{{end}}</h1>

<h2>Stacks: house ribbons and bonus columns, on a card of the house</h2>
<div class="row">{{range .Stacks}}{{if or (eq (slice .Name 0 4) "prin") (eq (slice .Name 0 4) "bonu")}}
<figure class="stack"><img src="{{$.Run}}/stacks/{{.Name}}.png" data-prev="{{if $.Prev}}{{$.Prev}}/stacks/{{.Name}}.png{{end}}"><figcaption>{{.Name}}<br>{{.Card}}</figcaption></figure>{{end}}{{end}}</div>

<h2>Stacks: lightning icons at places 1 to 5</h2>
<div class="row">{{range .Stacks}}{{if eq (slice .Name 0 4) "ligh"}}
<figure class="stack"><img src="{{$.Run}}/stacks/{{.Name}}.png" data-prev="{{if $.Prev}}{{$.Prev}}/stacks/{{.Name}}.png{{end}}"><figcaption>{{.Name}}<br>{{.Card}}</figcaption></figure>{{end}}{{end}}</div>

<h2>Real cards: scan, then ours</h2>
<div class="row">{{range .Stacks}}{{if eq (slice .Name 0 4) "card"}}
<figure class="stack"><img src="{{$.Run}}/stacks/{{.Name}}-scan.png"><figcaption>scan</figcaption></figure>
<figure class="stack"><img src="{{$.Run}}/stacks/{{.Name}}.png" data-prev="{{if $.Prev}}{{$.Prev}}/stacks/{{.Name}}.png{{end}}"><figcaption>{{.Card}}<br>{{range .Items}}{{.}} {{end}}</figcaption></figure>{{end}}{{end}}</div>

<h2>Sheets: input, other scans, Gemini output, cut layers</h2>
{{range .Sheets}}<h3>{{.Name}}</h3>
<div class="row sheet">
<figure><img src="{{$.Run}}/in/{{.Name}}.png"><figcaption>input</figcaption></figure>
{{if .Alt}}<figure><img src="{{$.Run}}/in/{{.Name}}-alt.png"><figcaption>other scans</figcaption></figure>{{end}}
<figure><img src="{{$.Run}}/out/{{.Name}}.png"><figcaption>output</figcaption></figure>
</div>
<div class="row layer">{{range .Layers}}<figure><img src="{{$.Run}}/layers/{{.Name}}.png"><figcaption>{{.Name}}<br><span {{if lt .Score 0.5}}class="bad"{{end}}>fit {{printf "%.2f" .Score}}</span></figcaption></figure>{{end}}</div>
<p>{{range .Cells}}{{index . "layer"}}: {{index . "ref"}}<br>{{end}}</p>
<pre>{{.Prompt}}</pre>
{{end}}
<script>
for (const img of document.querySelectorAll('img[data-prev]')) {
  if (!img.dataset.prev) continue;
  img.addEventListener('click', () => {
    const now = img.dataset.now || img.src;
    img.dataset.now = now;
    const flipped = img.classList.toggle('flip');
    img.src = flipped ? img.dataset.prev : now;
  });
}
</script>
</body></html>
`))
