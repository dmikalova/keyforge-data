package deckindex

import (
	"math"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/variants"
)

// markUnique finds the unique copies: the copies whose variant no other
// copy has, in another deck or in the same deck. A variant is the card, the
// printed house and the bonus icons in printed order, in any set
// (variants.Key.AnySet). A maverick prints another house, so it is another
// variant. markUnique sets snapshot.Unique and the uniques stat. A deck that
// a delta adds later has no unique copies until the next build.
func (x *Index) markUnique() {
	const many = math.MaxUint32
	vx := x.newVariantReader()
	// only maps a variant to the slot of its one copy plus 1, or to many.
	only := map[variants.Key]uint32{}
	keys := make([]variants.Key, 0, Stride)
	for d := range uint32(len(x.s.DeckIDs)) {
		keys, _ = vx.deck(d, keys[:0])
		for i, k := range keys {
			k = k.AnySet()
			if _, ok := only[k]; ok {
				only[k] = many
			} else {
				only[k] = vx.slots[i] + 1
			}
		}
	}
	u := roaring.New()
	for _, s := range only {
		if s != many {
			u.Add(s - 1)
		}
	}
	x.s.Unique = u
	col := x.stat(statUniques)
	it := u.Iterator()
	for it.HasNext() {
		d := it.Next() / Stride
		col.set(d, col.at(d)+1)
	}
}
