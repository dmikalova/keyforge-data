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
// The model is the hand-maintained rules of sources/packets. A deck has the
// packet if the sum of the Weight of the features that it has is MinScore or
// more (Score). A packet with a MinScore of 0 has no model.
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
	// Decks is the number of Menagerie decks of the analysis that have the
	// packet.
	Decks int `json:"decks"`
	// Titular is true for a packet of one titular card that a deck can also
	// get without the packet: a leader, Antiquities Dealer, or a gigantic
	// creature. A deck has 2 packets, so a deck with 2 other packets does
	// not get a titular packet (DeckPackets).
	Titular bool `json:"titular,omitzero"`
	// MinScore is the least Score of a deck with the packet. 0 is no model.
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
	// Last is true for a last-resort packet: it fills a deck only if the
	// other steps of DeckPackets leave the deck with 1 packet. Capture Chaos
	// has only Scrivener Favian as evidence, so it must not take the slot
	// of a packet with better evidence.
	Last bool `json:"last,omitzero"`
	// Pod is true for a model whose cards count only in one house of the
	// deck: the house with the best score. The packet puts its anchor and
	// its pool cards in the same house: Dark Æmber Vault brings the mutants
	// of the house of the vault. A model with a House ignores Pod.
	Pod bool `json:"pod,omitzero"`
	// Double is true for a packet that comes twice in a deck without another
	// packet: a deck whose only packet is Double has it twice. The confirmed
	// Shard deck has "Shard" alone, with shards in 2 houses.
	Double bool `json:"double,omitzero"`
	// Typical is the 25th percentile of the Score of the decks with the
	// packet. A Double packet wins over another packet that scores below
	// its Typical score (DeckPackets). 0 is no Typical score.
	Typical float64 `json:"typical,omitzero"`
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
	// Weight is the evidence of the feature: the amount that the feature
	// adds to the Score of a deck that has it. A member card has no weight:
	// the packet brings it, but it is no evidence of the packet.
	Weight float64 `json:"weight,omitzero"`
	// PacketOnly is true for a card that a deck gets only from a packet: the
	// card never comes from the normal deck generation. Most such cards have no
	// Menagerie printing, so each copy is a legacy copy.
	PacketOnly bool `json:"packetOnly,omitzero"`
	// Sure is true for an anchor card that only this packet brings. A deck
	// with the card always has the packet.
	Sure bool `json:"sure,omitzero"`
	// FillOnly is true for weak evidence: its Weight counts only for a fill-in
	// (Fill, a deck with fewer than 2 other packets), not for MinScore. Weak
	// cards of a packet are also common in other decks, so they must not give a
	// deck a third packet.
	FillOnly bool `json:"fillOnly,omitzero"`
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
	// Copies are the number of copies of each title.
	Copies map[string]int
	// dup is true if a second copy of a title counts as more evidence: only
	// for a deck that has 1 packet without it (DeckPackets).
	dup bool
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
		d.Copies = map[string]int{}
	}
	d.Copies[title]++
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

