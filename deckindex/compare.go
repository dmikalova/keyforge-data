package deckindex

import (
	"fmt"
	"maps"
	"reflect"
	"slices"

	"github.com/RoaringBitmap/roaring/v2"
)

// Diff returns the first part where the snapshots of two indexes differ,
// or "" when they have the same content. The build time does not count.
// It compares a build with the build of another builder.
//
// The snapshot bytes do not work for this: gob writes the maps of a
// snapshot (the labels, the card keywords) in a random order.
func Diff(a, b *Index) string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	b.mu.RLock()
	defer b.mu.RUnlock()
	sa, sb := &a.s, &b.s
	ha, hb := sa.Header, sb.Header
	ha.Built = hb.Built
	for _, c := range []struct {
		name string
		a, b any
	}{
		{"header", ha, hb},
		{"cards", sa.Cards, sb.Cards},
		{"sets", sa.Sets, sb.Sets},
		{"labels", sa.Labels, sb.Labels},
		{"prints", sa.Prints, sb.Prints},
		{"houses", sa.Houses, sb.Houses},
		{"accolades", sa.Accolades, sb.Accolades},
		{"deck IDs", sa.DeckIDs, sb.DeckIDs},
		{"names", names(sa), names(sb)},
		{"expansions", sa.Expansion, sb.Expansion},
		{"deck houses", sa.DeckHouses, sb.DeckHouses},
		{"registered", sa.seenValues(), sb.seenValues()},
		{"fetched", sa.Fetched, sb.Fetched},
		{"stats", statValues(sa), statValues(sb)},
		{"slot prints", sa.SlotPrint, sb.SlotPrint},
	} {
		if !reflect.DeepEqual(c.a, c.b) {
			return c.name
		}
	}
	if !samePrintSlots(a, b) {
		return "print slots"
	}
	if !legacyOf(sa).Equals(legacyOf(sb)) {
		return "legacy"
	}
	if !uniqueOf(sa).Equals(uniqueOf(sb)) {
		return "unique copies"
	}
	if !slices.Equal(slices.Sorted(maps.Keys(sa.Bonus)), slices.Sorted(maps.Keys(sb.Bonus))) {
		return "bonus icons"
	}
	for k, bm := range sa.Bonus {
		if !sameBitmaps(bm, sb.Bonus[k]) {
			return fmt.Sprintf("bonus %s", k)
		}
	}
	if !sameBitmaps(sa.AccoladeDecks, sb.AccoladeDecks) {
		return "accolade decks"
	}
	if !pairsOf(sa).Equals(pairsOf(sb)) {
		return "prophecy pairs"
	}
	return ""
}

func names(s *snapshot) []string {
	out := make([]string, s.NameCol.Len())
	for i := range out {
		out[i] = s.NameCol.Get(i)
	}
	return out
}

func statValues(s *snapshot) map[string][]uint16 {
	out := make(map[string][]uint16, len(s.stats))
	for k, c := range s.stats {
		out[k] = c.values()
	}
	return out
}

// samePrintSlots compares the slot bitmaps of the prints, one print at a
// time: a frozen print makes its bitmap for each read.
func samePrintSlots(a, b *Index) bool {
	if len(a.s.PrintSlots) != len(b.s.PrintSlots) {
		return false
	}
	for i := range a.s.PrintSlots {
		if !a.printBM(i).Equals(b.printBM(i)) {
			return false
		}
	}
	return true
}

func sameBitmaps(a, b []*roaring.Bitmap) bool {
	return slices.EqualFunc(a, b, func(x, y *roaring.Bitmap) bool { return x.Equals(y) })
}
