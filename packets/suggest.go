package packets

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
)

// The statistics only suggest changes to the rules. A person reads the
// suggestions and edits the rule files. Nothing here changes the packets
// of a deck.
//
// The statistics compare a card in the decks of a packet with the same card
// in the other decks that have the house of the packet: a house card is in
// every deck with the house, so a rate over all decks makes each card of
// the house look like a packet card. For each deck of the packet, the
// expected count adds the rate of the card in the other decks with the
// house of the packet in that deck. The lift is the count over the
// expected count, and the p-value is the Poisson upper tail.

// The thresholds of a suggested card.
const (
	suggestMin  = 5
	suggestLift = 2.0
	suggestP    = 1e-4
	suggestTop  = 15
)

// lift is the count of a card in a set of decks against the expected count.
type lift struct {
	K        int
	N        int
	Expected float64
}

// Lift returns the count over the expected count, or +Inf for a count
// with an expected count of 0.
func (l lift) Lift() float64 {
	if l.Expected == 0 {
		return math.Inf(1)
	}
	return float64(l.K) / l.Expected
}

// P returns the one-sided p-value of the count (poissonUpper).
func (l lift) P() float64 { return poissonUpper(l.K, l.Expected) }

func (l lift) String() string {
	return fmt.Sprintf("in %4d/%-4d expected %6.1f lift %5.1f", l.K, l.N, l.Expected, l.Lift())
}

// poissonUpper returns P(X >= k) for X Poisson with mean mu.
func poissonUpper(k int, mu float64) float64 {
	if k <= 0 {
		return 1
	}
	if mu <= 0 {
		return 0
	}
	// 1 - P(X <= k-1), with the terms in log space.
	sum, term := 0.0, math.Exp(-mu)
	for i := range k {
		if i > 0 {
			term *= mu / float64(i)
		}
		sum += term
	}
	return max(0, 1-sum)
}

// houseIndex counts the card titles in each house of the decks.
type houseIndex struct {
	// decks[h] is the number of decks with house h, and cards[h][t] the
	// number of them with a copy of t in house h.
	decks map[string]int
	cards map[string]map[string]int
}

// newHouseIndex counts the decks that keep accepts.
func (x *Detection) newHouseIndex(keep func(d int) bool) houseIndex {
	hi := houseIndex{decks: map[string]int{}, cards: map[string]map[string]int{}}
	for d, dk := range x.Decks {
		if !keep(d) {
			continue
		}
		for _, h := range dk.Houses {
			hi.decks[h]++
			if hi.cards[h] == nil {
				hi.cards[h] = map[string]int{}
			}
		}
		for h, ts := range houseTitles(dk) {
			for t := range ts {
				hi.cards[h][t]++
			}
		}
	}
	return hi
}

// rate returns the share of the decks with house h that have t in h.
func (hi houseIndex) rate(h, t string) float64 {
	if hi.decks[h] == 0 {
		return 0
	}
	return float64(hi.cards[h][t]) / float64(hi.decks[h])
}

// houseTitles returns the titles of the deck in each house, without the
// token creature.
func houseTitles(d Deck) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, c := range d.Cards {
		if c.Token {
			continue
		}
		if out[c.House] == nil {
			out[c.House] = map[string]bool{}
		}
		out[c.House][c.Title] = true
	}
	return out
}

// packetHouse returns the house of packet i in deck d: the House of the
// packet, or the house with the most copies of the cards of its rows.
func (x *Detection) packetHouse(i, d int) string {
	p := x.Rules.Packets[i]
	if p.House != "" {
		return p.House
	}
	n := map[string]int{}
	for _, c := range x.Decks[d].Cards {
		if p.Has(c.Title) {
			n[c.House]++
		}
	}
	best := ""
	for _, h := range slices.Sorted(maps.Keys(n)) {
		if n[h] > n[best] {
			best = h
		}
	}
	return best
}

// packetSet returns the decks of packet i: the decks of the rules and the
// confirmed decks of the packet.
func (x *Detection) packetSet(i int, seeds []Seed) []int {
	set := x.DecksOf(i)
	for _, s := range seeds {
		if s.Packet != x.Rules.Packets[i].Name {
			continue
		}
		if d := x.Index(s.Deck); d >= 0 && !slices.Contains(set, d) {
			set = append(set, d)
		}
	}
	return set
}

