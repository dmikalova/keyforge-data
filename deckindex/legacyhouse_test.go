package deckindex

import (
	"testing"

	"github.com/dmikalova/keyforge-data/card"
)

// legacyDeck returns the copies of a deck: n cards in each house of counts,
// plus the extra copies.
func legacyDeck(counts map[string]int, extra ...Copy) []Copy {
	var out []Copy
	for h, n := range counts {
		for range n {
			out = append(out, Copy{Card: &card.Card{Title: "Filler"}, Print: Print{DeckHouse: h}})
		}
	}
	return append(out, extra...)
}

func TestFixLegacyHouses(t *testing.T) {
	houses := []string{"redemption", "shadows", "untamed"}
	legacy := func(title, house string) Copy {
		return Copy{Card: &card.Card{Title: title}, Print: Print{DeckHouse: house}, Legacy: true}
	}
	cases := []struct {
		name  string
		cards []Copy
		moved int
		want  string
	}{
		{
			"outside the houses",
			legacyDeck(map[string]int{"redemption": 11, "shadows": 12, "untamed": 12},
				legacy("Æmberheart", "sanctum")),
			1,
			"redemption",
		},
		{
			"house with 13 cards",
			legacyDeck(map[string]int{"redemption": 11, "shadows": 12, "untamed": 12},
				legacy("Sacro-Beast", "untamed")),
			1,
			"redemption",
		},
		{
			"not a known card",
			legacyDeck(map[string]int{"redemption": 11, "shadows": 12, "untamed": 12},
				legacy("Troll", "sanctum")),
			0,
			"sanctum",
		},
		{
			"not legacy",
			legacyDeck(
				map[string]int{"redemption": 11, "shadows": 12, "untamed": 12},
				Copy{
					Card:  &card.Card{Title: "Æmberheart"},
					Print: Print{DeckHouse: "sanctum"},
				},
			),
			0,
			"sanctum",
		},
		{
			"2 short houses",
			legacyDeck(map[string]int{"redemption": 11, "shadows": 11, "untamed": 12},
				legacy("Æmberheart", "sanctum")),
			0,
			"sanctum",
		},
		{
			"a full house stays",
			legacyDeck(map[string]int{"redemption": 11, "shadows": 12, "untamed": 11},
				legacy("Sacro-Beast", "untamed")),
			0,
			"untamed",
		},
	}
	for _, tc := range cases {
		moved := fixLegacyHouses(houses, tc.cards)
		got := tc.cards[len(tc.cards)-1].Print.DeckHouse
		if moved != tc.moved || got != tc.want {
			t.Errorf("%s: moved %d to %s, want %d to %s", tc.name, moved, got, tc.moved, tc.want)
		}
	}
}

// TestFixMissingData checks that a card object without data goes to the
// house with 11 cards.
func TestFixMissingData(t *testing.T) {
	cards := legacyDeck(map[string]int{"brobnar": 12, "skyborn": 12, "unfathomable": 11},
		Copy{Card: &card.Card{ID: synthPrefix + "a6060474", Title: unknownTitle}})
	if moved := fixLegacyHouses(
		[]string{"brobnar", "skyborn", "unfathomable"},
		cards,
	); moved != 1 ||
		cards[len(cards)-1].Print.DeckHouse != "unfathomable" {
		t.Errorf("moved %d to %q", moved, cards[len(cards)-1].Print.DeckHouse)
	}
}
