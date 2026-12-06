package deckindex

import (
	"slices"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/card"
)

// houseDeck returns the copies of a deck: n cards in each house of counts,
// then the extra copies.
func houseDeck(counts map[string]int, extra ...houseCopy) []houseCopy {
	var out []houseCopy
	for h, n := range counts {
		for range n {
			out = append(out, houseCopy{card: &card.Card{Title: "Filler"}, house: h})
		}
	}
	return append(out, extra...)
}

func TestCorrectHouses(t *testing.T) {
	houses := []string{"redemption", "shadows", "untamed"}
	short := map[string]int{"redemption": 11, "shadows": 12, "untamed": 12}
	legacy := func(title, house string) houseCopy {
		return houseCopy{card: &card.Card{Title: title}, house: house, legacy: true}
	}
	cases := []struct {
		name  string
		cards []houseCopy
		moved int
		want  string
	}{
		{"outside the houses", houseDeck(short, legacy("Æmberheart", "sanctum")), 1, "redemption"},
		{
			"house with 13 cards",
			houseDeck(short, legacy("Sacro-Beast", "untamed")),
			1,
			"redemption",
		},
		{"not a known card", houseDeck(short, legacy("Troll", "sanctum")), 0, "sanctum"},
		{"not legacy", houseDeck(short,
			houseCopy{card: &card.Card{Title: "Æmberheart"}, house: "sanctum"}), 0, "sanctum"},
		{"2 short houses", houseDeck(map[string]int{"redemption": 11, "shadows": 11, "untamed": 12},
			legacy("Æmberheart", "sanctum")), 0, "sanctum"},
		{
			"a full house stays",
			houseDeck(map[string]int{"redemption": 11, "shadows": 12, "untamed": 11},
				legacy("Sacro-Beast", "untamed")),
			0,
			"untamed",
		},
		{
			"card object without data",
			houseDeck(
				short,
				houseCopy{
					card: &card.Card{ID: synthPrefix + "a6", Title: unknownTitle},
				},
			),
			1,
			"redemption",
		},
	}
	for _, tc := range cases {
		moved := correctHouses(houses, tc.cards)
		got := tc.cards[len(tc.cards)-1].house
		if moved != tc.moved || got != tc.want {
			t.Errorf("%s: moved %d to %s, want %d to %s", tc.name, moved, got, tc.moved, tc.want)
		}
	}
}

// TestBuildCorrectHouses checks that the index moves a legacy Æmberheart to
// the house with 11 cards: deckhouse: and the deck view use the moved house,
// and the Master Vault report still lists the copy in Sanctum.
func TestBuildCorrectHouses(t *testing.T) {
	const mvAember = "11111111-0000-0000-0000-0000000000ae"
	ds := fixtureDataset()
	ds.Cards = append(ds.Cards, card.Card{
		ID: "aemberheart", Title: "Æmberheart", House: "sanctum", Type: "creature",
		Printings: []card.Printing{{Set: "massmutation", Number: "142", MVIDs: []string{mvAember}}},
	})
	cards := fixtureMVCards()
	cards[mvAember] = MVCard{ID: mvAember, House: "Sanctum"}
	var mvids []string
	for range 12 {
		mvids = append(mvids, mvTroll, mvPit)
	}
	for range 11 {
		mvids = append(mvids, mvAccess)
	}
	b := NewBuilder(ds, cards, nil)
	b.Add(
		Deck{
			ID:        deckA,
			Name:      "A",
			Expansion: 435,
			Fetched:   time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
			Houses:    []string{"Brobnar", "Dis", "Logos"},
			Cards:     append(mvids, mvAember),
			Legacy:    []string{mvAember},
		},
	)
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(t, x, `card(n:æmberheart deckhouse:logos)`); !slices.Equal(got, []string{deckA}) {
		t.Errorf("deckhouse:logos = %v", got)
	}
	if got := ids(t, x, `card(n:æmberheart deckhouse:sanctum)`); len(got) != 0 {
		t.Errorf("deckhouse:sanctum = %v", got)
	}
	// The printed copy is a card of the corrected house, so house: is that
	// house too, and the copy is not a maverick.
	if got := ids(
		t,
		x,
		`card(n:æmberheart house:logos -maverick)`,
	); !slices.Equal(
		got,
		[]string{deckA},
	) {
		t.Errorf("house:logos = %v", got)
	}
	if got := ids(t, x, `card(n:æmberheart house:sanctum)`); len(got) != 0 {
		t.Errorf("house:sanctum = %v", got)
	}
	v, _ := x.Deck(deckA)
	i := slices.IndexFunc(v.Cards, func(c Copy) bool { return c.Card.Title == "Æmberheart" })
	if i < 0 || v.Cards[i].Print.DeckHouse != "logos" || !v.Cards[i].Legacy {
		t.Errorf("deck view: %+v", v.Cards[i])
	}
	odd := slices.IndexFunc(x.Oddities(3), func(o Oddity) bool {
		return o.Kind == OddOutsideHouses && o.Title == "Æmberheart" && o.House == "sanctum" &&
			o.Decks == 1
	})
	if odd < 0 {
		t.Errorf("oddities: %+v", x.Oddities(3))
	}
}

