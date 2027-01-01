package deckindex

import (
	"encoding/json/jsontext"
	"slices"
	"time"
)

// DeltaRow is one deck_delta row: a deck that a writer fetched after the
// snapshot.
type DeltaRow struct {
	Seq  int64
	Deck Deck
	// Accolades are the accolades of the deck, with their names.
	Accolades []Accolade
	// Cards are Master Vault card objects of the deck that the writer sent
	// first with this row. A card that is new to Master Vault is not in the
	// snapshot, and without its object the deck shows an unknown card.
	Cards []jsontext.Value
}

// DeltaSeq returns the highest deck_delta sequence number in the index.
func (x *Index) DeltaSeq() int64 {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return x.delta
}

// Fetched returns the newest fetch of a deck, and whether the index has the
// deck.
func (x *Index) Fetched(id string) (time.Time, bool) {
	key, ok := ParseID(id)
	if !ok {
		return time.Time{}, false
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	d, ok := x.byID.find(x.s.DeckIDs, key)
	if !ok {
		return time.Time{}, false
	}
	return time.Unix(int64(x.s.Fetched[d]), 0).UTC(), true
}

// Apply adds the rows after the index's delta cursor: a new deck goes at
// the next index, and a known deck takes the new fetch in its slots. It
// returns the number of rows that it applied. It moves the unique marks
// only after TrackUnique.
func (x *Index) Apply(rows []DeltaRow) int {
	x.mu.Lock()
	defer x.mu.Unlock()
	defer x.chunks.done()
	pb := &printBuilder{
		mvCards:  map[string]MVCard{},
		byMVID:   map[string]printRef{},
		cardIdx:  map[string]int32{},
		cards:    x.s.Cards,
		prints:   x.s.Prints,
		printIdx: x.byMVID,
	}
	for i, c := range x.s.Cards {
		pb.cardIdx[c.ID] = int32(i)
	}
	// A new Master Vault card object matches a card of the snapshot by its
	// set, number, and title.
	pb.dsCards = slices.Clone(x.s.Cards)
	pb.indexCards()
	nPrints, nHouses := len(x.s.Prints), len(x.s.Houses)
	uu := x.newUniqueUpdate()
	applied := 0
	var changed, added []uint32
	for _, r := range rows {
		if r.Seq <= x.delta {
			continue
		}
		x.delta = r.Seq
		pb.addMVCards(r.Cards)
		id, ok := ParseID(r.Deck.ID)
		if !ok {
			continue
		}
		acc := map[string]Accolade{}
		for _, a := range r.Accolades {
			acc[a.ID] = a
		}
		was := ""
		if d, ok := x.byID.find(x.s.DeckIDs, id); ok {
			x.chunks.pin(d)
			was = x.name(d)
			deck := r.Deck
			ordered := len(deck.Prophecies) > 0
			paired := x.s.ProphecyPairs.Contains(d)
			if !ordered {
				// A fetch without the prophecy order (a feed page) keeps the
				// order of the deck in the index.
				deck.Prophecies = keptProphecies(deck, Deck{Prophecies: x.slotProphecies(d, pb)})
			}
			uu.remove(d)
			x.clearDeck(d)
			x.fillDeck(d, deck, pb, acc)
			if !ordered && !paired {
				// The kept order is the order of the slots, and the index did
				// not know that it is the Master Vault order.
				x.s.ProphecyPairs.Remove(d)
			}
			x.indexDeckColumns(d)
		} else {
			d := uint32(len(x.s.DeckIDs))
			x.appendDeck(id, r.Deck, r.Deck.Fetched, pb, acc)
			x.byID.add(id, d)
			uu.add(d)
			x.growNames()
			x.all.Add(d)
			x.indexDeckColumns(d)
			added = append(added, d)
		}
		d, _ := x.byID.find(x.s.DeckIDs, id)
		changed = append(changed, d)
		x.setName(d, was, x.name(d))
		applied++
	}
	x.s.Cards, x.s.Prints = pb.cards, pb.prints
	x.chunks.flush()
	if len(x.s.Houses) != nHouses {
		// A house that no deck had can take copies of any deck.
		x.makeCopySets()
	} else {
		x.updateCopySets(changed)
	}
	if applied > 0 {
		x.cache.clear()
		x.sortCache.clear()
	}
	if len(x.s.Prints) != nPrints {
		// A new card object: the card query language needs its item.
		_ = x.rebuildCards()
	}
	if x.packets != nil {
		for _, d := range changed {
			x.findPackets(d)
		}
	}
	for _, d := range added {
		x.addTwin(d)
	}
	uu.finish()
	return applied
}

// clearDeck removes a deck from every slot bitmap, column, and deck
// bitmap. It keeps the prints of its slots, which fillDeck replaces.
func (x *Index) clearDeck(d uint32) {
	for i := range uint32(Stride) {
		slot := d*Stride + i
		x.s.Legacy.Remove(slot)
		x.s.Unique.Remove(slot)
		delete(x.s.BonusOrder, slot)
		for _, bms := range x.s.Bonus {
			for _, bm := range bms {
				bm.Remove(slot)
			}
		}
	}
	for _, col := range x.s.stats {
		col.set(d, 0)
	}
	for _, bm := range x.s.AccoladeDecks {
		bm.Remove(d)
	}
	x.s.ProphecyPairs.Remove(d)
	for _, bm := range x.houseBM {
		bm.Remove(d)
	}
	for _, bm := range x.setBM {
		bm.Remove(d)
	}
}

// slotProphecies returns the card object IDs of the prophecies of deck d,
// in the order of its slots. pb has the prints of the rows that Apply added.
func (x *Index) slotProphecies(d uint32, pb *printBuilder) []string {
	var out []string
	for i := range uint32(Stride) {
		p := x.slotPrint(d*Stride + i)
		if p == 0 {
			continue
		}
		pr := pb.prints[p-1]
		if pb.cards[pr.Card].Group == groupProphecy {
			out = append(out, pr.MVID)
		}
	}
	return out
}

// addMVCards adds the card objects of a delta row. An object that does not
// parse is left out, and its cards show as unknown cards.
func (pb *printBuilder) addMVCards(cards []jsontext.Value) {
	for _, raw := range cards {
		if c, err := ParseMVCard(raw); err == nil && c.ID != "" {
			pb.mvCards[c.ID] = c
		}
	}
}
