package card

import (
	"cmp"
	"math"
	"slices"
)

// Packet is a themed group of cards that the Menagerie set adds to a deck.
// Master Vault does not tell which packets a deck has. The packet analysis
// (kfdata packets) finds them from the cards of the Menagerie decks, and
// the model of a packet finds them in a new deck.
//
// A packet has one of two models:
//   - A rule model (MinScore is more than 0): the hand-maintained rules of
//     sources/packets. A deck has the packet if the sum of the Weight of
//     the features that it has is MinScore or more (Score).
//   - A naive Bayes model: Prior plus one term for each feature of Cards. A
//     deck has the packet if it has a signature feature and its log odds
//     are PacketThreshold or more (LogOdds).
//
// A rule model also has the Bayes fields (Prior, In, Out), fitted on the
// decks of the rules, so that an older reader of the data still works.
type Packet struct {
	// Name is the name of the packet on its reference card.
	Name string `json:"name"`
	// Description is the text of the reference card, or empty. Only a deck
	// with a token creature has the reference card.
	Description string `json:"description,omitempty"`
	// Confidence is how sure the analysis is of the model: "high",
	// "medium", "low", or "none" for a packet without a model.
	Confidence string `json:"confidence"`
	// Cards are the features of the model.
	Cards []PacketCard `json:"cards,omitempty"`
	// Prior is the log odds of the packet before the features.
	Prior float64 `json:"prior,omitzero"`
	// Decks is the number of Menagerie decks of the analysis that have the
	// packet.
	Decks int `json:"decks"`
	// Titular is true for a packet of one titular card that a deck can also
	// get without the packet: a leader, Antiquities Dealer, or a gigantic
	// creature. A deck has 2 packets, so a deck with 2 other packets does
	// not get a titular packet (DeckPackets).
	Titular bool `json:"titular,omitzero"`
	// MinScore is the least Score of a deck with the packet, for a rule
	// model. 0 is a naive Bayes model.
	MinScore float64 `json:"minScore,omitzero"`
	// Fill is the least Score of a rule model for a fill-in packet: a deck
	// with fewer than 2 other packets gets it (DeckPackets). 0 is no
	// fill-in.
	Fill float64 `json:"fill,omitzero"`
	// House is the house of the cards of a rule model: a card counts only
	// if the deck has a copy in this house. Empty is any house.
	House string `json:"house,omitempty"`
	// Max is the most times that a deck has the packet, once per house: 2
	// for Leader, with a leader in each of 2 houses. 0 is 1.
	Max int `json:"max,omitzero"`
}

// PacketCard is one feature of a packet model: a card, the token creature,
// a trait, or a list of cards.
type PacketCard struct {
	// Title is the card title of a card feature.
	Title string `json:"title,omitempty"`
	// Token is true for the token creature of the deck.
	Token bool `json:"token,omitzero"`
	// Trait is the trait of a trait feature, in lowercase. The deck has the
	// feature if Min or more of its card titles have the trait.
	Trait string `json:"trait,omitempty"`
	// AnyOf are the card titles of a list feature. The deck has the feature
	// if it has Min or more of the titles (1 if Min is 0). The list cards
	// are cards outside the Menagerie pool that the packet brings.
	AnyOf []string `json:"anyOf,omitempty"`
	Min   int      `json:"min,omitzero"`
	// Signature is true for a feature of which a deck with the packet has at
	// least one.
	Signature bool `json:"signature,omitzero"`
	// In is the share of the decks with the packet that have the feature.
	In float64 `json:"in"`
	// Out is the share of the other Menagerie decks that have the feature.
	Out float64 `json:"out"`
	// Weight is the evidence of the feature in a rule model: the amount that
	// the feature adds to the Score of a deck that has it.
	Weight float64 `json:"weight,omitzero"`
	// PacketOnly is true for a card that a deck gets only from a packet: the
	// card never comes from the normal deck generation (it has no Menagerie
	// printing, so each copy is a legacy copy).
	PacketOnly bool `json:"packetOnly,omitzero"`
}

// PacketDeck is the part of a deck that the packet models read.
type PacketDeck struct {
	// Cards are the titles of the cards, without the token creature.
	Cards map[string]bool
	// Houses are the houses of the copies of each title, if known.
	Houses map[string][]string
	// Token is the title of the token creature, or empty.
	Token string
	// Traits are the number of card titles with each trait, in lowercase.
	Traits map[string]int
}

