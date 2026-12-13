package enhance

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// placeColor is a color that marks place k on a test page.
func placeColor(k int) color.NRGBA {
	return color.NRGBA{uint8(40 * k), uint8(200 - 30*k), uint8(20 + 45*k), 255}
}

// testPage paints each row with the color of the place whose cell center is
// nearest, so a cell cut from place k has the color of k at its center.
func testPage() *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, pageW, pageH))
	for y := range pageH {
		best, d := 1, math.Inf(1)
		for k := 1; k <= Places; k++ {
			c := float64(cellY0+Offs[k]) + cellPH/2.0
			if e := math.Abs(float64(y) + 0.5 - c); e < d {
				best, d = k, e
			}
		}
		for x := range pageW {
			m.SetNRGBA(x, y, placeColor(best))
		}
	}
	return m
}

// box is a square cut at the center of the cell of place k.
func box(k int) Poly {
	o := CellOrigin(k)
	cx, cy := o.X+cellPW/2.0, o.Y+cellPH/2.0
	return Poly{{cx - 10, cy - 10}, {cx + 10, cy - 10}, {cx + 10, cy + 10}, {cx - 10, cy + 10}}
}

func testSource(t *testing.T) *Source {
	t.Helper()
	dir := t.TempDir()
	if err := savePNG(filepath.Join(dir, "page.png"), testPage()); err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"keyraken", "dis"} {
		if err := savePNG(filepath.Join(dir, h+".png"), filled(20, 20, placeColor(1))); err != nil {
			t.Fatal(err)
		}
	}
	s := &Source{
		Houses: []House{
			{Slug: "keyraken", Name: "Keyraken", Color: color.NRGBA{187, 128, 50, 255}},
			{Slug: "dis", Name: "Dis", Color: color.NRGBA{211, 67, 106, 255}},
		},
		Refs: []Ref{
			{
				Page:  "page.png",
				Card:  "Shape",
				House: "keyraken",
				At:    []string{Printed, Printed, Printed, Printed, Printed},
				Roles: []string{"gem", "shape"},
			},
			{
				Page:  "page.png",
				Card:  "Bolts",
				House: "dis",
				At:    []string{"house:logos", "capture", "damage", "draw", "discard"},
			},
			{
				Page:  "page.png",
				Card:  "More",
				House: "dis",
				At:    []string{Amber, "power", Printed, "draw", Amber},
			},
		},
		RefDir:   dir,
		BadgeDir: dir,
	}
	for k := 1; k <= Places; k++ {
		s.Gem[k], s.Plate[k] = box(k), box(k)
	}
	return s
}

func center(m *image.NRGBA) color.NRGBA { return m.NRGBAAt(cellW/2, cellH/2) }

// TestPlanPlaces checks that every plate and gem cell is cut from the
// window of its own place.
func TestPlanPlaces(t *testing.T) {
	sheets, err := Plan(testSource(t), Options{Houses: []string{"keyraken", "dis"}})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, s := range sheets {
		if len(s.Cells) > sheetCols*sheetRows {
			t.Errorf("%s: %d cells", s.Name, len(s.Cells))
		}
		for _, c := range s.Cells {
			if strings.HasPrefix(c.Layer, "icon-") || strings.HasPrefix(c.Layer, "badge-") {
				continue
			}
			if !strings.HasSuffix(c.Layer, fmt.Sprintf("-%d", c.Place)) {
				t.Errorf("%s: layer %s in the cell of place %d", s.Name, c.Layer, c.Place)
			}
			got := center(c.Input)
			if strings.HasPrefix(c.Layer, "ribbon-dis") && c.Place != 3 {
				continue // recolored from the shape card
			}
			if want := placeColor(c.Place); got != want {
				t.Errorf(
					"%s %s: center %v, want the color of place %d %v",
					s.Name,
					c.Layer,
					got,
					c.Place,
					want,
				)
			}
			n++
		}
	}
	// gems, lightning, the four rim kinds, ribbon-keyraken, ribbon-dis at 3.
	if n != 5+5+4*5+5+1 {
		t.Errorf("checked %d cells", n)
	}
}

