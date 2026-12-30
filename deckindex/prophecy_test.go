package deckindex

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/mv"
)

// TestProphecyOrder checks that the prophecies keep the Master Vault order
// after the other cards of their house, and that the other cards sort by
// title.
func TestProphecyOrder(t *testing.T) {
	t.Parallel()

	copies := []deckCopy{
		{house: 3, title: "The Cards Will Tell", prophecy: 1},
		{house: 0, title: "Zorg"},
		{house: 3, title: "Look How Far You've Come", prophecy: 2},
		{house: 3, title: "Archon Power"},
		{house: 3, title: "Stars Aligned", prophecy: 3},
		{house: 0, title: "Anger"},
		{house: 3, title: "Heads, I Win", prophecy: 4},
	}
	slices.SortStableFunc(copies, compareCopies)

	got := make([]string, len(copies))
	for i, c := range copies {
		got[i] = c.title
	}

	want := []string{
		"Anger", "Zorg", "Archon Power",
		"The Cards Will Tell", "Look How Far You've Come", "Stars Aligned", "Heads, I Win",
	}
	if !slices.Equal(got, want) {
		t.Errorf("order = %q, want %q", got, want)
	}
}

// The prophecies of the example deck "Abra el Hermoso del Volcán"
// (ea5f6d82-6f47-4a83-9f2a-d12640c52ad8). Master Vault shows them as two
// pairs: It Only Gets Worse and Stars Aligned, then Trust Your Feelings and
// Heads, I Win.
var exampleProphecies = []struct {
	number, title string
	sort          int
}{
	{"P07", "Heads, I Win", 912345},
	{"P08", "It Only Gets Worse", 103344},
	{"P13", "Stars Aligned", 288210},
	{"P20", "Trust Your Feelings", 650001},
}

// exampleTitles are the titles of exampleProphecies in the Master Vault
// order.
var exampleTitles = []string{
	"It Only Gets Worse", "Stars Aligned", "Trust Your Feelings", "Heads, I Win",
}

// prophecyFixture adds the example prophecies to the fixture dataset. It
// returns the builder inputs, the card object IDs in number order (the
// order of the Master Vault card list), and the linked card objects of a
// single-deck response.
func prophecyFixture() (*card.Dataset, map[string]MVCard, []string, []mv.Object) {
	ds := fixtureDataset()
	cards := fixtureMVCards()
	var ids []string
	var linked []mv.Object
	for i, p := range exampleProphecies {
		id := fmt.Sprintf("22222222-0000-0000-0000-00000000000%d", i)
		ds.Cards = append(ds.Cards, card.Card{
			ID: fmt.Sprintf("prophecy-%d", i), Title: p.title, Type: "reference",
			Flags: []string{"reference"}, Group: "prophecy",
			Printings: []card.Printing{{
				Set: "ageofascension", Number: p.number, Rarity: "Special",
				MVIDs: []string{id},
			}},
		})
		cards[id] = MVCard{ID: id, House: "Prophecy", IsNonDeck: true}
		ids = append(ids, id)
		linked = append(linked, mv.Object{ID: id, Raw: jsontext.Value(fmt.Sprintf(
			`{"id":%q,"card_number":%q,"card_type":"Prophecy","sort_override":%d}`,
			id, p.number, p.sort,
		))})
	}
	return ds, cards, ids, linked
}

// prophecyTitles returns the prophecy titles of a deck of the index, in the
// order of its slots.
func prophecyTitles(t *testing.T, x *Index, id string) []string {
	t.Helper()
	v, ok := x.Deck(id)
	if !ok {
		t.Fatalf("no deck %s", id)
	}
	var got []string
	for _, c := range v.Cards {
		if c.Card.Group == "prophecy" {
			got = append(got, c.Card.Title)
		}
	}
	return got
}

// TestProphecyOrderInDeck checks that a built deck lists its prophecies in
// the Master Vault order: the sort_override order of the card objects of a
// single-deck response (mv.ProphecyOrder), not the order of the card list.
func TestProphecyOrderInDeck(t *testing.T) {
	t.Parallel()

	ds, cards, ids, linked := prophecyFixture()
	order, _, err := mv.ProphecyOrder(ids, linked)
	if err != nil {
		t.Fatal(err)
	}
	b := NewBuilder(ds, cards, nil)
	b.Add(Deck{
		ID: deckA, Name: "A", Expansion: 341, Houses: []string{"Brobnar"},
		Cards: append([]string{mvTroll}, ids...), Prophecies: order, Fetched: time.Unix(100, 0),
	})
	// A later feed page shows the deck without the order.
	b.Add(Deck{
		ID: deckA, Name: "A", Expansion: 341, Houses: []string{"Brobnar"},
		Cards: append([]string{mvTroll}, ids...), Fetched: time.Unix(200, 0),
	})
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	if got := prophecyTitles(t, x, deckA); !slices.Equal(got, exampleTitles) {
		t.Errorf("prophecies = %q, want %q", got, exampleTitles)
	}
	// A feed fetch in deck_delta keeps the order too.
	x.Apply([]DeltaRow{{Seq: 1, Deck: Deck{
		ID: deckA, Name: "A", Expansion: 341, Houses: []string{"Brobnar"},
		Cards: append([]string{mvTroll}, ids...), Fetched: time.Unix(300, 0),
	}}})
	if got := prophecyTitles(t, x, deckA); !slices.Equal(got, exampleTitles) {
		t.Errorf("after a delta row: prophecies = %q, want %q", got, exampleTitles)
	}
}