// Add adds a card copy of the deck, without its house. A title counts once
// for each trait.
func (d *PacketDeck) Add(title string, traits []string) { d.AddIn(title, "", traits) }

// AddIn adds a card copy of the deck in a house. A model with a House, and
// a model with a Max of more than 1, read the houses.
func (d *PacketDeck) AddIn(title, house string, traits []string) {
	if d.Cards == nil {
		d.Cards = map[string]bool{}
		d.Houses = map[string][]string{}
		d.Traits = map[string]int{}
	}
	if house != "" && !slices.Contains(d.Houses[title], house) {
		d.Houses[title] = append(d.Houses[title], house)
	}
	if d.Cards[title] {
		return
	}
	d.Cards[title] = true
	for _, t := range traits {
		d.Traits[t]++
	}
}

// in reports whether the deck has a copy of a title in a house. An empty
// house is any house.
func (d PacketDeck) in(title, house string) bool {
	return d.Cards[title] && (house == "" || slices.Contains(d.Houses[title], house))
}

// Has reports whether the deck has a feature, in any house.
func (d PacketDeck) Has(c PacketCard) bool { return d.hasIn(c, "") }

// hasIn reports whether the deck has a feature with its cards in a house.
// An empty house is any house. A trait feature counts the titles of all
// houses.
func (d PacketDeck) hasIn(c PacketCard, house string) bool {
	switch {
	case len(c.AnyOf) > 0:
		n := 0
		for _, t := range c.AnyOf {
			if d.in(t, house) {
				n++
			}
		}
		return n >= max(1, c.Min)
	case c.Trait != "":
		return d.Traits[c.Trait] >= c.Min
	case c.Token:
		return d.Token == c.Title
	default:
		return d.in(c.Title, house)
	}
}

// without returns the deck without some card titles.
func (d PacketDeck) without(titles map[string]bool) PacketDeck {
	if len(titles) == 0 {
		return d
	}
	out := PacketDeck{Cards: map[string]bool{}, Houses: d.Houses, Token: d.Token, Traits: d.Traits}
	for t := range d.Cards {
		if !titles[t] {
			out.Cards[t] = true
		}
	}
	return out
}

// houses returns the houses of the copies of the deck.
func (d PacketDeck) houses() []string {
	var out []string
	for _, hs := range d.Houses {
		for _, h := range hs {
			if !slices.Contains(out, h) {
				out = append(out, h)
			}
		}
	}
	slices.Sort(out)
	return out
}

// PacketThreshold is the log odds of a posterior of 0.99.
var PacketThreshold = math.Log(0.99 / 0.01)

// LogOdds returns the log odds that a deck has the packet. ok is false if
// the deck has no signature feature.
func (p Packet) LogOdds(d PacketDeck) (odds float64, ok bool) {
	odds = p.Prior
	for _, c := range p.Cards {
		if d.Has(c) {
			ok = ok || c.Signature
			odds += math.Log(c.In / c.Out)
		} else {
			odds += math.Log((1 - c.In) / (1 - c.Out))
		}
	}
	return odds, ok
}

// Score returns the sum of the Weight of the features that a deck has in
// the House of the packet (any house if empty): the evidence of a rule
// model.
func (p Packet) Score(d PacketDeck) float64 { return p.scoreIn(d, p.House) }

func (p Packet) scoreIn(d PacketDeck, house string) float64 {
	s := 0.0
	for _, c := range p.Cards {
		if d.hasIn(c, house) {
			s += c.Weight
		}
	}
	return s
}

// Has reports whether a deck has the packet: the Score of a rule model, or
// the log odds of a naive Bayes model.
func (p Packet) Has(d PacketDeck) bool {
	if p.MinScore > 0 {
		return p.Score(d) >= p.MinScore
	}
	odds, ok := p.LogOdds(d)
	return ok && odds >= PacketThreshold
}

// fills reports whether a rule model has a Score of Fill or more: it can
// fill a deck with fewer than 2 packets.
func (p Packet) fills(d PacketDeck) bool {
	return p.Fill > 0 && p.MinScore > 0 && p.Score(d) >= p.Fill
}

