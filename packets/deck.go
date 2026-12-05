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
