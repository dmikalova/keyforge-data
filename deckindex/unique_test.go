package deckindex

import (
	"bytes"
	"context"
	"maps"
	"testing"
	"time"
)

// TestUnique checks the unique copies. A variant is the card, the printed
// house and the bonus icons in printed order, in any set.
func TestUnique(t *testing.T) {
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	b := NewBuilder(fixtureDataset(), fixtureMVCards(), nil)
	add := func(id string, cards []string, bonus ...Bonus) {
		b.Add(Deck{
			ID: id, Name: id, Expansion: 341, Houses: []string{"Brobnar", "Dis", "Logos"},
			Cards: cards, Bonus: bonus, Fetched: day,
		})
	}
	// Deck 1: a Troll in another house (a maverick), a Pitlord with house
	// and capture icons, and two copies of Library Access.
	add("11111111-0000-4000-8000-000000000001",
		[]string{mvTroll, mvTrollMav, mvPit, mvAccess, mvAccess},
		Bonus{CardID: mvPit, Icons: []string{"capture", "brobnar"}})
	// Deck 2: a Troll, and a Pitlord with the same icons in another Master
	// Vault order: the card prints the house icon first, so it is the same.
	add("22222222-0000-4000-8000-000000000002",
		[]string{mvTroll, mvPit},
		Bonus{CardID: mvPit, Icons: []string{"brobnar", "capture"}})
	// Deck 3: a Pitlord with two capture icons, which no other copy has.
	add("33333333-0000-4000-8000-000000000003",
		[]string{mvTroll, mvPit},
		Bonus{CardID: mvPit, Icons: []string{"capture", "capture"}})
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	// The maverick Troll and the Pitlord with two captures are unique. The
	// two copies of Library Access in one deck are not.
	if n := x.s.Unique.GetCardinality(); n != 2 {
		t.Errorf("unique copies %d, want 2", n)
	}
	for q, want := range map[string]int{
		"is:unique":                        2,
		"is:unique>=2":                     0,
		"card(is:unique name:troll)":       1,
		"card(is:unique bonus:capture>=2)": 1,
		"card(is:unique name:library)":     0,
		"-is:unique":                       1,
	} {
		res, err := x.Search(context.Background(), q, 0, 0)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		if res.Total != want {
			t.Errorf("%s: %d decks, want %d", q, res.Total, want)
		}
	}
	v, _ := x.Deck("33333333-0000-4000-8000-000000000003")
	n := 0
	for _, c := range v.Cards {
		if c.Unique {
			n++
		}
	}
	if n != 1 {
		t.Errorf("deck 3 has %d unique copies, want 1", n)
	}
	q, err := x.Parse("uniques>=2")
	if err != nil || q.String() != "card(is:unique)>=2" {
		t.Errorf("uniques>=2 reads as %v, %v", q, err)
	}
	// The unique copies survive a write and a load.
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	y, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if !y.s.Unique.Equals(x.s.Unique) || y.stat(statUniques).at(0) != x.stat(statUniques).at(0) {
		t.Error("the load lost the unique copies")
	}
	// The variant counts survive too, so the load needs no TrackUnique.
	if y.variantCounts == nil || !maps.Equal(y.variantCounts, x.variantCounts) {
		t.Errorf("the load has the counts %v, want %v", y.variantCounts, x.variantCounts)
	}
}

// TestUniqueApply checks that TrackUnique and Apply move the unique marks:
// after each delta, every deck has the unique copies of a fresh build of the
// same decks.
func TestUniqueApply(t *testing.T) {
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	deck := func(id string, cards []string, bonus ...Bonus) Deck {
		return Deck{
			ID: id, Name: id, Expansion: 341, Houses: []string{"Brobnar", "Dis", "Logos"},
			Cards: cards, Bonus: bonus, Fetched: day,
		}
	}
	const (
		id1 = "11111111-0000-4000-8000-000000000001"
		id2 = "22222222-0000-4000-8000-000000000002"
		id3 = "33333333-0000-4000-8000-000000000003"
		id4 = "44444444-0000-4000-8000-000000000004"
	)
	decks := map[string]Deck{
		id1: deck(id1, []string{mvTroll, mvTrollMav, mvPit, mvAccess},
			Bonus{CardID: mvPit, Icons: []string{"capture", "brobnar"}}),
		id2: deck(id2, []string{mvTroll, mvPit},
			Bonus{CardID: mvPit, Icons: []string{"brobnar", "capture"}}),
		id3: deck(id3, []string{mvTroll, mvPit},
			Bonus{CardID: mvPit, Icons: []string{"capture", "capture"}}),
	}
	order := []string{id1, id2, id3}
	build := func() *Index {
		b := NewBuilder(fixtureDataset(), fixtureMVCards(), nil)
		for _, id := range order {
			b.Add(decks[id])
		}
		x, err := b.Build(0)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	uniques := func(x *Index) map[string]int {
		out := map[string]int{}
		for _, id := range order {
			v, ok := x.Deck(id)
			if !ok {
				t.Fatalf("deck %s is missing", id)
			}
			for _, c := range v.Cards {
				if c.Unique {
					out[id]++
				}
			}
		}
		return out
	}
	x := build()
	// As a snapshot from before the counts: the first Apply leaves the
	// marks stale, and TrackUnique sets them.
	x.variantCounts, x.vids = nil, nil
	seq := int64(0)
	steps := []struct {
		name string
		deck Deck
		// track calls TrackUnique after the Apply, which sets the marks
		// that the Apply before it left stale.
		track bool
	}{
		// A new deck with a second maverick Troll: the Troll of deck 1 is
		// no longer unique, and the new deck's Library Access is.
		{"new deck", deck(id4, []string{mvTrollMav, mvAccess, mvAccess}), true},
		// Deck 3 loses its Pitlord with two captures.
		{"changed deck", deck(id3, []string{mvTroll, mvTroll}), false},
		// Deck 4 loses its maverick Troll: the Troll of deck 1 is unique
		// again, and Apply must find it in another deck.
		{"lost copy", deck(id4, []string{mvAccess}), false},
		// A fetch of a deck without a change keeps its marks.
		{"same deck", deck(id1, []string{mvTroll, mvTrollMav, mvPit, mvAccess},
			Bonus{CardID: mvPit, Icons: []string{"capture", "brobnar"}}), false},
	}
	for _, st := range steps {
		seq++
		if _, ok := decks[st.deck.ID]; !ok {
			order = append(order, st.deck.ID)
		}
		decks[st.deck.ID] = st.deck
		if n := x.Apply([]DeltaRow{{Seq: seq, Deck: st.deck}}); n != 1 {
			t.Fatalf("%s: applied %d rows", st.name, n)
		}
		if st.track && !x.TrackUnique() {
			t.Fatalf("%s: TrackUnique did not track", st.name)
		}
		got, want := uniques(x), uniques(build())
		for _, id := range order {
			if got[id] != want[id] {
				t.Errorf(
					"%s: deck %s has %d unique copies, want %d",
					st.name,
					id[:8],
					got[id],
					want[id],
				)
			}
		}
		for q, n := range map[string]int{"is:unique": len(want)} {
			res, err := x.Search(context.Background(), q, 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			if res.Total != n {
				t.Errorf("%s: %s gives %d decks, want %d", st.name, q, res.Total, n)
			}
		}
	}
}
