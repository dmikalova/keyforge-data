package deckindex

import (
	"cmp"
	"encoding/binary"
	"slices"
	"sort"
)

// deckLookup finds a deck by its Master Vault ID. The decks of the snapshot
// are in one list of deck indexes, in the order of their IDs: 4 bytes a
// deck. A Go map of the 3.6M IDs took about 110 MB. The decks that Apply
// adds after the load go in a small map.
type deckLookup struct {
	sorted []uint32
	added  map[[16]byte]uint32
}

// newDeckLookup makes the lookup of the deck IDs.
func newDeckLookup(ids [][16]byte) deckLookup {
	keys := make([]idKey, len(ids))
	for i, id := range ids {
		keys[i] = keyOf(id, uint32(i))
	}
	slices.SortFunc(keys, compareIDs)
	sorted := make([]uint32, len(keys))
	for i, k := range keys {
		sorted[i] = k.deck
	}
	return deckLookup{sorted: sorted, added: map[[16]byte]uint32{}}
}

// find returns the index of a deck in ids.
func (l *deckLookup) find(ids [][16]byte, id [16]byte) (uint32, bool) {
	if d, ok := l.added[id]; ok {
		return d, true
	}
	want := keyOf(id, 0)
	i := sort.Search(len(l.sorted), func(i int) bool {
		return compareIDs(keyOf(ids[l.sorted[i]], 0), want) >= 0
	})
	if i < len(l.sorted) && ids[l.sorted[i]] == id {
		return l.sorted[i], true
	}
	return 0, false
}

// add adds a deck that Apply appended.
func (l *deckLookup) add(id [16]byte, d uint32) { l.added[id] = d }

// idKey is a deck ID as two numbers, for a fast sort.
type idKey struct {
	hi, lo uint64
	deck   uint32
}

func keyOf(id [16]byte, d uint32) idKey {
	return idKey{
		hi:   binary.BigEndian.Uint64(id[:8]),
		lo:   binary.BigEndian.Uint64(id[8:]),
		deck: d,
	}
}

func compareIDs(a, b idKey) int {
	if a.hi != b.hi {
		return cmp.Compare(a.hi, b.hi)
	}
	return cmp.Compare(a.lo, b.lo)
}
