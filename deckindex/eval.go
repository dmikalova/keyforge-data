package deckindex

import (
	"slices"
	"strings"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/cardquery"
	"github.com/dmikalova/keyforge-data/query"
)

// match returns the deck bitmap of a query node. The caller holds the read
// lock and must not change the result.
func (x *Index) match(n query.Node) *roaring.Bitmap {
	if n == nil {
		return x.all
	}
	key := "d:" + (&query.Query{Root: n}).String()
	if v, ok := x.cache.get(key); ok {
		return v.(*roaring.Bitmap)
	}
	bm := x.deckNode(n)
	x.cache.put(key, bm)
	return bm
}

func (x *Index) deckNode(n query.Node) *roaring.Bitmap {
	switch n := n.(type) {
	case *query.And:
		return x.and(n.Children, x.all, x.match)
	case *query.Or:
		out := roaring.New()
		for _, c := range n.Children {
			out.Or(x.match(c))
		}
		return out
	case *query.Not:
		return roaring.AndNot(x.all, x.match(n.Child))
	case *query.Word:
		return x.names(query.OpHas, n.Text)
	case *query.Term:
		return x.deckTerm(n)
	case *query.Sub:
		return x.sub(n)
	}
	return roaring.New()
}

// and intersects the children. A NOT child removes its child's bitmap.
func (x *Index) and(
	children []query.Node,
	all *roaring.Bitmap,
	eval func(query.Node) *roaring.Bitmap,
) *roaring.Bitmap {
	var out *roaring.Bitmap
	var nots []query.Node
	for _, c := range children {
		if nc, ok := c.(*query.Not); ok {
			nots = append(nots, nc.Child)
			continue
		}
		if out == nil {
			out = eval(c).Clone()
			continue
		}
		out.And(eval(c))
	}
	if out == nil {
		out = all.Clone()
	}
	for _, c := range nots {
		out.AndNot(eval(c))
	}
	return out
}

func (x *Index) deckTerm(t *query.Term) *roaring.Bitmap {
	switch t.Field {
	case FieldName:
		return x.names(t.Op, t.Value.Text)
	case FieldSet:
		return x.negate(t, x.setDecks(t.Value.Text))
	case FieldHouse:
		return x.negate(t, x.houseDecks(t.Value.Text))
	case FieldAccolade:
		return x.accoladeDecks(t)
	case query.FlagField:
		return x.negate(t, x.flagDecks(query.Normalize(t.Value.Text)))
	case FieldType:
		return x.keyedStat(t, statType)
	case FieldRarity:
		return x.keyedStat(t, statRarity)
	case FieldBonus:
		if t.Key == "" {
			return x.statDecks(statBonus, numberPred(t))
		}
		return x.counted(x.bonusCounts(t.Key), keyedPred(t))
	case FieldKeyword, FieldTrait:
		return x.counted(x.cardCounts(t), keyedPred(t))
	}
	for _, f := range numberFields {
		if t.Field == f.name {
			return x.statDecks(f.stat, numberPred(t))
		}
	}
	return roaring.New()
}

// negate returns the decks without a match for a "!=" term.
func (x *Index) negate(t *query.Term, bm *roaring.Bitmap) *roaring.Bitmap {
	if t.Op == query.OpNe {
		return roaring.AndNot(x.all, bm)
	}
	return bm
}

// names matches the deck names.
func (x *Index) names(op query.Op, text string) *roaring.Bitmap {
	want := query.Fold(text)
	out := roaring.New()
	exact := op == query.OpEq
	for i, n := range x.folded {
		var ok bool
		if exact {
			ok = n == want
		} else {
			ok = strings.Contains(n, want)
		}
		if ok != (op == query.OpNe) {
			out.Add(uint32(i))
		}
	}
	return out
}

func (x *Index) setDecks(v string) *roaring.Bitmap {
	want := query.Normalize(v)
	for _, s := range x.s.Sets {
		if query.Normalize(s.Code) == want || query.Normalize(s.Slug) == want ||
			query.Normalize(s.Name) == want {
			if bm := x.setBM[uint16(s.Expansion)]; bm != nil {
				return bm
			}
		}
	}
	return roaring.New()
}

func (x *Index) houseDecks(v string) *roaring.Bitmap {
	want := query.Normalize(v)
	for i, h := range x.s.Houses {
		if query.Normalize(h) == want || query.Normalize(x.HouseName(h)) == want {
			return x.houseBM[i]
		}
	}
	return roaring.New()
}

func (x *Index) accoladeDecks(t *query.Term) *roaring.Bitmap {
	want := query.Fold(t.Value.Text)
	out := roaring.New()
	for i, a := range x.s.Accolades {
		name := query.Fold(a.Name)
		if t.Op == query.OpEq && name == want ||
			t.Op != query.OpEq && strings.Contains(name, want) {
			out.Or(x.s.AccoladeDecks[i])
		}
	}
	return x.negate(t, out)
}

