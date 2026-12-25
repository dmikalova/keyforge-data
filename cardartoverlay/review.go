package cardartoverlay

import (
	"encoding/json/v2"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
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
	Stacks    []jsStack
	Sheets    []ReviewSheet
	// Sprites and PrevSprites are the published layers of the run and of
	// prev, for cardart-overlay.js; PrevSprites is "" if prev has none.
	Sprites, PrevSprites string
	// Strip is the part of the card that a stack shows, in Master Vault px:
	// x, y, w, h.
	Strip [4]int
}

// jsStack is a stack that the review page draws with cardart-overlay.js, the code
// of the deck site.
type jsStack struct {
	Name  string   `json:"name"`
	Group string   `json:"group"`
	Card  string   `json:"card"`
	MV    string   `json:"mv"`
	House string   `json:"house"`
	Amber int      `json:"amber"`
	Icons []string `json:"icons"`
	Scan  string   `json:"scan"`
}

// jsStacks are the stacks of the run for cardart-overlay.js: the printed Æmber of a
// column is its amber, and the other items are its icons.
func (r *Run) jsStacks(rel func(string) string) []jsStack {
	var out []jsStack
	for _, s := range r.Stacks() {
		group, _, _ := strings.Cut(s.Name, "-")
		j := jsStack{
			Name:  s.Name,
			Group: group,
			Card:  s.Card,
			MV:    "./" + rel(filepath.Join(r.Src.MVDir, s.MV)),
			House: s.House,
			Icons: []string{},
		}
		for _, it := range s.Items {
			switch it.Kind {
			case "":
			case Printed:
				j.Amber++
			case Bonus:
				j.Icons = append(j.Icons, it.House)
			default:
				j.Icons = append(j.Icons, it.Kind)
			}
		}
		if s.Scan != "" {
			j.Scan = rel(r.path("stacks", s.Name+"-scan.png"))
		}
		out = append(out, j)
	}
	return out
}

// Review writes the one review page of the run to file, with links
// relative to it. prev is the dir of an earlier run for the click-to-flip
// compare, or "". js is the cardart-overlay.js of the deck site: the page draws the
// stacks with it, from the published layers (Publish) of the run.
func (r *Run) Review(file, prev, js string) error {
	rel := func(dir string) string {
		p, err := filepath.Rel(filepath.Dir(file), dir)
		if err != nil {
			return dir
		}
		return filepath.ToSlash(p)
	}
	work := filepath.Dir(file)
	if err := copyFile(js, filepath.Join(work, "cardart-overlay.js")); err != nil {
		return fmt.Errorf("copy the cardart-overlay.js of the deck site: %w", err)
	}
	page := reviewPage{
		Run:     rel(r.Dir),
		Houses:  r.houses(),
		Stacks:  r.jsStacks(rel),
		Sprites: rel(filepath.Join(work, "publish", filepath.Base(r.Dir))) + "/",
		Strip: [4]int{
			Strip.Min.X / canvasScale,
			Strip.Min.Y / canvasScale,
			Strip.Dx() / canvasScale,
			Strip.Dy() / canvasScale,
		},
	}
	if prev != "" {
		page.Prev = rel(prev)
		p := filepath.Join(work, "publish", filepath.Base(prev))
		if _, err := os.Stat(filepath.Join(p, "layout.json")); err == nil {
			page.PrevSprites = rel(p) + "/"
		}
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

<h2>Stacks: house ribbons, pushed-down Æmber and bonus columns, on a card of the house</h2>
<div class="row" id="houses"></div>

<h2>Stacks: lightning icons at places 1 to 5</h2>
<div class="row" id="lightning"></div>

<h2>Real cards: scan, then ours</h2>
<div class="row" id="cards"></div>
<p id="status">Drawing the stacks with cardart-overlay.js…</p>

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
<script src="cardart-overlay.js" data-sprites="{{.Sprites}}"></script>
<script>
const stacks = {{.Stacks}};
const prevSprites = {{.PrevSprites}};
const [sx, sy, sw, sh] = {{.Strip}};
const groups = {printed: 'houses', moved: 'houses', bonus: 'houses', lightning: 'lightning', card: 'cards'};
const S = 5;
const NL = String.fromCharCode(10);

// draw composes a stack and returns the strip of the column as a PNG URL.
async function draw(s) {
  const c = await KFCardartOverlay.compose({card: s.mv, house: s.house, amber: s.amber, icons: s.icons, scale: S, redraw: true});
  const out = document.createElement('canvas');
  out.width = sw * S;
  out.height = sh * S;
  out.getContext('2d').drawImage(c, sx * S, sy * S, sw * S, sh * S, 0, 0, sw * S, sh * S);
  return out.toDataURL('image/png');
}

function figure(src, caption) {
  const f = document.createElement('figure');
  f.className = 'stack';
  const img = document.createElement('img');
  img.src = src;
  const cap = document.createElement('figcaption');
  cap.innerText = caption;
  f.append(img, cap);
  return [f, img];
}

async function main() {
  const status = document.getElementById('status');
  const imgs = [];
  for (const s of stacks) {
    const row = document.getElementById(groups[s.group]);
    if (s.scan) row.append(figure(s.scan, 'scan')[0]);
    try {
      const [f, img] = figure(await draw(s), s.name + NL + s.card + (s.group === 'card' ? NL + s.icons.join(' ') + (s.amber ? ' +' + s.amber + ' Æ' : '') : ''));
      row.append(f);
      imgs.push([s, img]);
    } catch (err) {
      row.append(figure('', s.name + ': ' + err)[0]);
    }
  }
  if (prevSprites) {
    status.innerText = 'Drawing the stacks of ' + {{.Prev}} + '…';
    KFCardartOverlay.configure({sprites: prevSprites});
    for (const [s, img] of imgs) {
      try {
        img.dataset.prev = await draw(s);
      } catch (err) {
        continue;
      }
      img.addEventListener('click', () => {
        const now = img.dataset.now || img.src;
        img.dataset.now = now;
        const flipped = img.classList.toggle('flip');
        img.src = flipped ? img.dataset.prev : now;
      });
    }
  }
  status.innerText = 'Done.';
}
main();
</script>
</body></html>
`))

func copyFile(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, b, 0o644)
}
