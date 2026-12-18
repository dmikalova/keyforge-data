package deckindex

import (
	"bytes"
	"slices"
	"strings"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/query"
)

// The sets with twin decks. Master Vault has no twin field, so the deck
// names give the pairs.
const (
	// darkTidings has evil twins: "X’s Evil Twin" or "Evil Twin of X" is
	// the deck X with the evil twin version of each card.
	darkTidings = 496
	// windsOfExchange has "Twin of X": the same cards as X, for a deck that
	// the publisher printed twice by mistake.
	windsOfExchange = 600
)

// twinPatterns are the name forms of a twin deck, as prefix and suffix.
var twinPatterns = map[uint16][][2]string{
	darkTidings: {
		{"", "’s Evil Twin"},
		{"", "'s Evil Twin"},
		{"", "’ Evil Twin"},
		{"", "' Evil Twin"},
		{"Evil Twin of ", ""},
	},
	windsOfExchange: {{"Twin of ", ""}},
}

// twinBase returns the name of the base deck of a twin deck name.
func twinBase(exp uint16, name string) (string, bool) {
	for _, p := range twinPatterns[exp] {
		if base, ok := strings.CutPrefix(name, p[0]); ok && p[0] != "" && base != "" {
			return base, true
		}
		if base, ok := strings.CutSuffix(name, p[1]); ok && p[1] != "" && base != "" {
			return base, true
		}
	}
	return "", false
}

// twinState pairs each twin deck with its base decks. The caller holds the
// write lock to change it.
type twinState struct {
	// of has the other decks of each deck of a pair, both ways.
	of map[uint32][]uint32
	// all has every twin deck, with or without its base deck in the index,
	// and the base decks of the pairs.
	all *roaring.Bitmap
	// waiting has the twin decks without a base deck in the index, by the
	// folded base name, so that Apply pairs a new base deck.
	waiting map[string][]uint32
}

// findTwins pairs the twin decks of the index by their names.
func (x *Index) findTwins() {
	x.twins = twinState{
		of:      map[uint32][]uint32{},
		all:     roaring.New(),
		waiting: map[string][]uint32{},
	}
	for exp := range twinPatterns {
		bm := x.setBM[exp]
		if bm == nil {
			continue
		}
		it := bm.Iterator()
		for it.HasNext() {
			d := it.Next()
			if base, ok := twinBase(exp, x.s.NameCol.Get(int(d))); ok {
				f := query.Fold(base)
				x.twins.waiting[f] = append(x.twins.waiting[f], d)
				x.twins.all.Add(d)
			}
		}
	}
	for exp := range twinPatterns {
		if bm := x.setBM[exp]; bm != nil {
			it := bm.Iterator()
			for it.HasNext() {
				x.matchWaiting(it.Next())
			}
		}
	}
}

// matchWaiting pairs a deck with the waiting twin decks of its name and set.
func (x *Index) matchWaiting(d uint32) {
	ws := x.twins.waiting[string(x.folded.Bytes(int(d)))]
	for _, t := range ws {
		if x.s.Expansion[t] == x.s.Expansion[d] && t != d {
			x.pairTwins(t, d)
		}
	}
}

// addTwin pairs a deck that Apply added. A new twin deck looks for its base
// deck, and a new base deck takes the twin decks that wait for it.
func (x *Index) addTwin(d uint32) {
	exp := x.s.Expansion[d]
	if _, ok := twinPatterns[exp]; !ok || x.twins.of == nil {
		return
	}
	if base, ok := twinBase(exp, x.s.NameCol.Get(int(d))); ok {
		f := query.Fold(base)
		x.twins.waiting[f] = append(x.twins.waiting[f], d)
		x.twins.all.Add(d)
		if bm := x.setBM[exp]; bm != nil {
			it := bm.Iterator()
			for it.HasNext() {
				if b := it.Next(); b != d && bytes.Equal(x.folded.Bytes(int(b)), []byte(f)) {
					x.pairTwins(d, b)
				}
			}
		}
	}
	x.matchWaiting(d)
}

func (x *Index) pairTwins(a, b uint32) {
	if slices.Contains(x.twins.of[a], b) {
		return
	}
	x.twins.of[a] = append(x.twins.of[a], b)
	x.twins.of[b] = append(x.twins.of[b], a)
	x.twins.all.Add(a)
	x.twins.all.Add(b)
}

// Twins returns the decks that pair with a deck: the base deck of a twin
// deck, or the twin decks of a base deck.
func (x *Index) Twins(id string) []Summary {
	key, ok := ParseID(id)
	if !ok {
		return nil
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	d, ok := x.byID.find(x.s.DeckIDs, key)
	if !ok {
		return nil
	}
	var out []Summary
	for _, t := range x.twins.of[d] {
		out = append(out, x.summary(t))
	}
	return out
}
