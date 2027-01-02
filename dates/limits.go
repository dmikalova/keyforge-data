package dates

import (
	"math"
	"slices"
	"time"

	"github.com/dmikalova/keyforge-data/sets"
)

// firstRegistration is the time before which no deck was registered.
var firstRegistration = time.Date(2018, 11, 1, 0, 0, 0, 0, time.UTC)

const (
	// keptUpGap is the longest time between the DoK dates of two decks in a
	// row for which DoK kept up: the earlier deck then is an earliest time of
	// the later one (ADR 0017, "Time" 3).
	keptUpGap = 30 * time.Minute
	// keptUpLag is the longest time between the registration of a deck and its
	// DoK import, while DoK kept up. The median lag is a few minutes.
	keptUpLag = 30 * time.Minute
	// burstWindow is the time after a gap in the imports in which many imports
	// show a burst: DoK read the decks of the gap.
	burstWindow = 10 * time.Minute
	// rateWindow is the time before a gap in the imports that gives the rate
	// of the registrations, to size the burst of imports after the gap.
	rateWindow = 6 * time.Hour
	// firstRegistration is the earliest time of any deck: the start of the
	// KeyForge registrations is the launch in 2018-11.
	// startBefore is how long before the release of a set its decks can be
	// registered.
	startBefore = 14 * 24 * time.Hour
)

// limits is the latest and the earliest time of each deck of a sequence, in
// Unix seconds, and the rule of the latest time.
type limits struct {
	latest, earliest []int64
	rule             []Rule
	conflicts        int
}

// cleanAnchors returns the anchors of one set, in time order, with a count
// that grows. An anchor that goes back in count is a removal or a mistake of
// the source, and it is dropped.
func cleanAnchors(all []Anchor, set int) []Anchor {
	var list []Anchor
	for _, a := range all {
		if a.Set == set && (a.Count > 0 || a.Start) {
			list = append(list, a)
		}
	}
	slices.SortStableFunc(list, func(a, b Anchor) int { return a.At.Compare(b.At) })
	var out []Anchor
	for _, a := range list {
		if n := len(out); n > 0 && a.Count < out[n-1].Count {
			continue
		}
		out = append(out, a)
	}
	return out
}

// computeLimits finds the limits of the decks of one sequence.
func computeLimits(in *Input, set int, seq []int32, anchors []Anchor) limits {
	n := len(seq)
	lim := limits{
		latest:   make([]int64, n),
		earliest: make([]int64, n),
		rule:     make([]Rule, n),
	}
	// An anchor with a count of c says that the decks 0..c-1 are from before
	// the time, and the other decks are from after it.
	capAt := make([]int64, n)
	floorAt := make([]int64, n)
	for i := range capAt {
		capAt[i] = math.MaxInt64
	}
	for _, a := range anchors {
		c := min(a.Count, n)
		// A count above the decks that we hold says that we lack decks, so the
		// rank of the count is not known: it caps nothing.
		if c > 0 && a.Count <= n {
			capAt[c-1] = min(capAt[c-1], a.At.Unix())
		}
		if c < n {
			floorAt[c] = max(floorAt[c], a.At.Unix())
		}
	}
	lim.latestPass(in, seq, capAt)
	start := firstRegistration.Unix()
	// A count of 0 in the anchors file is the start of the set in Master
	// Vault (a floor through floorAt). Without it, the start is a guess from
	// the release date.
	if !slices.ContainsFunc(anchors, func(a Anchor) bool { return a.Count == 0 && a.Start }) {
		if s, ok := sets.ByExpansion(set); ok && s.Released != "" {
			if t, ok := releaseTime(s.Released); ok {
				start = max(start, t.Add(-startBefore).Unix())
			}
		}
	}
	lim.earliestPass(floorAt, start)
	return lim
}

// latestPass fills the latest time and its rule, from the end of the
// sequence.
func (lim *limits) latestPass(in *Input, seq []int32, capAt []int64) {
	cur := int64(math.MaxInt64)
	for i := len(seq) - 1; i >= 0; i-- {
		d := &in.Decks[seq[i]]
		own := int64(math.MaxInt64)
		if !d.DoK.IsZero() {
			own = d.DoK.Unix()
		}
		fetch := d.Fetch.Unix()
		cur = min(own, fetch, capAt[i], cur)
		lim.latest[i] = cur
		switch cur {
		case own:
			lim.rule[i] = RuleDoK
		case fetch:
			lim.rule[i] = RuleFetch
		case capAt[i]:
			lim.rule[i] = RuleAnchor
		default:
			lim.rule[i] = RuleOrder
		}
	}
}

// earliestPass fills the earliest time, from the start of the sequence. A
// deck is kept up when its DoK date is the latest time, and so is the date
// of the deck before it. After a gap in the imports a burst can follow: DoK
// read the decks of the gap, so the decks of the burst are not after the
// date of the deck before them. The burst has as many decks as the
// registrations of the gap, at the rate before the gap.
func (lim *limits) earliestPass(floorAt []int64, start int64) {
	floor := start
	burstUntil, burstFrom := -1, start
	for i := range lim.latest {
		floor = max(floor, floorAt[i])
		e := floor
		keptUp := lim.rule[i] == RuleDoK && (i == 0 || lim.rule[i-1] == RuleDoK)
		if keptUp {
			prev := int64(math.MinInt64)
			if i > 0 {
				prev = lim.latest[i-1]
				if i >= burstUntil && lim.startsBurst(i) {
					burstUntil = i + lim.burstSize(i)
					burstFrom = prev
				}
			}
			if i >= burstUntil {
				// DoK kept up: the deck was registered shortly before its import.
				e = max(e, prev, lim.latest[i]-int64(keptUpLag/time.Second))
			}
		}
		if i < burstUntil {
			e = max(e, burstFrom)
		}
		if i > 0 {
			e = max(e, lim.earliest[i-1])
		}
		if e > lim.latest[i] {
			e = lim.latest[i]
			lim.conflicts++
		}
		lim.earliest[i] = e
	}
}

// startsBurst reports whether the deck at i comes after a gap in the imports
// and many decks follow it: more than the rate before the gap shows.
func (lim *limits) startsBurst(i int) bool {
	if lim.latest[i]-lim.latest[i-1] <= int64(keptUpGap/time.Second) {
		return false
	}
	rate := rateBefore(lim.latest, i-1)
	after := countUntil(lim.latest, i, burstWindow)
	return float64(after) > 2*rate*burstWindow.Seconds()+3
}

// burstSize returns the number of decks in the burst that starts at i.
func (lim *limits) burstSize(i int) int {
	gap := lim.latest[i] - lim.latest[i-1]
	rate := rateBefore(lim.latest, i-1)
	return max(countUntil(lim.latest, i, burstWindow), int(math.Ceil(rate*float64(gap))))
}

// releaseTime parses the Released field of a set: YYYY-MM-DD or YYYY-MM.
func releaseTime(s string) (time.Time, bool) {
	for _, layout := range []string{"2006-01-02", "2006-01"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// countUntil returns the number of decks from i on with a latest time within
// w of the deck at i.
func countUntil(latest []int64, i int, w time.Duration) int {
	end, _ := slices.BinarySearch(latest[i:], latest[i]+int64(w/time.Second)+1)
	return end
}

// rateBefore returns the decks for each second in the rateWindow before the
// deck at i. latest does not decrease.
func rateBefore(latest []int64, i int) float64 {
	w := int64(rateWindow / time.Second)
	from, _ := slices.BinarySearch(latest, latest[i]-w)
	return float64(i-from+1) / float64(w)
}
