package deckindex

import (
	"math"
	"slices"
	"strings"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/query"
)

// The bonus bitmaps (snapshot.Bonus) count the icons of each kind on a
// copy, but they lose the order of the icons. Master Vault gives the icons
// of a copy in the order that the card shows them, and an image of the
// enhanced card needs that order. A copy with icons of only one kind has
// one order, so the index keeps the order only of a copy with icons of two
// or more kinds: BonusOrder maps its slot to an entry of BonusOrders.

// setBonusOrder keeps the order of the bonus icons of a slot.
func (x *Index) setBonusOrder(slot uint32, icons []string) {
	key := strings.Join(icons, ",")
	if x.orderIdx == nil {
		x.orderIdx = make(map[string]uint16, len(x.s.BonusOrders))
		for i, o := range x.s.BonusOrders {
			x.orderIdx[o] = uint16(i)
		}
	}
	i, ok := x.orderIdx[key]
	if !ok {
		if len(x.s.BonusOrders) > math.MaxUint16 {
			// More orders than an index can name: the copy shows its
			// icons sorted, as before.
			return
		}
		i = uint16(len(x.s.BonusOrders))
		x.s.BonusOrders = append(x.s.BonusOrders, key)
		x.orderIdx[key] = i
	}
	if x.s.BonusOrder == nil {
		x.s.BonusOrder = map[uint32]uint16{}
	}
	x.s.BonusOrder[slot] = i
}

// slotBonus returns the bonus icons of a slot, one entry per icon, in the
// Master Vault order.
func (x *Index) slotBonus(slot uint32) []string {
	if i, ok := x.s.BonusOrder[slot]; ok && int(i) < len(x.s.BonusOrders) {
		return strings.Split(x.s.BonusOrders[i], ",")
	}
	// The icons are all of one kind, so any order is the same.
	var out []string
	for icon, bms := range x.s.Bonus {
		for _, bm := range bms {
			if bm.Contains(slot) {
				out = append(out, icon)
			}
		}
	}
	slices.Sort(out)
	return out
}

// bonusOrderColumns returns BonusOrder as two columns sorted by slot, for
// the snapshot stream.
func bonusOrderColumns(m map[uint32]uint16) ([]uint32, []uint16) {
	slots := make([]uint32, 0, len(m))
	for s := range m {
		slots = append(slots, s)
	}
	slices.Sort(slots)
	idx := make([]uint16, len(slots))
	for i, s := range slots {
		idx[i] = m[s]
	}
	return slots, idx
}

// KeyOrder is the key of bonus: for icons in the order that the card shows
// them: card(bonus:order:capture,draw) matches a copy with a capture icon and
// a draw icon after it, with any other icons around them. house matches any
// house icon. The printed Æmber does not count.
const KeyOrder = "order"

// fieldBonusOrder is the old field of an icon order: bonusorder:"a,b" is
// bonus:order:a,b.
const fieldBonusOrder = "bonusorder"

// orderSlots returns the slots that have the icons of a bonus:order: term in
// that order.
func (x *Index) orderSlots(st *stop, t *query.Term) *roaring.Bitmap {
	keys := strings.Split(t.Value.Text, ",")
	match := make([]bool, len(x.s.BonusOrders))
	for i, o := range x.s.BonusOrders {
		match[i] = x.inOrder(strings.Split(o, ","), keys)
	}
	// The slots of BonusOrder have icons of two or more kinds. Every other
	// slot with icons has one kind, so its order is that kind n times.
	out := roaring.New()
	multi := roaring.New()
	st.tick(len(x.s.BonusOrder))
	for slot, i := range x.s.BonusOrder {
		multi.Add(slot)
		if int(i) < len(match) && match[i] {
			out.Add(slot)
		}
	}
	n := len(keys)
	for kind, bms := range x.s.Bonus {
		if len(bms) >= n && x.inOrder(slices.Repeat([]string{kind}, n), keys) {
			out.Or(roaring.AndNot(bms[n-1], multi))
		}
	}
	return out
}

// inOrder reports whether the icon kinds have a match for each key, in the
// order of the keys.
func (x *Index) inOrder(kinds, keys []string) bool {
	for _, k := range kinds {
		if len(keys) == 0 {
			break
		}
		if x.iconMatch(k, keys[0]) {
			keys = keys[1:]
		}
	}
	return len(keys) == 0
}
