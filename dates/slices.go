package dates

import (
	"cmp"
	"container/heap"
	"slices"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/crawl"
)

// SliceConfig sets the plan of the scored slice list (ADR 0017, "den").
type SliceConfig struct {
	// Limit is the most decks of a slice: two queries at the page limit.
	Limit int
	// MinCount is the fewest decks of a name slice. A small slice costs the
	// same requests for each deck as a large one, and there are more of
	// them.
	MinCount int
	// PerGroup is the most name slices that one group of decks offers. A
	// group is a set, or the decks of a set with the same houses.
	PerGroup int
	// PerSet is the most slices that the plan takes for one set.
	PerSet int
	// Max is the most slices of the list.
	Max int
	// Pairs adds the groups of decks with two given houses. Master Vault
	// must accept such a query (PairsAccepted).
	Pairs bool
	// PriorityFrom and PriorityTo are the time window of the decks that
	// the list puts first when they have no feed place: a time of
	// [PriorityFrom, PriorityTo).
	PriorityFrom, PriorityTo time.Time
}

// DefaultSliceConfig is the plan of the daily job.
func DefaultSliceConfig() SliceConfig {
	return SliceConfig{
		// Master Vault has more decks than we do, and two queries read
		// 2*(MaxFeedPages-1) pages with the overlap page: keep a margin.
		Limit:    18000,
		MinCount: 2000,
		PerGroup: 150,
		PerSet:   1500,
		Max:      4000,
		// The decks from 2026-11-30 to 2026-12-03 that the tail did not
		// place: the feed has many newer decks, so only a slice reaches them.
		PriorityFrom: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
		PriorityTo:   time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC),
	}
}

// priorityHours is the weight of a deck of the priority window, in hours of
// bound. It is larger than any bound, so the slices with such a deck go
// first.
const priorityHours = 24 * 365 * 10

// PairsAccepted reports if the answer of Master Vault to a query of two
// houses (crawl.HousesProbe) is the decks that have both houses: the count
// is the local count of those decks, with a margin for the decks that we do
// not have. It returns that local count.
func PairsAccepted(in *Input, p *crawl.HousesProbe) (bool, int) {
	if p == nil || len(p.Houses) != 2 {
		return false, 0
	}
	local := 0
	for i := range in.Decks {
		d := &in.Decks[i]
		if d.Set == p.Expansion && hasHouses(d.Houses, p.Houses) {
			local++
		}
	}
	margin := max(5, local/20)
	ok := p.Error == "" && p.Count > 0 && p.Count >= local-margin && p.Count <= local+margin
	return ok, local
}

func hasHouses(houses string, want []string) bool {
	for _, w := range want {
		if !strings.Contains(houses, w) {
			return false
		}
	}
	return houses != ""
}

// candidate is a possible slice: its decks without a feed place.
type candidate struct {
	crawl.OrderSlice
	open  []int32
	pages int
	gain  gain
}

// gain is what a slice gives when the slices before it are read.
type gain struct {
	hours          int64
	open, priority int
}

// better reports if a slice with gain a and pages pa goes before one with b
// and pb. The first key is the hours of bound for each page; the next key is
// the decks without a place for each page.
func better(a gain, pa int, b gain, pb int) int {
	if c := cmp.Compare(a.hours*int64(pb), b.hours*int64(pa)); c != 0 {
		return c
	}
	return cmp.Compare(a.open*pb, b.open*pa)
}

type candidates []*candidate

func (c candidates) Len() int { return len(c) }
func (c candidates) Less(i, j int) bool {
	if d := better(c[i].gain, c[i].pages, c[j].gain, c[j].pages); d != 0 {
		return d > 0
	}
	return lessSlice(c[i].OrderSlice, c[j].OrderSlice)
}
func (c candidates) Swap(i, j int) { c[i], c[j] = c[j], c[i] }
func (c *candidates) Push(x any) {
	if cand, ok := x.(*candidate); ok {
		*c = append(*c, cand)
	}
}
func (c *candidates) Pop() any {
	old := *c
	x := old[len(old)-1]
	*c = old[:len(old)-1]
	return x
}

