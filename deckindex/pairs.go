package deckindex

import (
	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/query"
)

// FieldPair is the card subquery field of the other side of a prophecy
// card. A Prophetic Visions deck has 2 prophecy cards with a prophecy on
// each side. card("forge ahead" pair:"stars aligned") matches a prophecy
// copy whose other side is Stars Aligned. The value is a card name, as in
// name:. Only the decks of snapshot.ProphecyPairs can match.
const FieldPair = "pair"

// groupProphecy is the card group of the prophecies.
const groupProphecy = "prophecy"

// pairSlots returns the prophecy slots whose other side matches the name
// term t. The two sides of one card are the prophecy slots 1 and 2, or 3
// and 4, of a deck of ProphecyPairs.
func (x *Index) pairSlots(st *stop, t *query.Term) *roaring.Bitmap {
	sides := x.printMatch(st, &query.Term{Field: "name", Op: t.Op, Value: t.Value, Pos: t.Pos})
	out := roaring.New()
	x.eachPair(st, func(a, b uint32) {
		if sides.Contains(b) {
			out.Add(a)
		}
		if sides.Contains(a) {
			out.Add(b)
		}
	})
	return out
}

// eachPair calls f with the two slots of each prophecy card of the decks
// of ProphecyPairs.
func (x *Index) eachPair(st *stop, f func(a, b uint32)) {
	prophecy := make([]bool, len(x.s.Prints))
	for i, p := range x.s.Prints {
		prophecy[i] = int(p.Card) < len(x.s.Cards) && x.s.Cards[p.Card].Group == groupProphecy
	}
	var slots [Stride]uint32
	it := x.s.ProphecyPairs.Iterator()
	for it.HasNext() {
		d := it.Next()
		if int(d) >= len(x.s.DeckIDs) {
			continue
		}
		st.tick(Stride)
		n := 0
		for i := range uint32(Stride) {
			slot := d*Stride + i
			if p := x.s.SlotPrint[slot]; p > 0 && prophecy[p-1] {
				slots[n] = slot
				n++
			}
		}
		for k := 0; k+1 < n; k += 2 {
			f(slots[k], slots[k+1])
		}
	}
}

// PairedDecks returns the number of decks whose prophecy pairs the index
// knows.
func (x *Index) PairedDecks() int {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return int(x.s.ProphecyPairs.GetCardinality())
}
