package enhance

import (
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"strings"
)

// GemLayer is the layer of the Æmber gem of place k.
func GemLayer(k int) string { return fmt.Sprintf("gem-%d", k) }

// LightningLayer is the layer of the lightning plate of place k.
func LightningLayer(k int) string { return fmt.Sprintf("lightning-%d", k) }

// RibbonLayer is the layer of the ribbon of house h at place k.
func RibbonLayer(h string, k int) string { return fmt.Sprintf("ribbon-%s-%d", h, k) }

// IconLayer is the layer of an icon kind, the same at every place.
func IconLayer(kind string) string { return "icon-" + kind }

// The disc of a house badge, in page px at place 1.
var (
	bonusCenter = Pt{88.5, 206.5}
	bonusR      = 34.5
)

// planner builds the sheets of a run from a source.
type planner struct {
	src   *Source
	pages map[string]*image.NRGBA
}

func (p *planner) page(r Ref) (*image.NRGBA, error) {
	if m, ok := p.pages[r.Page]; ok {
		return m, nil
	}
	m, err := loadImage(filepath.Join(p.src.RefDir, r.Page))
	if err != nil {
		return nil, err
	}
	p.pages[r.Page] = m
	return m, nil
}

// crop is the cell of place k of a reference page.
func (p *planner) crop(r Ref, k int) (*image.NRGBA, error) {
	m, err := p.page(r)
	if err != nil {
		return nil, err
	}
	return CropCell(m, k), nil
}

// Plan returns the sheets for the houses (all when empty).
func Plan(src *Source, houses []string) ([]*Sheet, error) {
	p := &planner{src: src, pages: map[string]*image.NRGBA{}}
	var sheets []*Sheet
	for _, f := range []func() (*Sheet, error){p.gems, p.lightning, p.icons} {
		s, err := f()
		if err != nil {
			return nil, err
		}
		sheets = append(sheets, s)
	}
	if len(houses) == 0 {
		for _, h := range src.Houses {
			houses = append(houses, h.Slug)
		}
	}
	for i := 0; i < len(houses); i += sheetCols * sheetRows {
		s, err := p.badges(
			houses[i:min(len(houses), i+sheetCols*sheetRows)],
			i/(sheetCols*sheetRows)+1,
		)
		if err != nil {
			return nil, err
		}
		sheets = append(sheets, s)
	}
	for _, h := range houses {
		s, err := p.ribbons(h)
		if err != nil {
			return nil, err
		}
		sheets = append(sheets, s)
	}
	return sheets, nil
}

// gems: the Æmber gem of each place, from the gem reference, on the key
// outside the gem cut.
func (p *planner) gems() (*Sheet, error) {
	r, ok := p.src.RefWithRole("gem")
	if !ok {
		return nil, fmt.Errorf("refs.tsv: no reference with the gem role")
	}
	s := &Sheet{Name: "gems", Brief: briefGems}
	for k := 1; k <= Places; k++ {
		c, err := p.crop(r, k)
		if err != nil {
			return nil, err
		}
		m := p.src.Gem[k].Mask(k)
		s.Cells = append(s.Cells, Cell{
			Layer: GemLayer(k), Place: k, Input: onKey(c, m), Mask: m, Keyed: true,
			Note: fmt.Sprintf("%s gem %d", r.Card, k),
		})
	}
	return s, nil
}

// isLightning reports whether a place holds an icon on the lightning plate.
func isLightning(at string) bool {
	return at == Amber || slices.Contains(IconKinds, at)
}

// lightning: the lightning plate of each place, from scans with a
// lightning icon at that place, on the key outside the plate cut.
func (p *planner) lightning() (*Sheet, error) {
	s := &Sheet{Name: "lightning", Brief: briefLightning}
	for k := 1; k <= Places; k++ {
		var refs []Ref
		for _, r := range p.src.Refs {
			if isLightning(r.At[k-1]) {
				refs = append(refs, r)
			}
		}
		if len(refs) == 0 {
			return nil, fmt.Errorf("no lightning plate reference at place %d", k)
		}
		m := p.src.Plate[k].Mask(k)
		c, err := p.crop(refs[0], k)
		if err != nil {
			return nil, err
		}
		cell := Cell{
			Layer: LightningLayer(k), Place: k, Input: onKey(c, m), Mask: m, Keyed: true,
			Note: fmt.Sprintf("%s (%s at %d)", refs[0].Card, refs[0].At[k-1], k),
		}
		if len(refs) > 1 {
			a, err := p.crop(refs[1], k)
			if err != nil {
				return nil, err
			}
			cell.Alt = onKey(a, m)
			cell.Note += fmt.Sprintf("; also %s (%s)", refs[1].Card, refs[1].At[k-1])
		}
		s.Cells = append(s.Cells, cell)
	}
	return s, nil
}

// iconRefs returns the references of an icon, top place first, with the
// place of each.
func (p *planner) iconRefs(kind string) ([]Ref, []int) {
	var refs []Ref
	var at []int
	for k := 1; k <= Places; k++ {
		for _, r := range p.src.Refs {
			v := r.At[k-1]
			if v == kind {
				refs = append(refs, r)
				at = append(at, k)
			}
		}
	}
	return refs, at
}

