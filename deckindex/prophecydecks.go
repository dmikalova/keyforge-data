package deckindex

import (
	"iter"

	"github.com/dmikalova/keyforge-data/card"
)

// ProphecyDeck is a deck with prophecies.
type ProphecyDeck struct {
	ID string
	// Prophecies are the prophecy cards in slot order.
	Prophecies []*card.Card
	// Ordered is true when the slot order is the Master Vault order
	// (Deck.Prophecies): sides 1 and 2 are one card, and 3 and 4 the other.
	Ordered bool
}

// ProphecyDecks iterates over the decks with prophecies, in index order. It
// holds the read lock of the index until the loop ends.
func (x *Index) ProphecyDecks() iter.Seq[ProphecyDeck] {
	return func(yield func(ProphecyDeck) bool) {
		x.mu.RLock()
		defer x.mu.RUnlock()
		prophecy := x.prophecyPrints()
		r := x.reader()
		for d := range uint32(len(x.s.DeckIDs)) {
			var cards []*card.Card
			for i := range uint32(Stride) {
				if p := r.print(d*Stride + i); p > 0 && prophecy[p-1] {
					cards = append(cards, x.items[p-1].Card)
				}
			}
			if len(cards) == 0 {
				continue
			}
			if !yield(ProphecyDeck{
				ID:         FormatID(x.s.DeckIDs[d]),
				Prophecies: cards,
				Ordered:    x.s.ProphecyPairs.Contains(d),
			}) {
				return
			}
		}
	}
}

// prophecyPrints reports for each print whether it is a prophecy.
func (x *Index) prophecyPrints() []bool {
	out := make([]bool, len(x.s.Prints))
	for i, p := range x.s.Prints {
		out[i] = int(p.Card) < len(x.s.Cards) && x.s.Cards[p.Card].Group == groupProphecy
	}
	return out
}
