package deckindex

import (
	"bytes"
	"hash/maphash"
	"maps"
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

// twinPattern is one name form of a twin deck: the base name with a prefix
// or a suffix. A Simplified Chinese twin swaps the first word of the base
// name, so its base name starts with basePrefix.
type twinPattern struct {
	prefix, suffix, basePrefix string
}

// twinPatterns are the name forms of a twin deck in each Master Vault
// language, as prefix and suffix. The base name can start with a lowercase
// letter after a prefix, and the folded names match it.
var twinPatterns = map[uint16][]twinPattern{
	darkTidings: {
		{"", "’s Evil Twin", ""},
		{"", "'s Evil Twin", ""},
		{"", "’ Evil Twin", ""},
		{"", "' Evil Twin", ""},
		{"Evil Twin of ", "", ""},
		{"Gemello di ", "", ""},
		{"Le Double Maléfique de ", "", ""},
		{"Reflejo Oscuro de ", "", ""},
		{"Gêmeo do Mal de ", "", ""},
		{"Böser Zwilling von ", "", ""},
		{"恶之", "", ""},
		// "来自X" (from X) has the twin "邪恶X" (evil X).
		{"邪恶", "", "来自"},
		{"", "의 사악한 분신", ""},
		{"", "的邪惡雙生", ""},
		{"", "的邪恶分身", ""},
		{"", " - Zły Bliźniak", ""},
		{"", " - Zła Bliźniaczka", ""},
		// Russian puts the base name in the genitive case, so only the cards
		// pair the twin (pairByCards).
		{"Двойник ", "", ""},
	},
	windsOfExchange: {{"Twin of ", "", ""}},
}

// twinBase returns the name of the base deck of a twin deck name.
func twinBase(exp uint16, name string) (string, bool) {
	for _, p := range twinPatterns[exp] {
		if base, ok := strings.CutPrefix(name, p.prefix); ok && p.prefix != "" && base != "" {
			return p.basePrefix + base, true
		}
		if base, ok := strings.CutSuffix(name, p.suffix); ok && p.suffix != "" && base != "" {
			return p.basePrefix + base, true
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
	// byCards has the twin decks that the names do not pair, by the hash of
	// their cards with each evil twin as its normal card (pairByCards).
	byCards map[uint64][]uint32
	seed    maphash.Seed
}

// findTwins pairs the twin decks of the index by their names.
func (x *Index) findTwins() {
	x.twins = twinState{
		of:      map[uint32][]uint32{},
		all:     roaring.New(),
		waiting: map[string][]uint32{},
		byCards: map[uint64][]uint32{},
		seed:    maphash.MakeSeed(),
	}
	for exp := range twinPatterns {
		bm := x.setBM[exp]
		if bm == nil {
			continue
		}
		it := bm.Iterator()
		for it.HasNext() {
			d := it.Next()
			if base, ok := twinBase(exp, x.name(d)); ok {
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
	x.pairByCards()
}

// loadTwins takes the twins of a snapshot: the twin decks, and a deck and
// its other deck for each entry of the pairs, in their order.
func (x *Index) loadTwins(all *roaring.Bitmap, pairs []uint32) {
	x.twins = twinState{
		of:      make(map[uint32][]uint32, len(pairs)/2),
		all:     all,
		waiting: map[string][]uint32{},
		byCards: map[uint64][]uint32{},
		seed:    maphash.MakeSeed(),
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		x.twins.of[pairs[i]] = append(x.twins.of[pairs[i]], pairs[i+1])
	}
	// The order of the decks of a name is the order of findTwins: the decks
	// of one set in their order.
	for it := all.Iterator(); it.HasNext(); {
		d := it.Next()
		if base, ok := twinBase(x.s.Expansion[d], x.name(d)); ok {
			f := query.Fold(base)
			x.twins.waiting[f] = append(x.twins.waiting[f], d)
		}
	}
	x.hashUnpaired(x.printKeys(NormalCardKey))
}

// twinPairs returns the pairs for loadTwins.
func (x *Index) twinPairs() []uint32 {
	var out []uint32
	for _, d := range slices.Sorted(maps.Keys(x.twins.of)) {
		for _, t := range x.twins.of[d] {
			out = append(out, d, t)
		}
	}
	return out
}

// hashUnpaired puts the twin decks without a pair in byCards.
func (x *Index) hashUnpaired(printKey []int32) {
	r := x.reader()
	for it := x.twins.all.Iterator(); it.HasNext(); {
		if d := it.Next(); len(x.twins.of[d]) == 0 {
			h := hashKeys(x.twins.seed, x.deckKeys(r, d, printKey, nil))
			x.twins.byCards[h] = append(x.twins.byCards[h], d)
		}
	}
}

// pairByCards pairs the twin decks that the names do not pair with the
// deck of the same set that has the same cards, with each evil twin as its
// normal card. A Russian twin name has the base name in another grammatical
// case, so only the cards pair it.
func (x *Index) pairByCards() {
	printKey, r := x.printKeys(NormalCardKey), x.reader()
	x.hashUnpaired(printKey)
	if len(x.twins.byCards) == 0 {
		return
	}
	for exp := range twinPatterns {
		if bm := x.setBM[exp]; bm != nil {
			it := bm.Iterator()
			for it.HasNext() {
				x.matchCards(r, it.Next(), printKey)
			}
		}
	}
}

// matchCards pairs a deck that is not a twin deck with the unpaired twin
// decks that have its cards.
func (x *Index) matchCards(r *slotReader, d uint32, printKey []int32) {
	if x.twins.all.Contains(d) {
		return
	}
	keys := x.deckKeys(r, d, printKey, nil)
	if len(keys) == 0 {
		return
	}
	for _, t := range x.twins.byCards[hashKeys(x.twins.seed, keys)] {
		if x.s.Expansion[t] == x.s.Expansion[d] &&
			slices.Equal(x.deckKeys(nil, t, printKey, nil), keys) {
			x.pairTwins(t, d)
		}
	}
}

// matchWaiting pairs a deck with the waiting twin decks of its name and set.
func (x *Index) matchWaiting(d uint32) {
	ws := x.twins.waiting[string(x.foldedName(d))]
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
	if base, ok := twinBase(exp, x.name(d)); ok {
		f := query.Fold(base)
		x.twins.waiting[f] = append(x.twins.waiting[f], d)
		x.twins.all.Add(d)
		if bm := x.setBM[exp]; bm != nil {
			// Two names with the same fold have the same key, and the key
			// is in memory: only a deck with the key folds its name.
			key := nameKey(nil, []byte(f))
			it := bm.Iterator()
			for it.HasNext() {
				b := it.Next()
				if b != d && x.keyIs(b, key) &&
					bytes.Equal(x.foldedName(b), []byte(f)) {
					x.pairTwins(d, b)
				}
			}
		}
	}
	x.matchWaiting(d)
	printKey, r := x.printKeys(NormalCardKey), x.reader()
	if x.twins.all.Contains(d) && len(x.twins.of[d]) == 0 {
		h := hashKeys(x.twins.seed, x.deckKeys(r, d, printKey, nil))
		x.twins.byCards[h] = append(x.twins.byCards[h], d)
		if bm := x.setBM[exp]; bm != nil {
			it := bm.Iterator()
			for it.HasNext() {
				x.matchCards(r, it.Next(), printKey)
			}
		}
		return
	}
	x.matchCards(r, d, printKey)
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