// packetLifts returns the lift of each card title in the decks of packet
// i, in the house of the packet in each deck.
func (x *Detection) packetLifts(i int, seeds []Seed) map[string]*lift {
	set := x.packetSet(i, seeds)
	in := map[int]bool{}
	for _, d := range set {
		in[d] = true
	}
	hi := x.newHouseIndex(func(d int) bool { return !in[d] })
	houses := map[int]string{}
	seen := map[string]bool{}
	for _, d := range set {
		houses[d] = x.packetHouse(i, d)
		for t := range houseTitles(x.Decks[d])[houses[d]] {
			seen[t] = true
		}
	}
	out := map[string]*lift{}
	for t := range seen {
		l := &lift{N: len(set)}
		for _, d := range set {
			l.Expected += hi.rate(houses[d], t)
			if houseTitles(x.Decks[d])[houses[d]][t] {
				l.K++
			}
		}
		out[t] = l
	}
	return out
}

// WriteSuggestions writes the suggestion report:
//  1. For each packet: the cards in its house that its decks have far more
//     often than the other decks with the house, and that its rows do not
//     name.
//  2. The cards that the decks with fewer than 2 packets have far more
//     often than the decks with 2 packets, in the same house: the cards of
//     a packet that the rules do not know yet.
//  3. The legacy cards that no packet of a deck names, and the decks
//     without a packet.
func (x *Detection) WriteSuggestions(w io.Writer, seeds []Seed) error {
	var b strings.Builder
	x.suggestCards(&b, seeds)
	x.suggestMissing(&b)
	x.suggestUnexplained(&b)
	_, err := io.WriteString(w, b.String())
	return err
}

// suggested returns the titles of ls that pass the thresholds and that
// keep accepts, the smallest p-value first.
func suggested(ls map[string]*lift, keep func(string) bool) []string {
	var out []string
	for t, l := range ls {
		if l.K >= suggestMin && l.Lift() >= suggestLift && l.P() < suggestP && keep(t) {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(cmp.Compare(ls[a].P(), ls[b].P()), strings.Compare(a, b))
	})
	return out[:min(suggestTop, len(out))]
}

func (x *Detection) suggestCards(b *strings.Builder, seeds []Seed) {
	fmt.Fprintln(b, "# 1. Cards to check: enriched in the packet decks, in the packet house")
	fmt.Fprintln(b, "#    expected = the count at the rate of the other decks with the house.")
	for i, p := range x.Rules.Packets {
		ls := x.packetLifts(i, seeds)
		ts := suggested(ls, func(t string) bool { return !p.Has(t) && !x.inTrait(p, t) })
		if len(ts) == 0 {
			continue
		}
		fmt.Fprintf(b, "\n## %s\n", p.Name)
		for _, t := range ts {
			fmt.Fprintf(b, "  %-34s %s %s\n", t, ls[t], x.Rules.Sources[t].Source)
		}
	}
}

// inTrait reports whether a card has the trait of a trait row of p.
func (x *Detection) inTrait(p *RulePacket, title string) bool {
	for _, row := range p.Rows {
		if row.Role == RoleTrait && slices.Contains(x.traits[title], row.Card) {
			return true
		}
	}
	return false
}

func (x *Detection) suggestMissing(b *strings.Builder) {
	fmt.Fprintln(b, "\n# 2. Cards of the decks with fewer than 2 packets")
	fmt.Fprintln(b, "#    expected = the count at the rate of the decks with 2 packets, by house.")
	two := x.newHouseIndex(func(d int) bool { return len(x.Assigned[d]) == 2 })
	ls := map[string]*lift{}
	n := 0
	for d, dk := range x.Decks {
		if len(x.Assigned[d]) >= 2 {
			continue
		}
		n++
		for h, ts := range houseTitles(dk) {
			for t := range ts {
				if ls[t] == nil {
					ls[t] = &lift{}
				}
				ls[t].K++
			}
			for t := range two.cards[h] {
				if ls[t] == nil {
					ls[t] = &lift{}
				}
				ls[t].Expected += two.rate(h, t)
			}
		}
	}
	for _, l := range ls {
		l.N = n
	}
	for _, t := range suggested(ls, func(string) bool { return true }) {
		fmt.Fprintf(b, "  %-34s %s %s\n", t, ls[t], x.Rules.Sources[t].Source)
	}
}

// Unexplained returns the legacy cards of deck d that no packet of the deck
// names.
func (x *Detection) Unexplained(d int) []string {
	var out []string
	for _, c := range x.Decks[d].Cards {
		if c.Legacy && !slices.Contains(out, c.Title) && !x.named(d, c.Title) {
			out = append(out, c.Title)
		}
	}
	return out
}