// lessSlice orders two slices by their text, so that a plan of the same
// input is the same.
func lessSlice(a, b crawl.OrderSlice) bool {
	return cmp.Or(
		cmp.Compare(a.Expansion, b.Expansion),
		cmp.Compare(strings.Join(a.Houses, ","), strings.Join(b.Houses, ",")),
		cmp.Compare(a.Search, b.Search),
	) < 0
}

// PlanSlices makes the scored slice list: the slices of one set, with or
// without houses, with or without a part of the name, that have Limit decks
// or fewer. The decks of a slice come from our names and houses, so the plan
// needs no request.
//
// The score of a slice is the bound that the feed places can remove for
// each page: the bound of its decks without a feed place. Such a deck from
// before 2019-06-01 has a bound that a place cannot change (its estimate is
// a count, and not a time), so it has no hours, and only the second key
// orders it: the decks without a place for each page. The pick is greedy for
// each set: a deck that an earlier slice reaches gives nothing to a later
// one. The list joins the sets by score.
func PlanSlices(in *Input, res *Result, cfg SliceConfig) []crawl.ListedSlice {
	bySet := map[int][]int32{}
	for i := range in.Decks {
		bySet[in.Decks[i].Set] = append(bySet[in.Decks[i].Set], int32(i))
	}
	w := weights(in, res, cfg)
	var all []*candidate
	for set, decks := range bySet {
		if set == 0 {
			continue
		}
		all = append(all, planSet(in, set, decks, w, cfg)...)
	}
	slices.SortStableFunc(all, func(a, b *candidate) int {
		if d := better(b.gain, b.pages, a.gain, a.pages); d != 0 {
			return d
		}
		if lessSlice(a.OrderSlice, b.OrderSlice) {
			return -1
		}
		return 1
	})
	if cfg.Max > 0 && len(all) > cfg.Max {
		all = all[:cfg.Max]
	}
	out := make([]crawl.ListedSlice, len(all))
	for i, c := range all {
		out[i] = crawl.ListedSlice{
			OrderSlice: c.OrderSlice,
			Open:       c.gain.open,
			Priority:   c.gain.priority,
			Hours:      c.gain.hours,
			Pages:      c.pages,
		}
	}
	return out
}

// weight is what a deck without a feed place gives to a slice that reaches
// it.
type weight struct {
	hours    int64
	priority bool
}

// weights returns the weight of each deck, and a zero weight for a deck with
// a place.
func weights(in *Input, res *Result, cfg SliceConfig) []weight {
	out := make([]weight, len(in.Decks))
	for i := range in.Decks {
		if in.Decks[i].Placed {
			continue
		}
		d := res.Dates[i]
		w := weight{}
		if d.Latest >= firstDated.Unix() {
			w.hours = (d.Latest - d.Earliest) / 3600
		}
		if inWindow(cfg, d.Estimate) || inWindow(cfg, in.Decks[i].DoK.Unix()) {
			w.priority = true
			w.hours += priorityHours
		}
		out[i] = w
	}
	return out
}

// planSet picks the slices of one set by the greedy rule.
func planSet(
	in *Input,
	set int,
	decks []int32,
	w []weight,
	cfg SliceConfig,
) []*candidate {
	h := &candidates{}
	for _, g := range groups(in, set, decks, cfg) {
		for _, c := range groupCandidates(in, g, w, cfg) {
			heap.Push(h, c)
		}
	}
	covered := map[int32]bool{}
	var out []*candidate
	for h.Len() > 0 && (cfg.PerSet == 0 || len(out) < cfg.PerSet) {
		top, ok := heap.Pop(h).(*candidate)
		if !ok {
			break
		}
		g := gainOf(top.open, covered, w)
		if g.open == 0 {
			continue
		}
		top.gain = g
		if h.Len() > 0 && better((*h)[0].gain, (*h)[0].pages, g, top.pages) > 0 {
			heap.Push(h, top)
			continue
		}
		for _, d := range top.open {
			covered[d] = true
		}
		top.open = nil
		out = append(out, top)
	}
	return out
}

// gainOf is the gain of the decks that are not covered.
func gainOf(open []int32, covered map[int32]bool, w []weight) gain {
	var g gain
	for _, d := range open {
		if covered[d] {
			continue
		}
		g.open++
		g.hours += w[d].hours
		if w[d].priority {
			g.priority++
		}
	}
	return g
}

