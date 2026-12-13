package enhance

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strings"
)

// Item is what sits at one place of the column.
type Item struct {
	Kind  string // Printed, Amber, an icon kind, or Bonus
	House string // the ribbon house of Printed, the badge house of Bonus
}

// Bonus is the kind of a bonus house icon.
const Bonus = "bonus"

// ParseItem reads one place of a references row: printed, amber, an icon
// kind, house:<name>, or none. house is the house of the card.
func ParseItem(at, house string) (Item, bool) {
	switch {
	case at == Printed:
		return Item{Kind: Printed, House: house}, true
	case strings.HasPrefix(at, "house:"):
		return Item{Kind: Bonus, House: HouseSlug(strings.TrimPrefix(at, "house:"))}, true
	case at == Amber || isLightning(at):
		return Item{Kind: at}, true
	}
	return Item{}, false
}

func (it Item) String() string {
	if it.House != "" {
		return it.Kind + ":" + it.House
	}
	return it.Kind
}

// BadgeLayer is the round badge of a house, the bonus house icon.
func BadgeLayer(h string) string { return "badge-" + h }

// Recipe is the layers of the sprite of it at place k, bottom first. The
// plate and gem layers are the ones of place k.
func Recipe(it Item, k int) []string {
	switch it.Kind {
	case Printed:
		return []string{RibbonLayer(it.House, k), GemLayer(k)}
	case Amber:
		return []string{LightningKindLayer(Amber, k), GemLayer(k)}
	case Bonus:
		return []string{LightningLayer(k), BadgeLayer(it.House)}
	}
	return []string{LightningKindLayer(it.Kind, k), IconLayer(it.Kind)}
}

// Layers is the cut layers of a run, by name, each a cell image.
type Layers map[string]*image.NRGBA

// Sprite stacks the layers of it at place k. The plate under an icon kind
// falls back to the plain lightning plate of the place.
func (l Layers) Sprite(it Item, k int) (*image.NRGBA, error) {
	out := image.NewNRGBA(image.Rect(0, 0, cellW, cellH))
	for _, name := range Recipe(it, k) {
		m, ok := l[name]
		if !ok && name == LightningKindLayer(it.Kind, k) {
			m, ok = l[LightningLayer(k)]
		}
		if !ok {
			return nil, fmt.Errorf("%s at place %d: no layer %s", it, k, name)
		}
		over(out, bake(name, m))
	}
	return out, nil
}

// bake applies the fit of the layer called name to its cut image m.
func bake(name string, m *image.NRGBA) *image.NRGBA {
	switch {
	// Stretch only the printed parts: they cover the same parts on the image.
	case strings.HasPrefix(name, "ribbon-") || strings.HasPrefix(name, "gem-"):
		return stretch(m, edgeGrow, edgeGrow+upRightGrow, edgeGrow+upRightGrow, edgeGrow)
	case name == IconLayer("power"):
		// Shrink the power counter: stacked counters overlap at full size.
		return stretch(m, -scale, -scale, -scale, -scale)
	}
	return m
}

// badgeCell scales the opaque box of the badge image b onto the bonus disc
// of a cell.
func badgeCell(b *image.NRGBA) *image.NRGBA {
	box := image.Rectangle{}
	for y := range b.Bounds().Dy() {
		for x := range b.Bounds().Dx() {
			if b.NRGBAAt(x, y).A > 128 {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	o := CellOrigin(1)
	d := int(2 * bonusR * scale)
	x0 := int((bonusCenter.X - bonusR - o.X) * scale)
	y0 := int((bonusCenter.Y - bonusR - o.Y) * scale)
	out := image.NewNRGBA(image.Rect(0, 0, cellW, cellH))
	draw.Draw(
		out,
		image.Rect(x0, y0, x0+d, y0+d),
		resize(b.SubImage(box), d, d),
		image.Point{},
		draw.Src,
	)
	return out
}

// The canvas of a composite: the Master Vault image (300 x 420) at
// canvasScale. Page point (x, y) is canvas ((x+6)*pageToCanvas, y*pageToCanvas).
const (
	canvasScale  = 5
	pageToCanvas = 2
	pageShiftX   = 6
)

// Strip is the part of the canvas that the column covers.
var Strip = image.Rect(0, 200, 440, 1250)

// Compose draws the items at places 1 to n on a Master Vault image and
// returns the canvas. Lower places go first, so each place covers the top
// of the place below, as on a printed card.
func (l Layers) Compose(mv *image.NRGBA, items []Item) (*image.NRGBA, error) {
	canvas := resize(mv, mv.Bounds().Dx()*canvasScale, mv.Bounds().Dy()*canvasScale)
	cw, ch := cellW*pageToCanvas/scale, cellH*pageToCanvas/scale
	for k := len(items); k >= 1; k-- {
		it := items[k-1]
		if it.Kind == "" {
			continue
		}
		s, err := l.Sprite(it, k)
		if err != nil {
			return nil, err
		}
		o := CellOrigin(k)
		x, y := int((o.X+pageShiftX)*pageToCanvas), int(o.Y*pageToCanvas)
		draw.Draw(
			canvas,
			image.Rect(x, y, x+cw, y+ch),
			tone(resize(s, cw, ch)),
			image.Point{},
			draw.Over,
		)
	}
	return canvas, nil
}

// PageOnCanvas draws a page-aligned scan where Compose puts the page.
func PageOnCanvas(page *image.NRGBA, w, h int) *image.NRGBA {
	canvas := filled(w, h, color.NRGBA{40, 40, 40, 255})
	sw, sh := pageW*pageToCanvas, pageH*pageToCanvas
	x := pageShiftX * pageToCanvas
	draw.Draw(canvas, image.Rect(x, 0, x+sw, sh), resize(page, sw, sh), image.Point{}, draw.Src)
	return canvas
}

// tone maps the sprite colors to the darker Master Vault print:
// v' = 16 + 0.857 v.
func tone(m *image.NRGBA) *image.NRGBA {
	for i := 0; i < len(m.Pix); i += 4 {
		for c := range 3 {
			m.Pix[i+c] = uint8(16 + int(m.Pix[i+c])*857/1000)
		}
	}
	return m
}