// count returns the number of copies of a title that the models count: 1,
// or 2 for 2 or more copies if the deck counts copies (dup).
func (d PacketDeck) count(title string) int {
	if !d.dup {
		return 1
	}
	return min(2, d.Copies[title])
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
				n += d.count(t)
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
	out := d
	out.Cards = map[string]bool{}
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

// Score returns the sum of the Weight of the features that a deck has in
// the House of the packet (any house if empty).
func (p Packet) Score(d PacketDeck) float64 { return p.scoreIn(d, p.home(d)) }

// home returns the house in which the cards of a model count: House, or
// for a Pod model the house of the deck with the best score. Empty is any
// house.
func (p Packet) home(d PacketDeck) string {
	if !p.Pod || p.House != "" {
		return p.House
	}
	best, score := "", -1.0
	for _, h := range d.houses() {
		if s := p.scoreIn(d, h); s > score {
			best, score = h, s
		}
	}
	return best
}

func (p Packet) scoreIn(d PacketDeck, house string) float64 { return p.scoreWith(d, house, true) }

// scoreWith returns the score of a deck in a house. fill false leaves out
// the FillOnly features.
func (p Packet) scoreWith(d PacketDeck, house string, fill bool) float64 {
	s := 0.0
	for _, c := range p.Cards {
		if (fill || !c.FillOnly) && d.hasIn(c, house) {
			s += c.Weight
			if c.Title != "" && !c.Token && d.count(c.Title) == 2 {
				s += c.Weight
			}
		}
	}
	return s
}

// Features returns the features of the model that a deck has in the House
// of the packet (any house if empty): the evidence of its Score.
func (p Packet) Features(d PacketDeck) []PacketCard {
	var out []PacketCard
	for _, c := range p.Cards {
		if d.hasIn(c, p.home(d)) {
			out = append(out, c)
		}
	}
	return out
}

// Has reports whether a deck has the packet: a Score of MinScore or more,
// without the FillOnly features.
func (p Packet) Has(d PacketDeck) bool {
	return p.MinScore > 0 && p.scoreWith(d, p.home(d), false) >= p.MinScore
}

// fills reports whether a model has a Score of Fill or more: it can fill a
// deck with fewer than 2 packets.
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

// strength returns how far the Score of a deck is over MinScore, without the
// FillOnly features: weak evidence fills an open slot, but it does not win
// the slot from another fill-in packet.
func (p Packet) strength(d PacketDeck) float64 {
	return p.scoreWith(d, p.home(d), false) - p.MinScore
}

// claimed returns the card titles of the features of a packet that a deck
// has: the cards that the packet brings. A feature without weight (a
// member card) claims nothing: it is not evidence of the packet.
func (p Packet) claimed(d PacketDeck, out map[string]bool) {
	home := p.home(d)
	for _, c := range p.Cards {
		if c.Weight == 0 {
			continue
		}
		for _, t := range append([]string{c.Title}, c.AnyOf...) {
			if t != "" && !c.Token && d.in(t, home) {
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
//  3. If it still has 1 packet, steps 1 and 2 run again with copies:
//     a second copy of a card of a model adds its Weight again, and 2
//     copies count as 2 cards of a list. The deck gets the result only if
//     it has 2 packets. A packet often brings a second copy of its cards,
//     such as a second Ceaseforge for Star Alliance Laws.
//     A deck with more than 2 packets keeps the 2 strongest: a Sure
//     packet first, then the most Score over the Typical score, then the
//     best Score.
//  4. A Double packet comes twice if it is the only packet, or if the
//     other packet scores below its Typical score and is not Sure: a weak
//     instance of a packet is more likely chance than a real packet.
//  5. If it still has 1 packet, a last-resort packet (Last) with a Score
//     of Fill or more fills it. It does not count the cards of the packet
//     of the deck.
//  6. If it still has 1 packet, the packet with the best Score fills it,
//     also without the cards of the packet of the deck; a tie goes to more
//     evidence cards, so 1 weak card is enough. A deck has 2 packets, and
//     a real packet sometimes brings too few cards.
func DeckPackets(ps []Packet, d PacketDeck) []int {
	out := StrictPackets(ps, d)
	if len(out) == 1 {
		out = weakest(ps, d, out)
	}
	return out
}

// StrictPackets returns the packets of a deck by steps 1 to 5 of
// DeckPackets: without the guess of step 6. The statistics of the packets
// use it, so a guess is not evidence.
func StrictPackets(ps []Packet, d PacketDeck) []int {
	out, sure := basePackets(ps, d)
	if sure {
		return out
	}
	out = strongest(ps, d, out)
	if i, ok := doubled(ps, d, out); ok {
		return []int{i, i}
	}
	if len(out) == 1 {
		out = lastResort(ps, d, out)
	}
	return out
}

// CandidatePackets returns the packets that the rules find in a deck: the
// packets of StrictPackets before the 2 strongest win, so a deck can have
// more than 2. The review pages show them.
func CandidatePackets(ps []Packet, d PacketDeck) []int {
	out, sure := basePackets(ps, d)
	if sure {
		return out
	}
	if i, ok := doubled(ps, d, out); ok {
		return []int{i, i}
	}
	if len(out) == 1 {
		out = lastResort(ps, d, out)
	}
	return out
}

// basePackets is steps 1 to 3 of DeckPackets, before the 2 strongest win.
// It reports true for a deck with 2 or more sure packets: it has only them.
func basePackets(ps []Packet, d PacketDeck) ([]int, bool) {
	if sure := surePackets(ps, d); len(sure) >= 2 {
		return sure, true
	}
	d.dup = false
	out := deckPackets(ps, d)
	if len(out) == 1 && d.Copies != nil {
		d.dup = true
		if o := deckPackets(ps, d); len(o) == 2 {
			out = o
		}
		d.dup = false
	}
	return out, false
}

// strongest keeps the 2 strongest packets of a deck with more than 2: a
// deck has 2 packets. A Sure packet comes first, then the packet with the
// most Score over its Typical score, then the best Score, then the order
// of ps.
func strongest(ps []Packet, d PacketDeck, out []int) []int {
	if len(out) <= 2 {
		return out
	}
	key := func(i int) float64 { return ps[i].Score(d) - ps[i].Typical }
	ranked := slices.Clone(out)
	slices.SortStableFunc(ranked, func(a, b int) int {
		if sa, sb := ps[a].Sure(d), ps[b].Sure(d); sa != sb {
			if sa {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(key(b), key(a)); c != 0 {
			return c
		}
		return cmp.Compare(ps[b].Score(d), ps[a].Score(d))
	})
	ranked = ranked[:2]
	slices.Sort(ranked)
	return ranked
}

// doubled is step 4 of DeckPackets: it returns the Double packet of out
// and true if the deck has it twice.
func doubled(ps []Packet, d PacketDeck, out []int) (int, bool) {
	switch {
	case len(out) == 1:
		return out[0], ps[out[0]].Double
	case len(out) != 2 || out[0] == out[1]:
		return 0, false
	}
	for k, i := range out {
		o := ps[out[1-k]]
		if ps[i].Double && o.Typical > 0 && !o.Sure(d) && o.Score(d) < o.Typical {
			return i, true
		}
	}
	return 0, false
}

// scoreEps is the tolerance of a tie of 2 scores.
const scoreEps = 1e-9

// weakest is step 6 of DeckPackets: it adds the packet with the best Score
// to a deck with 1 packet, without the cards of that packet. A tie goes to
// the packet with more evidence cards (evidence), so 1 weak card counts.
func weakest(ps []Packet, d PacketDeck, out []int) []int {
	claimed := map[string]bool{}
	ps[out[0]].claimed(d, claimed)
	rest := d.without(claimed)
	best, top, cards := -1, 0.0, 0
	for i, p := range ps {
		if i == out[0] || p.Confidence == "none" || len(p.Cards) == 0 || yields(ps, d, i) {
			continue
		}
		s, n := p.Score(rest), p.evidence(rest)
		// The scores are sums of quarters, so a tie is within scoreEps.
		tie := math.Abs(s-top) < scoreEps
		if n > 0 && (s > top && !tie || tie && n > cards) {
			best, top, cards = i, s, n
		}
	}
	if best < 0 {
		return out
	}
	out = append(out, best)
	slices.Sort(out)
	return out
}

// evidence returns the number of card titles of a deck in the features of
// a packet with a Weight, in its home house, without the Min of a list.
func (p Packet) evidence(d PacketDeck) int {
	home := p.home(d)
	seen := map[string]bool{}
	for _, c := range p.Cards {
		if c.Weight == 0 || c.Token {
			continue
		}
		for _, t := range append([]string{c.Title}, c.AnyOf...) {
			if t != "" && d.in(t, home) {
				seen[t] = true
			}
		}
	}
	return len(seen)
}

// lastResort is step 5 of DeckPackets: it adds the strongest last-resort
// packet that fills a deck with 1 packet.
func lastResort(ps []Packet, d PacketDeck, out []int) []int {
	claimed := map[string]bool{}
	for _, i := range out {
		ps[i].claimed(d, claimed)
	}
	rest := d.without(claimed)
	best := -1
	for i, p := range ps {
		if !p.Last || p.Confidence == "none" || len(p.Cards) == 0 || !p.fills(rest) {
			continue
		}
		if best < 0 || p.strength(rest) > ps[best].strength(rest) {
			best = i
		}
	}
	if best < 0 {
		return out
	}
	out = append(out, best)
	slices.Sort(out)
	return out
}

// deckPackets is steps 1 and 2 of DeckPackets.
func deckPackets(ps []Packet, d PacketDeck) []int {
	var out []int
	claimed := map[string]bool{}
	for i, p := range ps {
		if p.Confidence == "none" || len(p.Cards) == 0 || p.Last || p.Titular || !p.Has(d) ||
			yields(ps, d, i) {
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
		if p.Confidence == "none" || len(p.Cards) == 0 || p.Last || slices.Contains(out, i) ||
			yields(ps, d, i) {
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

// PacketsOf returns the indexes of the packets of a deck, in the order of
// ps: the confirmed packets of the deck (Dataset.ConfirmedPackets), or the
// packets of the rules (DeckPackets) for a deck without them. A confirmed
// name that ps does not have is skipped. A name that is there twice, such
// as Leader, gives its index twice.
func PacketsOf(ps []Packet, confirmed []string, d PacketDeck) []int {
	var out []int
	for _, name := range confirmed {
		if i := slices.IndexFunc(ps, func(p Packet) bool { return p.Name == name }); i >= 0 {
			out = append(out, i)
		}
	}
	if len(out) == 0 {
		return DeckPackets(ps, d)
	}
	slices.Sort(out)
	return out
}

// surePackets returns the packets that the deck has for sure: the deck has
// a Sure card of each one. A deck has 2 packets, so a deck with 2 sure
// packets has no other packet.
func surePackets(ps []Packet, d PacketDeck) []int {
	var out []int
	for i, p := range ps {
		if p.Sure(d) {
			out = append(out, i)
		}
	}
	return out
}

// Sure reports whether a deck has a Sure card of the packet: an anchor
// that only this packet brings, so the deck must have the packet.
func (p Packet) Sure(d PacketDeck) bool {
	home := p.home(d)
	return slices.ContainsFunc(
		p.Cards,
		func(c PacketCard) bool { return c.Sure && d.hasIn(c, home) },
	)
}

// yields reports whether packet i gives way to a pod packet of the deck:
// packet i has a House, and the deck has a pod packet with its home in
// that house. The pod brings cards of its home house that look like the
// cards of packet i: the vault in Dis brings Maleficorn and Hystricog, the
// cards of Dis Damage. Other packets can share a house.
func yields(ps []Packet, d PacketDeck, i int) bool {
	if ps[i].House == "" {
		return false
	}
	for j, q := range ps {
		if j != i && q.Pod && q.House == "" && q.Has(d) && q.home(d) == ps[i].House {
			return true
		}
	}
	return false
}
