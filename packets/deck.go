// Package packets finds the packets of Menagerie decks. A Menagerie deck
// gets themed bundles of cards, the packets, and Master Vault does not list
// them. The package infers the packets from the card lists: it starts from
// labelled decks, finds the cards that the labelled decks have more often
// than the other decks, and classifies every deck (docs/research).
package packets

import (
	"bufio"
	"encoding/json/v2"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
)

// Copy is one card copy of a deck.
type Copy struct {
	// Title is the card title.
	Title string `json:"t"`
	// House is the house that the copy is in, in the deck.
	House string `json:"h,omitempty"`
	// CardHouse is the house of the card, in its own set.
	CardHouse string `json:"ch,omitempty"`
	Type      string `json:"ty,omitempty"`
	Maverick  bool   `json:"m,omitzero"`
	Legacy    bool   `json:"l,omitzero"`
	Anomaly   bool   `json:"a,omitzero"`
	// Token is true for the token creature of the deck. It is not one of
	// the 36 cards.
	Token bool `json:"k,omitzero"`
	// Traits are the traits of the card, in lowercase.
	Traits []string `json:"tr,omitempty"`
}

// Deck is one deck and its card copies.
type Deck struct {
	ID     string   `json:"id"`
	Name   string   `json:"n"`
	Houses []string `json:"hs"`
	Cards  []Copy   `json:"c"`
}

// Feature is the name of the feature of a copy: the title, or the title
// with " (token)" for the token creature.
func (c Copy) Feature() string {
	if c.Token {
		return c.Title + " (token)"
	}
	return c.Title
}

// WriteDecks writes the decks as JSON lines.
func WriteDecks(w io.Writer, decks []Deck) error {
	bw := bufio.NewWriter(w)
	for _, d := range decks {
		b, err := json.Marshal(d)
		if err != nil {
			return err
		}
		if _, err := bw.Write(append(b, '\n')); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// ReadDecks reads the decks that WriteDecks wrote.
func ReadDecks(r io.Reader) ([]Deck, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	var out []Deck
	for sc.Scan() {
		if len(sc.Bytes()) == 0 {
			continue
		}
		var d Deck
		if err := json.Unmarshal(sc.Bytes(), &d); err != nil {
			return nil, fmt.Errorf("deck line %d: %w", len(out)+1, err)
		}
		out = append(out, d)
	}
	return out, sc.Err()
}

// TokenCreature returns the title of the deck's token creature, or "". The
// token creature's reference card prints the packet descriptions, so only
// the owner of a deck with one can read them.
func (d Deck) TokenCreature() string {
	for _, c := range d.Cards {
		if c.Token {
			return c.Title
		}
	}
	return ""
}

// TraitMins are the numbers of card titles with a trait that make a trait
// feature: a deck with 4 Bräkken cards has the features "trait:bräkken 3+"
// and "trait:bräkken 4+". A packet can pick its cards by trait, so that no
// single card is in all of its decks.
var TraitMins = []int{3, 4}

// traitPrefix starts the name of a trait feature.
const traitPrefix = "trait:"

// TraitFeature returns the name of a trait feature.
func TraitFeature(trait string, least int) string {
	return fmt.Sprintf("%s%s %d+", traitPrefix, trait, least)
}

// ParseTraitFeature returns the trait and the minimum of a trait feature
// name. ok is false for a card feature.
func ParseTraitFeature(name string) (trait string, least int, ok bool) {
	rest, ok := strings.CutPrefix(name, traitPrefix)
	if !ok {
		return "", 0, false
	}
	i := strings.LastIndexByte(rest, ' ')
	if i < 0 {
		return "", 0, false
	}
	n, err := strconv.Atoi(strings.TrimSuffix(rest[i+1:], "+"))
	if err != nil {
		return "", 0, false
	}
	return rest[:i], n, true
}

// Features returns the names of the features of the deck: the card
// features, then the trait features.
func (d Deck) Features() []string {
	var out []string
	titles := map[string]bool{}
	traits := map[string]int{}
	for _, c := range d.Cards {
		out = append(out, c.Feature())
		if c.Token || titles[c.Title] {
			continue
		}
		titles[c.Title] = true
		for _, t := range c.Traits {
			traits[t]++
		}
	}
	for _, t := range slices.Sorted(maps.Keys(traits)) {
		for _, m := range TraitMins {
			if traits[t] >= m {
				out = append(out, TraitFeature(t, m))
			}
		}
	}
	return out
}

// featureLabel returns the word of a feature that a packet name can match:
// the card title, or the trait.
func featureLabel(name string) string {
	if t, _, ok := ParseTraitFeature(name); ok {
		return t
	}
	return strings.TrimSuffix(name, " (token)")
}

// PacketDeck returns the deck in the form that the published packet models
// read.
func (d Deck) PacketDeck() card.PacketDeck {
	var out card.PacketDeck
	for _, c := range d.Cards {
		if c.Token {
			out.Token = c.Title
			continue
		}
		out.Add(c.Title, c.Traits)
	}
	return out
}
