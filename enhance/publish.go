package enhance

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gen2brain/webp"
)

// The Master Vault image is 300 x 420. Page point (x, y) is Master Vault
// point ((x+pageShiftX)*mvPerPage, y*mvPerPage).
const mvPerPage = 0.4

// publishScale is the published sprite px a page px: half the cut scale.
const publishScale = scale / 2

// Layout is the manifest of the published layers. The page draws layer
// name of place k at Cell.X, Cell.Y[k-1] on the Master Vault image, at
// Cell.W x Cell.H Master Vault px.
type Layout struct {
	Build  string   `json:"build"`
	MV     Size     `json:"mv"`
	Sprite Size     `json:"sprite"`
	Cell   CellBox  `json:"cell"`
	Badge  BadgeBox `json:"badge"`
	Layers []string `json:"layers"`
}

// Size is a width and a height in px.
type Size struct {
	W int `json:"w"`
	H int `json:"h"`
}

// BadgeBox is the house badge circle of a cell, in Master Vault px from the top
// left of the cell.
type BadgeBox struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	R float64 `json:"r"`
}

// CellBox is the box of the cell of each place in Master Vault px.
type CellBox struct {
	X float64   `json:"x"`
	Y []float64 `json:"y"`
	W float64   `json:"w"`
	H float64   `json:"h"`
}

// published reports whether a layer is one that a recipe can name.
func published(name string) bool {
	for _, p := range []string{"ribbon-", "gem-", "lightning-", "badge-", "icon-"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// Publish writes the layers of the run as WebP files to dir/layers, with
// their fit and the Master Vault tone baked in, and the layout to
// dir/layout.json.
func (r *Run) Publish(dir string) (Layout, error) {
	l, err := r.LoadLayers()
	if err != nil {
		return Layout{}, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "layers"), 0o755); err != nil {
		return Layout{}, err
	}
	out := Layout{
		MV:     Size{300, 420},
		Sprite: Size{cellPW * publishScale, cellPH * publishScale},
		Cell: CellBox{
			X: (cellX0 + pageShiftX) * mvPerPage,
			W: cellPW * mvPerPage,
			H: cellPH * mvPerPage,
		},
		Badge: BadgeBox{
			X: (bonusCenter.X - CellOrigin(1).X) * mvPerPage,
			Y: (bonusCenter.Y - CellOrigin(1).Y) * mvPerPage,
			R: bonusR * mvPerPage,
		},
	}
	for k := 1; k <= Places; k++ {
		out.Cell.Y = append(out.Cell.Y, CellOrigin(k).Y*mvPerPage)
	}
	for name := range l {
		if published(name) {
			out.Layers = append(out.Layers, name)
		}
	}
	slices.Sort(out.Layers)
	shifts, err := r.fitGemShift(l)
	if err != nil {
		return Layout{}, err
	}
	r.Log.Info("gem shift", "shifts", shifts)
	for k, s := range shifts {
		if g, ok := l[GemLayer(k+1)]; ok {
			l[GemLayer(k+1)] = shiftLayer(g, s)
		}
	}
	t, err := r.fitTone(l)
	if err != nil {
		return Layout{}, err
	}
	r.Log.Info("tone", "gem", t.gem, "ribbon", t.ribbon, "houses", len(t.house))
	sum := sha256.New()
	for _, name := range out.Layers {
		m := t.toneLayer(name, resize(bake(name, l[name]), out.Sprite.W, out.Sprite.H))
		var buf bytes.Buffer
		err := webp.Encode(&buf, m, webp.Options{Quality: 90, Method: 6, Exact: true})
		if err != nil {
			return Layout{}, err
		}
		sum.Write(buf.Bytes())
		if err := os.WriteFile(
			filepath.Join(dir, "layers", name+".webp"),
			buf.Bytes(),
			0o644,
		); err != nil {
			return Layout{}, err
		}
	}
	out.Build = hex.EncodeToString(sum.Sum(nil))[:12]
	return out, writeJSON(filepath.Join(dir, "layout.json"), out)
}
