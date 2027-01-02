package dates

import (
	"slices"
	"time"
)

// SheetStat is the check of the model against the rows of the registration
// sheets of one set. The model runs without every second row (the held-out
// rows). A held-out row with a higher count than the row before it says that
// the deck at the rank of the count was registered after the time of the row
// before and not after the time of the row. The error of the estimate is its
// distance from that interval, so it is zero inside.
type SheetStat struct {
	Set  int
	Rows int
	// Median and P90 are the median and the 90th percentile of the error.
	Median, P90 time.Duration
	// Inside is the share of rows whose estimate is in the interval, and
	// Overlap the share whose bound (earliest to latest) meets it.
	Inside, Overlap float64
}

// CheckSheets runs the model without every second sheet row and compares the
// estimates with the rows that it did not see. The feed count anchors stay.
func CheckSheets(in *Input) []SheetStat {
	// The rows of each set in time order, as given.
	type row struct {
		a    Anchor
		held bool
	}
	rows := map[int][]row{}
	var kept []Anchor
	for _, a := range in.Anchors {
		if a.Source == FeedCountSource || a.Start {
			kept = append(kept, a)
			continue
		}
		rows[a.Set] = append(rows[a.Set], row{a: a})
	}
	for set, list := range rows {
		slices.SortStableFunc(list, func(x, y row) int { return x.a.At.Compare(y.a.At) })
		for i := range list {
			list[i].held = i%2 == 1
			if !list[i].held {
				kept = append(kept, list[i].a)
			}
		}
		rows[set] = list
	}
	cut := *in
	cut.Anchors = kept
	res := Run(&cut)
	var out []SheetStat
	for set, list := range rows {
		seq := res.Sets[set]
		var errs []time.Duration
		inside, overlap := 0, 0
		for i := 1; i < len(list); i++ {
			a, before := list[i].a, list[i-1].a
			if !list[i].held || a.Count <= before.Count || a.Count >= len(seq) {
				continue
			}
			d := res.Dates[seq[a.Count-1]]
			lo, hi := before.At.Unix(), a.At.Unix()
			var miss int64
			switch {
			case d.Estimate < lo:
				miss = lo - d.Estimate
			case d.Estimate > hi:
				miss = d.Estimate - hi
			default:
				inside++
			}
			if d.Earliest <= hi && d.Latest >= lo {
				overlap++
			}
			errs = append(errs, time.Duration(miss)*time.Second)
		}
		if len(errs) > 0 {
			out = append(out, sheetStat(set, errs, inside, overlap))
		}
	}
	slices.SortFunc(out, func(a, b SheetStat) int { return a.Set - b.Set })
	return out
}

func sheetStat(set int, errs []time.Duration, inside, overlap int) SheetStat {
	slices.Sort(errs)
	n := float64(len(errs))
	return SheetStat{
		Set:     set,
		Rows:    len(errs),
		Median:  errs[(len(errs)-1)/2],
		P90:     errs[(len(errs)-1)*9/10],
		Inside:  float64(inside) / n,
		Overlap: float64(overlap) / n,
	}
}

// FeedStat is the check of the model against the feed places. The model runs
// without the feed places: only the DoK order, the dates and the anchors.
// Then each pair of decks in a row in a feed query is compared.
type FeedStat struct {
	// Pairs is the number of pairs of neighbours in the feed queries.
	// InOrder is the number of pairs where the sequence and the estimates
	// agree with the query, and OutOfOrder the others.
	Pairs, InOrder, OutOfOrder int
	// Decks is the number of decks with a feed place. Moved is the number of
	// them whose estimate with the places is more than an hour from the
	// estimate without them, and Moved24 more than a day.
	Decks, Moved, Moved24 int
}

// CheckFeed compares the model without the feed places with the places.
func CheckFeed(in *Input) FeedStat {
	cut := *in
	cut.Queries = nil
	base := Run(&cut)
	full := Run(in)
	pos := make([]int32, len(in.Decks))
	for _, seq := range base.Sets {
		for p, d := range seq {
			pos[d] = int32(p)
		}
	}
	var st FeedStat
	placed := map[int32]bool{}
	for _, q := range in.Queries {
		for _, part := range splitBySet(in, q) {
			for i := 1; i < len(part); i++ {
				a, b := part[i-1], part[i]
				st.Pairs++
				if base.Dates[a].Estimate <= base.Dates[b].Estimate && pos[a] < pos[b] {
					st.InOrder++
				} else {
					st.OutOfOrder++
				}
			}
			for _, d := range part {
				placed[d] = true
			}
		}
	}
	for d := range placed {
		st.Decks++
		diff := full.Dates[d].Estimate - base.Dates[d].Estimate
		diff = max(diff, -diff)
		if diff > 3600 {
			st.Moved++
		}
		if diff > 86400 {
			st.Moved24++
		}
	}
	return st
}

// StartStat is the start of one set in the estimates.
type StartStat struct {
	Set, Decks int
	// First is the earliest estimate of the set (Unix seconds), and Shared
	// the number of decks with that estimate: a pile-up at the start.
	First  int64
	Shared int
}

// CheckStarts reports, for each set, how many decks share the earliest
// estimate.
func CheckStarts(in *Input) []StartStat {
	res := Run(in)
	var out []StartStat
	for set, seq := range res.Sets {
		if len(seq) == 0 {
			continue
		}
		st := StartStat{Set: set, Decks: len(seq), First: res.Dates[seq[0]].Estimate}
		for _, d := range seq {
			if res.Dates[d].Estimate != st.First {
				break
			}
			st.Shared++
		}
		out = append(out, st)
	}
	slices.SortFunc(out, func(a, b StartStat) int { return a.Set - b.Set })
	return out
}

// FirstDay returns the number of decks of a set with an estimate before
// start+24h, and the earliest estimate, for the check of the start of a set.
func FirstDay(in *Input, set int, start time.Time) (n int, first int64) {
	res := Run(in)
	seq := res.Sets[set]
	if len(seq) == 0 {
		return 0, 0
	}
	end := start.Add(24 * time.Hour).Unix()
	for _, d := range seq {
		if res.Dates[d].Estimate < end {
			n++
		}
	}
	return n, res.Dates[seq[0]].Estimate
}
