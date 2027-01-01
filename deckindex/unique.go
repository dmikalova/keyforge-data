package deckindex

import (
	"cmp"
	"slices"
	"strings"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/cardquery"
	"github.com/dmikalova/keyforge-data/variants"
)

// markUnique finds the unique copies: the copies whose variant no other
// copy has, in another deck or in the same deck. A variant is the card, the
// printed house and the bonus icons in printed order, in any set
// (variants.Key.AnySet). A maverick prints another house, so it is another
// variant. markUnique sets snapshot.Unique and the uniques stat, which must
// be 0. After it or TrackUnique, Apply keeps them current for the decks
// that it adds or changes (uniqueUpdate).
func (x *Index) markUnique() {
	x.s.Unique = roaring.New()
	x.variantCounts = x.countVariants()
	x.syncUnique()
}

// variantID is a variant as a number: the base variant (the card, the
// printed house and the maverick flag) in the high 32 bits, and the order
// of the bonus icons in the low 32 bits.
type variantID uint64

// variantIDs numbers the variants. A base and an icon order keep their
// numbers for the life of the index, so the counts stay valid when Apply
// adds prints.
type variantIDs struct {
	// base is the base number of each print, or -1 for a print that no
	// deck counts (deckPrint) or a card object without data.
	base  []int32
	bases map[variants.Key]int32
	// basePrints are the prints of each base, for find.
	basePrints [][]int
	icons      map[string]uint32
	// orders caches the icon number of each entry of snapshot.BonusOrders,
	// and kinds the icon number of n icons of one kind.
	orders map[uint16]uint32
	kinds  map[iconRun]uint32
}

// iconRun is n bonus icons of one kind.
type iconRun struct {
	kind string
	n    int
}

// variantTable returns x.vids with a base for each print. Call it only
// when x.items has an item for each print.
func (x *Index) variantTable() *variantIDs {
	t := x.vids
	if t == nil {
		t = &variantIDs{
			bases:  map[variants.Key]int32{},
			icons:  map[string]uint32{"": 0},
			orders: map[uint16]uint32{},
			kinds:  map[iconRun]uint32{},
		}
		x.vids = t
	}
	for pi := len(t.base); pi < len(x.s.Prints); pi++ {
		b := int32(-1)
		if k, ok := x.printBase(pi); ok {
			id, seen := t.bases[k]
			if !seen {
				id = int32(len(t.basePrints))
				t.bases[k] = id
				t.basePrints = append(t.basePrints, nil)
			}
			t.basePrints[id] = append(t.basePrints[id], pi)
			b = id
		}
		t.base = append(t.base, b)
	}
	return t
}

// printBase returns the base variant of a print: the key without the
// bonus icons, in any set. ok is false for a print that no deck counts and
// for a card object without data.
func (x *Index) printBase(pi int) (variants.Key, bool) {
	p := x.s.Prints[pi]
	c := &x.s.Cards[p.Card]
	if p.NonDeck || c.HasFlag(cardquery.FlagReference) || c.HasFlag(cardquery.FlagTokenCreature) {
		return variants.Key{}, false
	}
	it := x.items[pi]
	if it.Printing == nil {
		return variants.Key{}, false
	}
	return variants.Key{Card: it.Card.ID, House: printedHouse(it, p), Maverick: it.Maverick}, true
}

// slotVariant returns the variant of the copy in a slot. icons is false
// when the caller knows that the copy has no bonus icons.
func (x *Index) slotVariant(t *variantIDs, slot uint32, icons bool) (variantID, bool) {
	return x.copyVariant(t, slot, x.slotPrint(slot), icons)
}

// copyVariant is slotVariant for a caller that has the print of the slot,
// plus 1.
func (x *Index) copyVariant(t *variantIDs, slot uint32, sp uint16, icons bool) (variantID, bool) {
	if sp == 0 || int(sp) > len(t.base) || t.base[sp-1] < 0 {
		return 0, false
	}
	id := variantID(uint64(t.base[sp-1]) << 32)
	if icons {
		id |= variantID(x.iconID(t, slot))
	}
	return id, true
}

