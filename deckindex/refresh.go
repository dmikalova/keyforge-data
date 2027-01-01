package deckindex

import (
	"reflect"
	"slices"

	"github.com/dmikalova/keyforge-data/card"
)

// RefreshCards takes the newer card data of a dataset, such as a fixed
// text or a new architect, without a new snapshot. A card takes the
// dataset card of its ID only when the dataset card keeps each printing
// that the decks use. The deck columns that the build counted from the
// cards, such as the rarity totals, wait for the next snapshot. It returns
// the number of cards that changed.
func (x *Index) RefreshCards(cards []card.Card) int {
	byID := make(map[string]*card.Card, len(cards))
	for i := range cards {
		byID[cards[i].ID] = &cards[i]
	}

	x.mu.Lock()
	defer x.mu.Unlock()

	moves := map[int32][]int16{}
	next := make([]card.Card, len(x.s.Cards))
	copy(next, x.s.Cards)
	for i := range x.s.Cards {
		nc, ok := byID[x.s.Cards[i].ID]
		if !ok || reflect.DeepEqual(&x.s.Cards[i], nc) {
			continue
		}
		move, ok := printingMoves(x.s.Cards[i].Printings, nc.Printings)
		if !ok {
			continue
		}
		next[i] = *nc
		moves[int32(i)] = move
	}
	if len(moves) == 0 {
		return 0
	}

	prints := make([]Print, len(x.s.Prints))
	copy(prints, x.s.Prints)
	for i, p := range prints {
		if move, ok := moves[p.Card]; ok && p.Printing >= 0 && int(p.Printing) < len(move) {
			prints[i].Printing = move[p.Printing]
		}
	}

	facts := x.copyFacts()
	oldCards, oldPrints := x.s.Cards, x.s.Prints
	x.s.Cards, x.s.Prints = next, prints
	if err := x.rebuildCards(); err != nil {
		x.s.Cards, x.s.Prints = oldCards, oldPrints
		_ = x.rebuildCards()
		return 0
	}
	if !slices.Equal(facts, x.copyFacts()) {
		x.makeCopySets()
	}
	x.cache.clear()
	x.sortCache.clear()
	return len(moves)
}

// printingMoves maps each old printing to its index in cur, by set and
// number. It is false when cur lost an old printing.
func printingMoves(old, cur []card.Printing) ([]int16, bool) {
	at := make(map[[2]string]int16, len(cur))
	for i, p := range cur {
		at[[2]string{p.Set, p.Number}] = int16(i)
	}
	move := make([]int16, len(old))
	for i, p := range old {
		j, ok := at[[2]string{p.Set, p.Number}]
		if !ok {
			return nil, false
		}
		move[i] = j
	}
	return move, true
}