// icons: the art of each icon kind, from the scan at
// the top place. The cell is the same at every place, so a scan at any
// place serves.
func (p *planner) icons() (*Sheet, error) {
	s := &Sheet{Name: "icons", Brief: briefIcons}
	for _, kind := range IconKinds {
		refs, at := p.iconRefs(kind)
		if len(refs) == 0 {
			return nil, fmt.Errorf("no reference of the %s icon", kind)
		}
		c, err := p.crop(refs[0], at[0])
		if err != nil {
			return nil, err
		}
		cell := Cell{
			Layer: IconLayer(kind),
			Place: at[0],
			Input: c,
			Note:  fmt.Sprintf("%s at %d", refs[0].Card, at[0]),
		}
		if len(refs) > 1 {
			if cell.Alt, err = p.crop(refs[1], at[1]); err != nil {
				return nil, err
			}
			cell.Note += fmt.Sprintf("; also %s at %d", refs[1].Card, at[1])
		}
		s.Cells = append(s.Cells, cell)
	}
	return s, nil
}

// ribbons: the five ribbons of one house. A place with a scan of a printed
// Æmber of the house uses it; another place uses the shape reference
// recolored to the house.
func (p *planner) ribbons(slug string) (*Sheet, error) {
	h, ok := p.src.House(slug)
	if !ok {
		return nil, fmt.Errorf("house %q is not in houses.tsv", slug)
	}
	shape, ok := p.src.RefWithRole("shape")
	if !ok {
		return nil, fmt.Errorf("refs.tsv: no reference with the shape role")
	}
	sh, ok := p.src.House(shape.House)
	if !ok {
		return nil, fmt.Errorf("shape house %q is not in houses.tsv", shape.House)
	}
	s := &Sheet{Name: "ribbon-" + slug, Brief: briefRibbons(h)}
	for k := 1; k <= Places; k++ {
		plate, gem := p.src.Plate[k].Mask(k), p.src.Gem[k].Mask(k)
		var own []Ref
		for _, r := range p.src.RefsAt(k, Printed) {
			if r.House == slug {
				own = append(own, r)
			}
		}
		cell := Cell{Layer: RibbonLayer(slug, k), Place: k, Mask: plate, Keyed: !greenish(h.Color)}
		switch {
		case len(own) > 0:
			c, err := p.crop(own[0], k)
			if err != nil {
				return nil, err
			}
			cell.Input, cell.Note = c, own[0].Card
		default:
			c, err := p.crop(shape, k)
			if err != nil {
				return nil, err
			}
			cell.Input = tint(c, minus(plate, gem), sh.Color, h.Color)
			cell.Note = shape.Card + " recolored"
		}
		cell.Input = onKey(cell.Input, union(plate, gem))
		if len(own) > 1 {
			a, err := p.crop(own[1], k)
			if err != nil {
				return nil, err
			}
			cell.Alt = onKey(a, union(plate, gem))
			cell.Note += "; also " + own[1].Card
		}
		s.Cells = append(s.Cells, cell)
	}
	return s, nil
}

func union(a, b *image.Alpha) *image.Alpha {
	out := image.NewAlpha(a.Bounds())
	for i := range out.Pix {
		out.Pix[i] = max(a.Pix[i], b.Pix[i])
	}
	return out
}

func minus(a, b *image.Alpha) *image.Alpha {
	out := image.NewAlpha(a.Bounds())
	for i := range out.Pix {
		out.Pix[i] = uint8(int(a.Pix[i]) * (255 - int(b.Pix[i])) / 255)
	}
	return out
}

// badges: the round badge of each house, from the badge image on the bonus
// disc, with a scan of the bonus icon of the house as the other reference.
func (p *planner) badges(houses []string, n int) (*Sheet, error) {
	s := &Sheet{Name: fmt.Sprintf("badges-%d", n), Brief: briefBadges}
	disc := Disc(bonusCenter, bonusR+1)
	for _, slug := range houses {
		b, err := loadImage(filepath.Join(p.src.BadgeDir, slug+".png"))
		if err != nil {
			return nil, err
		}
		in := filled(cellW, cellH, Key)
		over(in, badgeCell(b))
		cell := Cell{
			Layer: BadgeLayer(slug), Place: 1, Input: in, Mask: disc, Note: slug + ".png",
			Keyed: true,
		}
		for k := 1; k <= Places && cell.Alt == nil; k++ {
			for _, r := range p.src.Refs {
				if v := r.At[k-1]; strings.HasPrefix(v, "house:") &&
					HouseSlug(strings.TrimPrefix(v, "house:")) == slug {
					c, err := p.crop(r, k)
					if err != nil {
						return nil, err
					}
					cell.Alt = onKey(c, disc)
					cell.Note += fmt.Sprintf("; also %s at %d", r.Card, k)
					break
				}
			}
		}
		s.Cells = append(s.Cells, cell)
	}
	return s, nil
}