// iconID returns the number of the bonus icons of a slot in printed
// order, or 0 for none. It caches the numbers, because the full count
// reads millions of slots with icons.
func (x *Index) iconID(t *variantIDs, slot uint32) uint32 {
	if i, ok := x.s.BonusOrder[slot]; ok && int(i) < len(x.s.BonusOrders) {
		n, ok := t.orders[i]
		if !ok {
			n = t.intern(x.printedBonus(strings.Split(x.s.BonusOrders[i], ",")))
			t.orders[i] = n
		}
		return n
	}
	run := iconRun{}
	for icon, bms := range x.s.Bonus {
		// bms[k] has the slots with more than k icons of the kind.
		for _, bm := range bms {
			if !bm.Contains(slot) {
				break
			}
			if run.kind != "" && run.kind != icon {
				return t.intern(x.printedBonus(x.slotBonus(slot)))
			}
			run.kind = icon
			run.n++
		}
	}
	if run.n == 0 {
		return 0
	}
	return t.runID(run)
}

// runID returns the icon number of n icons of one kind.
func (t *variantIDs) runID(run iconRun) uint32 {
	n, ok := t.kinds[run]
	if !ok {
		icons := make([]string, run.n)
		for i := range icons {
			icons[i] = run.kind
		}
		n = t.intern(icons)
		t.kinds[run] = n
	}
	return n
}

// intern returns the number of an icon order.
func (t *variantIDs) intern(icons []string) uint32 {
	order := strings.Join(icons, ",")
	n, ok := t.icons[order]
	if !ok {
		n = uint32(len(t.icons))
		t.icons[order] = n
	}
	return n
}

// variantCount is the number of copies of a variant, and the slot plus 1 of
// its one copy. slot is 0 when the variant has more copies, or when Apply
// removed the copy that it knew and the other copy is still to find.
type variantCount struct{ n, slot uint32 }

