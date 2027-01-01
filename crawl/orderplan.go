package crawl

import (
	"strings"
	"unicode"

	"github.com/dmikalova/keyforge-data/mv"
)

// OrderDeck is one deck of a set for the order plan (PlanFragments).
type OrderDeck struct {
	ID   string
	Name string
	// Placed is true when the deck has a place in a feed query: a feed
	// record with raw.Record.Feed, a row of FeedOrderFile, or an order row
	// (OrderDir).
	Placed bool
}

// Fragment is one planned order slice of a set: the decks of the set whose
// name has the text Search.
type Fragment struct {
	Search string
	// Count is the number of decks of the set whose name has Search, by the
	// local names. Master Vault gives its own count on the first page.
	Count int
	// New is the number of decks without a place that the slice gives a
	// place.
	New int
}

// Fragment lengths in letters. A shorter fragment matches too many decks; a
// longer one matches too few to pay for its pages.
const (
	MinFragment = 3
	MaxFragment = 5
)

// PlanFragments picks name fragments that give a place to the decks of one
// set that have no place. Each fragment matches at most limit decks of the
// set, so both orders of its feed query read all of its decks. The pick is
// greedy: each step takes the fragment with the most decks without a place
// for each page that it costs. It returns the fragments in the order of the
// pick, and the IDs of the decks without a place that no fragment matches.
//
// Master Vault matches a fragment anywhere in the name and ignores case.
// The plan uses lowercase fragments of letters only.
func PlanFragments(decks []OrderDeck, limit int) ([]Fragment, []string) {
	open, postings := openPostings(decks)
	if len(open) == 0 {
		return nil, nil
	}
	counts := fragmentCounts(decks, postings)
	h := &fragmentHeap{}
	for f, p := range postings {
		if counts[f] <= limit {
			h.push(fragmentItem{f, len(p), counts[f]})
		}
	}
	out, covered := pickFragments(h, postings, len(open))
	var left []string
	for n, i := range open {
		if !covered[n] {
			left = append(left, decks[i].ID)
		}
	}
	return out, left
}

// openPostings returns the indexes of the decks without a place, and the
// postings of each of their fragments: the numbers of those decks in open.
// Only a fragment of a deck without a place is a candidate.
func openPostings(decks []OrderDeck) ([]int, map[string][]int32) {
	var open []int
	postings := map[string][]int32{}
	for i, d := range decks {
		if d.Placed {
			continue
		}
		n := int32(len(open))
		open = append(open, i)
		for f := range fragments(d.Name) {
			postings[f] = append(postings[f], n)
		}
	}
	return open, postings
}

// fragmentCounts counts the decks of each candidate fragment over every deck
// of the set: the feed query returns the placed decks too.
func fragmentCounts(decks []OrderDeck, postings map[string][]int32) map[string]int {
	counts := make(map[string]int, len(postings))
	for _, d := range decks {
		for f := range fragments(d.Name) {
			if _, ok := postings[f]; ok {
				counts[f]++
			}
		}
	}
	return counts
}

// pickFragments takes the best fragment until no fragment gives a new
// place. The gain of a fragment only goes down, so the heap updates a gain
// only when its fragment comes to the top (lazy greedy).
func pickFragments(h *fragmentHeap, postings map[string][]int32, open int) ([]Fragment, []bool) {
	covered := make([]bool, open)
	var out []Fragment
	for len(h.items) > 0 {
		top := h.pop()
		gain := 0
		for _, n := range postings[top.search] {
			if !covered[n] {
				gain++
			}
		}
		if gain == 0 {
			continue
		}
		top.gain = gain
		if len(h.items) > 0 && fragmentLess(h.items[0], top) {
			h.push(top)
			continue
		}
		for _, n := range postings[top.search] {
			covered[n] = true
		}
		out = append(out, Fragment{Search: top.search, Count: top.count, New: gain})
	}
	return out, covered
}

// fragments returns the distinct lowercase letter runs of the name with a
// length from MinFragment to MaxFragment.
func fragments(name string) map[string]struct{} {
	r := []rune(strings.ToLower(name))
	out := map[string]struct{}{}
	for i := range r {
		for n := 1; n <= MaxFragment && i+n <= len(r); n++ {
			if !unicode.IsLetter(r[i+n-1]) {
				break
			}
			if n >= MinFragment {
				out[string(r[i:i+n])] = struct{}{}
			}
		}
	}
	return out
}

// fragmentPages is the number of feed pages that reading a fragment's slice
// costs.
func fragmentPages(count int) int {
	return (count+mv.PageSize-1)/mv.PageSize + 1
}

type fragmentItem struct {
	search      string
	gain, count int
}

// fragmentLess reports whether a goes before b: more gain for each page. A
// tie goes to the fragment that sorts first, so the plan is the same for
// the same decks.
func fragmentLess(a, b fragmentItem) bool {
	// a.gain/pages(a) > b.gain/pages(b), without division.
	l := a.gain * fragmentPages(b.count)
	r := b.gain * fragmentPages(a.count)
	if l != r {
		return l > r
	}
	return a.search < b.search
}

// fragmentHeap is a binary heap of fragments, best first (fragmentLess).
type fragmentHeap struct{ items []fragmentItem }

func (h *fragmentHeap) push(x fragmentItem) {
	h.items = append(h.items, x)
	i := len(h.items) - 1
	for i > 0 {
		p := (i - 1) / 2
		if !fragmentLess(h.items[i], h.items[p]) {
			break
		}
		h.items[i], h.items[p] = h.items[p], h.items[i]
		i = p
	}
}

func (h *fragmentHeap) pop() fragmentItem {
	top := h.items[0]
	n := len(h.items) - 1
	h.items[0] = h.items[n]
	h.items = h.items[:n]
	i := 0
	for {
		best := i
		for _, c := range []int{2*i + 1, 2*i + 2} {
			if c < n && fragmentLess(h.items[c], h.items[best]) {
				best = c
			}
		}
		if best == i {
			return top
		}
		h.items[i], h.items[best] = h.items[best], h.items[i]
		i = best
	}
}

// NameFragments returns the distinct fragments of a deck name that an order
// slice can use (PlanFragments), in no order.
func NameFragments(name string) []string {
	m := fragments(name)
	out := make([]string, 0, len(m))
	for f := range m {
		out = append(out, f)
	}
	return out
}

// FragmentPages is the number of feed pages that reading a slice of count
// decks costs, in both orders.
func FragmentPages(count int) int { return fragmentPages(count) }
