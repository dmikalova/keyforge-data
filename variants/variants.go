// Package variants counts the physical card variants of the deck catalog.
//
// A variant is one look of a card copy: the card, the set of the printing,
// the set of the deck (a legacy copy is in a newer deck), the printed house
// (a maverick has another house), and the bonus icons in their order. Two
// copies with the same key are the same physical card, also in different
// decks.
//
// A Tally takes one deck at a time with Add, so a caller can build it once
// from a snapshot and then add each new deck as the crawler finds it.
// Report reads the tally and does not change it.
package variants

import (
	"strings"
)

// Key is one variant.
type Key struct {
	// Card is the card ID (card.Card.ID).
	Card string
	// House is the printed house of the copy: the deck house of a maverick,
	// or "none" for a card without a house.
	House string
	// Set is the set slug of the printing.
	Set string
	// DeckSet is the set slug of the deck. It differs from Set for a legacy
	// copy.
	DeckSet string
	// Icons are the bonus icons of the copy in the printed order, joined
	// with commas.
	Icons    string
	Maverick bool
	Legacy   bool
}

// IconCount returns the number of bonus icons of the variant.
func (k Key) IconCount() int {
	if k.Icons == "" {
		return 0
	}
	return strings.Count(k.Icons, ",") + 1
}

// AnySet returns the key without the sets. Two copies with the same card,
// printed house and bonus icons then count as one variant, in any set. The
// maverick mark stays: the printed house of a maverick is another house.
func (k Key) AnySet() Key {
	k.Set, k.DeckSet, k.Legacy = "", "", false
	return k
}

// base is the key without the bonus icons.
func (k Key) base() Key {
	k.Icons = ""
	return k
}

// Count is the number of decks and copies of a variant.
type Count struct {
	Decks  int32
	Copies int32
}

// setTally is the deck and copy counts of one deck set.
type setTally struct {
	decks  int
	copies int
}

// Tally is the variant counts of the decks added so far. It is not safe for
// concurrent use.
type Tally struct {
	variants map[Key]*Count
	sets     map[string]*setTally
	icons    map[string]string
	inDeck   map[Key]struct{}
}

// New returns an empty tally.
func New() *Tally {
	return &Tally{
		variants: map[Key]*Count{},
		sets:     map[string]*setTally{},
		icons:    map[string]string{},
		inDeck:   map[Key]struct{}{},
	}
}

// Add counts one deck: the set slug of the deck and the keys of its copies.
// Add each deck once: a deck that the tally has already counted counts
// twice.
func (t *Tally) Add(deckSet string, copies []Key) {
	st := t.sets[deckSet]
	if st == nil {
		st = &setTally{}
		t.sets[deckSet] = st
	}
	st.decks++
	st.copies += len(copies)
	clear(t.inDeck)
	for _, k := range copies {
		k.Icons = t.intern(k.Icons)
		c := t.variants[k]
		if c == nil {
			c = &Count{}
			t.variants[k] = c
		}
		c.Copies++
		if _, ok := t.inDeck[k]; !ok {
			t.inDeck[k] = struct{}{}
			c.Decks++
		}
	}
}

// intern returns one shared string for each icon order, so that millions
// of keys do not each keep a copy.
func (t *Tally) intern(s string) string {
	if s == "" {
		return ""
	}
	if v, ok := t.icons[s]; ok {
		return v
	}
	t.icons[s] = s
	return s
}

// Unique returns the number of variants with exactly one copy: one copy in
// one deck, and no other copy anywhere.
func (t *Tally) Unique() int {
	n := 0
	for _, c := range t.variants {
		if c.Copies == 1 {
			n++
		}
	}
	return n
}

// Len returns the number of variants.
func (t *Tally) Len() int { return len(t.variants) }

// Get returns the counts of a variant.
func (t *Tally) Get(k Key) (Count, bool) {
	c, ok := t.variants[k]
	if !ok {
		return Count{}, false
	}
	return *c, true
}

// OneOfAKind returns the number of copies in keys whose variant is in
// exactly one deck of the tally.
func (t *Tally) OneOfAKind(keys []Key) int {
	n := 0
	for _, k := range keys {
		if c, ok := t.variants[k]; ok && c.Decks == 1 {
			n++
		}
	}
	return n
}
