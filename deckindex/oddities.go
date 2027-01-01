package deckindex

import (
	"cmp"
	"slices"
	"strings"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/cardquery"
)

// The kinds of Master Vault data errors that the index finds in the decks.
const (
	// OddMaverickOwnHouse is a maverick copy in the house of its own
	// printing.
	OddMaverickOwnHouse = "maverick in its own house"
	// OddOutsideHouses is a copy in a house that the deck does not have, for
	// example a legacy card of a Tokens of Change deck that Master Vault
	// keeps in its old house, where the printed deck has it in Redemption.
	OddOutsideHouses = "copy outside the deck's houses"
	// OddWrongHouse is a legacy copy in a house of the deck with more than 12
	// cards, while another house has fewer: Master Vault keeps the copy in
	// the house of its old printing (legacyOldHouse).
	OddWrongHouse = "legacy copy in the wrong house of the deck"
	// OddMissingData is a card object that a deck lists, but that the raw
	// store has no data for: no title and no house. The crawl did not store
	// the linked card; a fetch of the deck again can get it.
	OddMissingData = "card object without data"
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
	out = append(out, x.slotOddities(OddOutsideHouses, x.outsideSlots(nil), sample)...)
	out = append(out, x.slotOddities(OddWrongHouse, x.wrongHouseSlots(nil), sample)...)
	out = append(out, x.slotOddities(OddMissingData, x.missingSlots(), sample)...)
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
	if p.DeckHouse != x.printHouse(p) {
		return Oddity{}, false
	}
	o := x.oddity(OddMaverickOwnHouse, p)
	o.Decks, o.Sample = x.decksOf(x.printBM(i), sample)
	return o, o.Decks > 0
}