// group is the decks of one set with the same houses filter.
type group struct {
	slice crawl.OrderSlice
	decks []int32
}

// groups returns the set, the decks of each three houses, and with
// cfg.Pairs the decks of each two houses.
func groups(in *Input, set int, decks []int32, cfg SliceConfig) []group {
	out := []group{{crawl.OrderSlice{Expansion: set}, decks}}
	byHouses := map[string][]int32{}
	for _, d := range decks {
		if hs := in.Decks[d].Houses; hs != "" {
			byHouses[hs] = append(byHouses[hs], d)
			if cfg.Pairs {
				p := strings.Split(hs, ",")
				for _, pair := range [][]string{{p[0], p[1]}, {p[0], p[2]}, {p[1], p[2]}} {
					k := strings.Join(pair, ",")
					byHouses[k] = append(byHouses[k], d)
				}
			}
		}
	}
	for k, ds := range byHouses {
		out = append(
			out,
			group{crawl.OrderSlice{Expansion: set, Houses: strings.Split(k, ",")}, ds},
		)
	}
	slices.SortFunc(out, func(a, b group) int {
		if lessSlice(a.slice, b.slice) {
			return -1
		}
		return 1
	})
	return out
}

// groupCandidates returns the slices of a group: the group itself if it is
// not more than the limit, and otherwise its name slices.
func groupCandidates(in *Input, g group, w []weight, cfg SliceConfig) []*candidate {
	open := func(ds []int32) []int32 {
		var o []int32
		for _, d := range ds {
			if !in.Decks[d].Placed {
				o = append(o, d)
			}
		}
		return o
	}
	if len(g.decks) <= cfg.Limit {
		o := open(g.decks)
		if len(o) == 0 {
			return nil
		}
		c := &candidate{OrderSlice: g.slice, open: o, pages: crawl.FragmentPages(len(g.decks))}
		c.Count = len(g.decks)
		c.gain = gainOf(o, nil, w)
		return []*candidate{c}
	}
	return nameCandidates(in, g, w, cfg)
}

// nameCandidates returns the best name slices of a group that is larger than
// the limit: the fragments that have from MinCount to Limit decks, with the
// most decks without a place.
func nameCandidates(in *Input, g group, w []weight, cfg SliceConfig) []*candidate {
	type count struct{ n, open int32 }
	counts := map[string]count{}
	for _, d := range g.decks {
		dk := &in.Decks[d]
		for _, f := range crawl.NameFragments(dk.Name) {
			c := counts[f]
			c.n++
			if !dk.Placed {
				c.open++
			}
			counts[f] = c
		}
	}
	var picks []string
	for f, c := range counts {
		if c.open > 0 && int(c.n) >= cfg.MinCount && int(c.n) <= cfg.Limit {
			picks = append(picks, f)
		}
	}
	slices.SortFunc(picks, func(a, b string) int {
		return cmp.Or(cmp.Compare(counts[b].open, counts[a].open), cmp.Compare(a, b))
	})
	if len(picks) > cfg.PerGroup {
		picks = picks[:cfg.PerGroup]
	}
	cands := make(map[string]*candidate, len(picks))
	for _, f := range picks {
		s := g.slice
		s.Search, s.Count = f, int(counts[f].n)
		cands[f] = &candidate{OrderSlice: s, pages: crawl.FragmentPages(s.Count)}
	}
	for _, d := range g.decks {
		dk := &in.Decks[d]
		if dk.Placed {
			continue
		}
		for _, f := range crawl.NameFragments(dk.Name) {
			if c := cands[f]; c != nil {
				c.open = append(c.open, d)
			}
		}
	}
	out := make([]*candidate, 0, len(picks))
	for _, f := range picks {
		c := cands[f]
		c.gain = gainOf(c.open, nil, w)
		out = append(out, c)
	}
	return out
}

// inWindow reports if a Unix time is in the priority window.
func inWindow(cfg SliceConfig, t int64) bool {
	return !cfg.PriorityFrom.IsZero() && t >= cfg.PriorityFrom.Unix() && t < cfg.PriorityTo.Unix()
}
