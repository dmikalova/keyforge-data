package deckindex

import (
	"strings"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/cardquery"
	"github.com/dmikalova/keyforge-data/variants"
)

// EachDeckVariants calls fn with the set slug and the variant keys of the
// 36 cards of each deck. It skips the copies of a card object that the
// dataset does not have, and returns their number. fn must not keep keys:
// the next call reuses it.
func (x *Index) EachDeckVariants(fn func(set string, keys []variants.Key)) int {
	x.mu.RLock()
	defer x.mu.RUnlock()
	vx := x.newVariantReader()
	skipped := 0
	keys := make([]variants.Key, 0, Stride)
	for d := range uint32(len(x.s.DeckIDs)) {
		var n int
		keys, n = vx.deck(d, keys[:0])
		skipped += n
		fn(vx.deckSet(d), keys)
	}
	return skipped
}

// DeckVariants returns the set slug and the variant keys of one deck, for a
// tally that adds the new decks (variants.Tally.Add).
func (x *Index) DeckVariants(id string) (string, []variants.Key, bool) {
	key, ok := ParseID(id)
	if !ok {
		return "", nil, false
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	d, ok := x.byID.find(x.s.DeckIDs, key)
	if !ok {
		return "", nil, false
	}
	vx := x.newVariantReader()
	keys, _ := vx.deck(d, nil)
	return vx.deckSet(d), keys, true
}

// variantReader reads the variant keys of decks. The caller holds the read
// lock.
type variantReader struct {
	x *Index
	// slots are the slots of the keys of the last deck call.
	slots []uint32
	// iconSlots are the slots with one or more bonus icons.
	iconSlots *roaring.Bitmap
	setSlugs  map[uint16]string
	// cardPrints are the print indexes of each card ID, for find.
	cardPrints map[string][]int
}

func (x *Index) newVariantReader() *variantReader {
	vx := &variantReader{x: x, iconSlots: roaring.New(), setSlugs: map[uint16]string{}}
	for _, bms := range x.s.Bonus {
		if len(bms) > 0 {
			vx.iconSlots.Or(bms[0])
		}
	}
	return vx
}

func (vx *variantReader) deckSet(d uint32) string {
	exp := vx.x.s.Expansion[d]
	slug, ok := vx.setSlugs[exp]
	if !ok {
		s, _ := vx.x.SetOfExpansion(int(exp))
		slug = s.Slug
		vx.setSlugs[exp] = slug
	}
	return slug
}

// deck appends the keys of the deck's 36 cards to keys. It also returns the
// number of copies that it skipped.
func (vx *variantReader) deck(d uint32, keys []variants.Key) ([]variants.Key, int) {
	set := vx.deckSet(d)
	skipped := 0
	vx.slots = vx.slots[:0]
	for i := range uint32(Stride) {
		slot := d*Stride + i
		k, ok, skip := vx.slotKey(slot, set)
		if skip {
			skipped++
		}
		if !ok {
			continue
		}
		keys = append(keys, k)
		vx.slots = append(vx.slots, slot)
	}
	return keys, skipped
}

// slotKey returns the variant key of the copy in a slot of a deck of the
// set. ok is false for an empty slot, a card that no deck counts, and a
// card object that the dataset does not have. skip is true for the last.
func (vx *variantReader) slotKey(slot uint32, set string) (k variants.Key, ok, skip bool) {
	x := vx.x
	p, ok := x.deckPrint(slot)
	if !ok {
		return variants.Key{}, false, false
	}
	it := x.items[x.s.SlotPrint[slot]-1]
	if it.Printing == nil {
		return variants.Key{}, false, true
	}
	k = variants.Key{
		Card:     it.Card.ID,
		House:    printedHouse(it, p),
		Set:      it.Printing.Set,
		DeckSet:  set,
		Maverick: it.Maverick,
		Legacy:   x.s.Legacy.Contains(slot),
	}
	if vx.iconSlots.Contains(slot) {
		k.Icons = strings.Join(x.printedBonus(x.slotBonus(slot)), ",")
	}
	return k, true, false
}

// printedHouse returns the house that the copy shows: the deck house of a
// maverick, of a moved copy, and of a printing in the house of the deck.
func printedHouse(it *cardquery.Item, p Print) string {
	if it.Maverick || p.Moved || it.Printing.House == cardquery.HouseNone {
		return p.DeckHouse
	}
	return cardquery.PrintHouse(it.Card, it.Printing)
}

// CardTitles returns the title of each card ID, for the variant reports.
func (x *Index) CardTitles() map[string]string {
	x.mu.RLock()
	defer x.mu.RUnlock()
	out := make(map[string]string, len(x.s.Cards))
	for _, c := range x.s.Cards {
		out[c.ID] = c.Title
	}
	return out
}

// printedBonus returns the bonus icons in the order that the card prints
// them. Master Vault gives the icons in any order, but a card prints its
// house icons first, before the other icons and the printed Æmber.
func (x *Index) printedBonus(icons []string) []string {
	out := make([]string, 0, len(icons))
	for _, ic := range icons {
		if x.isHouseIcon(ic) {
			out = append(out, ic)
		}
	}
	for _, ic := range icons {
		if !x.isHouseIcon(ic) {
			out = append(out, ic)
		}
	}
	return out
}

func (x *Index) isHouseIcon(icon string) bool {
	_, ok := x.houseIdx[cardquery.HouseSlug(icon)]
	return ok
}