// TestProphecyOrderFromAnOlderFetch checks that an older fetch with the
// order gives it to a newer feed fetch that the build read first.
func TestProphecyOrderFromAnOlderFetch(t *testing.T) {
	t.Parallel()

	ds, cards, ids, linked := prophecyFixture()
	order, _, err := mv.ProphecyOrder(ids, linked)
	if err != nil {
		t.Fatal(err)
	}
	b := NewBuilder(ds, cards, nil)
	deck := Deck{
		ID: deckA, Name: "A", Expansion: 341, Houses: []string{"Brobnar"},
		Cards: append([]string{mvTroll}, ids...), Fetched: time.Unix(200, 0),
	}
	b.Add(deck)
	deck.Prophecies, deck.Fetched = order, time.Unix(100, 0)
	b.Add(deck)
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	if got := prophecyTitles(t, x, deckA); !slices.Equal(got, exampleTitles) {
		t.Errorf("prophecies = %q, want %q", got, exampleTitles)
	}
}

// TestProphecyOrderWithoutOrder checks that a deck without the Master
// Vault order keeps the order of the card list.
func TestProphecyOrderWithoutOrder(t *testing.T) {
	t.Parallel()

	ds, cards, ids, _ := prophecyFixture()
	b := NewBuilder(ds, cards, nil)
	b.Add(Deck{
		ID: deckA, Name: "A", Expansion: 341, Houses: []string{"Brobnar"},
		Cards: append([]string{mvTroll}, ids...), Fetched: time.Unix(100, 0),
	})
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Heads, I Win", "It Only Gets Worse", "Stars Aligned", "Trust Your Feelings"}
	if got := prophecyTitles(t, x, deckA); !slices.Equal(got, want) {
		t.Errorf("prophecies = %q, want %q", got, want)
	}
}

// pairIndex builds deckA with the Master Vault order of the example
// prophecies, and deckB with the same cards and no order.
func pairIndex(t *testing.T) (*Index, []string) {
	t.Helper()
	ds, cards, ids, linked := prophecyFixture()
	order, _, err := mv.ProphecyOrder(ids, linked)
	if err != nil {
		t.Fatal(err)
	}
	b := NewBuilder(ds, cards, nil)
	b.Add(Deck{
		ID: deckA, Name: "A", Expansion: 341, Houses: []string{"Brobnar"},
		Cards: append([]string{mvTroll}, ids...), Prophecies: order, Fetched: time.Unix(100, 0),
	})
	b.Add(Deck{
		ID: deckB, Name: "B", Expansion: 341, Houses: []string{"Brobnar"},
		Cards: append([]string{mvTroll}, ids...), Fetched: time.Unix(100, 0),
	})
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	return x, ids
}

// TestProphecyPair checks that pair: matches the other side of a prophecy
// card, and only in a deck with the Master Vault order.
func TestProphecyPair(t *testing.T) {
	t.Parallel()

	x, _ := pairIndex(t)
	if got := x.PairedDecks(); got != 1 {
		t.Errorf("PairedDecks = %d, want 1", got)
	}
	for _, c := range []struct {
		q    string
		want []string
	}{
		{`card("worse" pair:"stars aligned")`, []string{deckA}},
		{`card("stars aligned" pair:worse)`, []string{deckA}},
		{`card(pair="Heads, I Win")`, []string{deckA}},
		{`card("trust your feelings" pair:"heads")`, []string{deckA}},
		{`card("worse" pair:"heads")`, nil},
		{`card("worse" pair:"trust")`, nil},
		{`card(pair:"stars aligned")>=2`, nil},
		{`card(pair!="stars aligned")>=3`, []string{deckA}},
		{`card(pair!="stars aligned")>=4`, nil},
		{`card(name:troll pair:"stars")`, nil},
	} {
		if got := ids(t, x, c.q); !slices.Equal(got, c.want) {
			t.Errorf("%s = %v, want %v", c.q, got, c.want)
		}
	}
}

