package packets

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// A Menagerie deck gets its cards from the card pool (the cards with a
// Menagerie printing) and from its packets. A card outside the pool can come
// only with a packet. The deck has such a card as a legacy copy: in the
// Menagerie decks, a copy is a legacy copy exactly if its card has no
// Menagerie printing. Many packets are one anchor card and 1 to 3 cards
// from a list of cards outside the pool. Each list card is in few decks of
// the packet. So a deck with one list card often scores too low, and each
// list card that a deck does not have takes a small penalty. A list feature
// is one feature for all the list cards: the deck has N or more of them.

// listPrefix starts the name of a list feature.
const listPrefix = "list:"

// listSep separates the card titles of a list feature name.
const listSep = " | "

// minList is the least number of cards that make a list.
const minList = 2

// ListFeature returns the name of a list feature.
func ListFeature(titles []string, least int) string {
	return fmt.Sprintf("%s%d+ %s", listPrefix, least, strings.Join(titles, listSep))
}

// ParseListFeature returns the card titles and the minimum of a list
// feature name. ok is false for another feature.
func ParseListFeature(name string) (titles []string, least int, ok bool) {
	rest, ok := strings.CutPrefix(name, listPrefix)
	if !ok {
		return nil, 0, false
	}
	n, rest, ok := strings.Cut(rest, "+ ")
	if !ok {
		return nil, 0, false
	}
	least, err := strconv.Atoi(n)
	if err != nil {
		return nil, 0, false
	}
	return strings.Split(rest, listSep), least, true
}

// listFeature puts the list features in the place of the list cards of the
// core: one feature for each minimum of Options.ListMins. A list card is a
// card outside the Menagerie pool that does not have the packet name, with:
//   - a rate in the packet decks below listRate,
//   - listIn or more packet decks,
//   - a purity of 0.5 or more, and
//   - a lift of MinLift or more.
//
// A list card does not have to be a core card: the list feature also
// collects the cards that are too rare for a feature of their own. The
// first list feature is a signature feature if the packet has no named
// cards and half or more of the decks with the feature have the packet:
// the rule of a signature card (fitCore).
func (r *Result) listFeature(p *Packet, set, core []int, stats []CardStat) []int {
	mins := r.opts.ListMins
	if len(mins) == 0 {
		return core
	}
	var list []int
	for _, s := range stats {
		if r.m.legacy[s.idx] && s.Rate < listRate && s.In >= listIn &&
			s.Purity >= 0.5 && s.Lift >= r.opts.MinLift &&
			!slices.Contains(p.named, s.idx) &&
			!slices.Contains(r.opts.Exclude[p.Name], r.m.names[s.idx]) {
			list = append(list, s.idx)
		}
	}
	if len(list) < max(minList, mins[0]) {
		return core
	}
	titles := make([]string, len(list))
	for i, c := range list {
		titles[i] = r.m.names[c]
	}
	slices.Sort(titles)
	drop := func(c int) bool { return slices.Contains(list, c) }
	core = slices.DeleteFunc(core, drop)
	p.sig = slices.DeleteFunc(p.sig, drop)
	for i, n := range mins {
		if n > len(list) {
			break
		}
		f := r.m.listColumn(ListFeature(titles, n), list, n)
		core = append(core, f)
		k := 0
		for _, d := range set {
			if r.m.has[d][f] {
				k++
			}
		}
		if i == 0 && len(p.named) == 0 && 2*k >= r.m.cnt[f] {
			p.sig = append(p.sig, f)
		}
	}
	return core
}

const (
	// listRate is the rate in the packet decks of a card that a deck has
	// in place of other cards of a list. A card with a higher rate keeps
	// its own feature.
	listRate = 0.5
	// listIn is the least number of packet decks of a list card.
	listIn = 2
)

// listColumn adds the feature of a list to the matrix, or returns the one
// that it has. A deck has the feature if it has least or more of the cards.
func (m *matrix) listColumn(name string, list []int, least int) int {
	if i, ok := m.idx[name]; ok {
		return i
	}
	i := m.id(name)
	m.cnt = append(m.cnt, 0)
	for _, h := range m.has {
		n := 0
		for _, c := range list {
			if h[c] {
				n++
			}
		}
		if n >= least {
			h[i] = true
			m.cnt[i]++
		}
	}
	return i
}