// named reports whether a packet of deck d has a row for a card.
func (x *Detection) named(d int, title string) bool {
	for _, i := range x.Assigned[d] {
		if x.Rules.Packets[i].Has(title) {
			return true
		}
	}
	return false
}

func (x *Detection) suggestUnexplained(b *strings.Builder) {
	fmt.Fprintln(b, "\n# 3. Decks that the rules do not explain")
	fmt.Fprintln(b, "#    Legacy cards that no packet of the deck names.")
	fmt.Fprintln(
		b,
		"#    decks = decks with the card unexplained; none = of them, decks with no packet.",
	)
	type count struct {
		decks, none int
		ids         []string
	}
	cards := map[string]*count{}
	for d, dk := range x.Decks {
		for _, t := range x.Unexplained(d) {
			c := cards[t]
			if c == nil {
				c = &count{}
				cards[t] = c
			}
			c.decks++
			if len(c.ids) < 3 {
				c.ids = append(c.ids, SiteDeckURL(dk.ID))
			}
			if len(x.Assigned[d]) == 0 {
				c.none++
			}
		}
	}
	titles := slices.Collect(maps.Keys(cards))
	slices.SortFunc(titles, func(a, b string) int {
		return cmp.Or(cmp.Compare(cards[b].decks, cards[a].decks), strings.Compare(a, b))
	})
	for _, t := range titles {
		if c := cards[t]; c.decks >= 3 {
			fmt.Fprintf(b, "  %-34s decks %4d none %4d  %s\n", t, c.decks, c.none,
				strings.Join(c.ids, " "))
		}
	}
	var empty []int
	for d := range x.Decks {
		if len(x.Assigned[d]) == 0 {
			empty = append(empty, d)
		}
	}
	fmt.Fprintf(b, "\n## Decks with no packet: %d\n", len(empty))
	for _, d := range empty {
		fmt.Fprintf(b, "  %s  houses: %s  token: %s  possible: %s\n", SiteDeckURL(x.Decks[d].ID),
			strings.Join(x.Decks[d].Houses, ", "), x.Decks[d].TokenCreature(),
			x.scoreList(d, x.possible(d), ", "))
	}
}

// WriteRowsTSV writes the evidence of each rule row, for a spreadsheet:
// the lift of its card in the packet decks, in the packet house, and the
// decks whose packets change without the row. A row that changes no deck
// adds nothing to the rules. A trait row and an ignore row have no lift.
// The columns are packet, card, role, in, decks, expected, lift, p, changed
// and confirmed (the changed decks that are confirmed decks).
func (x *Detection) WriteRowsTSV(w io.Writer, seeds []Seed) error {
	confirmed := map[string]bool{}
	for _, s := range seeds {
		confirmed[s.Deck] = true
	}
	var b strings.Builder
	b.WriteString("packet\tcard\trole\tin\tdecks\texpected\tlift\tp\tchanged\tconfirmed\n")
	for i, p := range x.Rules.Packets {
		ls := x.packetLifts(i, seeds)
		for r, row := range p.Rows {
			l := ls[row.Card]
			if l == nil || row.Role == RoleTrait {
				l = &lift{N: len(x.packetSet(i, seeds))}
			}
			changed, conf := x.withoutRow(i, r, confirmed)
			fmt.Fprintf(&b, "%s\t%s\t%s\t%d\t%d\t%.1f\t%.1f\t%.1e\t%d\t%d\n", p.Name, row.Card,
				row.Role, l.K, l.N, l.Expected, l.Lift(), l.P(), changed, conf)
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// withoutRow returns the number of decks whose packets change without row
// r of packet i, and how many of them are confirmed decks. Only a deck with
// the card of the row can change.
func (x *Detection) withoutRow(i, r int, confirmed map[string]bool) (changed, conf int) {
	p := *x.Rules.Packets[i]
	row := p.Rows[r]
	p.Rows = slices.Delete(slices.Clone(p.Rows), r, r+1)
	models := slices.Clone(x.Models)
	models[i] = x.model(&p)
	for d, dk := range x.Decks {
		if !slices.ContainsFunc(dk.Cards, func(c Copy) bool {
			return c.Title == row.Card ||
				row.Role == RoleTrait && slices.Contains(c.Traits, row.Card)
		}) {
			continue
		}
		if !slices.Equal(card.DeckPackets(models, dk.PacketDeck()), x.Assigned[d]) {
			changed++
			if confirmed[dk.ID] {
				conf++
			}
		}
	}
	return changed, conf
}