// TestRecipePlaces checks that every sprite at place k stacks the plate and
// gem layers of place k, and that icon layers carry no place.
func TestRecipePlaces(t *testing.T) {
	items := []Item{{Kind: Printed, House: "dis"}, {Kind: Amber}, {Kind: Bonus, House: "logos"}}
	for _, kind := range IconKinds {
		items = append(items, Item{Kind: kind})
	}
	for k := 1; k <= Places; k++ {
		for _, it := range items {
			layers := Recipe(it, k)
			if !strings.HasSuffix(layers[0], fmt.Sprintf("-%d", k)) {
				t.Errorf("%s at %d: plate %s", it, k, layers[0])
			}
			for _, l := range layers[1:] {
				if strings.HasPrefix(l, "gem-") && l != GemLayer(k) {
					t.Errorf("%s at %d: gem %s", it, k, l)
				}
			}
		}
	}
}

func TestParseItem(t *testing.T) {
	for _, tc := range []struct {
		at, house string
		want      Item
		ok        bool
	}{
		{Printed, "dis", Item{Kind: Printed, House: "dis"}, true},
		{"house:star alliance", "dis", Item{Kind: Bonus, House: "staralliance"}, true},
		{"house:elders", "dis", Item{Kind: Bonus, House: "mars"}, true},
		{"damage", "dis", Item{Kind: "damage"}, true},
		{None, "dis", Item{}, false},
	} {
		got, ok := ParseItem(tc.at, tc.house)
		if got != tc.want || ok != tc.ok {
			t.Errorf("ParseItem(%q) = %v %v, want %v %v", tc.at, got, ok, tc.want, tc.ok)
		}
	}
}

// TestRegister checks that a cell drawn shifted and scaled in a sheet is
// found again.
func TestRegister(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	ref := filled(cellW, cellH, Key)
	for range 40 {
		x, y, r := rng.IntN(cellW), rng.IntN(cellH), 10+rng.IntN(40)
		c := color.NRGBA{uint8(rng.IntN(256)), uint8(rng.IntN(120)), uint8(rng.IntN(256)), 255}
		for j := max(0, y-r); j < min(cellH, y+r); j++ {
			for i := max(0, x-r); i < min(cellW, x+r); i++ {
				ref.SetNRGBA(i, j, c)
			}
		}
	}
	const x0, y0, dx, dy, sc = 100.0, 80.0, 7.0, -5.0, 1.02
	out := filled(sheetW, sheetH, Key)
	for j := range sheetH {
		for i := range sheetW {
			u := (float64(i) + 0.5 - (x0 + dx)) / sc
			v := (float64(j) + 0.5 - (y0 + dy)) / sc
			if u >= 0 && v >= 0 && u < cellW && v < cellH {
				out.SetNRGBA(i, j, ref.NRGBAAt(int(u), int(v)))
			}
		}
	}
	f := register(out, ref, x0, y0)
	if math.Abs(f.X-(x0+dx)) > 1.5 || math.Abs(f.Y-(y0+dy)) > 1.5 || math.Abs(f.S-sc) > 0.011 {
		t.Errorf("fit %+v, want x %v y %v s %v", f, x0+dx, y0+dy, sc)
	}
}

func TestKeyed(t *testing.T) {
	m := filled(2, 1, Key)
	m.SetNRGBA(1, 0, color.NRGBA{200, 40, 40, 255})
	k := keyed(m)
	if a := k.NRGBAAt(0, 0).A; a != 0 {
		t.Errorf("key alpha %d", a)
	}
	if a := k.NRGBAAt(1, 0).A; a != 255 {
		t.Errorf("red alpha %d", a)
	}
}

