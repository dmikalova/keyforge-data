package packets

import (
	"math"
	"slices"
	"strconv"

	"github.com/dmikalova/keyforge-data/card"
)

// model returns the rule model of a packet (card.Packet.MinScore). The
// model gives the score of the rules:
//   - an anchor row is a card feature with anchorWeight,
//   - a core row is a card feature with coreWeight,
//   - the pool rows are one list feature (AnyOf) with poolWeight and the
//     minimum PoolMin, and a trait row is one trait feature,
//   - a row with a legacy copy that is strong evidence (Rules.strong) adds
//     strongWeight: on the card feature of an anchor or core row, and as
//     its own card feature for a pool row.
//
// In the Menagerie decks a copy is a legacy copy exactly if its card is
// outside the Menagerie pool, so the model knows a legacy copy by the
// title. A legacy "only" row of a card without a legacy copy never counts.
func (x *Detection) model(p *RulePacket) card.Packet {
	m := card.Packet{
		Name: p.Name, Description: p.Description, Titular: p.Titular,
		Confidence: confidence(p), House: p.House, Max: p.Max,
	}
	if m.Confidence == "none" {
		return m
	}
	m.MinScore, m.Fill = Enough, Fill
	var pool []string
	var bonus []card.PacketCard
	for _, row := range p.Rows {
		if row.Legacy == LegacyOnly && !x.legacy[row.Card] {
			continue
		}
		strong := x.legacy[row.Card] && x.Rules.strong(row)
		only := x.Rules.Sources[row.Card].Source == SourcePacket
		switch row.Role {
		case RoleAnchor, RoleCore:
			f := card.PacketCard{
				Title: row.Card, Token: x.token[row.Card], Signature: true,
				Weight: roleWeight[row.Role], PacketOnly: only,
			}
			if strong {
				f.Weight += strongWeight
			}
			m.Cards = append(m.Cards, f)
		case RoleMember:
			// The sites show the card in the packet. It adds nothing to the
			// score.
			m.Cards = append(m.Cards, card.PacketCard{
				Title: row.Card, Token: x.token[row.Card], PacketOnly: only,
			})
		case RolePool:
			pool = append(pool, row.Card)
			if strong {
				bonus = append(bonus, card.PacketCard{
					Title:      row.Card,
					Token:      x.token[row.Card],
					Weight:     strongWeight,
					PacketOnly: only,
				})
			}
		case RoleTrait:
			m.Cards = append(m.Cards, card.PacketCard{
				Trait: row.Card, Min: max(1, p.PoolMin), Weight: poolWeight,
			})
		}
	}
	if len(pool) > 0 {
		m.Cards = append(
			m.Cards,
			card.PacketCard{AnyOf: pool, Min: max(1, p.PoolMin), Weight: poolWeight},
		)
	}
	m.Cards = append(m.Cards, bonus...)
	return m
}

// confidence returns the confidence of the published packet:
//   - "none": no row counts as evidence.
//   - "high": an anchor row.
//   - "low": no anchor row, and titular (for example the leaders). The
//     sites show such a packet as "likely".
//   - "medium": no anchor row.
func confidence(p *RulePacket) string {
	has := func(r Role) bool {
		return slices.ContainsFunc(p.Rows, func(row RuleRow) bool { return row.Role == r })
	}
	switch {
	case !has(RoleAnchor) && !has(RoleCore) && !has(RolePool) && !has(RoleTrait):
		return "none"
	case has(RoleAnchor):
		return "high"
	case p.Titular:
		return card.PacketLow
	}
	return "medium"
}

// Published returns the models of the packets for the dataset
// (overrides/_packets.json), in the order of their names: the order that
// breaks a tie of 2 fill-in packets (card.DeckPackets). Decks counts the
// decks of each packet. Each model also has the naive Bayes fields (Prior,
// In, Out), fitted on the decks of the rules, for the sites that still read
// them (keyforge-data v1.91.0 and older).
func (x *Detection) Published() []card.Packet {
	out := make([]card.Packet, 0, len(x.Models))
	for i, m := range x.Models {
		m.Cards = slices.Clone(m.Cards)
		m.Decks = x.Count(i)
		if m.Confidence != "none" {
			x.fit(&m, x.DecksOf(i))
		}
		out = append(out, m)
	}
	return out
}

// fit sets the naive Bayes fields of a model: the prior and the share of
// the packet decks (In) and of the other decks (Out) with each feature,
// with Laplace smoothing.
func (x *Detection) fit(cp *card.Packet, set []int) {
	in := map[int]bool{}
	for _, d := range set {
		in[d] = true
	}
	n, rest := len(set), len(x.Decks)-len(set)
	k := make([]int, len(cp.Cards))
	o := make([]int, len(cp.Cards))
	for d, dk := range x.Decks {
		pd := dk.PacketDeck()
		for j, c := range cp.Cards {
			if !pd.Has(c) {
				continue
			}
			if in[d] {
				k[j]++
			} else {
				o[j]++
			}
		}
	}
	for j := range cp.Cards {
		cp.Cards[j].In = digits((float64(k[j]) + 0.5) / (float64(n) + 1))
		cp.Cards[j].Out = digits((float64(o[j]) + 0.5) / (float64(rest) + 1))
	}
	cp.Prior = digits(math.Log((float64(n) + 0.5) / (float64(rest) + 0.5)))
}

// digits rounds a value to 6 significant digits, so that the file stays
// short and the model keeps its small rates.
func digits(v float64) float64 {
	if v == 0 || math.IsInf(v, 0) || math.IsNaN(v) {
		return v
	}
	f, err := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 6, 64), 64)
	if err != nil {
		return v
	}
	return f
}
