package deckindex

import (
	"slices"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/cardquery"
)

const mvEvilTroll = "33333333-0000-0000-0000-000000000001"

// sameCardsIndex has a deck and its copy, a deck with the evil twin of a
// card of the first deck, and a deck with other cards.
func sameCardsIndex(t *testing.T) *Index {
	t.Helper()
	ds := fixtureDataset()
	ds.Cards[1].Related = []card.Related{{Label: evilTwinThread, Cards: []string{"troll-evil"}}}
	ds.Cards = append(ds.Cards, card.Card{
		ID: "troll-evil", Title: "Troll", House: "brobnar", Type: "creature",
		Flags:   []string{cardquery.FlagEvilTwin},
		Related: []card.Related{{Label: evilTwinThread, Cards: []string{"troll"}}},
		Printings: []card.Printing{{
			Set: "ageofascension", Number: "50e", Rarity: "Rare", MVIDs: []string{mvEvilTroll},
		}},
	})
	mv := fixtureMVCards()
	mv[mvEvilTroll] = MVCard{ID: mvEvilTroll, House: "Brobnar"}
	b := NewBuilder(ds, mv, nil)
	at := time.Unix(100, 0)
	for _, d := range []Deck{
		{ID: deckA, Name: "A", Cards: []string{mvTroll, mvPit, mvAccess}},
		{ID: deckB, Name: "B", Cards: []string{mvAccess, mvPit, mvTroll}},
		{ID: deckC, Name: "C", Cards: []string{mvEvilTroll, mvPit, mvAccess}},
		{ID: twinAlone, Name: "D", Cards: []string{mvTroll, mvPit, mvPit}},
	} {
		d.Expansion, d.Houses, d.Fetched = 341, []string{"Brobnar", "Dis", "Logos"}, at
		b.Add(d)
	}
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func groupIDs(gs []SameCardsGroup) [][]string {
	var out [][]string
	for _, g := range gs {
		var ids []string
		for _, d := range g.Decks {
			ids = append(ids, d.ID)
		}
		slices.Sort(ids)
		out = append(out, ids)
	}
	return out
}

// TestSameCards checks that SameCards groups the decks with the same cards
// in any order, and that NormalCardKey also groups an evil twin.
func TestSameCards(t *testing.T) {
	t.Parallel()

	x := sameCardsIndex(t)
	if got := groupIDs(x.SameCards(CardKey)); !slices.EqualFunc(
		got, [][]string{{deckA, deckB}}, slices.Equal,
	) {
		t.Errorf("CardKey groups = %v", got)
	}
	if got := groupIDs(x.SameCards(NormalCardKey)); !slices.EqualFunc(
		got, [][]string{{deckA, deckB, deckC}}, slices.Equal,
	) {
		t.Errorf("NormalCardKey groups = %v", got)
	}
}