// slotOddities groups the copies of slots with an error of a kind by card
// object. The moved copies of a card object (Print.Moved) are in the same
// group.
func (x *Index) slotOddities(kind string, slots *roaring.Bitmap, sample int) []Oddity {
	byMVID := map[string]*roaring.Bitmap{}
	first := map[string]uint16{}
	r := x.reader()
	it := slots.Iterator()
	for it.HasNext() {
		slot := it.Next()
		pi := r.print(slot) - 1
		id := x.s.Prints[pi].MVID
		if byMVID[id] == nil {
			byMVID[id] = roaring.New()
			first[id] = pi
		}
		byMVID[id].Add(slot)
	}
	out := make([]Oddity, 0, len(byMVID))
	for id, slots := range byMVID {
		o := x.oddity(kind, x.s.Prints[first[id]])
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
	return x.decksOf(x.printBM(int(pi)), sample)
}

func (x *Index) oddity(kind string, p Print) Oddity {
	c := &x.s.Cards[p.Card]
	o := Oddity{Kind: kind, Title: c.Title, MVID: p.MVID, House: p.mvHouse()}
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
	decks := x.slotDecks(nil, slots)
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
func (x *Index) outsideSlots(st *stop) *roaring.Bitmap {
	const key = "outside-slots"
	if v, ok := x.cache.get(key); ok {
		return v.(*roaring.Bitmap)
	}
	// The scan reads every slot, so the tests of a card object run once for
	// each object and not for each copy.
	houses := make([]int, len(x.s.Prints))
	for i, p := range x.s.Prints {
		houses[i] = x.mvHouseIdx(p)
		if p.NonDeck || x.s.Cards[p.Card].HasFlag(cardquery.FlagReference) {
			houses[i] = anyHouse
		}
	}
	out := roaring.New()
	if x.chunks == nil {
		return out
	}
	// The entries of a print have the same house, so the pass reads no
	// slot of a card object that fits in each deck.
	n := uint32(len(x.s.DeckIDs))
	// has is a bitset of the decks of each house: one read for each copy.
	has := make([]dense, len(x.s.Houses))
	for h := range has {
		has[h] = newDense(int(n))
	}
	for i, h := range x.s.DeckHouses[:3*n] {
		if int(h) < len(has) {
			has[h].set(uint32(i / 3))
		}
	}
	var hits []uint32
	x.chunks.walk(func(p uint16, base uint32, vals []uint16) {
		if int(p) >= len(houses) || houses[p] == anyHouse {
			return
		}
		st.tick(len(vals))
		var decks dense
		if h := houses[p]; h >= 0 && h < len(has) {
			decks = has[h]
		}
		for _, v := range vals {
			slot := base | uint32(v)
			if d := slot / Stride; d < n && (decks == nil || !decks.has(d)) {
				hits = append(hits, slot)
			}
		}
	})
	out.AddMany(hits)
	x.cache.put(key, out)
	return out
}

// The results of mvHouseIdx that are not an index of a house.
const (
	// noHouse is a house that no deck has.
	noHouse = -1
	// anyHouse marks a card object that fits in each deck.
	anyHouse = -2
)

// mvHouseIdx returns the index in Houses of the house that Master Vault
// gives a card object, or noHouse.
func (x *Index) mvHouseIdx(p Print) int {
	if h, ok := x.houseIdx[p.mvHouse()]; ok {
		return int(h)
	}
	return noHouse
}

// mvErrorSlots returns the slots of the copies with a Master Vault data
// error: cardquery.MVError, or a copy outside the deck's houses.
func (x *Index) mvErrorSlots(st *stop) *roaring.Bitmap {
	bms := []*roaring.Bitmap{x.outsideSlots(st), x.wrongHouseSlots(st)}
	for i, it := range x.items {
		st.tick(unitsItem)
		if cardquery.MVError(it) {
			bms = append(bms, x.printBM(i))
		}
	}
	return roaring.FastOr(bms...)
}

// wrongHouseSlots returns the slots of the legacy copies in a house of their
// deck with more than 12 cards, in a deck with a house of fewer than 12
// cards (OddWrongHouse). If the house has a known card (legacyOldHouse),
// only its copies count. The result is in the query cache, which a delta
// apply clears.
func (x *Index) wrongHouseSlots(st *stop) *roaring.Bitmap {
	const key = "wrong-house-slots"
	if v, ok := x.cache.get(key); ok {
		return v.(*roaring.Bitmap)
	}
	out := roaring.New()
	// Only a legacy copy can be wrong, and few decks have one.
	decks := x.slotDecks(st, x.s.Legacy).Iterator()
	w := x.newWrongHouse()
	for decks.HasNext() {
		st.tick(Stride)
		out.AddMany(w.copies(int(decks.Next())))
	}
	x.cache.put(key, out)
	return out
}

// wrongHouse finds the copies of wrongHouseSlots in one deck after the
// other. The house of a copy is the house that Master Vault gives it.
type wrongHouse struct {
	x *Index
	r *slotReader
	// house is the number of the house of each print, or -1 for a print
	// that is not one of the 36 cards of a deck. A number is not an index
	// of Houses: deck has the number of each house of Houses.
	house []int16
	deck  []int16
	// count is the number of copies of the deck in each house.
	count []int
}

// newWrongHouse gives each house name of the prints a number. A count of
// the copies by these numbers needs no map of the names for each deck.
func (x *Index) newWrongHouse() *wrongHouse {
	w := &wrongHouse{x: x, r: x.reader(), house: make([]int16, len(x.s.Prints))}
	numbers := map[string]int16{}
	number := func(name string) int16 {
		n, ok := numbers[name]
		if !ok {
			n = int16(len(numbers))
			numbers[name] = n
		}
		return n
	}
	for _, name := range x.s.Houses {
		w.deck = append(w.deck, number(name))
	}
	for i := range x.s.Prints {
		w.house[i] = -1
		if p, ok := x.deckPrintOf(uint16(i + 1)); ok {
			w.house[i] = number(p.mvHouse())
		}
	}
	w.count = make([]int, len(numbers))
	return w
}

// copies returns the slots of deck d for wrongHouseSlots.
func (w *wrongHouse) copies(d int) []uint32 {
	x := w.x
	clear(w.count)
	var houses [Stride]int16
	for i := range houses {
		houses[i] = -1
		if pi := w.r.print(uint32(d*Stride + i)); pi != 0 && int(pi) <= len(w.house) {
			houses[i] = w.house[pi-1]
		}
		if houses[i] >= 0 {
			w.count[houses[i]]++
		}
	}
	short := slices.ContainsFunc(x.s.DeckHouses[d*3:d*3+3], func(h uint8) bool {
		n := w.count[w.deck[h]]
		return n > 0 && n < deckCards
	})
	if !short {
		return nil
	}
	var all, known []uint32
	for i, h := range houses {
		slot := uint32(d*Stride + i)
		if h < 0 || w.count[h] <= deckCards || !x.s.Legacy.Contains(slot) {
			continue
		}
		all = append(all, slot)
		if p := x.s.Prints[w.r.print(slot)-1]; legacyOldHouse[x.s.Cards[p.Card].Title] {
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

// deckPrint returns the card object of a slot if the copy is one of the 36
// cards of the deck: not the token creature and not a reference card.
func (x *Index) deckPrint(slot uint32) (Print, bool) {
	return x.deckPrintOf(x.slotPrint(slot))
}

// deckPrintOf is deckPrint for the print of a slot, plus 1.
func (x *Index) deckPrintOf(pi uint16) (Print, bool) {
	if pi == 0 {
		return Print{}, false
	}
	p := x.s.Prints[pi-1]
	c := &x.s.Cards[p.Card]
	if p.NonDeck || c.HasFlag(cardquery.FlagReference) || c.HasFlag(cardquery.FlagTokenCreature) {
		return Print{}, false
	}
	return p, true
}

// missingSlots returns the slots of the card objects without data
// (OddMissingData).
func (x *Index) missingSlots() *roaring.Bitmap {
	out := roaring.New()
	for i, p := range x.s.Prints {
		if c := &x.s.Cards[p.Card]; c.Title == unknownTitle &&
			strings.HasPrefix(c.ID, synthPrefix) {
			out.Or(x.printBM(i))
		}
	}
	return out
}

// MissingDataDecks returns up to limit IDs of the decks with a card object
// without data (OddMissingData). The crawl did not store the linked card,
// and a fetch of the deck again can get it: the index build puts these
// decks in the refresh queue.
func (x *Index) MissingDataDecks(limit int) []string {
	x.mu.RLock()
	defer x.mu.RUnlock()
	_, out := x.decksOf(x.missingSlots(), limit)
	return out
}

// UnknownAccoladeDecks returns up to limit IDs of the decks with an accolade
// without a name (UnknownAccolade). A deck links its accolades by IDs that
// are not the IDs of the accolade objects. A fetch of the deck alone gives
// the names, so the index build puts these decks in the refresh queue.
func (x *Index) UnknownAccoladeDecks(limit int) []string {
	x.mu.RLock()
	defer x.mu.RUnlock()
	decks := roaring.New()
	for i, a := range x.s.Accolades {
		if a.Name == UnknownAccolade {
			decks.Or(x.s.AccoladeDecks[i])
		}
	}
	var ids []string
	it := decks.Iterator()
	for it.HasNext() && len(ids) < limit {
		ids = append(ids, FormatID(x.s.DeckIDs[it.Next()]))
	}
	return ids
}