func TestPolyMask(t *testing.T) {
	m := box(2).Mask(2)
	if a := m.AlphaAt(cellW/2, cellH/2).A; a != 255 {
		t.Errorf("center %d", a)
	}
	if a := m.AlphaAt(2, 2).A; a != 0 {
		t.Errorf("corner %d", a)
	}
	o := box(2).Centroid()
	c := CellOrigin(2)
	if math.Abs(o.X-(c.X+cellPW/2.0)) > 1e-9 || math.Abs(o.Y-(c.Y+cellPH/2.0)) > 1e-9 {
		t.Errorf("centroid %v", o)
	}
}

// TestSnap checks that a reference crop moves onto the cut when its gem
// sits off the cut on the page.
func TestSnap(t *testing.T) {
	const k, shift = 2, 2.0 // page px to the right
	g := box(k)
	c := g.Centroid()
	page := filled(pageW, pageH, color.NRGBA{60, 60, 60, 255})
	for y := int(c.Y - 6); y < int(c.Y+6); y++ {
		for x := int(c.X - 6 + shift); x < int(c.X+6+shift); x++ {
			page.SetNRGBA(x, y, color.NRGBA{250, 200, 40, 255})
		}
	}
	// The clean gem layer on the cut: the same bright core in a dark ring.
	layer := image.NewNRGBA(image.Rect(0, 0, cellW, cellH))
	for j := range cellH {
		for i := range cellW {
			q := pagePoint(k, i, j)
			if !g.Inside(q) {
				continue
			}
			v := color.NRGBA{60, 60, 60, 255}
			if q.X >= c.X-6 && q.X < c.X+6 && q.Y >= c.Y-6 && q.Y < c.Y+6 {
				v = color.NRGBA{250, 200, 40, 255}
			}
			layer.SetNRGBA(i, j, v)
		}
	}
	p := &planner{Prior: Layers{GemLayer(k): layer}}
	r := Ref{At: []string{None, Printed, None, None, None}}
	d := p.snap(page, r, k)
	if math.Abs(d.X-shift*scale) > 1 || math.Abs(d.Y) > 1 {
		t.Errorf("snap %v, want (%v, 0)", d, shift*scale)
	}
}

func TestStretch(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 6; y < 10; y++ {
		for x := 6; x < 10; x++ {
			m.SetNRGBA(x, y, color.NRGBA{10, 20, 30, 255})
		}
	}
	s := stretch(m, 1, 2, 2, 1)
	if got, want := opaqueBox(s), image.Rect(5, 4, 12, 11); got != want {
		t.Errorf("box %v, want %v", got, want)
	}
	if c := s.NRGBAAt(8, 8); c != (color.NRGBA{10, 20, 30, 255}) {
		t.Errorf("center %v, want the layer color", c)
	}
}

func TestHarmonize(t *testing.T) {
	src := testSource(t)
	for k := 1; k <= Places; k++ {
		o := CellOrigin(k)
		src.Plate[k] = Poly{
			{o.X, o.Y},
			{o.X + cellPW, o.Y},
			{o.X + cellPW, o.Y + cellPH},
			{o.X, o.Y + cellPH},
		}
		src.Gem[k] = Poly{{o.X, o.Y}, {o.X + 2, o.Y}, {o.X + 2, o.Y + 2}}
	}
	layers := map[string]*image.NRGBA{
		RibbonLayer("dis", 1): filled(cellW, cellH, color.NRGBA{100, 40, 120, 255}),
		RibbonLayer("dis", 2): filled(cellW, cellH, color.NRGBA{120, 40, 100, 255}),
	}
	harmonize(layers, src, []string{"dis"})
	a := layers[RibbonLayer("dis", 1)].NRGBAAt(0, 0)
	b := layers[RibbonLayer("dis", 2)].NRGBAAt(0, 0)
	if a != b || a.R != 110 || a.B != 110 {
		t.Errorf("got %v and %v, want both at the mean 110,40,110", a, b)
	}
}

