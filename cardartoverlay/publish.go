package cardartoverlay

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"image"
	"maps"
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
	// Logo is the box of the logo and plate layers, or nil if the run has none.
	Logo *Box `json:"logo,omitempty"`
	// Banners are the banner clips of the logo houses: on an artifact or an
	// upgrade the plain plate shows inside, in Master Vault px of the logo box.
	Banners map[string]Poly `json:"banners,omitempty"`
	// Cuts are the logo swap cuts: art-<type> is the art window, plate-<type>
	// the plate area, logo-<house> the old logo area to delete, in Master
	// Vault px of the logo box.
	Cuts map[string]Poly `json:"cuts,omitempty"`
	// Maverick is the box of the creature maverick plate layer, or nil if
	// the run has none. Mavericks has it too, for older pages.
	Maverick *Box `json:"maverick,omitempty"`
	// Mavericks are the boxes of the maverick marker layers, by plate
	// variant.
	Mavericks map[string]*Box `json:"mavericks,omitempty"`
	Layers    []string        `json:"layers"`
}

// MaverickLayer is the maverick marker layer of plate variant v.
func MaverickLayer(v string) string {
	if v == "creature" {
		return "maverick"
	}
	return "maverick-" + v
}

// MaverickBoxes are the boxes of the maverick marker layers on a Master
// Vault image, by plate variant: the plate in the top right corner of a
// creature, the marker under the right end of the title banner of an
// artifact (with room for its long tail and its bottom tip), and the marker where the text box of an upgrade meets the art.
var MaverickBoxes = map[string]image.Rectangle{
	"creature": image.Rect(204, 0, 300, 96),
	"artifact": image.Rect(194, 24, 300, 130),
	"upgrade":  image.Rect(224, 164, 300, 240),
}

// Box is a box in Master Vault px.
type Box struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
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
			socket := socketMask(g)
			for name, p := range l {
				if socketLayer(name, k+1) {
					l[name] = fillSocket(p, socket)
				}
			}
			l[GemLayer(k+1)] = shiftLayer(g, s)
		}
	}
	t, err := r.fitTone(l)
	if err != nil {
		return Layout{}, err
	}
	r.Log.Info("tone", "gem", t.gem, "gemAt", t.gemAt, "ribbon", t.ribbon, "houses", len(t.house))
	sum := sha256.New()
	for _, name := range out.Layers {
		m := t.toneLayer(name, resize(bake(name, l[name]), out.Sprite.W, out.Sprite.H))
		if err := writeLayer(dir, name, m, sum); err != nil {
			return Layout{}, err
		}
	}
	logos, err := r.logoAndPlateLayers(dir)
	if err != nil {
		return Layout{}, err
	}
	if len(logos) > 0 {
		out.Logo = boxOf(LogoBox)
		out.Banners = r.Src.Banners
		out.Cuts = r.Src.Cuts
		out.Mavericks = maverickBoxes(logos)
		out.Maverick = out.Mavericks["creature"]
	}
	for _, name := range slices.Sorted(maps.Keys(logos)) {
		if err := writeLayer(dir, name, logos[name], sum); err != nil {
			return Layout{}, err
		}
		out.Layers = append(out.Layers, name)
	}
	out.Build = hex.EncodeToString(sum.Sum(nil))[:12]
	return out, writeJSON(filepath.Join(dir, "layout.json"), out)
}

// logoAndPlateLayers are the logo layers, with Logos, and the plate layers
// of each house, with Plates. It writes the plate report to dir/plates.json.
func (r *Run) logoAndPlateLayers(dir string) (map[string]*image.NRGBA, error) {
	if !r.Logos {
		return nil, nil
	}
	logos, err := r.logoLayers()
	if err != nil || len(logos) == 0 {
		return logos, err
	}
	for v, path := range r.Src.Mavericks {
		m, err := loadImage(path)
		if err != nil {
			return nil, err
		}
		b := MaverickBoxes[v]
		logos[MaverickLayer(v)] = resize(m, b.Dx()*logoScale, b.Dy()*logoScale)
	}
	if r.Plates == "" {
		return logos, nil
	}
	greys, err := PlateGreys(r.Plates)
	if err != nil {
		return nil, err
	}
	plates, report, err := r.plateLayers(greys, logos)
	if err != nil {
		return nil, err
	}
	maps.Copy(logos, plates)
	borders, err := r.borderLayers(greys)
	if err != nil {
		return nil, err
	}
	maps.Copy(logos, borders)
	maps.Copy(logos, r.swapLayers(logos, greys))
	return logos, writeJSON(filepath.Join(dir, "plates.json"), report)
}

// maverickBoxes are the boxes of the maverick marker layers in logos.
func maverickBoxes(logos map[string]*image.NRGBA) map[string]*Box {
	out := map[string]*Box{}
	for v, b := range MaverickBoxes {
		if _, ok := logos[MaverickLayer(v)]; ok {
			out[v] = boxOf(b)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// boxOf is the rectangle as a layout box.
func boxOf(b image.Rectangle) *Box {
	return &Box{float64(b.Min.X), float64(b.Min.Y), float64(b.Dx()), float64(b.Dy())}
}

// writeLayer writes the layer as dir/layers/name.webp and adds it to sum.
// A swap mask is lossless: its channels are class bits. The swap layers
// take the faster method 4: there are hundreds, and method 6 makes them no
// smaller.
func writeLayer(dir, name string, m *image.NRGBA, sum hash.Hash) error {
	var buf bytes.Buffer
	o := webp.Options{Quality: 90, Method: 6, Exact: true}
	if strings.HasPrefix(name, "swap") {
		o.Method = 4
	}
	if strings.HasPrefix(name, "swapmask-") {
		o.Lossless = true
	}
	if err := webp.Encode(&buf, m, o); err != nil {
		return err
	}
	sum.Write(buf.Bytes())
	return os.WriteFile(filepath.Join(dir, "layers", name+".webp"), buf.Bytes(), 0o644)
}
