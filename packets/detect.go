package packets

import (
	"slices"

	"github.com/dmikalova/keyforge-data/card"
)

// Detection is the result of the rules on the decks. The rules become rule
// models (card.Packet), and the models decide the packets of each deck
// (card.DeckPackets): the sites use the same models, so they show the same
// packets.
type Detection struct {
	Rules *Rules
	Decks []Deck
	// Models are the rule models of the packets, in the order of
	// Rules.Packets.
	Models []card.Packet
	// Scores[d][p] is the score of packet p in deck d (card.Packet.Score).
	Scores [][]float64
	// Assigned[d] are the packets of deck d, in the order of Rules.Packets.
	// A packet that the deck has twice (card.Packet.Max) is there twice.
	Assigned [][]int
	// Strict[d] are the packets of deck d without the guess of the last
	// step (card.StrictPackets). The statistics use them.
	Strict [][]int
	// Candidates[d] are the packets that the rules find in deck d before
	// the 2 strongest win (card.CandidatePackets). The review pages use
	// them.
	Candidates [][]int
	// legacy are the titles with a legacy copy in any deck: the cards
	// outside the Menagerie pool.
	legacy map[string]bool
	// token are the titles of the token creatures.
	token map[string]bool
	// traits are the traits of each card title.
	traits map[string][]string
}

// Detect applies the rules to the decks.
func Detect(decks []Deck, rules *Rules) *Detection {
	x := &Detection{
		Rules: rules, Decks: decks,
		legacy: map[string]bool{}, token: map[string]bool{}, traits: map[string][]string{},
	}
	for _, d := range decks {
		for _, c := range d.Cards {
			x.legacy[c.Title] = x.legacy[c.Title] || c.Legacy
			x.token[c.Title] = x.token[c.Title] || c.Token
			x.traits[c.Title] = c.Traits
		}
	}
	for _, p := range rules.Packets {
		x.Models = append(x.Models, x.model(p))
	}
	pds := make([]card.PacketDeck, len(decks))
	for d, dk := range decks {
		pds[d] = dk.PacketDeck()
		sc := make([]float64, len(x.Models))
		for i, m := range x.Models {
			sc[i] = m.Score(pds[d])
		}
		x.Scores = append(x.Scores, sc)
		x.Assigned = append(x.Assigned, card.DeckPackets(x.Models, pds[d]))
	}
	// The Typical scores come from the packets without them, and the decks
	// get their packets again with them (card.Packet.Typical).
	for i := range x.Models {
		x.Models[i].Typical = x.typical(i)
	}
	x.Strict = make([][]int, len(decks))
	x.Candidates = make([][]int, len(decks))
	for d := range decks {
		x.Assigned[d] = card.DeckPackets(x.Models, pds[d])
		x.Strict[d] = card.StrictPackets(x.Models, pds[d])
		x.Candidates[d] = card.CandidatePackets(x.Models, pds[d])
	}
	return x
}

// strict returns the packets of deck d without the guess of the last step:
// Strict, or Assigned for a Detection without Strict (a test fixture).
func (x *Detection) strict(d int) []int {
	if x.Strict == nil {
		return x.Assigned[d]
	}
	return x.Strict[d]
}

// candidates returns the packet candidates of deck d: Candidates, or
// Assigned for a Detection without Candidates (a test fixture).
func (x *Detection) candidates(d int) []int {
	if x.Candidates == nil {
		return x.Assigned[d]
	}
	return x.Candidates[d]
}

// strictDecksOf returns the decks that have packet i by strict.
func (x *Detection) strictDecksOf(i int) []int {
	var out []int
	for d := range x.Assigned {
		if slices.Contains(x.strict(d), i) {
			out = append(out, d)
		}
	}
	return out
}

// typicalPercentile is the percentile of the Score of the decks with a
// packet that is its Typical score.
const typicalPercentile = 25

// typical returns the Typical score of packet i: the typicalPercentile
// percentile (nearest rank) of the Score of the decks with it, or 0 for a
// packet without decks.
func (x *Detection) typical(i int) float64 {
	var s []float64
	for d, a := range x.Assigned {
		if slices.Contains(a, i) {
			s = append(s, x.Scores[d][i])
		}
	}
	if len(s) == 0 {
		return 0
	}
	slices.Sort(s)
	return s[(len(s)-1)*typicalPercentile/100]
}

// Count returns the number of decks that have packet i.
func (x *Detection) Count(i int) int { return len(x.DecksOf(i)) }

// DecksOf returns the decks that have packet i.
func (x *Detection) DecksOf(i int) []int {
	var out []int
	for d, a := range x.Assigned {
		if slices.Contains(a, i) {
			out = append(out, d)
		}
	}
	return out
}

// Names returns the packet names of deck d.
func (x *Detection) Names(d int) []string {
	out := make([]string, 0, len(x.Assigned[d]))
	for _, i := range x.Assigned[d] {
		out = append(out, x.Rules.Packets[i].Name)
	}
	return out
}

// Index returns the index of a deck ID, or -1.
func (x *Detection) Index(id string) int {
	return slices.IndexFunc(x.Decks, func(d Deck) bool { return d.ID == id })
}

// Lookup returns the packet names of a deck ID. ok is false for a deck
// that the data does not have.
func (x *Detection) Lookup(id string) (names []string, ok bool) {
	if d := x.Index(id); d >= 0 {
		return x.Names(d), true
	}
	return nil, false
}
