package distill

import (
	"cmp"
	"slices"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/overlay"
)

// packets returns the packets of overrides/_packets.json, by name. A packet
// card (not a trait feature) whose title no card has is a problem.
func (r *run) packets(cards []card.Card) []card.Packet {
	in := r.in.Overrides[overlay.PacketsFile].Packets
	if len(in) == 0 {
		return nil
	}
	titles := make(map[string]bool, len(cards))
	for _, c := range cards {
		titles[c.Title] = true
	}
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b card.Packet) int { return cmp.Compare(a.Name, b.Name) })
	for _, p := range out {
		for _, c := range p.Cards {
			if c.Trait == "" && !titles[c.Title] {
				r.problem(Problem{
					Kind: ProblemPacketCard, Set: "menagerie", Title: c.Title,
					Detail: p.Name,
				})
			}
		}
	}
	return out
}
