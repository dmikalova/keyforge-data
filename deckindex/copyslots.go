package deckindex

import "github.com/RoaringBitmap/roaring/v2"

// Eight decks are 320 slots: five words of a bitset.
const (
	groupDecks = 8
	groupWords = groupDecks * Stride / 64
)

// copySlots returns the slots with a copy: a new bitmap.
//
// Only a query with NOT needs it, and the pod layouts give it: the copies of
// a deck are in its first slots. Most groups of eight decks have one layout,
// and get their words in one copy. A bitmap of 17 MiB held the same facts.
func (x *Index) copySlots() *roaring.Bitmap {
	l := x.layout
	if l == nil {
		return roaring.New()
	}
	n := len(x.s.DeckIDs)
	out := newDense((n + groupDecks) * Stride)
	groups := make([][groupWords]uint64, len(l.ends))
	for c, e := range l.ends {
		for d := range uint32(groupDecks) {
			setRun(groups[c][:], d*Stride, e[3])
		}
	}
	for d := 0; d < n; d += groupDecks {
		codes := l.code[d:min(d+groupDecks, n)]
		if c := codes[0]; len(codes) == groupDecks && c != podMixed && allSame(codes) {
			copy(out[d/groupDecks*groupWords:], groups[c][:])
			continue
		}
		for i, c := range codes {
			slot := uint32(d+i) * Stride
			if c != podMixed {
				setRun(out, slot, l.ends[c][3])
				continue
			}
			for k, p := range x.deckPrints(uint32(d + i)) {
				if p != 0 {
					out.set(slot + uint32(k))
				}
			}
		}
	}
	return out.bitmap()
}

// otherSlots returns the slots with a copy that are not in slots.
func (x *Index) otherSlots(slots *roaring.Bitmap) *roaring.Bitmap {
	out := x.copySlots()
	out.AndNot(slots)
	return out
}

// setRun sets n bits of out from bit at. n is not over 64.
func setRun(out []uint64, at uint32, n uint8) {
	run := uint64(1)<<n - 1
	out[at/64] |= run << (at % 64)
	if at%64+uint32(n) > 64 {
		out[at/64+1] |= run >> (64 - at%64)
	}
}

// allSame reports whether the codes are equal.
func allSame(codes []uint8) bool {
	for _, c := range codes[1:] {
		if c != codes[0] {
			return false
		}
	}
	return true
}
