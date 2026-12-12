package packets

import (
	"slices"
	"strings"
)

// GroupSep separates the group and the member in a packet name: the
// member packet "Leader: Lord Invidius" is in the group "Leader". A real
// deck names only the group, so a confirmation can name the group.
const GroupSep = ": "

// Group returns the group of a member packet name, or "" for a packet that
// is not in a group.
func Group(name string) string {
	g, _, ok := strings.Cut(name, GroupSep)
	if !ok {
		return ""
	}
	return g
}

// ResolveGroups replaces each seed that names a group, such as "Leader",
// with the member packet whose anchor card the deck has, such as
// "Leader: Lord Invidius". It returns the seeds and the group seeds that
// it could not resolve: the deck has no free member anchor, or more free
// member anchors than group seeds. An unresolved seed keeps the group
// name.
func ResolveGroups(seeds []Seed, decks []Deck, r *Rules) (out, unresolved []Seed) {
	members := map[string][]*RulePacket{}
	for _, p := range r.Packets {
		if g := Group(p.Name); g != "" {
			members[g] = append(members[g], p)
		}
	}
	byID := make(map[string]*Deck, len(decks))
	for i := range decks {
		byID[decks[i].ID] = &decks[i]
	}
	type key struct{ deck, group string }
	want := map[key]int{}
	named := map[key][]string{}
	for _, s := range seeds {
		if g := Group(s.Packet); g != "" {
			named[key{s.Deck, g}] = append(named[key{s.Deck, g}], s.Packet)
		} else if members[s.Packet] != nil {
			want[key{s.Deck, s.Packet}]++
		}
	}
	picked := map[key][]string{}
	for k, n := range want {
		d := byID[k.deck]
		if d == nil {
			continue
		}
		var free []string
		for _, p := range members[k.group] {
			if !slices.Contains(named[k], p.Name) && hasAnchor(d, p) {
				free = append(free, p.Name)
			}
		}
		if len(free) == n {
			picked[k] = free
		}
	}
	out = make([]Seed, 0, len(seeds))
	for _, s := range seeds {
		k := key{s.Deck, s.Packet}
		if members[s.Packet] == nil {
			out = append(out, s)
			continue
		}
		if len(picked[k]) == 0 {
			out = append(out, s)
			unresolved = append(unresolved, s)
			continue
		}
		s.Packet = picked[k][0]
		picked[k] = picked[k][1:]
		out = append(out, s)
	}
	return out, unresolved
}

func hasAnchor(d *Deck, p *RulePacket) bool {
	for _, row := range p.Rows {
		if row.Role != RoleAnchor {
			continue
		}
		for _, c := range d.Cards {
			if c.Title == row.Card {
				return true
			}
		}
	}
	return false
}
