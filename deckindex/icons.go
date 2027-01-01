package deckindex

import (
	"strconv"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/cardquery"
	"github.com/dmikalova/keyforge-data/query"
)

// IconHouse is the icon key of every house icon: bonus:house matches a copy
// with a house enhancement of any house.
const IconHouse = "house"

// fieldIcons is the old field of the printed and the bonus icons together:
// icons:amber is amber, and icons:draw is bonus:draw, because a card prints
// only Æmber.
const fieldIcons = "icons"

// PartPrinted is the part of amber: that is printed on the cards:
// amber:printed>=8. amber: alone counts the bonus Æmber of the copies too,
// and bonus:amber counts only that.
const PartPrinted = "printed"

// amberPrinted is the sort key of the printed Æmber.
const amberPrinted = FieldAmber + ":" + PartPrinted

// iconAmber is the Æmber icon kind, in the spelling of Master Vault.
// oldIconAmber is the spelling of the card data, which a query can use.
const (
	iconAmber    = "amber"
	oldIconAmber = "aember"
)

// iconCanon writes the old spelling of the Æmber icon as amber.
var iconCanon = map[string]string{oldIconAmber: iconAmber}

// amberIcon returns the icon kind with aember spelled amber, so both
// spellings of the data match both spellings of a query.
func amberIcon(k string) string {
	if k == oldIconAmber {
		return iconAmber
	}
	return k
}

// iconMatch reports whether a bonus icon kind matches an icon key: the same
// icon, any house icon for IconHouse, or any icon for an empty key.
func (x *Index) iconMatch(kind, key string) bool {
	switch k := query.Normalize(key); k {
	case "":
		return true
	case IconHouse:
		_, ok := x.houseIdx[cardquery.HouseSlug(kind)]
		return ok
	default:
		return amberIcon(query.Normalize(kind)) == amberIcon(k)
	}
}

// iconLevels returns the slots by icon count: levels[k] has the slots with
// more than k icons that match the key.
func (x *Index) iconLevels(key string) []*roaring.Bitmap {
	var levels []*roaring.Bitmap
	for _, slots := range x.bonusLevels(key) {
		if len(levels) == 0 || levels[len(levels)-1].Intersects(slots) {
			levels = append(levels, roaring.New())
		}
		for k := len(levels) - 1; k > 0; k-- {
			levels[k].Or(roaring.And(levels[k-1], slots))
		}
		levels[0].Or(slots)
	}
	for len(levels) > 0 && levels[len(levels)-1].IsEmpty() {
		levels = levels[:len(levels)-1]
	}
	return levels
}

// amberSlots returns the slots whose Æmber passes pred: the printed Æmber of
// the card, and the bonus Æmber unless only the printed part counts.
func (x *Index) amberSlots(st *stop, printedOnly bool, pred func(int) bool) *roaring.Bitmap {
	var prints []int
	for i := range x.s.Prints {
		st.tick(1)
		if pred(x.printedAmber(i)) {
			prints = append(prints, i)
		}
	}
	out := x.printsOr(st, prints)
	if printedOnly {
		return out
	}
	// Few copies have bonus Æmber, so a walk tests each of them.
	levels := x.iconLevels(iconAmber)
	if len(levels) == 0 {
		return out
	}
	out.AndNot(levels[0])
	byPrinted := x.copies.amber
	for k := range levels {
		exact := levels[k]
		if k+1 < len(levels) {
			exact = roaring.AndNot(exact, levels[k+1])
		}
		// A copy of exact has k+1 bonus Æmber, and the copies of byPrinted
		// give its printed Æmber a.
		for a := range len(byPrinted) + 1 {
			if !pred(a + k + 1) {
				continue
			}
			part := exact
			if a > 0 {
				part = roaring.And(exact, byPrinted[a-1])
			}
			if a < len(byPrinted) {
				part = roaring.AndNot(part, byPrinted[a])
			}
			out.Or(part)
		}
	}
	return out
}

// amberTotals returns the Æmber of each deck, printed and bonus. The
// snapshot has the printed stat, so the sum is made at the first query that
// needs it, and the cache keeps it.
func (x *Index) amberTotals(st *stop) *column {
	key := "amber:" + strconv.FormatInt(x.delta, 10)
	if v, ok := x.cache.get(key); ok {
		return v.(*column)
	}
	sums := x.bonusCounts(st, iconAmber)
	if printed := x.statCol(statAember); printed != nil {
		for d := range sums {
			sums[d] += printed.at(uint32(d))
		}
	}
	col := columnOf(sums)
	x.cache.put(key, col)
	return col
}

// levelsMatch returns the slots whose icon count passes pred.
func (x *Index) levelsMatch(levels []*roaring.Bitmap, pred func(int) bool) *roaring.Bitmap {
	out := roaring.New()
	if pred(0) {
		if len(levels) == 0 {
			return x.copySlots()
		}
		out = x.otherSlots(levels[0])
	}
	for k, bm := range levels {
		if !pred(k + 1) {
			continue
		}
		exact := bm
		if k+1 < len(levels) {
			exact = roaring.AndNot(bm, levels[k+1])
		}
		out.Or(exact)
	}
	return out
}