// TrackUnique counts the copies of each variant, so that each later Apply
// moves the unique marks of the decks that it changes. Before it, Apply
// leaves those marks stale, and TrackUnique sets them again. A snapshot
// that has the counts needs no TrackUnique. It counts by
// bitmaps under the read lock, in about 0.3 s on the full catalog. It
// reports false if an Apply ran meanwhile.
func (x *Index) TrackUnique() bool {
	x.mu.RLock()
	if x.variantCounts != nil {
		// The snapshot had the counts (loadVariants).
		x.mu.RUnlock()
		return true
	}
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
// lock, and only one caller at a time changes x.vids: TrackUnique and Apply
// do not run at the same time.
func (x *Index) countVariants() map[variantID]variantCount {
	vc := variantCounter{x: x, t: x.variantTable(), counts: map[variantID]variantCount{}}
	mixed, anyIcon := x.iconSlots()
	vc.plain(anyIcon)
	vc.runs(mixed)
	it := mixed.Iterator()
	for it.HasNext() {
		slot := it.Next()
		vc.add(slot, x.iconID(vc.t, slot))
	}
	return vc.counts
}

// iconSlots returns the copies with icons of two or more kinds, and the
// copies with any icon.
func (x *Index) iconSlots() (mixed, anyIcon *roaring.Bitmap) {
	mixed, anyIcon = roaring.New(), roaring.New()
	for slot := range x.s.BonusOrder {
		mixed.Add(slot)
	}
	for _, bms := range x.s.Bonus {
		if len(bms) > 0 {
			mixed.Or(roaring.And(anyIcon, bms[0]))
			anyIcon.Or(bms[0])
		}
	}
	return mixed, anyIcon
}

// variantCounter fills the counts of countVariants.
type variantCounter struct {
	x      *Index
	t      *variantIDs
	counts map[variantID]variantCount
}

// plain counts the copies without icons by bitmap cardinality per print,
// so that the count does not read the 130 million slots one by one.
func (vc *variantCounter) plain(anyIcon *roaring.Bitmap) {
	for b, prints := range vc.t.basePrints {
		var n uint64
		var one uint32
		for _, pi := range prints {
			if pi >= vc.x.printCount() {
				continue
			}
			bm := vc.x.printBM(pi)
			k := bm.GetCardinality() - bm.AndCardinality(anyIcon)
			if n == 0 && k == 1 {
				one = roaring.AndNot(bm, anyIcon).Minimum()
			}
			n += k
		}
		if n > 0 {
			c := variantCount{n: uint32(n)}
			if n == 1 {
				c.slot = one + 1
			}
			vc.counts[variantID(uint64(b)<<32)] = c
		}
	}
}

// runs counts the copies with icons of one kind. Bonus[kind][k] has the
// slots with more than k icons of the kind, so the slots with exactly k+1
// icons are a difference.
func (vc *variantCounter) runs(mixed *roaring.Bitmap) {
	for kind, bms := range vc.x.s.Bonus {
		for k, bm := range bms {
			exact := roaring.AndNot(bm, mixed)
			if k+1 < len(bms) {
				exact.AndNot(bms[k+1])
			}
			if exact.IsEmpty() {
				continue
			}
			icon := vc.t.runID(iconRun{kind: kind, n: k + 1})
			it := exact.Iterator()
			for it.HasNext() {
				vc.add(it.Next(), icon)
			}
		}
	}
}

// add counts the copy in a slot with an icon number.
func (vc *variantCounter) add(slot, icon uint32) {
	t := vc.t
	sp := vc.x.slotPrint(slot)
	if sp == 0 || int(sp) > len(t.base) || t.base[sp-1] < 0 {
		return
	}
	id := variantID(uint64(t.base[sp-1])<<32 | uint64(icon))
	c := vc.counts[id]
	addCopy(&c, slot)
	vc.counts[id] = c
}

// addCopy counts one more copy of a variant.
func addCopy(c *variantCount, slot uint32) {
	c.n++
	c.slot = 0
	if c.n == 1 {
		c.slot = slot + 1
	}
}

// syncUnique sets the unique marks from x.variantCounts. It reads only the
// marked copies and the variants with one copy. The caller holds the write
// lock.
func (x *Index) syncUnique() {
	t := x.variantTable()
	var off []uint32
	it := x.s.Unique.Iterator()
	for it.HasNext() {
		slot := it.Next()
		id, ok := x.slotVariant(t, slot, true)
		if !ok || x.variantCounts[id].slot != slot+1 {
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
	before map[variantID]uint32
	seen   map[uint32]bool
	decks  []uint32
}

func (x *Index) newUniqueUpdate() *uniqueUpdate {
	if x.variantCounts == nil {
		return nil
	}
	return &uniqueUpdate{x: x, before: map[variantID]uint32{}, seen: map[uint32]bool{}}
}

// remove takes the copies of a known deck out of the counts. Only the first
// call for a deck reads it: a later call sees copies of this Apply, which
// can have prints that x.vids does not have yet.
func (u *uniqueUpdate) remove(d uint32) {
	if u == nil || u.seen[d] {
		return
	}
	u.add(d)
	x := u.x
	for i := range uint32(Stride) {
		slot := d*Stride + i
		if id, ok := x.slotVariant(x.vids, slot, true); ok {
			u.change(id, slot, false)
		}
	}
}

// add records a deck whose copies finish counts.
func (u *uniqueUpdate) add(d uint32) {
	if u != nil && !u.seen[d] {
		u.seen[d] = true
		u.decks = append(u.decks, d)
	}
}

func (u *uniqueUpdate) change(id variantID, slot uint32, add bool) {
	counts := u.x.variantCounts
	c := counts[id]
	if _, ok := u.before[id]; !ok {
		u.before[id] = 0
		if c.n == 1 {
			u.before[id] = c.slot
		}
	}
	switch {
	case add:
		addCopy(&c, slot)
	case c.slot == slot+1:
		c.n--
		c.slot = 0
	default:
		c.n--
	}
	if c.n == 0 {
		delete(counts, id)
		return
	}
	counts[id] = c
}

// finish counts the copies of the decks of the Apply, and moves the marks
// of the variants that changed. It removes the old marks first, so that a
// slot that now has another unique variant keeps its new mark.
func (u *uniqueUpdate) finish() {
	if u == nil || len(u.decks) == 0 {
		return
	}
	x := u.x
	t := x.variantTable()
	for _, d := range u.decks {
		for i := range uint32(Stride) {
			slot := d*Stride + i
			if id, ok := x.slotVariant(t, slot, true); ok {
				u.change(id, slot, true)
			}
		}
	}
	marks := make([]uint32, 0, len(u.before))
	for id, old := range u.before {
		now := uint32(0)
		if c, ok := x.variantCounts[id]; ok && c.n == 1 {
			if c.slot == 0 {
				if s, found := x.find(t, id); found {
					c.slot = s + 1
					x.variantCounts[id] = c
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

// find returns the slot of a copy of a variant. It reads the slots of the
// prints of its base, so Apply calls it only when a variant goes from two
// copies to one.
func (x *Index) find(t *variantIDs, id variantID) (uint32, bool) {
	for _, pi := range t.basePrints[id>>32] {
		if pi >= x.printCount() {
			continue
		}
		it := x.printBM(pi).Iterator()
		for it.HasNext() {
			slot := it.Next()
			// The copies of a print are in many chunks: the print is known,
			// and a read of it would decode each of them.
			if v, ok := x.copyVariant(t, slot, uint16(pi)+1, true); ok && v == id {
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

// variantRow is one variant count of a snapshot: the base and icon numbers
// of its variantID, the count, and the slot plus 1 of its one copy.
type variantRow struct {
	Base, Icon, N, Slot uint32
}

// variantRows returns the variant counts and the icon orders by number,
// for a snapshot, or nothing before the count. The base numbers follow the
// order of the prints, so a load of the same prints makes the same ones.
func (x *Index) variantRows() ([]variantRow, []string) {
	if x.variantCounts == nil || x.vids == nil {
		return nil, nil
	}
	orders := make([]string, len(x.vids.icons))
	for o, n := range x.vids.icons {
		orders[n] = o
	}
	rows := make([]variantRow, 0, len(x.variantCounts))
	for id, c := range x.variantCounts {
		rows = append(
			rows,
			variantRow{Base: uint32(id >> 32), Icon: uint32(id), N: c.n, Slot: c.slot},
		)
	}
	slices.SortFunc(rows, func(a, b variantRow) int {
		return cmp.Or(cmp.Compare(a.Base, b.Base), cmp.Compare(a.Icon, b.Icon))
	})
	return rows, orders
}

// loadVariants makes variantCounts from the counts of a snapshot. It drops
// counts that do not fit the prints, and TrackUnique then counts again.
func (x *Index) loadVariants() {
	rows, orders := x.s.variants, x.s.iconOrders
	x.s.variants, x.s.iconOrders = nil, nil
	if len(rows) == 0 || len(orders) == 0 || orders[0] != "" {
		return
	}
	t := x.variantTable()
	counts := make(map[variantID]variantCount, len(rows))
	for _, r := range rows {
		if int(r.Base) >= len(t.basePrints) || int(r.Icon) >= len(orders) || r.N == 0 {
			x.vids = nil
			return
		}
		counts[variantID(uint64(r.Base)<<32|uint64(r.Icon))] = variantCount{n: r.N, slot: r.Slot}
	}
	icons := make(map[string]uint32, len(orders))
	for n, o := range orders {
		icons[o] = uint32(n)
	}
	t.icons = icons
	x.variantCounts = counts
}
