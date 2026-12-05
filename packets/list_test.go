package packets

import (
	"fmt"
	"slices"
	"strconv"
	"testing"
)

// TestParseListFeature checks the round trip of a list feature name.
func TestParseListFeature(t *testing.T) {
	titles := []string{"City Gates", "Epic Poem", "Saury About That"}
	got, n, ok := ParseListFeature(ListFeature(titles, 2))
	if !ok || n != 2 || !slices.Equal(got, titles) {
		t.Errorf("parse: %v %d %v", got, n, ok)
	}
	for _, name := range []string{"Epic Poem", "trait:clock 3+", "list:x+ A"} {
		if _, _, ok := ParseListFeature(name); ok {
			t.Errorf("parse of %q: want not ok", name)
		}
	}
}

// TestListFeature checks that the list cards of a packet (legacy cards, each
// in few packet decks) become the list features, that a pool card stays a
// card feature, and that the first list feature is a signature feature.
func TestListFeature(t *testing.T) {
	list := []string{"Epic Poem", "City Gates", "Decadence", "Spoils of Battle", "Chant of Hubris"}
	var decks []Deck
	var set []int
	for i := range 600 {
		d := Deck{ID: strconv.Itoa(i)}
		for j := range 30 {
			d.Cards = append(d.Cards, Copy{Title: fmt.Sprintf("Filler %d", (i*7+j*13)%300)})
		}
		if i%10 == 0 {
			set = append(set, i)
			d.Cards = append(d.Cards,
				Copy{Title: "Tertiate"},
				Copy{Title: list[(i/10)%len(list)], Legacy: true},
			)
			if i%30 == 0 {
				d.Cards = append(d.Cards, Copy{Title: list[(i/30)%len(list)], Legacy: true})
			}
		}
		decks = append(decks, d)
	}
	r := &Result{m: newMatrix(decks, nil), opts: DefaultOptions()}
	p := &Packet{Name: "Dino Piñata", Known: true}
	stats := r.m.enrich(set)
	core := []int{r.m.idx["Tertiate"], r.m.idx["Epic Poem"]}
	p.sig = slices.Clone(core)
	core = r.listFeature(p, set, core, stats)
	var got []string
	for _, c := range core {
		got = append(got, r.m.names[c])
	}
	slices.Sort(list)
	want := []string{"Tertiate", ListFeature(list, 1), ListFeature(list, 2)}
	if !slices.Equal(got, want) {
		t.Errorf("core = %q, want %q", got, want)
	}
	f := r.m.idx[ListFeature(list, 1)]
	if !slices.Contains(p.sig, f) || slices.Contains(p.sig, r.m.idx["Epic Poem"]) {
		t.Errorf("signature features: %v", p.sig)
	}
	if r.m.cnt[f] != len(set) {
		t.Errorf("decks with the list feature: %d, want %d", r.m.cnt[f], len(set))
	}
	off := &Result{m: r.m, opts: Options{}}
	if c := off.listFeature(p, set, []int{1}, stats); !slices.Equal(c, []int{1}) {
		t.Errorf("no ListMins: core = %v", c)
	}
}
