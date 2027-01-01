package deckindex

import (
	"bytes"
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// nameDecks returns decks with many equal names, and names that differ
// only in case, so that sort:name has many ties.
func nameDecks(n int) []Deck {
	r := rand.New(rand.NewPCG(1, 2))
	forms := []func(string) string{
		func(s string) string { return s },
		func(s string) string { return "THE " + s },
		func(s string) string { return "the " + s },
	}
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	decks := make([]Deck, n)
	for i := range decks {
		cards := []string{mvTroll}
		if r.IntN(2) == 0 {
			cards = append(cards, mvTroll)
		}
		if r.IntN(50) == 0 {
			cards = append(cards, mvPit)
		}
		decks[i] = Deck{
			ID:        fmt.Sprintf("cccccccc-0000-0000-0000-%012d", i),
			Name:      forms[r.IntN(len(forms))](fmt.Sprintf("name%d", r.IntN(40))),
			Expansion: 341,
			Houses:    []string{"Brobnar", "Dis", "Logos"},
			Cards:     cards,
			Fetched:   day.Add(time.Duration(i) * time.Minute),
		}
	}
	return decks
}

func buildDecks(t *testing.T, decks []Deck) *Index {
	t.Helper()
	b := NewBuilder(fixtureDataset(), fixtureMVCards(), nil)
	for _, d := range decks {
		b.Add(d)
	}
	x, err := b.Build(1)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

// sameNamePages checks that every page of sort:name in x is the page that
// the sort of the names gives in ref.
func sameNamePages(t *testing.T, name string, x, ref *Index) {
	t.Helper()
	if !x.byName.ok() || ref.byName.ok() {
		t.Fatalf("%s: x has ranks %v, ref has ranks %v", name, x.byName.ok(), ref.byName.ok())
	}
	ctx := context.Background()
	for _, filter := range []string{``, `card(troll)>=2`, `card(pitlord)`, `name7`} {
		for _, order := range []string{``, ` order:asc`, ` order:desc`} {
			q := filter + ` sort:name` + order
			for _, page := range [][2]int{{0, 10}, {7, 100}, {500, 50}, {1990, 100}, {0, 5000}} {
				got, err := x.Search(ctx, q, page[0], page[1])
				if err != nil {
					t.Fatal(err)
				}
				want, err := ref.Search(ctx, q, page[0], page[1])
				if err != nil {
					t.Fatal(err)
				}
				g, w := summaryIDs(got.Decks), summaryIDs(want.Decks)
				if !slices.Equal(g, w) || got.Total != want.Total {
					t.Fatalf("%s: Search(%q, %d, %d) = %d decks %v, want %d decks %v",
						name, q, page[0], page[1], len(g), head(g), len(w), head(w))
				}
			}
		}
	}
}

func summaryIDs(s []Summary) []string {
	out := make([]string, len(s))
	for i, d := range s {
		out[i] = d.ID
	}
	return out
}

func head(s []string) []string { return s[:min(len(s), 5)] }

// TestNameOrder checks that the name ranks give the same order as the sort
// of the names: after a build, a load, new decks, and new names.
func TestNameOrder(t *testing.T) {
	// A broad result sorts by a walk, and a narrow one by its names.
	for _, most := range []int{nameSortMax, 100} {
		for _, version := range nameFormats {
			nameOrders(t, version, most)
		}
	}
}

func nameOrders(t *testing.T, version, most int) {
	t.Helper()
	old := nameSortMax
	nameSortMax = most
	defer func() { nameSortMax = old }()
	decks := nameDecks(2000)
	x := buildDecks(t, decks)
	ref := buildDecks(t, decks)
	ref.byName = nameOrder{}
	sameNamePages(t, "build", x, ref)
	y := reload(t, x, version)
	sameNamePages(t, "load", y, ref)

	// New decks, a new name, and a new name that only changes the case.
	later := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	rows := []DeltaRow{
		{Seq: 2, Deck: Deck{ID: decks[3].ID, Name: "name5", Expansion: 341, Fetched: later}},
		{Seq: 3, Deck: Deck{ID: decks[4].ID, Name: "NAME7", Expansion: 341, Fetched: later}},
		{Seq: 4, Deck: Deck{ID: decks[5].ID, Name: decks[5].Name, Expansion: 341, Fetched: later}},
	}
	for i := range 30 {
		rows = append(rows, DeltaRow{Seq: int64(5 + i), Deck: Deck{
			ID:        fmt.Sprintf("dddddddd-0000-0000-0000-%012d", i),
			Name:      fmt.Sprintf("Name%d", i%12),
			Expansion: 341,
			Houses:    []string{"Brobnar", "Dis", "Logos"},
			Cards:     []string{mvTroll, mvTroll, mvPit},
			Fetched:   later,
		}})
	}
	for _, z := range []*Index{x, y, ref} {
		if n := z.Apply(rows); n != len(rows) {
			t.Fatalf("applied %d of %d rows", n, len(rows))
		}
	}
	if n := x.byName.unranked.GetCardinality(); n != 32 {
		t.Errorf("unranked decks = %d, want 32", n)
	}
	sameNamePages(t, "delta", x, ref)
	sameNamePages(t, "loaded delta", y, ref)

	// A snapshot of an index with new decks has new ranks.
	z := reload(t, x, version)
	if !z.byName.unranked.IsEmpty() {
		t.Errorf("unranked decks after a load = %d", z.byName.unranked.GetCardinality())
	}
	sameNamePages(t, "load after delta", z, ref)
}

// TestNameOrderOldSnapshot checks that a snapshot without the name ranks
// loads, and sort:name sorts by the names.
func TestNameOrderOldSnapshot(t *testing.T) {
	x := buildDecks(t, nameDecks(300))
	var buf bytes.Buffer
	// newIndex moved the ranks out of the snapshot, so writeStream writes
	// none, as a writer from before them did.
	if err := writeStream(&buf, flatSnapshot(x)); err != nil {
		t.Fatal(err)
	}
	y, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if y.byName.ok() {
		t.Fatal("a snapshot without ranks has a name order")
	}
	ctx := context.Background()
	got, err := y.Search(ctx, `sort:name order:desc`, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	want, err := x.Search(ctx, `sort:name order:desc`, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	if g, w := summaryIDs(got.Decks), summaryIDs(want.Decks); len(g) != 300 || !slices.Equal(g, w) {
		t.Errorf("sort:name = %v, want %v", head(g), head(w))
	}
}

// TestNewNameOrderBadRanks checks that bad ranks give no order.
func TestNewNameOrderBadRanks(t *testing.T) {
	for _, rank := range [][]uint32{nil, {0, 5}, {0, 0, 0}} {
		if o := newNameOrder(rank, 2); o.ok() {
			t.Errorf("ranks %v gave an order", rank)
		}
	}
	o := newNameOrder([]uint32{1, 0, 1}, 5)
	if !slices.Equal(o.perm, []uint32{1, 2, 0}) || o.unranked.GetCardinality() != 2 {
		t.Errorf("perm %v, unranked %v", o.perm, o.unranked.ToArray())
	}
}
