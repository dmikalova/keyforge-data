package enhance

import (
	"fmt"
	"image"
	"math"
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

// LightningKindLayer is the lightning plate of place k under an icon kind,
// with the rim that the plate has around the outline of that icon.
func LightningKindLayer(
	kind string,
	k int,
) string {
	return fmt.Sprintf("lightning-%s-%d", kind, k)
}

// IconLayer is the layer of an icon kind, the same at every place.
func IconLayer(kind string) string { return "icon-" + kind }

// The disc of a house badge, in page px at place 1.
var (
	bonusCenter = Pt{88.5, 206.5}
	bonusR      = 34.5
)

// Options choose what Plan builds on.
type Options struct {
	Houses []string // the ribbon houses; empty: all
	// Prior is the layers of an earlier run. Its gem, icon and badge layers
	// snap the reference crops to the cuts, and its ribbons of Master are
	// the model that the other houses recolor.
	Prior  Layers
	Master string
}

// planner builds the sheets of a run from a source.
type planner struct {
	src   *Source
	pages map[string]*image.NRGBA
	Options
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

// crop is the cell of place k of a reference page, snapped to the cuts.
func (p *planner) crop(r Ref, k int) (*image.NRGBA, error) {
	m, err := p.page(r)
	if err != nil {
		return nil, err
	}
	d := p.snap(m, r, k)
	return cropCellAt(m, k, d.X, d.Y), nil
}

// snapRange is how far snap looks, in cell px each way.
const snapRange = 16

// snap finds the shift (cell px) that best lines up the item of r at place
// k with its clean layer of the prior run, which sits on the cuts. With no
// such layer it returns no shift.
func (p *planner) snap(page *image.NRGBA, r Ref, k int) Pt {
	var name string
	switch at := r.At[k-1]; {
	case at == Printed || at == Amber:
		name = GemLayer(k)
	case slices.Contains(IconKinds, at):
		name = IconLayer(at)
	case strings.HasPrefix(at, "house:"):
		name = BadgeLayer(HouseSlug(strings.TrimPrefix(at, "house:")))
	}
	t, ok := p.Prior[name]
	if name == "" || !ok {
		return Pt{}
	}
	type sample struct {
		u, v int
		l    float64
	}
	var pts []sample
	for v := 0; v < cellH; v += 3 {
		for u := 0; u < cellW; u += 3 {
			if c := t.NRGBAAt(u, v); c.A > 200 {
				pts = append(pts, sample{u, v, lum(float64(c.R), float64(c.G), float64(c.B))})
			}
		}
	}
	if len(pts) < 100 {
		return Pt{}
	}
	sx := float64(page.Bounds().Dx()) / pageW
	sy := float64(page.Bounds().Dy()) / pageH
	score := func(dx, dy float64) float64 {
		var a, b, ab, aa, bb float64
		for _, s := range pts {
			q := pagePoint(k, s.u, s.v)
			c := bilinear(page, (q.X+dx/scale)*sx, (q.Y+dy/scale)*sy)
			l := lum(c[0], c[1], c[2])
			a += s.l
			b += l
			ab += s.l * l
			aa += s.l * s.l
			bb += l * l
		}
		n := float64(len(pts))
		va, vb := aa-a*a/n, bb-b*b/n
		if va <= 0 || vb <= 0 {
			return -1
		}
		return (ab - a*b/n) / math.Sqrt(va*vb)
	}
	best, bs := Pt{}, score(0, 0)
	look := func(c Pt, r, step float64) {
		for dy := -r; dy <= r; dy += step {
			for dx := -r; dx <= r; dx += step {
				if s := score(c.X+dx, c.Y+dy); s > bs {
					best, bs = Pt{c.X + dx, c.Y + dy}, s
				}
			}
		}
	}
	look(Pt{}, snapRange, 2)
	look(best, 1, 1)
	return best
}

// hidden is the part of the cell of place k that the place above covers on
// a card: its plate and its gem or icon.
func (p *planner) hidden(k int) *image.Alpha {
	if k == 1 {
		return image.NewAlpha(image.Rect(0, 0, cellW, cellH))
	}
	return union(p.src.Plate[k-1].Mask(k), p.src.Gem[k-1].Mask(k))
}

// markHidden paints Hide where the part under mask is covered by the place
// above, so that Gemini continues the part under it.
func (p *planner) markHidden(in *image.NRGBA, mask *image.Alpha, k int) *image.NRGBA {
	h := p.hidden(k)
	for j := range cellH {
		for i := range cellW {
			if h.AlphaAt(i, j).A > 127 && mask.AlphaAt(i, j).A > 127 {
				in.SetNRGBA(i, j, Hide)
			}
		}
	}
	return in
}

// part puts a crop on the key outside mask and marks its hidden part.
func (p *planner) part(c *image.NRGBA, mask *image.Alpha, k int) *image.NRGBA {
	return p.markHidden(onKey(c, mask), mask, k)
}

// context is the whole column of the reference page that scores best, for
// the spare cell of a sheet.
func (p *planner) context(score func(Ref) int) (*image.NRGBA, string, error) {
	var best Ref
	n := 0
	for _, r := range p.src.Refs {
		if s := score(r); s > n {
			best, n = r, s
		}
	}
	if n == 0 {
		return nil, "", nil
	}
	m, err := p.page(best)
	if err != nil {
		return nil, "", err
	}
	return columnCell(m), best.Card, nil
}

// Plan returns the sheets of a run.
func Plan(src *Source, o Options) ([]*Sheet, error) {
	if o.Master == "" {
		o.Master = src.Master
	}
	p := &planner{src: src, pages: map[string]*image.NRGBA{}, Options: o}
	var sheets []*Sheet
	for _, f := range []func() (*Sheet, error){p.gems, p.lightning, p.icons} {
		s, err := f()
		if err != nil {
			return nil, err
		}
		sheets = append(sheets, s)
	}
	for _, kind := range append([]string{Amber}, IconKinds...) {
		s, err := p.lightningKind(kind)
		if err != nil {
			return nil, err
		}
		sheets = append(sheets, s)
	}
	houses := o.Houses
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

// plateCells makes the lightning plate cell of each place from the refs
// that match at that place, the first as the input and the second as the
// other reference. A later matcher serves a place that no earlier one does.
func (p *planner) plateCells(
	layer func(k int) string,
	match ...func(at string) bool,
) ([]Cell, error) {
	var cells []Cell
	for k := 1; k <= Places; k++ {
		var refs []Ref
		for _, m := range match {
			for _, r := range p.src.Refs {
				if m(r.At[k-1]) {
					refs = append(refs, r)
				}
			}
			if len(refs) > 0 {
				break
			}
		}
		if len(refs) == 0 {
			return nil, fmt.Errorf("%s: no reference at place %d", layer(k), k)
		}
		m := p.src.Plate[k].Mask(k)
		c, err := p.crop(refs[0], k)
		if err != nil {
			return nil, err
		}
		cell := Cell{
			Layer: layer(k), Place: k, Input: p.part(c, m, k), Mask: m, Keyed: true,
			Note: fmt.Sprintf("%s (%s at %d)", refs[0].Card, refs[0].At[k-1], k),
		}
		if len(refs) > 1 {
			a, err := p.crop(refs[1], k)
			if err != nil {
				return nil, err
			}
			cell.Alt = p.part(a, m, k)
			cell.Note += fmt.Sprintf("; also %s (%s)", refs[1].Card, refs[1].At[k-1])
		}
		cells = append(cells, cell)
	}
	return cells, nil
}

// lightning: the lightning plate of each place, with no icon, from scans
// with a lightning icon at that place.
func (p *planner) lightning() (*Sheet, error) {
	cells, err := p.plateCells(LightningLayer, isLightning)
	if err != nil {
		return nil, err
	}
	return &Sheet{Name: "lightning", Brief: briefLightning, Cells: cells}, nil
}

// lightningKind: the lightning plate of each place under one icon kind,
// from scans with that icon at that place, else any lightning icon.
func (p *planner) lightningKind(kind string) (*Sheet, error) {
	layer := func(k int) string { return LightningKindLayer(kind, k) }
	cells, err := p.plateCells(layer, func(at string) bool { return at == kind }, isLightning)
	if err != nil {
		return nil, err
	}
	s := &Sheet{Name: "lightning-" + kind, Brief: briefLightningKind(kind), Cells: cells}
	s.Context, s.ContextNote, err = p.context(func(r Ref) int { return count(r.At, kind) })
	return s, err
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

// ribbons: the five ribbons of one house. With prior ribbons of the master
// house, another house recolors them; else a place with a reference of a
// printed Æmber of the house uses it, and another place uses the shape
// reference recolored.
func (p *planner) ribbons(slug string) (*Sheet, error) {
	h, ok := p.src.House(slug)
	if !ok {
		return nil, fmt.Errorf("house %q is not in houses.tsv", slug)
	}
	var s *Sheet
	var err error
	if mh, ok := p.src.House(p.Master); ok && slug != p.Master && p.hasRibbons(p.Master) {
		s, err = p.recolor(h, mh)
	} else {
		s, err = p.scanRibbons(h)
	}
	if err != nil {
		return nil, err
	}
	s.Context, s.ContextNote, err = p.context(func(r Ref) int {
		if r.House != slug {
			return 0
		}
		return count(r.At, Printed)
	})
	if s.Context == nil && err == nil {
		s.Context, s.ContextNote, err = p.context(func(r Ref) int {
			if slices.Contains(r.Roles, "shape") {
				return 1
			}
			return 0
		})
	}
	return s, err
}

// scanRibbons: the ribbons of house h from its own references, else from
// the shape reference recolored.
func (p *planner) scanRibbons(h House) (*Sheet, error) {
	shape, ok := p.src.RefWithRole("shape")
	if !ok {
		return nil, fmt.Errorf("refs.tsv: no reference with the shape role")
	}
	sh, ok := p.src.House(shape.House)
	if !ok {
		return nil, fmt.Errorf("shape house %q is not in houses.tsv", shape.House)
	}
	s := &Sheet{Name: "ribbon-" + h.Slug, Brief: briefRibbons(h)}
	for k := 1; k <= Places; k++ {
		plate, gem := p.src.Plate[k].Mask(k), p.src.Gem[k].Mask(k)
		var own []Ref
		for _, r := range p.src.RefsAt(k, Printed) {
			if r.House == h.Slug {
				own = append(own, r)
			}
		}
		cell := Cell{
			Layer: RibbonLayer(h.Slug, k),
			Place: k,
			Mask:  plate,
			Keyed: !greenish(h.Color),
		}
		src, note := shape, shape.Card+" recolored"
		if len(own) > 0 {
			src, note = own[0], own[0].Card
		}
		c, err := p.crop(src, k)
		if err != nil {
			return nil, err
		}
		if len(own) == 0 {
			c = tint(c, minus(plate, gem), sh.Color, h.Color)
		}
		cell.Input, cell.Note = p.part(c, union(plate, gem), k), note
		if len(own) > 1 {
			a, err := p.crop(own[1], k)
			if err != nil {
				return nil, err
			}
			cell.Alt = p.part(a, union(plate, gem), k)
			cell.Note += "; also " + own[1].Card
		}
		s.Cells = append(s.Cells, cell)
	}
	return s, nil
}

func (p *planner) hasRibbons(slug string) bool {
	for k := 1; k <= Places; k++ {
		if _, ok := p.Prior[RibbonLayer(slug, k)]; !ok {
			return false
		}
	}
	return true
}

// recolor: the prior ribbons of the master house, recolored to house h, on
// the prior gems, with the printed Æmber of h at the same place as the
// other reference.
func (p *planner) recolor(h, master House) (*Sheet, error) {
	s := &Sheet{Name: "ribbon-" + h.Slug, Brief: briefRecolor(h, master)}
	for k := 1; k <= Places; k++ {
		plate, gem := p.src.Plate[k].Mask(k), p.src.Gem[k].Mask(k)
		in := filled(cellW, cellH, Key)
		over(
			in,
			tint(p.Prior[RibbonLayer(master.Slug, k)], minus(plate, gem), master.Color, h.Color),
		)
		if g, ok := p.Prior[GemLayer(k)]; ok {
			over(in, g)
		}
		cell := Cell{
			Layer: RibbonLayer(h.Slug, k), Place: k, Mask: plate, Keyed: !greenish(h.Color),
			Input: p.markHidden(in, union(plate, gem), k),
			Note:  fmt.Sprintf("%s ribbon %d recolored", master.Name, k),
		}
		for _, r := range p.src.RefsAt(k, Printed) {
			if r.House == h.Slug {
				a, err := p.crop(r, k)
				if err != nil {
					return nil, err
				}
				cell.Alt = p.part(a, union(plate, gem), k)
				cell.Note += "; truth " + r.Card
				break
			}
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
