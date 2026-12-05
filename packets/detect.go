package packets

import (
	"cmp"
	"slices"
)

// ruleDeck is the part of a deck that the rules read.
type ruleDeck struct {
	// titles are the card titles of the deck, with the token creature.
	titles map[string]bool
	// legacy are the titles with a legacy copy.
	legacy map[string]bool
	// traits are the titles of each trait, without the token creature.
	traits map[string][]string
}

func newRuleDeck(d Deck) ruleDeck {
	rd := ruleDeck{
		titles: map[string]bool{},
		legacy: map[string]bool{},
		traits: map[string][]string{},
	}
	for _, c := range d.Cards {
		if c.Legacy {
			rd.legacy[c.Title] = true
		}
		if rd.titles[c.Title] {
			continue
		}
		rd.titles[c.Title] = true
		if c.Token {
			continue
		}
		for _, t := range c.Traits {
			rd.traits[t] = append(rd.traits[t], c.Title)
		}
	}
	return rd
}

// counts reports whether the deck has the card of a row: a copy of the
// card, or a legacy copy for legacy "only".
func (d ruleDeck) counts(row RuleRow) bool {
	if row.Legacy == LegacyOnly {
		return d.legacy[row.Card]
	}
	return d.titles[row.Card]
}

// Score returns the evidence of packet p in a deck: the sum of
//   - anchorWeight for each anchor card,
//   - coreWeight for each core card,
//   - poolWeight once if the deck has PoolMin or more pool cards (at least
//     1): the cards of the pool rows and the titles with the trait of a
//     trait row,
//   - strongWeight for each core or pool card that the deck has as a
//     legacy copy, if the card is strong evidence (Rules.strong).
//
// A deck has the packet if the score is Enough or more.
func (r *Rules) Score(p *RulePacket, d ruleDeck) float64 {
	s := 0.0
	pool := map[string]bool{}
	hasPool := false
	for _, row := range p.Rows {
		switch row.Role {
		case RoleTrait:
			hasPool = true
			for _, t := range d.traits[row.Card] {
				pool[t] = true
			}
			continue
		case RolePool:
			hasPool = true
		case RoleIgnore:
			continue
		}
		if !d.counts(row) {
			continue
		}
		s += roleWeight[row.Role]
		if row.Role == RolePool {
			pool[row.Card] = true
		}
		if d.legacy[row.Card] && r.strong(row) {
			s += strongWeight
		}
	}
	if hasPool && len(pool) >= max(1, p.PoolMin) {
		s += poolWeight
	}
	return s
}

// Detection is the result of the rules on the decks.
type Detection struct {
	Rules *Rules
	Decks []Deck
	// Scores[d][p] is the score of packet p in deck d.
	Scores [][]float64
	// Assigned[d] are the packets of deck d (Assign), best first.
	Assigned [][]int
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
		Rules: rules, Decks: decks, legacy: map[string]bool{}, token: map[string]bool{},
		traits: map[string][]string{},
	}
	for _, d := range decks {
		rd := newRuleDeck(d)
		for t := range rd.legacy {
			x.legacy[t] = true
		}
		for _, c := range d.Cards {
			if c.Token {
				x.token[c.Title] = true
			}
			x.traits[c.Title] = c.Traits
		}
		sc := make([]float64, len(rules.Packets))
		for i, p := range rules.Packets {
			sc[i] = rules.Score(p, rd)
		}
		x.Scores = append(x.Scores, sc)
		x.Assigned = append(x.Assigned, rules.Assign(sc))
	}
	return x
}

// Assign returns the packets of a deck from its scores, best first. A deck
// has 2 packets:
//   - It gets each packet that is not titular with a score of Enough or
//     more.
//   - If it has fewer than 2, the fill-in packets fill it up to 2 packets,
//     best score first. A fill-in packet is a titular packet with a score
//     of Enough or more, or another packet with a score of Fill or more.
func (r *Rules) Assign(scores []float64) []int {
	var plain, titular []int
	for i, s := range scores {
		switch {
		case s >= Enough && !r.Packets[i].Titular:
			plain = append(plain, i)
		case s >= Fill:
			titular = append(titular, i)
		}
	}
	best := func(a, b int) int {
		if c := cmp.Compare(scores[b], scores[a]); c != 0 {
			return c
		}
		return cmp.Compare(r.Packets[a].Name, r.Packets[b].Name)
	}
	slices.SortFunc(plain, best)
	slices.SortFunc(titular, best)
	if len(plain) < 2 {
		plain = append(plain, titular[:min(2-len(plain), len(titular))]...)
	}
	return plain
}

// Count returns the number of decks that have packet i.
func (x *Detection) Count(i int) int {
	n := 0
	for _, a := range x.Assigned {
		if slices.Contains(a, i) {
			n++
		}
	}
	return n
}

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

// Legacy reports whether a card title has a legacy copy in the decks.
func (x *Detection) Legacy(title string) bool { return x.legacy[title] }

// Lookup returns the packet names of a deck ID. ok is false for a deck
// that the data does not have.
func (x *Detection) Lookup(id string) (names []string, ok bool) {
	for d, dk := range x.Decks {
		if dk.ID == id {
			return x.Names(d), true
		}
	}
	return nil, false
}
