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
// order of the decks, so the service does not sort 3.6M names (about 8 s of
// one CPU).
//
// perm is the decks in the order of their folded names. A tie goes to the
// newer deck in both directions, so the decks of one name have the newest
// deck first. same has a bit for each place of perm with the same folded
// name as the place before it.
//
// A deck that the index adds or renames after the snapshot has no correct
// place. It is in unranked, and a search sorts it by its folded name.
type nameOrder struct {
	perm     []uint32
	same     dense
	unranked *roaring.Bitmap
}

// The cost of the sort of n decks by name is about sortUnits*n walk steps.
// A walk of perm that needs more steps than that stops, and the search
// sorts the decks.
const sortUnits = 16

// nameSortMax is the largest result that sorts by its names: 2 ms. A walk
// of all of perm takes about 10 ms, and gives a larger result in its order.
var nameSortMax = 4096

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
	same := newDense(len(perm))
	for i := 1; i < len(perm); i++ {
		if rank[perm[i]] == rank[perm[i-1]] {
			same.set(uint32(i))
		}
	}
	return orderOf(perm, same, decks)
}

// orderOf returns the order of perm. The decks after the decks of perm have
// no place.
func orderOf(perm []uint32, same dense, decks int) nameOrder {
	unranked := roaring.New()
	unranked.AddRange(uint64(len(perm)), uint64(decks))
	return nameOrder{perm: perm, same: same, unranked: unranked}
}

// ranks returns the rank of each deck: the place of its folded name among
// the distinct folded names.
func (o *nameOrder) ranks() []uint32 {
	rank := make([]uint32, len(o.perm))
	r := uint32(0)
	for i, d := range o.perm {
		if i > 0 && !o.same.has(uint32(i)) {
			r++
		}
		rank[d] = r
	}
	return rank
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

// writeRanks returns the name ranks for a snapshot before wordsFormat: the
// ranks of the order if every deck has a place, or else new ranks.
func (x *Index) writeRanks(folded *Strings) []uint32 {
	o := &x.byName
	if o.ok() && o.unranked.IsEmpty() && len(o.perm) == folded.Len() {
		return o.ranks()
	}
	return nameRanks(folded)
}

// nameCmp compares two decks in the order of sort:name: by the folded name,
// and a tie goes to the newer deck.
func (x *Index) nameCmp(desc bool) func(a, b uint32) int {
	return func(a, b uint32) int {
		r := bytes.Compare(x.foldedName(a), x.foldedName(b))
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
// broad result and sorts the names of a narrow result. The decks without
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
	perm, same := x.byName.perm, x.byName.same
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
	// A descending walk goes from the last name, but in each group of one
	// name the newer deck still comes first: perm has it first.
	for i := len(perm) - 1; i >= 0 && len(out) < want; {
		j := i
		for j > 0 && same.has(uint32(j)) {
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
// the names or a walk of all of perm. The sort cache keeps the order of the last queries.
func (x *Index) sortedNames(st *stop, q *query.Query, ranked *roaring.Bitmap, desc bool) []uint32 {
	ck := q.String() + "|name-rank|" + strconv.FormatBool(desc) + "|" +
		strconv.FormatInt(x.delta, 10)
	if v, ok := x.sortCache.get(ck); ok && !st.private() {
		return v.([]uint32)
	}
	var out []uint32
	if n := int(ranked.GetCardinality()); n <= nameSortMax {
		out = x.sortNames(st, ranked, desc)
	} else {
		out = x.walkAll(st, ranked, n, desc)
	}
	if !st.private() {
		x.sortCache.put(ck, out)
	}
	return out
}

// sortNames sorts a narrow result by the folded names. It folds each name
// one time.
func (x *Index) sortNames(st *stop, ranked *roaring.Bitmap, desc bool) []uint32 {
	type named struct {
		d    uint32
		name []byte
	}
	decks := make([]named, 0, ranked.GetCardinality())
	for it := ranked.Iterator(); it.HasNext(); {
		d := it.Next()
		decks = append(decks, named{d: d, name: x.foldedName(d)})
	}
	st.tick(sortUnits * len(decks))
	slices.SortFunc(decks, func(a, b named) int {
		r := bytes.Compare(a.name, b.name)
		if desc {
			r = -r
		}
		return cmp.Or(r, cmp.Compare(b.d, a.d))
	})
	out := make([]uint32, len(decks))
	for i, n := range decks {
		out[i] = n.d
	}
	return out
}

// walkAll returns the n decks of ranked in name order, from a walk of all
// of perm.
func (x *Index) walkAll(st *stop, ranked *roaring.Bitmap, n int, desc bool) []uint32 {
	perm, same := x.byName.perm, x.byName.same
	in := newDense(len(perm))
	for it := ranked.Iterator(); it.HasNext(); {
		in.set(it.Next())
	}
	st.tick(len(perm))
	out := make([]uint32, 0, n)
	if !desc {
		for _, d := range perm {
			if in.has(d) {
				out = append(out, d)
			}
		}
		return out
	}
	for i := len(perm); i > 0; {
		j := i - 1
		for j > 0 && same.has(uint32(j)) {
			j--
		}
		for _, d := range perm[j:i] {
			if in.has(d) {
				out = append(out, d)
			}
		}
		i = j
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
