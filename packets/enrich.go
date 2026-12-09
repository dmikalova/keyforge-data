package packets

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strings"
)

// The enrichment table finds the cards of a packet (kfdata packets
// -enrich). It compares 3 groups of decks. Each group has only the decks
// with the house of the packet, and a card counts only with a copy in
// that house:
//
//   - The packet decks: the decks with the packet (the rules and the
//     confirmed decks).
//   - The base: all the other decks. A titular fill-in or a deck with 1
//     packet stays in the base, so the base is not biased to the decks
//     that the rules already explain.
//   - The open decks: the decks with 1 packet that are not packet decks.
//     A card that is frequent there can be the missing packet.
//
// For each card, the table gives the share of the decks in each group, the
// lift (packet share over base share), and the z-score of the 2 shares
// (2-proportion test with the pooled share).
//
// A packet takes slots of its house, so a normal card of the house is in
// fewer packet decks than base decks. The dilution is the median lift of
// the common cards that no packet has a row for (about 0.75 for Total
// Exhaustion). The expected share of a card that the packet does not bring
// is the base share times the dilution. The adjusted z-score compares the
// packet share with the expected share, and "brought" estimates the share
// of the packet decks where the packet brings the card. A common card of
// the house (Call of the Void, 36% of the base) can have a small lift and
// still be a packet card. The table is sorted by the adjusted z-score.
//
// The shared-card check looks
// at a card that another packet also has a row for: its share in the
// packet decks without the other packet, and in the other packet decks
// without this packet. A share near 0 in the decks without the other
// packet means the card belongs to the other packet.

// AnyHouse is the house argument of Enrichment that counts all the decks
// and the copies in all houses.
const AnyHouse = "any"

// Share is a count of decks out of a number of decks.
type Share struct {
	K, N int
}

// Rate returns K/N, or 0 for no decks.
func (s Share) Rate() float64 {
	if s.N == 0 {
		return 0
	}
	return float64(s.K) / float64(s.N)
}

func (s Share) String() string {
	return fmt.Sprintf("%3.0f%% %d/%d", 100*s.Rate(), s.K, s.N)
}

// zScore returns the 2-proportion z-score of a against b, with the pooled
// share. It is 0 if a group is empty or the pooled share is 0 or 1.
func zScore(a, b Share) float64 {
	if a.N == 0 || b.N == 0 {
		return 0
	}
	p := float64(a.K+b.K) / float64(a.N+b.N)
	se := math.Sqrt(p * (1 - p) * (1/float64(a.N) + 1/float64(b.N)))
	if se == 0 {
		return 0
	}
	return (a.Rate() - b.Rate()) / se
}

// SharedCheck is the share of a card in the decks of 2 packets that also
// have a row for the card.
type SharedCheck struct {
	Packet string
	// Without is the share in the decks of the packet without Packet.
	Without Share
	// Other is the share in the decks of Packet without the packet.
	Other Share
}

// EnrichRow is one card of the enrichment table.
type EnrichRow struct {
	Card string
	// Role is the role of the card in the packet, or empty.
	Role           Role
	In, Base, Open Share
	Lift, Z, OpenZ float64
	// Expected is the share of the packet decks with the card if the packet
	// does not bring it: the base share times the dilution.
	Expected float64
	// Brought is the estimated share of the packet decks where the packet
	// brings the card: (packet share - Expected) / (1 - Expected).
	Brought float64
	// AdjZ is the z-score of the packet share against Expected.
	AdjZ   float64
	Shared []SharedCheck
}

// Enrichment is the enrichment table of a packet.
type Enrichment struct {
	Packet string
	// House is the house of the comparison, or AnyHouse.
	House string
	// Copies is the least number of copies of a card in a deck.
	Copies int
	// Dilution is the median lift of the common cards without a row
	// (Detection.dilution).
	Dilution float64
	// Decks are the numbers of decks of the 3 groups.
	Decks, Base, Open int
	Rows              []EnrichRow
}

// EnrichOptions are the options of an enrichment table.
type EnrichOptions struct {
	// House is the house of the comparison: empty for the house of the
	// packet, or AnyHouse.
	House string
	// Min is the least count of a card in the packet decks or in the open
	// decks for a row.
	Min int
	// Copies is the least number of copies in the house for a card to count
	// in a deck. 0 and 1 count a deck with 1 copy. 2 finds the cards that a
	// packet brings as a second copy.
	Copies int
}

