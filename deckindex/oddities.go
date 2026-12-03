package deckindex

import (
	"cmp"
	"slices"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/cardquery"
)

// The kinds of Master Vault data errors that the index finds in the decks.
const (
	// OddHouselessMaverick is a card without a house that Master Vault marks
	// as a maverick. A card without a house cannot be a maverick.
	OddHouselessMaverick = "houseless maverick"
	// OddMaverickOwnHouse is a maverick copy in the house of its own
	// printing.
	OddMaverickOwnHouse = "maverick in its own house"
	// OddOutsideHouses is a copy in a house that the deck does not have, for
	// example a legacy card of a Tokens of Change deck that Master Vault
	// keeps in its old house, where the printed deck has it in Redemption.
	OddOutsideHouses = "copy outside the deck's houses"
)

// Oddity is one Master Vault data error of one card object.
type Oddity struct {
	Kind  string
	Title string
	// Set and Number are the printing of the card object, if the dataset
	// has it.
	Set    string
	Number string
	// MVID is the Master Vault card object.
	MVID string
	// House is the house that Master Vault gives the copy.
	House string
	// Detail says more, for example the houses of a deck.
	Detail string
	// Decks is the number of decks with the error, and Sample is some of
	// them.
	Decks  int
	Sample []string
}

// Oddities returns the Master Vault data errors in the decks, each with up
// to sample deck IDs. The anomalies are in any house, and the 12-card decks
// of Martian Civil War are a product, so they are not errors.
func (x *Index) Oddities(sample int) []Oddity {
	x.mu.RLock()
	defer x.mu.RUnlock()
	var out []Oddity
	for i := range x.s.Prints {
		if o, ok := x.printOddity(i, sample); ok {
			out = append(out, o)
		}
	}
	out = append(out, x.outsideHouses(sample)...)
	slices.SortFunc(out, func(a, b Oddity) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(b.Decks, a.Decks),
			cmp.Compare(a.Title, b.Title), cmp.Compare(a.MVID, b.MVID))
	})
	return out
}

// printOddity checks the maverick flag of one card object.
func (x *Index) printOddity(i, sample int) (Oddity, bool) {
	p := x.s.Prints[i]
	if !p.Maverick || p.NonDeck {
		return Oddity{}, false
	}
	c := &x.s.Cards[p.Card]
	kind := ""
	switch {
	case c.House == "" || c.HasFlag(cardquery.FlagHouseless):
		kind = OddHouselessMaverick
	case p.DeckHouse == x.printHouse(p):
		kind = OddMaverickOwnHouse
	default:
		return Oddity{}, false
	}
	o := x.oddity(kind, p)
	o.Decks, o.Sample = x.decksOf(x.s.PrintSlots[i], sample)
	return o, o.Decks > 0
}

// outsideHouses finds the copies in a house that their deck does not have.
// It groups them by card object.
func (x *Index) outsideHouses(sample int) []Oddity {
	byPrint := map[uint16]*roaring.Bitmap{}
	it := x.outsideSlots().Iterator()
	for it.HasNext() {
		slot := it.Next()
		pi := x.s.SlotPrint[slot] - 1
		if byPrint[pi] == nil {
			byPrint[pi] = roaring.New()
		}
		byPrint[pi].Add(slot)
	}
	out := make([]Oddity, 0, len(byPrint))
	for pi, slots := range byPrint {
		o := x.oddity(OddOutsideHouses, x.s.Prints[pi])
		o.Decks, o.Sample = x.decksOf(slots, sample)
		if x.s.Legacy.Intersects(slots) {
			o.Detail = "legacy copy"
		}
		out = append(out, o)
	}
	return out
}

// CardDecks returns the number of decks with a Master Vault card object,
// and up to sample of their IDs.
func (x *Index) CardDecks(mvid string, sample int) (int, []string) {
	x.mu.RLock()
	defer x.mu.RUnlock()
	pi, ok := x.byMVID[mvid]
	if !ok {
		return 0, nil
	}
	return x.decksOf(x.s.PrintSlots[pi], sample)
}

func (x *Index) oddity(kind string, p Print) Oddity {
	c := &x.s.Cards[p.Card]
	o := Oddity{Kind: kind, Title: c.Title, MVID: p.MVID, House: p.DeckHouse}
	if p.Printing >= 0 {
		pr := c.Printings[p.Printing]
		o.Set, o.Number = pr.Set, pr.Number
	}
	return o
}

// printHouse is the house of a card object's printing.
func (x *Index) printHouse(p Print) string {
	c := &x.s.Cards[p.Card]
	if p.Printing < 0 {
		return cardquery.HouseOf(c)
	}
	return cardquery.PrintHouse(c, &c.Printings[p.Printing])
}

// decksOf returns the number of decks with a slot in slots, and the IDs of
// the first sample of them.
func (x *Index) decksOf(slots *roaring.Bitmap, sample int) (int, []string) {
	decks := x.slotDecks(slots)
	var ids []string
	it := decks.Iterator()
	for it.HasNext() && len(ids) < sample {
		ids = append(ids, FormatID(x.s.DeckIDs[it.Next()]))
	}
	return int(decks.GetCardinality()), ids
}

// outsideSlots returns the slots of the copies in a house that their deck
// does not have (OddOutsideHouses). The result is in the query cache, which
// a delta apply clears.
func (x *Index) outsideSlots() *roaring.Bitmap {
	const key = "outside-slots"
	if v, ok := x.cache.get(key); ok {
		return v.(*roaring.Bitmap)
	}
	out := roaring.New()
	for d := range x.s.DeckIDs {
		houses := x.s.DeckHouses[d*3 : d*3+3]
		for i := range Stride {
			slot := uint32(d*Stride + i)
			pi := x.s.SlotPrint[slot]
			if pi == 0 {
				continue
			}
			p := x.s.Prints[pi-1]
			if p.NonDeck || x.s.Cards[p.Card].HasFlag(cardquery.FlagReference) ||
				slices.ContainsFunc(
					houses,
					func(h uint8) bool { return x.s.Houses[h] == p.DeckHouse },
				) {
				continue
			}
			out.Add(slot)
		}
	}
	x.cache.put(key, out)
	return out
}

// mvErrorSlots returns the slots of the copies with a Master Vault data
// error: cardquery.MVError, or a copy outside the deck's houses.
func (x *Index) mvErrorSlots() *roaring.Bitmap {
	bms := []*roaring.Bitmap{x.outsideSlots()}
	for i, it := range x.items {
		if cardquery.MVError(it) {
			bms = append(bms, x.printBM(i))
		}
	}
	return roaring.FastOr(bms...)
}
