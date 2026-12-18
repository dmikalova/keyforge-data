package main

import (
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/sets"
)

// TestWriteSameCards checks that the report puts a group that the names do
// not pair under "not named", with deck page links, and only once.
func TestWriteSameCards(t *testing.T) {
	woe, _ := sets.BySlug("windsofexchange")
	a := deckindex.Summary{ID: "a1", Name: "Announcer Brightkin", Set: woe}
	b := deckindex.Summary{ID: "b2", Name: "Twin of Announcer Brightkin", Set: woe}
	c := deckindex.Summary{ID: "c3", Name: "Other", Set: woe}
	d := deckindex.Summary{ID: "d4", Name: "Copy", Set: woe}
	exact := []deckindex.SameCardsGroup{{Decks: []deckindex.Summary{a, b}, Named: true}}
	normal := []deckindex.SameCardsGroup{
		{Decks: []deckindex.Summary{a, b}, Named: true},
		{Decks: []deckindex.Summary{c, d}},
	}
	var sb strings.Builder
	writeSameCards(&sb, deckindex.Header{Built: time.Unix(0, 0).UTC(), Decks: 4}, exact, normal)
	got := sb.String()
	for _, want := range []string{
		"## Same cards, not named\n\nNone.",
		"not named\n\n- [Other](https://decks.keyforge.cards/d/c3) (WoE)\n" +
			"  [Copy](https://decks.keyforge.cards/d/d4) (WoE)\n",
		"## Named twins with the same cards\n\n- [Announcer Brightkin]",
		"- Same cards: 1 groups, 1 named.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}