// Enrich returns the enrichment table of a packet, sorted by z-score.
func (x *Detection) Enrich(name string, seeds []Seed, o EnrichOptions) (*Enrichment, error) {
	i := slices.IndexFunc(x.Rules.Packets, func(p *RulePacket) bool { return p.Name == name })
	if i < 0 {
		return nil, fmt.Errorf("no packet %q", name)
	}
	set := x.packetSet(i, seeds)
	house := o.House
	if house == "" {
		house = x.mainHouse(i, set)
	}
	titles, group := x.enrichGroups(set, house, o.Copies)
	e := &Enrichment{Packet: name, House: house, Copies: max(1, o.Copies)}
	e.Decks, e.Base, e.Open = len(group[0]), len(group[1]), len(group[2])
	count := func(g []int, t string) Share {
		s := Share{N: len(g)}
		for _, d := range g {
			if titles[d][t] {
				s.K++
			}
		}
		return s
	}
	seen := map[string]bool{}
	for _, g := range []int{0, 2} {
		for _, d := range group[g] {
			for t := range titles[d] {
				seen[t] = true
			}
		}
	}
	p := x.Rules.Packets[i]
	for _, t := range slices.Sorted(maps.Keys(seen)) {
		r := EnrichRow{Card: t, In: count(group[0], t), Open: count(group[2], t)}
		if r.In.K < o.Min && r.Open.K < o.Min {
			continue
		}
		r.Base = count(group[1], t)
		r.Z, r.OpenZ = zScore(r.In, r.Base), zScore(r.Open, r.Base)
		r.Lift = math.Inf(1)
		if r.Base.Rate() > 0 {
			r.Lift = r.In.Rate() / r.Base.Rate()
		}
		r.Role = rowRole(p, t)
		r.Shared = x.sharedChecks(i, t, group[0], titles, o.Copies)
		e.Rows = append(e.Rows, r)
	}
	e.Dilution = x.dilution(e.Rows)
	for k := range e.Rows {
		e.Rows[k].adjust(e.Dilution)
	}
	slices.SortStableFunc(e.Rows, func(a, b EnrichRow) int { return cmp.Compare(b.AdjZ, a.AdjZ) })
	return e, nil
}

// enrichGroups returns the titles of each deck with the house (with copies
// or more copies in the house), and the 3 groups of decks: the packet decks
// set, the base, and the open decks.
func (x *Detection) enrichGroups(
	set []int,
	house string,
	copies int,
) ([]map[string]bool, [3][]int) {
	in := map[int]bool{}
	for _, d := range set {
		in[d] = true
	}
	titles := make([]map[string]bool, len(x.Decks))
	var group [3][]int
	for d := range x.Decks {
		if house != AnyHouse && !slices.Contains(x.Decks[d].Houses, house) {
			continue
		}
		titles[d] = x.titlesIn(d, house, copies)
		switch {
		case in[d]:
			group[0] = append(group[0], d)
		case len(x.Assigned[d]) == 1:
			group[1] = append(group[1], d)
			group[2] = append(group[2], d)
		default:
			group[1] = append(group[1], d)
		}
	}
	return titles, group
}

// rowRole returns the role of a card in a packet, or empty.
func rowRole(p *RulePacket, title string) Role {
	for _, row := range p.Rows {
		if row.Card == title {
			return row.Role
		}
	}
	return ""
}

// mainHouse returns the house of packet i: its House, or the house where
// the most of its decks have it (packetHouse).
func (x *Detection) mainHouse(i int, set []int) string {
	if h := x.Rules.Packets[i].House; h != "" {
		return h
	}
	n := map[string]int{}
	for _, d := range set {
		n[x.packetHouse(i, d)]++
	}
	best := AnyHouse
	for _, h := range slices.Sorted(maps.Keys(n)) {
		if h != "" && n[h] > n[best] {
			best = h
		}
	}
	return best
}

// titlesIn returns the titles of deck d with copies or more copies in
// house (at least 1), without the token creature. AnyHouse takes all
// houses.
func (x *Detection) titlesIn(d int, house string, copies int) map[string]bool {
	n := map[string]int{}
	for _, c := range x.Decks[d].Cards {
		if !c.Token && (house == AnyHouse || c.House == house) {
			n[c.Title]++
		}
	}
	out := map[string]bool{}
	for t, k := range n {
		if k >= max(1, copies) {
			out[t] = true
		}
	}
	return out
}

