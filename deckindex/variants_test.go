package deckindex

import (
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/variants"
)

// The fixture decks are in Call of the Archons (expansion 341), and their
// printings are in Age of Ascension.
const deckSet = "callofthearchons"

func TestEachDeckVariants(t *testing.T) {
	x := fixture(t)
	tally := variants.New()
	decks := 0
	if skipped := x.EachDeckVariants(func(set string, keys []variants.Key) {
		decks++
		if set != deckSet {
			t.Errorf("set %q", set)
		}
		tally.Add(set, keys)
	}); skipped != 0 {
		t.Errorf("skipped %d", skipped)
	}
	if decks != 2 {
		t.Fatalf("%d decks, want 2", decks)
	}
	key := func(c, house string) variants.Key {
		return variants.Key{Card: c, House: house, Set: "ageofascension", DeckSet: deckSet}
	}
	mav := key("troll", "dis")
	mav.Maverick = true
	legacy := key("pitlord", "dis")
	legacy.Legacy = true
	icons := key("library-access", "logos")
	icons.Icons = "capture,capture"
	want := map[variants.Key]variants.Count{
		key("troll", "brobnar"):        {Decks: 1, Copies: 2},
		mav:                            {Decks: 1, Copies: 1},
		key("pitlord", "dis"):          {Decks: 2, Copies: 2},
		legacy:                         {Decks: 1, Copies: 1},
		key("library-access", "logos"): {Decks: 2, Copies: 2},
		icons:                          {Decks: 1, Copies: 1},
	}
	if tally.Len() != len(want) {
		t.Errorf("%d variants, want %d", tally.Len(), len(want))
	}
	for k, w := range want {
		if got, _ := tally.Get(k); got != w {
			t.Errorf("%+v: %+v, want %+v", k, got, w)
		}
	}
	set, keys, ok := x.DeckVariants(deckB)
	if !ok || set != deckSet || len(keys) != 4 {
		t.Fatalf("DeckVariants(B) = %q, %d keys, %v", set, len(keys), ok)
	}
	if !slices.Contains(keys, mav) {
		t.Errorf("deck B keys %+v, want the maverick Troll", keys)
	}
	if _, _, ok := x.DeckVariants(deckC); ok {
		t.Error("deck C is not in the index")
	}
	if got := x.CardTitles()["troll"]; got != "Troll" {
		t.Errorf("title %q", got)
	}
}