func (x *Index) flagDecks(flag string) *roaring.Bitmap {
	switch flag {
	case FlagMaverick:
		return x.statDecks(statMavericks, func(n int) bool { return n > 0 })
	case FlagLegacy:
		return x.statDecks(statLegacies, func(n int) bool { return n > 0 })
	case FlagAnomaly:
		return x.statDecks(statAnomalies, func(n int) bool { return n > 0 })
	case FlagEnhanced:
		return x.statDecks(statEnhanced, func(n int) bool { return n > 0 })
	case FlagAccoladed:
		return x.statDecks(statAccolades, func(n int) bool { return n > 0 })
	case FlagToken:
		slots := roaring.New()
		for i, it := range x.items {
			if it.NonDeck || it.Card.HasFlag(cardquery.FlagTokenCreature) {
				slots.Or(x.printBM(i))
			}
		}
		return x.slotDecks(slots)
	}
	return roaring.New()
}

// keyedStat matches a keyed term on the stat columns with the prefix.
func (x *Index) keyedStat(t *query.Term, prefix string) *roaring.Bitmap {
	if t.Key != "" {
		return x.statDecks(prefix+query.Normalize(t.Key), keyedPred(t))
	}
	pred := numberPred(t)
	var cols [][]uint16
	for k, col := range x.s.Stats {
		if strings.HasPrefix(k, prefix) {
			cols = append(cols, col)
		}
	}
	out := roaring.New()
	for d := range x.s.DeckIDs {
		total := 0
		for _, col := range cols {
			total += int(col[d])
		}
		if pred(total) {
			out.Add(uint32(d))
		}
	}
	return out
}

// statDecks returns the decks whose stat matches the predicate. A deck
// without the stat has the value 0.
func (x *Index) statDecks(key string, pred func(int) bool) *roaring.Bitmap {
	col := x.statCol(key)
	out := roaring.New()
	for d := range x.s.DeckIDs {
		v := 0
		if col != nil {
			v = int(col[d])
		}
		if pred(v) {
			out.Add(uint32(d))
		}
	}
	return out
}

func (x *Index) statCol(key string) []uint16 {
	if col, ok := x.s.Stats[key]; ok {
		return col
	}
	for k, col := range x.s.Stats {
		if query.Normalize(k) == query.Normalize(key) {
			return col
		}
	}
	return nil
}

// counted returns the decks whose count matches the predicate.
func (x *Index) counted(counts []uint16, pred func(int) bool) *roaring.Bitmap {
	out := roaring.New()
	for d, n := range counts {
		if pred(int(n)) {
			out.Add(uint32(d))
		}
	}
	return out
}

// bonusCounts returns the number of bonus icons of a kind in each deck.
func (x *Index) bonusCounts(icon string) []uint16 {
	counts := make([]uint16, len(x.s.DeckIDs))
	for k, bms := range x.s.Bonus {
		if query.Normalize(k) != query.Normalize(icon) {
			continue
		}
		for _, bm := range bms {
			addSlots(counts, bm, 1)
		}
	}
	return counts
}

// cardCounts returns the keyword or trait total of each deck.
func (x *Index) cardCounts(t *query.Term) []uint16 {
	counts := make([]uint16, len(x.s.DeckIDs))
	want := query.Normalize(t.Key)
	for i, it := range x.items {
		w := 0
		switch t.Field {
		case FieldKeyword:
			for k, n := range it.Card.Keywords {
				if want == "" || query.Normalize(k) == want {
					w += max(n, 1)
				}
			}
		case FieldTrait:
			for _, tr := range it.Card.Traits {
				if want == "" || query.Normalize(tr) == want {
					w++
				}
			}
		}
		if w > 0 {
			addSlots(counts, x.printBM(i), w)
		}
	}
	return counts
}

func addSlots(counts []uint16, slots *roaring.Bitmap, w int) {
	it := slots.ManyIterator()
	buf := make([]uint32, 4096)
	for n := it.NextMany(buf); n > 0; n = it.NextMany(buf) {
		for _, s := range buf[:n] {
			d := s / Stride
			if int(d) < len(counts) {
				counts[d] = uint16(min(int(counts[d])+w, 1<<16-1))
			}
		}
	}
}

// slotDecks returns the decks of the slots.
func (x *Index) slotDecks(slots *roaring.Bitmap) *roaring.Bitmap {
	out := roaring.New()
	it := slots.ManyIterator()
	buf := make([]uint32, 4096)
	last := ^uint32(0)
	for n := it.NextMany(buf); n > 0; n = it.NextMany(buf) {
		for _, s := range buf[:n] {
			if d := s / Stride; d != last {
				out.Add(d)
				last = d
			}
		}
	}
	return out
}