// TestProphecyPairDelta checks the pairs of the decks that deck_delta
// changes: a feed row keeps the pairs of a deck with the order, a feed row
// of a deck without the order does not add them, and a row with the order
// adds them.
func TestProphecyPairDelta(t *testing.T) {
	t.Parallel()

	x, mvids := pairIndex(t)
	_, _, _, linked := prophecyFixture()
	order, _, err := mv.ProphecyOrder(mvids, linked)
	if err != nil {
		t.Fatal(err)
	}
	q := `card("worse" pair:"stars aligned")`
	feed := func(id string, seq int64, prophecies []string) DeltaRow {
		return DeltaRow{Seq: seq, Deck: Deck{
			ID: id, Name: "X", Expansion: 341, Houses: []string{"Brobnar"},
			Cards:      append([]string{mvTroll}, mvids...),
			Prophecies: prophecies, Fetched: time.Unix(200+seq, 0),
		}}
	}
	x.Apply([]DeltaRow{feed(deckA, 1, nil), feed(deckB, 2, nil)})
	if got := ids(t, x, q); !slices.Equal(got, []string{deckA}) {
		t.Errorf("after feed rows: %s = %v", q, got)
	}
	x.Apply([]DeltaRow{feed(deckB, 3, order)})
	if got := ids(t, x, q); !slices.Equal(got, []string{deckA, deckB}) &&
		!slices.Equal(got, []string{deckB, deckA}) {
		t.Errorf("after an ordered row: %s = %v", q, got)
	}
	if got := x.PairedDecks(); got != 2 {
		t.Errorf("PairedDecks = %d, want 2", got)
	}
}

// TestProphecyPairSnapshot checks that format 5 keeps the pairs, and that
// a snapshot of format 4 loads without them.
func TestProphecyPairSnapshot(t *testing.T) {
	t.Parallel()

	x, _ := pairIndex(t)
	q := `card("worse" pair:"stars aligned")`
	for _, version := range []int{format, sectionsFormat} {
		var buf bytes.Buffer
		if err := x.writeSections(&buf, version); err != nil {
			t.Fatal(err)
		}
		y, err := Load(&buf)
		if err != nil {
			t.Fatalf("format %d: %v", version, err)
		}
		want := []string{deckA}
		if version < pairsFormat {
			want = nil
		}
		if got := ids(t, y, q); !slices.Equal(got, want) {
			t.Errorf("format %d: %s = %v, want %v", version, q, got, want)
		}
	}
}

// TestCardMatchesPair checks that a pair: condition marks both sides of
// the prophecy pair, and only that pair.
func TestCardMatchesPair(t *testing.T) {
	t.Parallel()

	x, _ := pairIndex(t)
	v, ok := x.Deck(deckA)
	if !ok {
		t.Fatal("no deck A")
	}
	for _, c := range []struct {
		q    string
		want []string
	}{
		{`card("worse" pair:"stars aligned")`, []string{"It Only Gets Worse", "Stars Aligned"}},
		{`card(pair:"heads")`, []string{"Heads, I Win", "Trust Your Feelings"}},
		{`card("worse")`, []string{"It Only Gets Worse"}},
	} {
		got, err := x.CardMatches(context.Background(), c.q, []string{deckA})
		if err != nil {
			t.Fatal(err)
		}
		var titles []string
		for _, cp := range v.Cards {
			if slices.Contains(got[deckA], cp.Slot) {
				titles = append(titles, cp.Card.Title)
			}
		}
		slices.Sort(titles)
		if !slices.Equal(titles, c.want) {
			t.Errorf("%s marks %v, want %v", c.q, titles, c.want)
		}
	}
}

// TestProphecyGroup checks prophecy() of ADR 0015: a name matches a card
// when one of its two sides matches, and card(x pair:y) is an alias.
func TestProphecyGroup(t *testing.T) {
	t.Parallel()

	x, _ := pairIndex(t)
	for _, c := range []struct {
		q    string
		want []string
	}{
		{`prophecy("worse" "stars aligned")`, []string{deckA}},
		{`prophecy("worse" and "stars aligned")`, []string{deckA}},
		{`prophecy(worse)`, []string{deckA}},
		{`prophecy(n="Heads, I Win")`, []string{deckA}},
		{`prophecy("worse" "heads")`, nil},
		{`prophecy("worse" or "heads")`, []string{deckA}},
		{`prophecy(-"stars aligned")`, []string{deckA}},
		{`prophecy("worse" -"stars aligned")`, nil},
		{`prophecy(-troll)>=2`, []string{deckA}},
		{`prophecy(-troll)>=3`, nil},
		{`prophecy(troll)`, nil},
	} {
		if got := ids(t, x, c.q); !slices.Equal(got, c.want) {
			t.Errorf("%s = %v, want %v", c.q, got, c.want)
		}
	}

	for _, c := range []struct{ in, want string }{
		{`card("worse" pair:"stars aligned")`, `prophecy("worse" and "stars aligned")`},
		{`card(pair:heads)`, `prophecy("heads")`},
		{`card(pair="Heads, I Win")`, `prophecy(name="Heads, I Win")`},
		{`card(name:troll pair:"stars")`, `prophecy(name:troll and "stars")`},
		{`card(pair:"stars aligned")>=2`, `card(pair:"stars aligned")>=2`},
		{`card(pair!="stars aligned")`, `card(pair!="stars aligned")`},
	} {
		q, err := x.Parse(c.in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", c.in, err)
		}
		if got := q.String(); got != c.want {
			t.Errorf("Parse(%q) = %q, want %q", c.in, got, c.want)
		}
	}

	if _, err := x.Parse(`pod(prophecy(worse))`); err == nil {
		t.Error("prophecy() parses inside pod()")
	}
	if _, err := x.Parse(`prophecy(house:dis)`); err == nil {
		t.Error("prophecy() takes a field other than name")
	}
}
