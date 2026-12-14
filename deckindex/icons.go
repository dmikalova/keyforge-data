package deckindex

import (
	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/cardquery"
	"github.com/dmikalova/keyforge-data/query"
)

// IconHouse is the icon key of every house icon: bonus:house matches a copy
// with a house enhancement of any house.
const IconHouse = "house"

// FieldIcons is the card subquery field of all icons of a copy: the printed
// bonus icons of the card and the bonus icons of the copy.
// card(icons:amber>=2) matches a copy with 2 or more Æmber icons, printed
// or enhanced. Only Æmber is a printed icon in the dataset.
const FieldIcons = "icons"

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
// more than k icons that match the key. With printed set, the printed Æmber
// of the card counts too.
func (x *Index) iconLevels(key string, printed bool) []*roaring.Bitmap {
	var levels []*roaring.Bitmap
	// add adds 1 icon, times times, to each slot of slots.
	add := func(slots *roaring.Bitmap, times int) {
		for range times {
			if len(levels) == 0 || levels[len(levels)-1].Intersects(slots) {
				levels = append(levels, roaring.New())
			}
			for k := len(levels) - 1; k > 0; k-- {
				levels[k].Or(roaring.And(levels[k-1], slots))
			}
			levels[0].Or(slots)
		}
	}
	for kind, bms := range x.s.Bonus {
		if !x.iconMatch(kind, key) {
			continue
		}
		for _, bm := range bms {
			add(bm, 1)
		}
	}
	if printed && x.iconMatch(iconAmber, key) {
		// The slots of the cards with printed Æmber, by the amount.
		byAmount := map[int]*roaring.Bitmap{}
		for i, p := range x.s.Prints {
			if a := x.s.Cards[p.Card].Aember; a > 0 {
				if byAmount[a] == nil {
					byAmount[a] = roaring.New()
				}
				byAmount[a].Or(x.s.PrintSlots[i])
			}
		}
		for a, slots := range byAmount {
			add(slots, a)
		}
	}
	for len(levels) > 0 && levels[len(levels)-1].IsEmpty() {
		levels = levels[:len(levels)-1]
	}
	return levels
}

// levelsMatch returns the slots whose icon count passes pred.
func (x *Index) levelsMatch(levels []*roaring.Bitmap, pred func(int) bool) *roaring.Bitmap {
	out := roaring.New()
	if pred(0) {
		if len(levels) == 0 {
			return x.allSlots.Clone()
		}
		out = roaring.AndNot(x.allSlots, levels[0])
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
