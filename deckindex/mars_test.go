package deckindex

import (
	"context"
	"slices"
	"testing"
	"time"
)

// TestMarsFactions checks that house:mars finds the Mars factions of
// Martian Civil War, and that the house facet folds them into Mars unless
// every result is a Martian Civil War deck.
func TestMarsFactions(t *testing.T) {
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	b := NewBuilder(fixtureDataset(), fixtureMVCards(), nil)
	b.Add(Deck{ID: deckA, Name: "Red", Expansion: 341,
		Houses: []string{"Brobnar", "Mars", "Logos"}, Cards: []string{mvTroll}, Fetched: day})
	b.Add(Deck{
		ID:        deckB,
		Name:      "Civil",
		Expansion: martianCivilWar,
		Houses: []string{
			"Brobnar",
			"Elders",
			"Ironyx Rebels",
		},
		Cards:   []string{mvTroll},
		Fetched: day,
	})
	x, err := b.Build(7)
	if err != nil {
		t.Fatal(err)
	}

	if got := ids(t, x, "house:mars"); len(got) != 2 {
		t.Errorf("house:mars = %v, want both decks", got)
	}
	if got := ids(t, x, "house:elders"); !slices.Equal(got, []string{deckB}) {
		t.Errorf("house:elders = %v, want the Martian Civil War deck", got)
	}

	houses := func(q string) []string {
		r, err := x.Search(context.Background(), q, 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range r.Houses {
			out = append(out, c.Value)
		}
		return out
	}
	if got := houses(""); slices.Contains(got, "elders") || slices.Contains(got, "ironyxrebels") ||
		!slices.Contains(got, "mars") {
		t.Errorf("houses of all decks = %v, want the factions folded into mars", got)
	}
	if got := houses("house:elders"); !slices.Contains(got, "elders") ||
		!slices.Contains(got, "ironyxrebels") || slices.Contains(got, "mars") {
		t.Errorf("houses of the Martian Civil War deck = %v, want the factions", got)
	}
}
