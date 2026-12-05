package packets

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
)

// Published returns the packets of the rules for the dataset
// (overrides/_packets.json): a rule model (card.Packet.MinScore) for each
// packet. The model gives the Score of Rules.Score in every deck:
//   - an anchor row is a card feature with anchorWeight,
//   - a core row is a card feature with coreWeight, plus strongWeight if
//     its legacy copy is strong evidence,
//   - the pool rows are one list feature (AnyOf) with poolWeight and the
//     minimum PoolMin, and a trait row is one trait feature,
//   - each pool card that is strong evidence adds a card feature with
//     strongWeight.
//
// The rules know a legacy copy by the copy. In the Menagerie decks, a copy
// is a legacy copy exactly if its card is outside the Menagerie pool, so
// the model knows it by the title (Detection.Legacy). The anchor and core
// features are the signature features of the naive Bayes fields, which
// the model fits on the decks of the rules for an older reader. Decks
// counts the decks of the packet. The packets are in the order of their
// names.
func (x *Detection) Published() []card.Packet {
	out := make([]card.Packet, 0, len(x.Rules.Packets))
	for i, p := range x.Rules.Packets {
		cp := card.Packet{
			Name: p.Name, Description: p.Description, Titular: p.Titular,
			Decks: x.Count(i), Confidence: confidence(p),
		}
		if cp.Confidence != "none" {
			cp.Cards = x.features(p)
			cp.MinScore, cp.Fill = Enough, Fill
			x.fit(&cp, x.DecksOf(i))
		}
		out = append(out, cp)
	}
	// The dataset has the packets by name (distill), and a tie of 2 fill-in
	// packets goes to the first name (Rules.Assign, card.DeckPackets).
	slices.SortFunc(out, func(a, b card.Packet) int { return strings.Compare(a.Name, b.Name) })
	return out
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

// features returns the features of the rule model of a packet.
func (x *Detection) features(p *RulePacket) []card.PacketCard {
	var out []card.PacketCard
	var pool []string
	var bonus []card.PacketCard
	for _, row := range p.Rows {
		// A legacy "only" row of a card without a legacy copy never counts.
		if row.Legacy == LegacyOnly && !x.legacy[row.Card] {
			continue
		}
		strong := x.legacy[row.Card] && x.Rules.strong(row)
		only := x.Rules.Sources[row.Card].Source == SourcePacket
		switch row.Role {
		case RoleAnchor, RoleCore:
			f := x.cardFeature(row.Card)
			f.Weight, f.Signature, f.PacketOnly = roleWeight[row.Role], true, only
			if strong {
				f.Weight += strongWeight
			}
			out = append(out, f)
		case RolePool:
			pool = append(pool, row.Card)
			if strong {
				f := x.cardFeature(row.Card)
				f.Weight, f.PacketOnly = strongWeight, only
				bonus = append(bonus, f)
			}
		case RoleTrait:
			out = append(out, card.PacketCard{
				Trait: row.Card, Min: max(1, p.PoolMin), Weight: poolWeight,
			})
		}
	}
	if len(pool) > 0 {
		out = append(out, card.PacketCard{AnyOf: pool, Min: max(1, p.PoolMin), Weight: poolWeight})
	}
	return append(out, bonus...)
}

// cardFeature returns the feature of a card title: the token creature for
// the title of a token creature.
func (x *Detection) cardFeature(title string) card.PacketCard {
	return card.PacketCard{Title: title, Token: x.token[title]}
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
