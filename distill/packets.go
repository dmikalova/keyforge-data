package distill

import (
	"cmp"
	"slices"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/overrides"
)

// packets returns the packets of overrides/_packets.json, by name. A title
// of a card feature or of a list feature (AnyOf) that no card has is a
// problem. A trait feature has no title.
func (r *run) packets(cards []card.Card) []card.Packet {
	in := r.in.Overrides[overrides.PacketsFile].Packets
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
			for _, t := range packetTitles(c) {
				if !titles[t] {
					r.problem(Problem{
						Kind: ProblemPacketCard, Set: "menagerie", Title: t,
						Detail: p.Name,
					})
				}
			}
		}
	}
	return out
}

// packetTitles returns the card titles of a packet feature: the titles of
// a list feature, none for a trait feature, or the title.
func packetTitles(c card.PacketCard) []string {
	switch {
	case len(c.AnyOf) > 0:
		return c.AnyOf
	case c.Trait != "":
		return nil
	}
	return []string{c.Title}
}