// sharedChecks returns the shared-card check of a card in the packet decks
// pd of packet i against each other packet with a row for the card (not
// an ignore row).
func (x *Detection) sharedChecks(
	i int,
	title string,
	pd []int,
	titles []map[string]bool,
	copies int,
) []SharedCheck {
	var out []SharedCheck
	for j, q := range x.Rules.Packets {
		if j == i || !slices.ContainsFunc(q.Rows, func(r RuleRow) bool {
			return r.Card == title && r.Role != RoleIgnore
		}) {
			continue
		}
		c := SharedCheck{Packet: q.Name}
		for _, d := range pd {
			if !slices.Contains(x.Assigned[d], j) {
				c.Without.N++
				if titles[d][title] {
					c.Without.K++
				}
			}
		}
		for _, d := range x.DecksOf(j) {
			if slices.Contains(x.Assigned[d], i) {
				continue
			}
			c.Other.N++
			if x.titlesIn(d, x.packetHouse(j, d), copies)[title] {
				c.Other.K++
			}
		}
		out = append(out, c)
	}
	return out
}

// Write writes the table, at most top rows (0: all).
func (e *Enrichment) Write(w io.Writer, top int) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s, house %s, %d+ copies: %d packet decks, %d base decks, "+
		"%d open decks (1 packet)\n",
		e.Packet, e.House, e.Copies, e.Decks, e.Base, e.Open)
	fmt.Fprintf(&b, "dilution %.2f (median lift of the common cards without a row)\n", e.Dilution)
	b.WriteString("z: 2-proportion z-score against the base; adj z: against the base share " +
		"times the dilution; brought: estimated share of the packet decks where the packet " +
		"brings the card; shared: in the packet decks without the other packet / in the " +
		"other packet decks without this packet\n\n")
	fmt.Fprintf(&b, "%-28s %-6s %-13s %-13s %5s %6s %6s %7s %-11s %6s  %s\n",
		"card", "role", "packet", "base", "lift", "z", "adj z", "brought", "open", "open z",
		"shared")
	for n, r := range e.Rows {
		if top > 0 && n >= top {
			break
		}
		var sh []string
		for _, c := range r.Shared {
			sh = append(sh, fmt.Sprintf("%s: %s / %s", c.Packet, c.Without, c.Other))
		}
		fmt.Fprintf(&b, "%-28s %-6s %-13s %-13s %5.1f %6.1f %6.1f %6.0f%% %-11s %6.1f  %s\n",
			r.Card, r.Role, r.In, r.Base, r.Lift, r.Z, r.AdjZ, 100*r.Brought, r.Open, r.OpenZ,
			strings.Join(sh, "; "))
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// dilutionMinBase is the least base share of a card that sets the dilution.
const dilutionMinBase = 0.10

// dilution returns the median lift of the common cards (a base share of
// dilutionMinBase or more) that no packet has a row for. A packet takes
// slots of the house, so a normal card of the house is in fewer packet
// decks than base decks: the lift of a normal card is below 1. It is at most 1,
// and 1 if no card qualifies.
func (x *Detection) dilution(rows []EnrichRow) float64 {
	var lifts []float64
	for _, r := range rows {
		if r.Base.Rate() >= dilutionMinBase && !x.inAnyPacket(r.Card) {
			lifts = append(lifts, r.Lift)
		}
	}
	if len(lifts) == 0 {
		return 1
	}
	slices.Sort(lifts)
	n := len(lifts)
	if n%2 == 1 {
		return min(1, lifts[n/2])
	}
	return min(1, (lifts[n/2-1]+lifts[n/2])/2)
}

// inAnyPacket reports whether a packet has a row for a card.
func (x *Detection) inAnyPacket(title string) bool {
	return slices.ContainsFunc(x.Rules.Packets, func(p *RulePacket) bool { return p.Has(title) })
}

// adjust sets the expected share, the brought share and the adjusted
// z-score of a row from the dilution f.
func (r *EnrichRow) adjust(f float64) {
	exp := min(1, f*r.Base.Rate())
	r.Expected = exp
	if exp < 1 {
		r.Brought = (r.In.Rate() - exp) / (1 - exp)
	}
	r.AdjZ = r.Z
	if se := math.Sqrt(exp * (1 - exp) / float64(max(1, r.In.N))); se > 0 {
		r.AdjZ = (r.In.Rate() - exp) / se
	}
}
