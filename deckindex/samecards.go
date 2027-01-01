package deckindex

import (
	"cmp"
	"hash/maphash"
	"slices"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/cardquery"
)

// SameCardsGroup is a group of decks with the same cards.
type SameCardsGroup struct {
	Decks []Summary
	// Named is true if the deck names already pair every deck of the group
	// (is:twin).
	Named bool
}

// SameCards returns the groups of two or more decks with the same cards in
// the same houses, largest group first. key names the card of a copy: two
// copies match if their keys match, so a key that gives an evil twin the
// key of its normal card also finds the Dark Tidings twins. A deck without
// cards is in no group.
func (x *Index) SameCards(key func(*card.Card) string) []SameCardsGroup {
	x.mu.RLock()
	defer x.mu.RUnlock()
	printKey := x.printKeys(key)
	seed := maphash.MakeSeed()
	byHash := map[uint64][]uint32{}
	cards := make([]int32, 0, Stride)
	x.eachDeck(func(d uint32, prints []uint16) {
		cards = cards[:0]
		for _, p := range prints {
			if p > 0 {
				cards = append(cards, printKey[p-1])
			}
		}
		if len(cards) == 0 {
			return
		}
		slices.Sort(cards)
		h := hashKeys(seed, cards)
		byHash[h] = append(byHash[h], d)
	})
	var out []SameCardsGroup
	for _, ds := range byHash {
		if len(ds) < 2 {
			continue
		}
		for _, g := range x.splitSame(ds, printKey) {
			out = append(out, x.sameGroup(g))
		}
	}
	slices.SortFunc(out, func(a, b SameCardsGroup) int {
		if len(a.Decks) != len(b.Decks) {
			return len(b.Decks) - len(a.Decks)
		}
		return cmp.Compare(a.Decks[0].Name, b.Decks[0].Name)
	})
	return out
}

// printKeys numbers the keys of the prints: the key of the card and the
// house of the copy, so a maverick differs from the card in its own house.
func (x *Index) printKeys(key func(*card.Card) string) []int32 {
	ids := map[string]int32{}
	out := make([]int32, len(x.items))
	for i, it := range x.items {
		k := "mv:" + x.s.Prints[i].MVID
		if it.Card != nil {
			k = key(it.Card)
		}
		k += "|" + x.s.Prints[i].DeckHouse
		n, ok := ids[k]
		if !ok {
			n = int32(len(ids))
			ids[k] = n
		}
		out[i] = n
	}
	return out
}

// deckKeys appends the sorted print keys of the cards of a deck to dst. r
// reads the decks of a pass in their order, and is nil for one deck.
func (x *Index) deckKeys(r *slotReader, d uint32, printKey []int32, dst []int32) []int32 {
	var prints [Stride]uint16
	if r == nil {
		prints = x.deckPrints(d)
	} else {
		for i := range prints {
			prints[i] = r.print(d*Stride + uint32(i))
		}
	}
	for _, p := range prints {
		if p > 0 {
			dst = append(dst, printKey[p-1])
		}
	}
	slices.Sort(dst)
	return dst
}

func hashKeys(seed maphash.Seed, keys []int32) uint64 {
	var h maphash.Hash
	h.SetSeed(seed)
	var b [4]byte
	for _, k := range keys {
		b[0], b[1], b[2], b[3] = byte(k), byte(k>>8), byte(k>>16), byte(k>>24)
		_, _ = h.Write(b[:])
	}
	return h.Sum64()
}

// splitSame splits the decks of one hash into the groups with equal keys,
// because two different card lists can have the same hash.
func (x *Index) splitSame(ds []uint32, printKey []int32) [][]uint32 {
	type keyed struct {
		keys  []int32
		decks []uint32
	}
	var groups []keyed
	for _, d := range ds {
		k := x.deckKeys(nil, d, printKey, nil)
		i := slices.IndexFunc(groups, func(g keyed) bool { return slices.Equal(g.keys, k) })
		if i < 0 {
			groups = append(groups, keyed{keys: k})
			i = len(groups) - 1
		}
		groups[i].decks = append(groups[i].decks, d)
	}
	var out [][]uint32
	for _, g := range groups {
		if len(g.decks) > 1 {
			out = append(out, g.decks)
		}
	}
	return out
}

func (x *Index) sameGroup(ds []uint32) SameCardsGroup {
	g := SameCardsGroup{Named: true}
	for i, d := range ds {
		g.Decks = append(g.Decks, x.summary(d))
		for _, e := range ds[i+1:] {
			if !slices.Contains(x.twins.of[d], e) {
				g.Named = false
			}
		}
	}
	return g
}

// CardKey is the key of SameCards that matches only the same card.
func CardKey(c *card.Card) string { return c.ID }

// NormalCardKey is the key of SameCards that gives an evil twin the key of
// its normal card.
func NormalCardKey(c *card.Card) string {
	if c.HasFlag(cardquery.FlagEvilTwin) {
		for _, r := range c.Related {
			if r.Label == evilTwinThread && len(r.Cards) > 0 {
				return r.Cards[0]
			}
		}
	}
	return c.ID
}

// evilTwinThread is the label of the related thread of an evil twin and its
// normal card (distill).
const evilTwinThread = "Evil twin"
