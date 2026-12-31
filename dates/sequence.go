package dates

import (
	"cmp"
	"math"
	"slices"
)

// maxPasses is the most passes over the queries. A query can move a deck that
// an earlier query placed, so the passes go on until nothing moves.
const maxPasses = 4

// sequences returns the sequence of each set.
func sequences(in *Input) (map[int][]int32, int) {
	key := make([]float64, len(in.Decks))
	for i, d := range in.Decks {
		key[i] = math.NaN()
		if d.Seq > 0 {
			key[i] = float64(d.Seq)
		}
	}
	pl := newPlacer(in, key)
	for range maxPasses {
		moved := false
		for _, q := range in.Queries {
			if applyQuery(in, q, key, pl) {
				moved = true
			}
		}
		if !moved {
			break
		}
	}
	violations := 0
	for _, q := range in.Queries {
		for _, part := range splitBySet(in, q) {
			for i := 1; i < len(part); i++ {
				if !(key[part[i-1]] < key[part[i]]) {
					violations++
				}
			}
		}
	}
	return orderSets(in, key), violations
}

// splitBySet splits the decks of a query by set. A query of one set gives the
// same list.
func splitBySet(in *Input, q []int32) [][]int32 {
	if len(q) == 0 {
		return nil
	}
	set := in.Decks[q[0]].Set
	same := true
	for _, d := range q {
		if in.Decks[d].Set != set {
			same = false
			break
		}
	}
	if same {
		return [][]int32{q}
	}
	by := map[int][]int32{}
	var order []int
	for _, d := range q {
		s := in.Decks[d].Set
		if _, ok := by[s]; !ok {
			order = append(order, s)
		}
		by[s] = append(by[s], d)
	}
	out := make([][]int32, 0, len(order))
	for _, s := range order {
		out = append(out, by[s])
	}
	return out
}

// applyQuery makes the keys of the decks of a query follow the order of the
// query. The decks of the longest increasing run of keys stay. The others
// get keys between their fixed neighbours.
func applyQuery(in *Input, q []int32, key []float64, pl *placer) bool {
	moved := false
	for _, part := range splitBySet(in, q) {
		if applyPart(in, part, key, pl) {
			moved = true
		}
	}
	return moved
}

func applyPart(in *Input, part []int32, key []float64, pl *placer) bool {
	fixed := longestIncreasing(part, key)
	moved := false
	for i := 0; i < len(part); {
		if fixed[i] {
			i++
			continue
		}
		j := i
		for j < len(part) && !fixed[j] {
			j++
		}
		// part[i:j] is a run of decks to place.
		m := j - i
		var lo, hi float64
		hasLo, hasHi := i > 0, j < len(part)
		if hasLo {
			lo = key[part[i-1]]
		}
		if hasHi {
			hi = key[part[j]]
		}
		for k := range m {
			d := part[i+k]
			var v float64
			switch {
			case hasLo && hasHi:
				v = lo + (hi-lo)*float64(k+1)/float64(m+1)
			case hasHi:
				// No deck of the query before it: by the first fetch, but before the
				// deck after it.
				v = min(pl.key(in, d), hi-gapStep*float64(m-k))
			default:
				// No fixed deck of the query before it: by the first fetch, and after
				// the deck before it. A deck that DoK does not know (a new deck) goes
				// to the end of its set this way.
				v = pl.key(in, d)
				if hasLo {
					v = max(v, lo+gapStep)
				}
				if k > 0 {
					v = max(v, key[part[i+k-1]]+gapStep)
				}
			}
			if cmp.Compare(key[d], v) != 0 {
				key[d], moved = v, true
			}
		}
		i = j
	}
	return moved
}