func TestPlanSockets(t *testing.T) {
	prior := Layers{IconLayer("power"): filled(cellW, cellH, color.NRGBA{200, 40, 30, 255})}
	for k := 1; k <= Places; k++ {
		prior[LightningLayer(k)] = filled(cellW, cellH, color.NRGBA{20, 30, 60, 255})
		prior[GemLayer(k)] = filled(cellW, cellH, color.NRGBA{240, 160, 20, 255})
	}
	sheets, err := Plan(testSource(t), Options{Houses: []string{"dis"}, Prior: prior})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range SocketKinds {
		i := slices.IndexFunc(sheets, func(s *Sheet) bool { return s.Name == "lightning-"+kind })
		if i < 0 {
			t.Fatalf("no lightning-%s sheet", kind)
		}
		for k, c := range sheets[i].Cells {
			if c.Layer != LightningKindLayer(kind, k+1) {
				t.Errorf("cell %d: layer %s", k+1, c.Layer)
			}
		}
	}
}

func TestClearOutline(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 9, 9))
	for y := 2; y < 7; y++ {
		for x := 2; x < 7; x++ {
			m.SetNRGBA(x, y, color.NRGBA{100, 20, 20, 255})
		}
	}
	for y := 3; y < 6; y++ {
		for x := 3; x < 6; x++ {
			m.SetNRGBA(x, y, color.NRGBA{220, 60, 30, 255})
		}
	}
	m.SetNRGBA(4, 4, color.NRGBA{90, 10, 10, 255})
	clearOutline(m)
	if c := m.NRGBAAt(2, 2); c.A != 0 {
		t.Errorf("outline %v, want clear", c)
	}
	if c := m.NRGBAAt(4, 4); c != (color.NRGBA{90, 10, 10, 255}) {
		t.Errorf("inner dark %v, want kept", c)
	}
}

func TestReadClear(t *testing.T) {
	in := filled(cellW, cellH, Key)
	red := color.NRGBA{200, 30, 30, 255}
	sq := image.Rect(cellW/4, cellH/4, 3*cellW/4, 3*cellH/4)
	draw.Draw(in, sq, &image.Uniform{red}, image.Point{}, draw.Src)
	s := &Sheet{Name: "t", Cells: []Cell{{Layer: "t-1", Place: 1, Input: in}}}
	reply := image.NewNRGBA(image.Rect(0, 0, sheetW, sheetH))
	p := cellAt(0)
	draw.Draw(reply, sq.Add(p), &image.Uniform{red}, image.Point{}, draw.Src)
	cells, _ := s.Read(reply)
	if c := cells[0].NRGBAAt(cellW/2, cellH/2); c != red {
		t.Errorf("center %v, want %v", c, red)
	}
	if a := cells[0].NRGBAAt(4, 4).A; a != 0 {
		t.Errorf("corner alpha %d, want 0", a)
	}
}

func TestFitSums(t *testing.T) {
	var s fitSums
	for _, x := range []float64{10, 50, 100, 200} {
		s.add(x, 0.8*x+20)
	}
	if f := s.fit(); math.Abs(f.A-0.8) > 1e-9 || math.Abs(f.B-20) > 1e-9 {
		t.Errorf("fit = %+v, want 0.8 and 20", f)
	}
	// The slope stays in 0.6 to 1.4.
	var steep fitSums
	steep.add(10, 0)
	steep.add(20, 100)
	if f := steep.fit(); math.Abs(f.A-1.4) > 1e-9 {
		t.Errorf("steep fit = %+v, want slope 1.4", f)
	}
	if f := (fitSums{}).fit(); math.Abs(f.A-1) > 1e-9 || math.Abs(f.B) > 1e-9 {
		t.Errorf("empty fit = %+v, want identity", f)
	}
}

func TestToneOffsets(t *testing.T) {
	var c channelSums
	for i := range 3 {
		c[i].add(100, 90)
		c[i].add(200, 170)
	}
	all := toneFit{{A: 0.5}, {A: 0.5}, {A: 0.5}}
	got := c.offsets(all)
	// The mean of ours is 150 and of the print 130: 0.5*150 + 55 = 130.
	if math.Abs(got[0].A-0.5) > 1e-9 || math.Abs(got[0].B-55) > 1e-9 {
		t.Errorf("offsets = %+v, want slope 0.5 and offset 55", got[0])
	}
}
