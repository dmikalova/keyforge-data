package packets

import (
	"slices"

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
		Confidence: confidence(p), House: p.House, Max: p.Max, Last: p.Last, Pod: p.Pod,
		Double: p.Double,
	}
	if m.Confidence == "none" {
		return m
	}
	m.MinScore, m.Fill = Enough, Fill
	var pool []string
	var weak []string
	var bonus []card.PacketCard
	for _, row := range p.Rows {
		if row.Legacy == LegacyOnly && !x.legacy[row.Card] {
			continue
		}
		only := x.Rules.Sources[row.Card].Source == SourcePacket
		// Each copy of a card that only a packet brings is strong evidence,
		// also a copy of a Menagerie printing (Hallafest). Another card is
		// strong evidence only as a legacy copy.
		strong := only && row.Legacy != LegacyNo || x.legacy[row.Card] && x.Rules.strong(row)
		switch row.Role {
		case RoleAnchor, RoleCore:
			f := card.PacketCard{
				Title: row.Card, Token: x.token[row.Card],
				Weight: roleWeight[row.Role], PacketOnly: only,
			}
			if strong {
				f.Weight += strongWeight
			}
			f.Sure = row.Role == RoleAnchor && only && row.Legacy != LegacyNo &&
				x.Rules.sole(p, row.Card)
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
		case RoleWeak:
			weak = append(weak, row.Card)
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
	if len(weak) > 0 {
		m.Cards = append(m.Cards, card.PacketCard{
			AnyOf: weak, Min: weakMin, Weight: weakWeight, FillOnly: true,
		})
	}
	if len(weak) >= weakManyMin {
		m.Cards = append(m.Cards, card.PacketCard{
			AnyOf: weak, Min: weakManyMin, Weight: coreWeight, FillOnly: true,
		})
	}
	m.Cards = append(m.Cards, bonus...)
	return m
}

// confidence returns the confidence of the published packet:
//   - "none": no row counts as evidence.
//   - "high": an anchor row.
//   - "low": no anchor row, and titular (for example the leaders).
//   - "medium": no anchor row.
func confidence(p *RulePacket) string {
	has := func(r Role) bool {
		return slices.ContainsFunc(p.Rows, func(row RuleRow) bool { return row.Role == r })
	}
	switch {
	case !has(RoleAnchor) && !has(RoleCore) && !has(RolePool) && !has(RoleTrait) && !has(RoleWeak):
		return "none"
	case p.Last:
		return card.PacketLow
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
// decks of each packet.
func (x *Detection) Published() []card.Packet {
	out := make([]card.Packet, 0, len(x.Models))
	for i, m := range x.Models {
		m.Cards = slices.Clone(m.Cards)
		m.Decks = x.Count(i)
		out = append(out, m)
	}
	return out
}