// longestIncreasing marks the decks of the longest strictly increasing run of
// keys. A deck without a key is never in it.
func longestIncreasing(part []int32, key []float64) []bool {
	// tails[k] is the index in part of the least last key of an increasing
	// run of length k+1.
	var tails []int
	prev := make([]int, len(part))
	for i, d := range part {
		prev[i] = -1
		if math.IsNaN(key[d]) {
			continue
		}
		k, _ := slices.BinarySearchFunc(tails, key[d], func(t int, v float64) int {
			return cmp.Compare(key[part[t]], v)
		})
		if k > 0 {
			prev[i] = tails[k-1]
		}
		if k == len(tails) {
			tails = append(tails, i)
		} else {
			tails[k] = i
		}
	}
	fixed := make([]bool, len(part))
	if len(tails) > 0 {
		for i := tails[len(tails)-1]; i >= 0; i = prev[i] {
			fixed[i] = true
		}
	}
	return fixed
}

// orderSets sorts the decks of each set by key. A deck without a key (no DoK
// number and no feed place) goes after the last deck that was surely
// registered before our first fetch of it.
func orderSets(in *Input, key []float64) map[int][]int32 {
	bySet := map[int][]int32{}
	var loose []int32
	for i, d := range in.Decks {
		if math.IsNaN(key[i]) {
			loose = append(loose, int32(i))
			continue
		}
		bySet[d.Set] = append(bySet[d.Set], int32(i))
	}
	for _, s := range bySet {
		sortByKey(in, s, key)
	}
	if len(loose) > 0 {
		pl := newPlacer(in, key)
		for _, d := range loose {
			key[d] = pl.key(in, d)
			bySet[in.Decks[d].Set] = append(bySet[in.Decks[d].Set], d)
		}
		for _, s := range bySet {
			sortByKey(in, s, key)
		}
	}
	return bySet
}

func sortByKey(in *Input, s []int32, key []float64) {
	slices.SortFunc(s, func(a, b int32) int {
		if c := cmp.Compare(key[a], key[b]); c != 0 {
			return c
		}
		if c := in.Decks[a].Fetch.Compare(in.Decks[b].Fetch); c != 0 {
			return c
		}
		return cmp.Compare(in.Decks[a].ID, in.Decks[b].ID)
	})
}

// latestTimes returns the plain latest time of each deck of a sequence, from
// the DoK dates and the first fetches only. It is not decreasing.
func latestTimes(in *Input, seq []int32) []int64 {
	out := make([]int64, len(seq))
	cur := int64(math.MaxInt64)
	for i := len(seq) - 1; i >= 0; i-- {
		d := in.Decks[seq[i]]
		cur = min(cur, d.Fetch.Unix())
		if !d.DoK.IsZero() {
			cur = min(cur, d.DoK.Unix())
		}
		out[i] = cur
	}
	return out
}

// gapStep is the least distance between two keys that are placed by a rule.
const gapStep = 1e-6

// placer gives a key to a deck that has none, by its first fetch: the place
// after the last deck of its set whose latest time is not after the fetch.
type placer struct {
	sets map[int]*placerSet
}

type placerSet struct {
	keys []float64
	late []int64
}

// newPlacer reads the decks that have a key now.
func newPlacer(in *Input, key []float64) *placer {
	by := map[int][]int32{}
	for i, d := range in.Decks {
		if !math.IsNaN(key[i]) {
			by[d.Set] = append(by[d.Set], int32(i))
		}
	}
	p := &placer{sets: map[int]*placerSet{}}
	for set, seq := range by {
		sortByKey(in, seq, key)
		ps := &placerSet{late: latestTimes(in, seq)}
		for _, d := range seq {
			ps.keys = append(ps.keys, key[d])
		}
		p.sets[set] = ps
	}
	return p
}

// key returns the key of a deck by its first fetch.
func (p *placer) key(in *Input, d int32) float64 {
	ps := p.sets[in.Decks[d].Set]
	if ps == nil || len(ps.keys) == 0 {
		return 0
	}
	f := in.Decks[d].Fetch.Unix()
	at, _ := slices.BinarySearchFunc(ps.late, f, func(l, v int64) int {
		if l <= v {
			return -1
		}
		return 1
	})
	if at == 0 {
		return ps.keys[0] - 0.5
	}
	return ps.keys[at-1] + 0.5
}