// TestMissingDataDecks checks the decks with a card object that the raw
// store has no data for (OddMissingData).
func TestMissingDataDecks(t *testing.T) {
	const mvGone = "99999999-0000-0000-0000-000000000099"
	var mvids []string
	for range 12 {
		mvids = append(mvids, mvTroll, mvPit)
	}
	for range 11 {
		mvids = append(mvids, mvAccess)
	}
	b := NewBuilder(fixtureDataset(), fixtureMVCards(), nil)
	fetched := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	houses := []string{"Brobnar", "Dis", "Logos"}
	b.Add(Deck{ID: deckA, Name: "A", Expansion: 435, Fetched: fetched, Houses: houses,
		Cards: append(slices.Clone(mvids), mvGone)})
	b.Add(Deck{ID: deckB, Name: "B", Expansion: 435, Fetched: fetched, Houses: houses,
		Cards: append(slices.Clone(mvids), mvAccess)})
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	if got := x.MissingDataDecks(10); !slices.Equal(got, []string{deckA}) {
		t.Errorf("got %v, want [%s]", got, deckA)
	}
	if got := x.MissingDataDecks(0); len(got) != 0 {
		t.Errorf("limit 0: %v", got)
	}
}

// TestUnknownAccoladeDecks checks the decks with an accolade that the index
// has no name for.
func TestUnknownAccoladeDecks(t *testing.T) {
	acc := map[string]Accolade{"known": {ID: "known", Name: "Vault Tour Winner"}}
	b := NewBuilder(fixtureDataset(), fixtureMVCards(), acc)
	houses := []string{"Brobnar", "Dis", "Logos"}
	b.Add(Deck{ID: deckA, Name: "A", Expansion: 435, Houses: houses, Accolades: []string{"other"}})
	b.Add(Deck{ID: deckB, Name: "B", Expansion: 435, Houses: houses, Accolades: []string{"known"}})
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	if got := x.UnknownAccoladeDecks(10); !slices.Equal(got, []string{deckA}) {
		t.Errorf("got %v, want [%s]", got, deckA)
	}
	if got := x.UnknownAccoladeDecks(0); len(got) != 0 {
		t.Errorf("limit 0: %v", got)
	}
}

// TestAccoladeGetsItsName checks that an accolade that the index has
// without a name gets the name when a later build knows it.
func TestAccoladeGetsItsName(t *testing.T) {
	x := &Index{accIdx: map[string]int{}}
	i := x.accolade("a1", nil)
	if x.s.Accolades[i].Name != UnknownAccolade {
		t.Fatalf("name = %q, want unknown", x.s.Accolades[i].Name)
	}
	known := map[string]Accolade{"a1": {ID: "a1", Name: "Vault Tour 2026", Image: "x.png"}}
	if j := x.accolade("a1", known); j != i || x.s.Accolades[i].Name != "Vault Tour 2026" {
		t.Errorf("index %d name %q, want %d and the known name", j, x.s.Accolades[i].Name, i)
	}
	// A known name stays.
	x.accolade("a1", map[string]Accolade{"a1": {ID: "a1", Name: "Other"}})
	if x.s.Accolades[i].Name != "Vault Tour 2026" {
		t.Errorf("name = %q, want it kept", x.s.Accolades[i].Name)
	}
}
