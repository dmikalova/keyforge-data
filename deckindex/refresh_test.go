package deckindex

import (
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
)

// TestRefreshCards checks that the newer card data of a dataset reaches the
// card queries without a new snapshot.
func TestRefreshCards(t *testing.T) {
	x := fixture(t)
	if got := ids(t, x, "card(is:architect)"); len(got) != 0 {
		t.Fatalf("before: %v", got)
	}

	ds := fixtureDataset()
	troll := &ds.Cards[1]
	// A new printing before the old one moves the printing index.
	troll.Printings = append(
		[]card.Printing{{Set: "ageofascension", Number: "49"}},
		troll.Printings...)
	for i := range troll.Printings {
		troll.Printings[i].Architect = &card.Architect{Kind: card.ArchitectAnonymous}
	}
	// A card that lost the printing of the decks keeps its old data.
	ds.Cards[2].Printings = nil
	ds.Cards[2].Title = "Lost"

	if n := x.RefreshCards(ds.Cards); n != 1 {
		t.Fatalf("changed = %d, want 1", n)
	}
	if got := ids(t, x, "card(is:architect)"); !slices.Equal(got, []string{deckA, deckB}) &&
		!slices.Equal(got, []string{deckB, deckA}) {
		t.Errorf("after: %v", got)
	}
	if got := ids(t, x, `card(n:troll rarity:rare)`); len(got) != 2 {
		t.Errorf("the troll printing moved: %v", got)
	}
	if got := ids(t, x, "card(n:pitlord)"); len(got) != 2 {
		t.Errorf("the lost printing changed Pitlord: %v", got)
	}
	if n := x.RefreshCards(ds.Cards); n != 0 {
		t.Errorf("second refresh changed %d", n)
	}
}
