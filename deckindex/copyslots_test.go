package deckindex

import (
	"math/rand/v2"
	"testing"

	"github.com/RoaringBitmap/roaring/v2"
)

// TestCopySlots checks the slots with a copy against the slot prints: groups
// of equal layouts, groups of different ones, a deck with a gap, and a last
// group that is not full.
func TestCopySlots(t *testing.T) {
	t.Parallel()

	r := rand.New(rand.NewPCG(5, 6))
	x := buildDecks(t, nameDecks(203))
	check := func(name string) {
		t.Helper()
		want, all := roaring.New(), roaring.New()
		prints := x.slotPrints()
		for slot, p := range prints {
			if p != 0 {
				want.Add(uint32(slot))
			}
		}
		all.AddRange(0, uint64(len(prints)))
		if !x.copySlots().Equals(want) {
			t.Errorf("%s: the slots with a copy differ from the slot prints", name)
		}
		if got := x.otherSlots(want); !got.IsEmpty() {
			t.Errorf("%s: %d other slots, want none", name, got.GetCardinality())
		}
	}
	check("build")
	for range 60 {
		prints := make([]uint16, Stride)
		for i := range prints[:r.IntN(Stride+1)] {
			prints[i] = uint16(1 + r.IntN(x.printCount()))
		}
		if r.IntN(3) == 0 {
			prints[r.IntN(Stride)] = 0
		}
		x.setSlots(uint32(r.IntN(len(x.s.DeckIDs))), prints)
	}
	x.chunks.flush()
	check("changed")
}
