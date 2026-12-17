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
// variant. markUnique sets snapshot.Unique and the uniques stat. After
// TrackUnique, Apply keeps them current for the decks that it adds or
// changes (uniqueUpdate).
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

// variantCount is the number of copies of a variant, and the slot plus 1 of
// its one copy. slot is 0 when the variant has more copies, or when Apply
// removed the copy that it knew and the other copy is still to find.
type variantCount struct{ n, slot uint32 }

// TrackUnique counts the copies of each variant, so that each later Apply
// moves the unique marks of the decks that it changes. Before it, Apply
// leaves those marks stale, and TrackUnique sets them again. It reads every
// deck under the read lock, which takes seconds on the full catalog. Call it
// from the goroutine that calls Apply: a writer that waits for the lock
// stops new searches. It reports false if an Apply ran meanwhile.
func (x *Index) TrackUnique() bool {
	x.mu.RLock()
	seq := x.delta
	counts := x.countVariants()
	x.mu.RUnlock()
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.delta != seq {
		return false
	}
	x.variantCounts = counts
	x.syncUnique()
	x.cache.clear()
	x.sortCache.clear()
	return true
}

// countVariants counts the copies of each variant. The caller holds the
// lock.
func (x *Index) countVariants() map[variants.Key]variantCount {
	counts := map[variants.Key]variantCount{}
	vx := x.newVariantReader()
	keys := make([]variants.Key, 0, Stride)
	for d := range uint32(len(x.s.DeckIDs)) {
		keys, _ = vx.deck(d, keys[:0])
		for i, k := range keys {
			k = k.AnySet()
			c := counts[k]
			c.n++
			c.slot = 0
			if c.n == 1 {
				c.slot = vx.slots[i] + 1
			}
			counts[k] = c
		}
	}
	return counts
}

// syncUnique sets the unique marks from x.variantCounts. It reads only the
// marked copies and the variants with one copy. The caller holds the write
// lock.
func (x *Index) syncUnique() {
	vx := x.newVariantReader()
	var off []uint32
	it := x.s.Unique.Iterator()
	for it.HasNext() {
		slot := it.Next()
		k, ok, _ := vx.slotKey(slot, vx.deckSet(slot/Stride))
		if !ok || x.variantCounts[k.AnySet()].slot != slot+1 {
			off = append(off, slot)
		}
	}
	for _, slot := range off {
		x.setUnique(slot, false)
	}
	for _, c := range x.variantCounts {
		if c.n == 1 {
			x.setUnique(c.slot-1, true)
		}
	}
}

// uniqueUpdate moves the unique marks for the decks of one Apply. Call
// remove before Apply clears a known deck, add after Apply appends a new
// deck, and finish after the new card objects are in x.items. The caller
// holds the write lock. A nil uniqueUpdate (before TrackUnique) does
// nothing.
type uniqueUpdate struct {
	x *Index
	// before is the one copy, plus 1, of each changed variant before the
	// Apply, or 0 if the variant did not have exactly one copy.
	before map[variants.Key]uint32
	seen   map[uint32]bool
	decks  []uint32
	// old reads the decks before Apply changes them. Each deck is read
	// before its first change, so one reader serves the whole Apply.
	old *variantReader
}

func (x *Index) newUniqueUpdate() *uniqueUpdate {
	if x.variantCounts == nil {
		return nil
	}
	return &uniqueUpdate{x: x, before: map[variants.Key]uint32{}, seen: map[uint32]bool{}}
}

// remove takes the copies of a known deck out of the counts. Only the first
// call for a deck reads it: a later call sees copies of this Apply, which
// can have card objects that x.items does not have yet.
func (u *uniqueUpdate) remove(d uint32) {
	if u == nil || u.seen[d] {
		return
	}
	u.add(d)
	if u.old == nil {
		u.old = u.x.newVariantReader()
	}
	keys, _ := u.old.deck(d, nil)
	for i, k := range keys {
		u.change(k.AnySet(), u.old.slots[i], false)
	}
}

// add records a deck whose copies finish counts.
func (u *uniqueUpdate) add(d uint32) {
	if u != nil && !u.seen[d] {
		u.seen[d] = true
		u.decks = append(u.decks, d)
	}
}

func (u *uniqueUpdate) change(k variants.Key, slot uint32, add bool) {
	counts := u.x.variantCounts
	c := counts[k]
	if _, ok := u.before[k]; !ok {
		u.before[k] = 0
		if c.n == 1 {
			u.before[k] = c.slot
		}
	}
	switch {
	case add:
		c.n++
		c.slot = 0
		if c.n == 1 {
			c.slot = slot + 1
		}
	case c.slot == slot+1:
		c.n--
		c.slot = 0
	default:
		c.n--
	}
	if c.n == 0 {
		delete(counts, k)
		return
	}
	counts[k] = c
}

// finish counts the copies of the decks of the Apply, and moves the marks
// of the variants that changed. It removes the old marks first, so that a
// slot that now has another unique variant keeps its new mark.
func (u *uniqueUpdate) finish() {
	if u == nil || len(u.decks) == 0 {
		return
	}
	x := u.x
	vx := x.newVariantReader()
	keys := make([]variants.Key, 0, Stride)
	for _, d := range u.decks {
		keys, _ = vx.deck(d, keys[:0])
		for i, k := range keys {
			u.change(k.AnySet(), vx.slots[i], true)
		}
	}
	marks := make([]uint32, 0, len(u.before))
	for k, old := range u.before {
		now := uint32(0)
		if c, ok := x.variantCounts[k]; ok && c.n == 1 {
			if c.slot == 0 {
				if s, found := vx.find(k); found {
					c.slot = s + 1
					x.variantCounts[k] = c
				}
			}
			now = c.slot
		}
		if old != 0 && old != now {
			x.setUnique(old-1, false)
		}
		if now != 0 {
			marks = append(marks, now-1)
		}
	}
	for _, s := range marks {
		x.setUnique(s, true)
	}
}

// find returns the slot of a copy of a variant. It reads the slots of every
// print of the card, so Apply calls it only when a variant goes from two
// copies to one.
func (vx *variantReader) find(k variants.Key) (uint32, bool) {
	x := vx.x
	if vx.cardPrints == nil {
		vx.cardPrints = map[string][]int{}
		for pi, p := range x.s.Prints {
			id := x.s.Cards[p.Card].ID
			vx.cardPrints[id] = append(vx.cardPrints[id], pi)
		}
	}
	for _, pi := range vx.cardPrints[k.Card] {
		if pi >= len(x.s.PrintSlots) {
			continue
		}
		it := x.s.PrintSlots[pi].Iterator()
		for it.HasNext() {
			slot := it.Next()
			sk, ok, _ := vx.slotKey(slot, vx.deckSet(slot/Stride))
			if ok && sk.AnySet() == k {
				return slot, true
			}
		}
	}
	return 0, false
}

// setUnique marks or unmarks one copy, and keeps the uniques stat of its
// deck in step.
func (x *Index) setUnique(slot uint32, on bool) {
	col := x.stat(statUniques)
	d := slot / Stride
	switch {
	case on && x.s.Unique.CheckedAdd(slot):
		col.set(d, col.at(d)+1)
	case !on && x.s.Unique.CheckedRemove(slot):
		col.set(d, col.at(d)-1)
	}
}
