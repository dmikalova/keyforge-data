package deckindex

import (
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/sets"
)

// TestUsedSetsAreInSetNumberOrder checks that a set the dataset does not
// list, such as Unchained 2022, takes its place by set number, not the end.
func TestUsedSetsAreInSetNumberOrder(t *testing.T) {
	woe, _ := sets.BySlug("windsofexchange")
	vm23, _ := sets.BySlug("vaultmasters2023")
	uc22, _ := sets.BySlug("unchained2022")
	ds := &card.Dataset{Sets: []sets.Set{woe, vm23}}
	decks := map[[16]byte]packedDeck{
		{1}: {expansion: int32(woe.Expansion)},
		{2}: {expansion: int32(vm23.Expansion)},
		{3}: {expansion: int32(uc22.Expansion)},
	}
	var got []string
	for _, s := range usedSets(ds, decks) {
		got = append(got, s.Code)
	}
	if want := []string{woe.Code, uc22.Code, vm23.Code}; !slices.Equal(got, want) {
		t.Errorf("sets = %v, want %v", got, want)
	}
}
