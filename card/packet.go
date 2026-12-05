package card

import "math"

// Packet is a themed group of cards that the Menagerie set adds to a deck.
// Master Vault does not tell which packets a deck has. The packet analysis
// (kfdata packets) finds them from the cards of the Menagerie decks, and
// the model of a packet finds them in a new deck.
//
// The model is naive Bayes: Prior plus one term for each card of Cards. A
// deck has the packet if it has a signature card and its log odds are
// PacketThreshold or more.
type Packet struct {
	// Name is the name of the packet on its reference card.
	Name string `json:"name"`
	// Description is the text of the reference card, or empty. Only a deck
	// with a token creature has the reference card.
	Description string `json:"description,omitempty"`
	// Confidence is how sure the analysis is of the model: "high",
	// "medium", "low", or "none" for a packet without a model.
	Confidence string `json:"confidence"`
	// Cards are the cards of the model.
	Cards []PacketCard `json:"cards,omitempty"`
	// Prior is the log odds of the packet before the cards.
	Prior float64 `json:"prior,omitzero"`
	// Decks is the number of Menagerie decks of the analysis that have the
	// packet.
	Decks int `json:"decks"`
}

// PacketCard is one card of a packet model.
type PacketCard struct {
	Title string `json:"title"`
	// Token is true for the token creature of the deck.
	Token bool `json:"token,omitzero"`
	// Signature is true for a card of which a deck with the packet has at
	// least one.
	Signature bool `json:"signature,omitzero"`
	// In is the share of the decks with the packet that have the card.
	In float64 `json:"in"`
	// Out is the share of the other Menagerie decks that have the card.
	Out float64 `json:"out"`
}

// PacketThreshold is the log odds of a posterior of 0.99.
var PacketThreshold = math.Log(0.99 / 0.01)

// LogOdds returns the log odds that a deck has the packet. has reports
// whether the deck has a card, or the token creature if token is true. ok
// is false if the deck has no signature card.
func (p Packet) LogOdds(has func(title string, token bool) bool) (odds float64, ok bool) {
	odds = p.Prior
	for _, c := range p.Cards {
		if has(c.Title, c.Token) {
			ok = ok || c.Signature
			odds += math.Log(c.In / c.Out)
		} else {
			odds += math.Log((1 - c.In) / (1 - c.Out))
		}
	}
	return odds, ok
}

// Has reports whether a deck has the packet.
func (p Packet) Has(has func(title string, token bool) bool) bool {
	odds, ok := p.LogOdds(has)
	return ok && odds >= PacketThreshold
}
