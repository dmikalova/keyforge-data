package deckindex

import (
	"slices"
	"testing"
)

// TestProphecyDecks checks the prophecies of a deck with the Master Vault
// order and of a deck without it.
func TestProphecyDecks(t *testing.T) {
	t.Parallel()

	x, _ := pairIndex(t)
	want := map[string]struct {
		titles  []string
		ordered bool
	}{
		deckA: {exampleTitles, true},
		deckB: {[]string{
			"Heads, I Win", "It Only Gets Worse", "Stars Aligned", "Trust Your Feelings",
		}, false},
	}
	n := 0
	for d := range x.ProphecyDecks() {
		n++
		var titles []string
		for _, c := range d.Prophecies {
			titles = append(titles, c.Title)
		}
		w := want[d.ID]
		if !slices.Equal(titles, w.titles) || d.Ordered != w.ordered {
			t.Errorf("%s = %q ordered %v, want %q ordered %v",
				d.ID, titles, d.Ordered, w.titles, w.ordered)
		}
	}
	if n != len(want) {
		t.Errorf("%d decks, want %d", n, len(want))
	}
}