// copies returns how many times a deck has a packet that it has, or that
// fills it: 1, or for a Max of more than 1, the number of houses in which
// the deck has the packet alone, from 1 to Max.
func (p Packet) copies(d PacketDeck, bar float64) int {
	if p.Max <= 1 || p.MinScore == 0 {
		return 1
	}
	n := 0
	for _, h := range d.houses() {
		if (p.House == "" || p.House == h) && p.scoreIn(d, h) >= bar {
			n++
		}
	}
	return min(p.Max, max(n, 1))
}

// PacketLow is the confidence of a model that the analysis is not sure of.
const PacketLow = "low"

// likelyShare is the share In of a feature that makes a model of more than
// one card.
const likelyShare = 0.5

// Likely reports whether the model of the packet is not sure. Show the
// packet of such a model as "likely". A model is not sure if:
//   - its confidence is PacketLow, or
//   - it is a model of one card: it has 1 signature feature, the feature is
//     a card title, and no other feature has an In of 0.5 or more.
//
// The card of a model of one card can be a random card of the deck. The
// rules of the deck can then add the other cards (for example Niffle Kong).
func (p Packet) Likely() bool {
	if p.Confidence == PacketLow {
		return true
	}
	signatures, common := 0, 0
	plain := false
	for _, c := range p.Cards {
		switch {
		case c.Signature:
			signatures++
			plain = c.Title != "" && c.Trait == "" && !c.Token
		case c.In >= likelyShare:
			common++
		}
	}
	return signatures == 1 && plain && common == 0
}

// strength returns how far a deck is over the bar of the packet: the Score
// over MinScore of a rule model, or the log odds over PacketThreshold.
func (p Packet) strength(d PacketDeck) float64 {
	if p.MinScore > 0 {
		return p.Score(d) - p.MinScore
	}
	odds, _ := p.LogOdds(d)
	return odds - PacketThreshold
}

// claimed returns the card titles of the features of a packet that a deck
// has: the cards that the packet brings. A feature without weight (a
// member card) claims nothing: it is not evidence of the packet.
func (p Packet) claimed(d PacketDeck, out map[string]bool) {
	for _, c := range p.Cards {
		if c.Weight == 0 {
			continue
		}
		for _, t := range append([]string{c.Title}, c.AnyOf...) {
			if t != "" && !c.Token && d.in(t, p.House) {
				out[t] = true
			}
		}
	}
}

// DeckPackets returns the indexes of the packets of ps that a deck has, in
// the order of ps. An index is there twice for a packet that the deck has
// twice (Max). It skips a packet without a model. A deck has 2 packets:
//  1. It gets each packet that is not titular and that it has.
//  2. If it has fewer than 2, the fill-in packets fill it up to 2, the
//     strongest first. A fill-in packet is a titular packet that the deck
//     has, or a rule model with a Score of Fill or more. A fill-in packet
//     does not count the cards of the packets of step 1: a deck with all
//     the Gizelhart's Legacy cards does not get Leader for Mad Prophet
//     Gizelhart.
func DeckPackets(ps []Packet, d PacketDeck) []int {
	var out []int
	claimed := map[string]bool{}
	for i, p := range ps {
		if p.Confidence == "none" || len(p.Cards) == 0 || p.Titular || !p.Has(d) {
			continue
		}
		for range p.copies(d, p.MinScore) {
			out = append(out, i)
		}
		p.claimed(d, claimed)
	}
	if len(out) >= 2 {
		return out
	}
	rest := d.without(claimed)
	var fill []int
	for i, p := range ps {
		if p.Confidence == "none" || len(p.Cards) == 0 || slices.Contains(out, i) {
			continue
		}
		if p.Titular && p.Has(rest) || p.fills(rest) {
			fill = append(fill, i)
		}
	}
	slices.SortStableFunc(fill, func(a, b int) int {
		return cmp.Compare(ps[b].strength(rest), ps[a].strength(rest))
	})
	for _, i := range fill {
		bar := ps[i].Fill
		if bar == 0 {
			bar = ps[i].MinScore
		}
		for range ps[i].copies(rest, bar) {
			if len(out) < 2 {
				out = append(out, i)
			}
		}
	}
	slices.Sort(out)
	return out
}
