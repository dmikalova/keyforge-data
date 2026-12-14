package deckindex

import (
	"bytes"
	"cmp"
	"slices"
	"strconv"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/query"
)

// nameOrder is the order of the decks for sort:name. The snapshot keeps the
// name rank of each deck, so the service does not sort 3.6M names (about 8
// s of one CPU).
//
// The rank of a deck is the place of its folded name among the distinct
// folded names, so decks with the same name have the same rank. The order
// of sort:name is the rank, and a tie goes to the newer deck in both
// directions. perm is the decks in that order from the lowest rank.
//
// A deck that the index adds or renames after the snapshot has no correct
// rank. It is in unranked, and a search sorts it by its folded name.
type nameOrder struct {
	rank     []uint32
	perm     []uint32
	unranked *roaring.Bitmap
}

// The cost of the sort of n decks by rank is about sortUnits*n walk steps.
// A walk of perm that needs more steps than that stops, and the search
// sorts the decks.
const sortUnits = 16

// newNameOrder makes the order of the ranks of a snapshot. A snapshot
// without ranks, or with bad ranks, gives no order: the search then sorts
// by the names.
func newNameOrder(rank []uint32, decks int) nameOrder {
	if len(rank) == 0 || len(rank) > decks {
		return nameOrder{}
	}
	// A counting sort: the start of each rank in perm.
	start := make([]uint32, len(rank)+1)
	for _, r := range rank {
		if int(r) >= len(rank) {
			return nameOrder{}
		}
		start[r+1]++
	}
	for i := 1; i < len(start); i++ {
		start[i] += start[i-1]
	}
	perm := make([]uint32, len(rank))
	for d, r := range slices.Backward(rank) {

		perm[start[r]] = uint32(d)
		start[r]++
	}
	unranked := roaring.New()
	unranked.AddRange(uint64(len(rank)), uint64(decks))
	return nameOrder{rank: rank, perm: perm, unranked: unranked}
}

func (o *nameOrder) ok() bool { return o.perm != nil }

// nameRanks returns the rank of the folded name of each deck.
func nameRanks(folded *Strings) []uint32 {
	n := folded.Len()
	decks := make([]uint32, n)
	for i := range decks {
		decks[i] = uint32(i)
	}
	slices.SortFunc(decks, func(a, b uint32) int { return folded.Compare(int(a), int(b)) })
	rank := make([]uint32, n)
	var r uint32
	for i, d := range decks {
		if i > 0 && !bytes.Equal(folded.Bytes(int(decks[i-1])), folded.Bytes(int(d))) {
			r++
		}
		rank[d] = r
	}
	return rank
}

// writeRanks returns the name ranks for a snapshot: the loaded ranks if
// every deck has a correct rank, or else new ranks.
func (x *Index) writeRanks() []uint32 {
	o := &x.byName
	if o.ok() && o.unranked.IsEmpty() && len(o.rank) == x.folded.Len() {
		return o.rank
	}
	return nameRanks(&x.folded)
}

// setFolded sets the folded name of a deck. A new deck or a new name has
// no correct rank.
func (x *Index) setFolded(d uint32, name string) {
	f := query.Fold(name)
	if x.byName.ok() &&
		(int(d) >= len(x.byName.rank) || !bytes.Equal(x.folded.Bytes(int(d)), []byte(f))) {
		x.byName.unranked.Add(d)
	}
	x.folded.Set(int(d), f)
	if x.keys.keyed != nil {
		x.keys.set(d, f)
	}
}

// nameCmp compares two decks in the order of sort:name: by the folded name,
// and a tie goes to the newer deck.
func (x *Index) nameCmp(desc bool) func(a, b uint32) int {
	return func(a, b uint32) int {
		r := x.folded.Compare(int(a), int(b))
		if desc {
			r = -r
		}
		if r == 0 {
			return cmp.Compare(b, a)
		}
		return r
	}
}

