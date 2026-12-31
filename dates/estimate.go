package dates

import (
	"time"
)

// Profile is the share of the registrations in each hour of the week, from
// the DoK dates (ADR 0017, "Time" 5). It keeps one count for each hour of the
// week and each month.
type Profile struct {
	months map[int]*[168]float64
}

// monthKey is the number of the month of a time.
func monthKey(t time.Time) int { return t.Year()*12 + int(t.Month()) - 1 }

// hourOfWeek is the hour of the week of a time in UTC, from Monday 00:00.
func hourOfWeek(t time.Time) int {
	return (int(t.Weekday())+6)%7*24 + t.Hour()
}

// NewProfile counts the DoK dates of the decks.
func NewProfile(decks []Deck) *Profile {
	p := &Profile{months: map[int]*[168]float64{}}
	for i := range decks {
		d := decks[i].DoK
		if d.IsZero() {
			continue
		}
		d = d.UTC()
		k := monthKey(d)
		m := p.months[k]
		if m == nil {
			m = new([168]float64)
			p.months[k] = m
		}
		m[hourOfWeek(d)]++
	}
	return p
}

// firstDated is the first day of the DoK dates. The decks from before it use
// the dates of 2019 (the pandemic changed 2020).
var firstDated = time.Date(2019, 6, 1, 0, 0, 0, 0, time.UTC)

// weights returns the weight of each hour of the week for decks around a
// time: the dates of 2019 for a time from before the first DoK date, and the
// 12 months around the time for a later time.
func (p *Profile) weights(mid time.Time) *[168]float64 {
	from, to := monthKey(mid)-6, monthKey(mid)+6
	if mid.Before(firstDated) {
		from, to = 2019*12, 2019*12+11
	}
	var w [168]float64
	total := 0.0
	for k := from; k <= to; k++ {
		if m := p.months[k]; m != nil {
			for h, c := range m {
				w[h] += c
				total += c
			}
		}
	}
	// A floor keeps every hour possible, and a profile without dates is flat.
	floor := 1.0
	if total > 0 {
		floor = total / 168 / 100
	}
	for h := range w {
		w[h] += floor
	}
	return &w
}

// spread places m decks between two times by rank: deck j is at the time
// where the share of the registrations from the start is (j+0.5)/m, with the
// weights of the hours of the week. The places are Unix seconds.
func spread(w *[168]float64, from, to int64, m int) []int64 {
	out := make([]int64, m)
	if to <= from {
		for j := range out {
			out[j] = from
		}
		return out
	}
	// Cut the span at the hour borders.
	type slot struct {
		start, end int64
		cum        float64 // the mass up to the end of the slot
	}
	var slots []slot
	cum := 0.0
	for t := from; t < to; {
		end := min((t/3600+1)*3600, to)
		hw := w[hourOfWeek(time.Unix(t, 0).UTC())]
		cum += hw * float64(end-t) / 3600
		slots = append(slots, slot{t, end, cum})
		t = end
	}
	k := 0
	for j := range out {
		target := cum * (float64(j) + 0.5) / float64(m)
		for k < len(slots)-1 && slots[k].cum < target {
			k++
		}
		s := slots[k]
		prev := s.cum - w[hourOfWeek(time.Unix(s.start, 0).UTC())]*float64(s.end-s.start)/3600
		frac := 0.0
		if s.cum > prev {
			frac = (target - prev) / (s.cum - prev)
		}
		out[j] = s.start + int64(frac*float64(s.end-s.start))
	}
	return out
}

// estimateSet fills the dates of one sequence.
func estimateSet(
	prof *Profile,
	seq []int32,
	lim limits,
	out []Date,
) {
	short := int64(ShortBound / time.Second)
	est := make([]int64, len(seq))
	rule := make([]Rule, len(seq))
	for i := 0; i < len(seq); {
		if lim.latest[i]-lim.earliest[i] <= short {
			est[i], rule[i] = lim.latest[i], lim.rule[i]
			i++
			continue
		}
		// A run of decks with the same earliest time and a long bound: they
		// share the time from the earliest to the latest of the last one.
		j := i
		for j < len(seq) && lim.earliest[j] == lim.earliest[i] &&
			lim.latest[j]-lim.earliest[j] > short {
			j++
		}
		from, to := lim.earliest[i], lim.latest[j-1]
		mid := time.Unix(from+(to-from)/2, 0).UTC()
		for k, t := range spread(prof.weights(mid), from, to, j-i) {
			est[i+k], rule[i+k] = t, RuleRank
		}
		i = j
	}
	// The estimates keep the order of the sequence. The earlier estimate is
	// never after the latest time of a later deck, so the cut keeps the
	// limits.
	for i := range est {
		est[i] = min(max(est[i], lim.earliest[i]), lim.latest[i])
		if i > 0 && est[i] < est[i-1] {
			est[i] = est[i-1]
		}
		out[seq[i]] = Date{
			Estimate: est[i],
			Earliest: lim.earliest[i],
			Latest:   lim.latest[i],
			Rule:     rule[i],
		}
	}
}

// Run makes the dates of all decks.
func Run(in *Input) *Result {
	seqs, violations := sequences(in)
	res := &Result{Dates: make([]Date, len(in.Decks)), Sets: seqs, Violations: violations}
	prof := NewProfile(in.Decks)
	for set, seq := range seqs {
		lim := computeLimits(in, set, seq, cleanAnchors(in.Anchors, set))
		res.Conflicts += lim.conflicts
		estimateSet(prof, seq, lim, res.Dates)
	}
	return res
}
