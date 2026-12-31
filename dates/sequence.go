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
	for range maxPasses {
		moved := false
		for _, q := range in.Queries {
			if applyQuery(in, q, key) {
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
func applyQuery(in *Input, q []int32, key []float64) bool {
	moved := false
	for _, part := range splitBySet(in, q) {
		if applyPart(part, key) {
			moved = true
		}
	}
	return moved
}

func applyPart(part []int32, key []float64) bool {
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
			var v float64
			switch {
			case hasLo && hasHi:
				v = lo + (hi-lo)*float64(k+1)/float64(m+1)
			case hasLo:
				v = lo + float64(k+1)
			case hasHi:
				v = hi - float64(m-k)
			default:
				v = float64(k + 1)
			}
			d := part[i+k]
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
		byLoose := map[int][]int32{}
		for _, d := range loose {
			byLoose[in.Decks[d].Set] = append(byLoose[in.Decks[d].Set], d)
		}
		for set, ds := range byLoose {
			seq := bySet[set]
			late := latestTimes(in, seq)
			for _, d := range ds {
				f := in.Decks[d].Fetch.Unix()
				at, _ := slices.BinarySearchFunc(late, f, func(l int64, v int64) int {
					if l <= v {
						return -1
					}
					return 1
				})
				switch {
				case len(seq) == 0:
					key[d] = 0
				case at == 0:
					key[d] = key[seq[0]] - 0.5
				default:
					key[d] = key[seq[at-1]] + 0.5
				}
			}
			bySet[set] = append(seq, ds...)
			sortByKey(in, bySet[set], key)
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