// sub matches a card subquery.
func (x *Index) sub(n *query.Sub) *roaring.Bitmap {
	slots := x.slots(n.Child)
	if n.Op == "" {
		return x.slotDecks(slots)
	}
	counts := make([]uint16, len(x.s.DeckIDs))
	addSlots(counts, slots, 1)
	return x.counted(counts, n.Matches)
}

// slots returns the slot bitmap of a card subquery node. The caller must
// not change the result.
func (x *Index) slots(n query.Node) *roaring.Bitmap {
	key := "s:" + (&query.Query{Root: n}).String()
	if v, ok := x.cache.get(key); ok {
		return v.(*roaring.Bitmap)
	}
	var bm *roaring.Bitmap
	if !hasSlotTerm(n) {
		bm = x.printMatch(n)
	} else {
		bm = x.slotNode(n)
	}
	x.cache.put(key, bm)
	return bm
}

func (x *Index) slotNode(n query.Node) *roaring.Bitmap {
	switch n := n.(type) {
	case *query.And:
		return x.and(n.Children, x.allSlots, x.slots)
	case *query.Or:
		out := roaring.New()
		for _, c := range n.Children {
			out.Or(x.slots(c))
		}
		return out
	case *query.Not:
		return roaring.AndNot(x.allSlots, x.slots(n.Child))
	case *query.Term:
		if slotTerm(n) {
			return x.slotTermBM(n)
		}
	}
	return x.printMatch(n)
}

// slotTermBM matches is:legacy or bonus: on one copy.
func (x *Index) slotTermBM(t *query.Term) *roaring.Bitmap {
	if t.Field == query.FlagField {
		if t.Op == query.OpNe {
			return roaring.AndNot(x.allSlots, x.s.Legacy)
		}
		return x.s.Legacy
	}
	pred := keyedPred(t)
	if t.Key == "" {
		pred = numberPred(t)
	}
	// counts of icons per slot, for the slots with icons
	per := map[uint32]int{}
	for k, bms := range x.s.Bonus {
		if t.Key != "" && query.Normalize(k) != query.Normalize(t.Key) {
			continue
		}
		for _, bm := range bms {
			it := bm.Iterator()
			for it.HasNext() {
				per[it.Next()]++
			}
		}
	}
	out := roaring.New()
	if pred(0) {
		out = x.allSlots.Clone()
	}
	for s, n := range per {
		if pred(n) {
			out.Add(s)
		} else {
			out.Remove(s)
		}
	}
	return out
}

// printMatch returns the slots of the prints that match a card query node.
func (x *Index) printMatch(n query.Node) *roaring.Bitmap {
	match := x.cards.Match(&query.Query{Root: n})
	var bms []*roaring.Bitmap
	for i, it := range x.items {
		if match(it) {
			bms = append(bms, x.printBM(i))
		}
	}
	return roaring.FastOr(bms...)
}

func (x *Index) printBM(i int) *roaring.Bitmap {
	if i < len(x.s.PrintSlots) {
		return x.s.PrintSlots[i]
	}
	return roaring.New()
}

// hasSlotTerm reports whether a card subquery node has a term on the copy.
func hasSlotTerm(n query.Node) bool {
	switch n := n.(type) {
	case *query.And:
		if slices.ContainsFunc(n.Children, hasSlotTerm) {
			return true
		}
	case *query.Or:
		if slices.ContainsFunc(n.Children, hasSlotTerm) {
			return true
		}
	case *query.Not:
		return hasSlotTerm(n.Child)
	case *query.Term:
		return slotTerm(n)
	}
	return false
}

// numberPred returns the test of a number term.
func numberPred(t *query.Term) func(int) bool {
	v := t.Value
	if v.Range {
		return func(n int) bool { return n >= v.Num && n <= v.Hi }
	}
	return func(n int) bool { return compare(n, t.Op, v.Num) }
}

// keyedPred returns the test of a keyed term: the key alone means 1 or
// more.
func keyedPred(t *query.Term) func(int) bool {
	if t.Value.Text == "" && !t.Value.Range {
		return func(n int) bool { return n > 0 }
	}
	return numberPred(t)
}

func compare(a int, op query.Op, b int) bool {
	switch op {
	case query.OpHas, query.OpEq:
		return a == b
	case query.OpNe:
		return a != b
	case query.OpLt:
		return a < b
	case query.OpLe:
		return a <= b
	case query.OpGt:
		return a > b
	case query.OpGe:
		return a >= b
	}
	return false
}
