package deckindex

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"slices"
	"time"
	"unique"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/sets"
)

// The builder before the packed decks (2026-12-04), kept as the reference
// that the packed builder must match (Diff).

// refBuilder makes an index from decks. Add keeps one copy of each deck: the
// newest fetch. The first fetch is the time the deck was first seen.
type refBuilder struct {
	ds        *card.Dataset
	mvCards   map[string]MVCard
	accolades map[string]Accolade
	decks     map[[16]byte]*refDeck
}

type refDeck struct {
	Deck
	seen time.Time
}

// newRefBuilder returns a builder. mvCards are the Master Vault card objects
// by ID, and accolades are the Master Vault accolades by ID.
func newRefBuilder(
	ds *card.Dataset,
	mvCards map[string]MVCard,
	accolades map[string]Accolade,
) *refBuilder {
	return &refBuilder{
		ds:        ds,
		mvCards:   mvCards,
		accolades: accolades,
		decks:     map[[16]byte]*refDeck{},
	}
}

// Add adds one fetch of a deck.
func (b *refBuilder) Add(d Deck) {
	id, ok := ParseID(d.ID)
	if !ok {
		return
	}
	refIntern(&d)
	cur := b.decks[id]
	if cur == nil {
		b.decks[id] = &refDeck{Deck: d, seen: d.Fetched}
		return
	}
	if d.Fetched.Before(cur.seen) {
		cur.seen = d.Fetched
	}
	// A Master Vault fetch replaces a rebuilt deck, and a rebuilt deck never
	// replaces a Master Vault fetch, at any fetch time.
	replace := !d.Fetched.Before(cur.Fetched)
	if d.Rebuilt != cur.Rebuilt {
		replace = cur.Rebuilt
	}
	if replace {
		// A fetch that does not show the accolade names keeps the names of
		// an older fetch with the same accolades.
		if len(d.AccoladeNames) == 0 && slices.Equal(d.Accolades, cur.Accolades) {
			d.AccoladeNames = cur.AccoladeNames
		}
		seen := cur.seen
		cur.Deck = d
		cur.seen = seen
	}
}

// refIntern makes the repeated strings of a deck share one copy: the card
// IDs, the houses, and the accolades. A build of millions of decks holds
// each card ID millions of times, and a copy for each took most of the
// build memory.
func refIntern(d *Deck) {
	in := func(list []string) {
		for i, s := range list {
			list[i] = unique.Make(s).Value()
		}
	}
	in(d.Houses)
	in(d.Cards)
	in(d.Legacy)
	in(d.Accolades)
	in(d.AccoladeNames)
	for i := range d.Bonus {
		d.Bonus[i].CardID = unique.Make(d.Bonus[i].CardID).Value()
		in(d.Bonus[i].Icons)
	}
}

// Len returns the number of decks.
func (b *refBuilder) Len() int { return len(b.decks) }

// Build makes the index. The decks are in the order of their first fetch,
// so the newest deck has the highest index.
func (b *refBuilder) Build(deltaSeq int64) (*Index, error) {
	ids := make([][16]byte, 0, len(b.decks))
	for id := range b.decks {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, c [16]byte) int {
		da, dc := b.decks[a], b.decks[c]
		if r := da.seen.Compare(dc.seen); r != 0 {
			return r
		}
		return slices.Compare(a[:], c[:])
	})
	s := snapshot{
		Header: Header{
			Format:   format,
			Built:    time.Now().UTC(),
			DeltaSeq: deltaSeq,
			Dataset:  b.ds.Version,
			Decks:    len(ids),
		},
		Labels:        b.ds.Labels,
		stats:         map[string]*column{},
		Legacy:        roaring.New(),
		ProphecyPairs: roaring.New(),
		Bonus:         map[string][]*roaring.Bitmap{},
		Accolades:     nil,
	}
	x := &Index{
		s:        s,
		byMVID:   map[string]uint16{},
		houseIdx: map[string]uint8{},
		accIdx:   map[string]int{},
	}
	pb := newPrintBuilder(b.ds, b.mvCards)
	x.s.Sets = refUsedSets(b.ds, b.decks)
	hash := sha256.New()
	if _, err := io.WriteString(hash, b.ds.Version); err != nil {
		return nil, err
	}
	for _, id := range ids {
		d := b.decks[id]
		hash.Write(id[:])
		var ts [8]byte
		binary.LittleEndian.PutUint64(ts[:], uint64(d.Fetched.Unix()))
		hash.Write(ts[:])
		binary.LittleEndian.PutUint64(ts[:], uint64(d.seen.Unix()))
		hash.Write(ts[:])
		x.appendDeck(id, d.Deck, d.seen, pb, b.accolades)
	}
	x.s.Cards, x.s.Prints = pb.cards, pb.prints
	x.s.Header.Version = hex.EncodeToString(hash.Sum(nil))[:12]
	y, err := newIndex(x.s, nil)
	if err != nil {
		return nil, err
	}
	y.markUnique()
	return y, nil
}

func refUsedSets(ds *card.Dataset, decks map[[16]byte]*refDeck) []sets.Set {
	packed := make(map[[16]byte]packedDeck, len(decks))
	for id, d := range decks {
		packed[id] = packedDeck{expansion: int32(d.Expansion)}
	}
	return usedSets(ds, packed)
}