// namePage returns the decks of one page of sort:name. It walks perm for a
// broad result and sorts the ranks for a narrow result. The decks without
// a correct rank sort by their names, and merge into the page.
func (x *Index) namePage(
	st *stop,
	q *query.Query,
	bm *roaring.Bitmap,
	offset, limit int,
	desc bool,
) []uint32 {
	want := offset + limit
	ranked := bm
	var extra []uint32
	if bm.Intersects(x.byName.unranked) {
		ranked = roaring.AndNot(bm, x.byName.unranked)
		extra = roaring.And(bm, x.byName.unranked).ToArray()
		st.tick(len(extra))
		slices.SortFunc(extra, x.nameCmp(desc))
	}
	head, ok := x.walkNames(st, ranked, want, desc)
	if !ok {
		head = x.sortedNames(st, q, ranked, desc)
	}
	out := mergeFirst(head, extra, want, x.nameCmp(desc))
	if offset >= len(out) {
		return nil
	}
	return slices.Clone(out[offset:])
}

// walkNames returns the first want decks of ranked in name order, from a
// walk of perm. It returns false if the walk would cost more than a sort.
func (x *Index) walkNames(st *stop, ranked *roaring.Bitmap, want int, desc bool) ([]uint32, bool) {
	n := ranked.GetCardinality()
	if n == 0 {
		return nil, true
	}
	budget := sortUnits * n
	if uint64(want)*uint64(len(x.byName.perm))/n > budget {
		return nil, false
	}
	perm, rank := x.byName.perm, x.byName.rank
	out := make([]uint32, 0, min(uint64(want), n))
	steps := uint64(0)
	if !desc {
		for _, d := range perm {
			if len(out) >= want {
				break
			}
			if steps++; steps > 2*budget {
				return nil, false
			}
			st.tick(1)
			if ranked.Contains(d) {
				out = append(out, d)
			}
		}
		return out, true
	}
	// A descending walk goes from the last rank, but in each group of one
	// rank the newer deck still comes first: perm has it first.
	for i := len(perm) - 1; i >= 0 && len(out) < want; {
		j := i
		for j > 0 && rank[perm[j-1]] == rank[perm[i]] {
			j--
		}
		for _, d := range perm[j : i+1] {
			if steps++; steps > 2*budget {
				return nil, false
			}
			st.tick(1)
			if ranked.Contains(d) {
				out = append(out, d)
			}
		}
		i = j - 1
	}
	return out[:min(want, len(out))], true
}

// sortedNames returns every deck of ranked in name order, from a sort of
// the ranks. The sort cache keeps the order of the last queries.
func (x *Index) sortedNames(st *stop, q *query.Query, ranked *roaring.Bitmap, desc bool) []uint32 {
	ck := q.String() + "|name-rank|" + strconv.FormatBool(desc) + "|" +
		strconv.FormatInt(x.delta, 10)
	if v, ok := x.sortCache.get(ck); ok && !st.private() {
		return v.([]uint32)
	}
	// The key is the rank, and then the deck inverted: a tie goes to the
	// newer deck.
	keys := make([]uint64, 0, ranked.GetCardinality())
	it := ranked.Iterator()
	for it.HasNext() {
		d := it.Next()
		r := x.byName.rank[d]
		if desc {
			r = ^r
		}
		keys = append(keys, uint64(r)<<32|uint64(^d))
	}
	st.tick(sortUnits * len(keys))
	slices.Sort(keys)
	out := make([]uint32, len(keys))
	for i, k := range keys {
		out[i] = ^uint32(k)
	}
	if !st.private() {
		x.sortCache.put(ck, out)
	}
	return out
}

// mergeFirst merges the first n values of two sorted lists.
func mergeFirst(a, b []uint32, n int, less func(a, b uint32) int) []uint32 {
	a, b = a[:min(n, len(a))], b[:min(n, len(b))]
	if len(b) == 0 {
		return a
	}
	out := make([]uint32, 0, min(n, len(a)+len(b)))
	for len(out) < n && (len(a) > 0 || len(b) > 0) {
		if len(b) == 0 || (len(a) > 0 && less(a[0], b[0]) <= 0) {
			out, a = append(out, a[0]), a[1:]
		} else {
			out, b = append(out, b[0]), b[1:]
		}
	}
	return out
}

// writeKeys returns the name keys for a snapshot: the loaded keys if no
// delta changed a name, or else new keys.
func (x *Index) writeKeys() nameKeys {
	if x.keys.keyed != nil && len(x.keys.over) == 0 {
		return x.keys
	}
	return buildKeys(&x.folded)
}
