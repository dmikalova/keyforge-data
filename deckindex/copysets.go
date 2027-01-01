package deckindex

import (
	"slices"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/cardquery"
)

// copySets has the copies that a query would find only in a pass over the
// decks. The snapshot has them, and Apply reads the decks that it changed,
// so no query makes them.
type copySets struct {
	// amber has at a-1 the copies with bonus Æmber of a card with a or more
	// printed Æmber.
	amber []*roaring.Bitmap
	// outside has the copies in a house that their deck does not have
	// (OddOutsideHouses), and wrong the copies of OddWrongHouse.
	outside, wrong *roaring.Bitmap
}

// makeCopySets makes the sets from all the decks.
func (x *Index) makeCopySets() {
	x.copies = copySets{outside: roaring.New(), wrong: roaring.New()}
	bonus := x.amberSlotsOf()
	for a := 1; ; a++ {
		var prints []int
		for i := range x.s.Prints {
			if x.printedAmber(i) >= a {
				prints = append(prints, i)
			}
		}
		if len(prints) == 0 {
			break
		}
		bm := x.printsOr(nil, prints)
		bm.And(bonus)
		x.copies.amber = append(x.copies.amber, bm)
	}
	houses, legacy := x.printHouses(), x.s.Legacy.Iterator()
	x.eachDeck(func(d uint32, prints []uint16) {
		for i, p := range prints {
			if p != 0 && x.isOutside(d, houses[p-1]) {
				x.copies.outside.Add(d*Stride + uint32(i))
			}
		}
		if legacyIn(legacy, d) {
			x.copies.wrong.AddMany(x.wrongHouseCopies(d, prints))
		}
	})
}

// updateCopySets reads the decks that Apply changed again.
func (x *Index) updateCopySets(decks []uint32) {
	levels := x.bonusLevels(iconAmber)
	for _, d := range decks {
		first := uint64(d) * Stride
		for _, bm := range x.copies.amber {
			bm.RemoveRange(first, first+Stride)
		}
		x.copies.outside.RemoveRange(first, first+Stride)
		x.copies.wrong.RemoveRange(first, first+Stride)
		prints := x.deckPrints(d)
		for i, p := range prints {
			if p == 0 {
				continue
			}
			slot := uint32(first) + uint32(i)
			if x.isOutside(d, x.printHouseIdx(int(p-1))) {
				x.copies.outside.Add(slot)
			}
			n := x.printedAmber(int(p - 1))
			if n == 0 || !slices.ContainsFunc(levels, func(bm *roaring.Bitmap) bool {
				return bm.Contains(slot)
			}) {
				continue
			}
			for len(x.copies.amber) < n {
				x.copies.amber = append(x.copies.amber, roaring.New())
			}
			for a := range n {
				x.copies.amber[a].Add(slot)
			}
		}
		if legacyIn(x.s.Legacy.Iterator(), d) {
			x.copies.wrong.AddMany(x.wrongHouseCopies(d, prints[:]))
		}
	}
}

// copyFacts are the facts of a print that the sets read from its card.
type copyFacts struct {
	amber    int
	house    int
	deckCard bool
	oldHouse bool
}

// copyFacts returns the facts of each print. RefreshCards makes the sets
// again only when they change.
func (x *Index) copyFacts() []copyFacts {
	out := make([]copyFacts, len(x.s.Prints))
	for i := range out {
		_, ok := x.deckPrintOf(uint16(i + 1))
		out[i] = copyFacts{
			amber:    x.printedAmber(i),
			house:    x.printHouseIdx(i),
			deckCard: ok,
			oldHouse: legacyOldHouse[x.s.Cards[x.s.Prints[i].Card].Title],
		}
	}
	return out
}

// printedAmber returns the Æmber that the card of a print has on it.
func (x *Index) printedAmber(pi int) int {
	if c := x.s.Prints[pi].Card; int(c) < len(x.s.Cards) {
		return x.s.Cards[c].Aember
	}
	return 0
}

// amberSlotsOf returns the copies with bonus Æmber: a new bitmap.
func (x *Index) amberSlotsOf() *roaring.Bitmap {
	return roaring.FastOr(x.bonusLevels(iconAmber)...)
}

// legacyIn reports whether a deck has a legacy copy. Only a legacy copy can
// be in a wrong house, and few decks have one. A pass over the decks gives
// one iterator of the legacy copies to each call.
func legacyIn(it roaring.IntPeekable, d uint32) bool {
	it.AdvanceIfNeeded(d * Stride)
	return it.HasNext() && it.PeekNext() < (d+1)*Stride
}

// printHouses returns printHouseIdx of each print.
func (x *Index) printHouses() []int {
	out := make([]int, len(x.s.Prints))
	for i := range out {
		out[i] = x.printHouseIdx(i)
	}
	return out
}

// printHouseIdx returns the index in Houses of the house that Master Vault
// gives a print, noHouse, or anyHouse.
func (x *Index) printHouseIdx(pi int) int {
	p := x.s.Prints[pi]
	if p.NonDeck || x.s.Cards[p.Card].HasFlag(cardquery.FlagReference) {
		return anyHouse
	}
	return x.mvHouseIdx(p)
}

// isOutside reports whether a copy in house h is outside the houses of its
// deck.
func (x *Index) isOutside(d uint32, h int) bool {
	a := x.s.DeckHouses[d*3 : d*3+3]
	return h != anyHouse && h != int(a[0]) && h != int(a[1]) && h != int(a[2])
}

// wrongHouseCopies returns the slots of the legacy copies in a house of
// their deck with more than 12 cards, in a deck with a house of fewer than
// 12 cards (OddWrongHouse). If the house has a known card (legacyOldHouse),
// only its copies count.
func (x *Index) wrongHouseCopies(d uint32, prints []uint16) []uint32 {
	// A deck has copies of few houses, so a list is faster than a map.
	type count struct {
		house string
		n     int
	}
	var counts []count
	of := func(house string) *count {
		for i := range counts {
			if counts[i].house == house {
				return &counts[i]
			}
		}
		counts = append(counts, count{house: house})
		return &counts[len(counts)-1]
	}
	for _, pi := range prints {
		if p, ok := x.deckPrintOf(pi); ok {
			of(p.mvHouse()).n++
		}
	}
	short := slices.ContainsFunc(x.s.DeckHouses[d*3:d*3+3], func(h uint8) bool {
		n := of(x.s.Houses[h]).n
		return n > 0 && n < deckCards
	})
	if !short {
		return nil
	}
	var all, known []uint32
	for i, pi := range prints {
		slot := d*Stride + uint32(i)
		p, ok := x.deckPrintOf(pi)
		if !ok || of(p.mvHouse()).n <= deckCards || !x.s.Legacy.Contains(slot) {
			continue
		}
		all = append(all, slot)
		if legacyOldHouse[x.s.Cards[p.Card].Title] {
			known = append(known, slot)
		}
	}
	// A known card (legacyOldHouse) is the wrong copy. Without one, any
	// legacy copy of the house can be.
	if len(known) > 0 {
		return known
	}
	return all
}
