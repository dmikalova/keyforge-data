package deckindex

import (
	"slices"
	"strings"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/cardquery"
	"github.com/dmikalova/keyforge-data/query"
)

// match returns the deck bitmap of a query node. The caller holds the read
// lock and must not change the result.
func (x *Index) match(st *stop, n query.Node) *roaring.Bitmap {
	st.check()
	if n == nil {
		return x.all
	}
	// The decks of a user term belong to one person, so the bitmap of a node
	// with one never goes in the shared cache.
	if st.private() && hasUserTerm(n) {
		return x.deckNode(st, n)
	}
	key := "d:" + (&query.Query{Root: n}).String()
	if v, ok := x.cache.get(key); ok {
		return v.(*roaring.Bitmap)
	}
	bm := x.deckNode(st, n)
	x.cache.put(key, bm)
	return bm
}

func (x *Index) deckNode(st *stop, n query.Node) *roaring.Bitmap {
	switch n := n.(type) {
	case *query.And:
		return x.and(st, n.Children, x.all, x.match)
	case *query.Or:
		out := roaring.New()
		for _, c := range n.Children {
			out.Or(x.match(st, c))
		}
		return out
	case *query.Not:
		return roaring.AndNot(x.all, x.match(st, n.Child))
	case *query.Word:
		return x.names(st, query.OpHas, n.Text)
	case *query.Term:
		return x.deckTerm(st, n)
	case *query.Sub:
		switch n.Field {
		case FieldPod:
			return x.pod(st, n)
		case FieldProphecy:
			return x.prophecy(st, n)
		}
		return x.sub(st, n)
	}
	return roaring.New()
}

// and intersects the children. A NOT child removes its child's bitmap.
func (x *Index) and(
	st *stop,
	children []query.Node,
	all *roaring.Bitmap,
	eval func(*stop, query.Node) *roaring.Bitmap,
) *roaring.Bitmap {
	var out *roaring.Bitmap
	var nots []query.Node
	for _, c := range children {
		if nc, ok := c.(*query.Not); ok {
			nots = append(nots, nc.Child)
			continue
		}
		if out == nil {
			out = eval(st, c).Clone()
			continue
		}
		out.And(eval(st, c))
	}
	if out == nil {
		out = all.Clone()
	}
	for _, c := range nots {
		out.AndNot(eval(st, c))
	}
	return out
}

func (x *Index) deckTerm(st *stop, t *query.Term) *roaring.Bitmap {
	if ut, ok := userTerm(t); ok {
		return x.negate(t, st.userDecks(ut))
	}
	switch t.Field {
	case FieldRegistered:
		return x.registeredDecks(t)
	case FieldName:
		return x.names(st, t.Op, t.Value.Text)
	case FieldSet:
		return x.negate(t, x.setDecks(t.Value.Text))
	case FieldHouse:
		return x.negate(t, x.houseDecks(t.Value.Text))
	case FieldPacket:
		return x.negate(t, x.packetDecks(t.Value.Text))
	case FieldAccolade:
		return x.accoladeDecks(st, t)
	case query.FlagField:
		if t.Key != "" {
			return x.statDecks(st, countFlags[t.Key], keyedPred(t))
		}
		return x.negate(t, x.flagDecks(st, query.Normalize(t.Value.Text)))
	case FieldHas:
		return x.negate(t, x.sub(st, hasSub(t.Value.Text)))
	case FieldType:
		return x.keyedStat(st, t, statType)
	case FieldRarity:
		return x.keyedStat(st, t, statRarity)
	case FieldBonus:
		if t.Key == "" {
			return x.statDecks(st, statBonus, numberPred(t))
		}
		return counted(st, x.bonusCounts(st, t.Key), keyedPred(t))
	case FieldPodBonus:
		return counted(st, x.podBonusCounts(st, t.Key), keyedPred(t))
	case FieldKeyword, FieldTrait, FieldCounter:
		return counted(st, x.cardCounts(st, t), keyedPred(t))
	}
	if t.Field == FieldAmber && t.Key == "" {
		return x.amberTotals(st).match(st, numberPred(t))
	}
	for _, f := range numberFields {
		if t.Field == f.name {
			return x.statDecks(st, f.stat, keyedOrNumber(t))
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
	if want == marsHouse || want == query.Normalize(x.HouseName(marsHouse)) {
		return x.marsDecks()
	}
	for i, h := range x.s.Houses {
		if query.Normalize(h) == want || query.Normalize(x.HouseName(h)) == want {
			return x.houseBM[i]
		}
	}
	return roaring.New()
}

func (x *Index) accoladeDecks(st *stop, t *query.Term) *roaring.Bitmap {
	switch t.Op {
	case query.OpLt, query.OpLe, query.OpGt, query.OpGe:
		return x.statDecks(st, statAccolades, numberPred(t))
	}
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

func (x *Index) flagDecks(st *stop, flag string) *roaring.Bitmap {
	switch flag {
	case FlagMaverick:
		return x.statDecks(st, statMavericks, func(n int) bool { return n > 0 })
	case FlagLegacy:
		return x.statDecks(st, statLegacies, func(n int) bool { return n > 0 })
	case FlagUnique:
		return x.statDecks(st, statUniques, func(n int) bool { return n > 0 })
	case FlagAnomaly:
		return x.statDecks(st, statAnomalies, func(n int) bool { return n > 0 })
	case FlagEnhanced:
		return x.statDecks(st, statEnhanced, func(n int) bool { return n > 0 })
	case FlagAccoladed:
		return x.statDecks(st, statAccolades, func(n int) bool { return n > 0 })
	case FlagMVError:
		return x.slotDecks(st, x.mvErrorSlots(st))
	case FlagTwin:
		return x.twins.all.Clone()
	case FlagToken:
		slots := roaring.New()
		for i, it := range x.items {
			st.tick(unitsItem)
			if cardquery.IsToken(it.Card) {
				slots.Or(x.printBM(i))
			}
		}
		return x.slotDecks(st, slots)
	}
	return roaring.New()
}

// keyedStat matches a keyed term on the stat columns with the prefix.
func (x *Index) keyedStat(st *stop, t *query.Term, prefix string) *roaring.Bitmap {
	if t.Key != "" {
		return x.statDecks(st, prefix+query.Normalize(t.Key), keyedPred(t))
	}
	pred := numberPred(t)
	var cols []*column
	for k, col := range x.s.stats {
		if strings.HasPrefix(k, prefix) {
			cols = append(cols, col)
		}
	}
	out := newDense(len(x.s.DeckIDs))
	for d := range x.s.DeckIDs {
		st.tick(1)
		total := 0
		for _, col := range cols {
			total += int(col.at(uint32(d)))
		}
		if pred(total) {
			out.set(uint32(d))
		}
	}
	return out.bitmap()
}

// statDecks returns the decks whose stat matches the predicate. A deck
// without the stat has the value 0.
func (x *Index) statDecks(st *stop, key string, pred func(int) bool) *roaring.Bitmap {
	col := x.statCol(key)
	if col == nil {
		if pred(0) {
			return x.all.Clone()
		}
		return roaring.New()
	}
	return col.match(st, pred)
}

// match returns the indexes whose value meets pred.
func (c *column) match(st *stop, pred func(int) bool) *roaring.Bitmap {
	if c.wide != nil {
		return matching(st, c.wide, pred)
	}
	return matching(st, c.narrow, pred)
}

func (x *Index) statCol(key string) *column {
	if col, ok := x.s.stats[key]; ok {
		return col
	}
	for k, col := range x.s.stats {
		if query.Normalize(k) == query.Normalize(key) {
			return col
		}
	}
	return nil
}

// counted returns the decks whose count matches the predicate.
func counted(st *stop, counts []uint16, pred func(int) bool) *roaring.Bitmap {
	return matching(st, counts, pred)
}

// matching returns the decks whose value matches the predicate. The test
// of each value is in a table, so the scan is one lookup per deck.
func matching[T uint8 | uint16](st *stop, vals []T, pred func(int) bool) *roaring.Bitmap {
	var table [1 << 16]bool
	hi := T(0)
	for _, n := range vals {
		hi = max(hi, n)
	}
	for v := range int(hi) + 1 {
		table[v] = pred(v)
	}
	out := newDense(len(vals))
	for d, n := range vals {
		st.tick(1)
		if table[n] {
			out.set(uint32(d))
		}
	}
	return out.bitmap()
}

// bonusCounts returns the number of bonus icons of a kind in each deck.
func (x *Index) bonusCounts(st *stop, icon string) []uint16 {
	counts := make([]uint16, len(x.s.DeckIDs))
	for k, bms := range x.s.Bonus {
		if !x.iconMatch(k, icon) {
			continue
		}
		for _, bm := range bms {
			addSlots(st, counts, bm, 1)
		}
	}
	return counts
}

// cardCounts returns the number of cards of each deck with a keyword, a
// trait, or a counter type. A card counts once, also with a keyword value ("assault 3") or
// with more than one matching keyword. Only the 36 cards count: the token
// creature and the reference cards do not.
func (x *Index) cardCounts(st *stop, t *query.Term) []uint16 {
	counts := make([]uint16, len(x.s.DeckIDs))
	want := query.Normalize(t.Key)
	for i, it := range x.items {
		st.tick(unitsItem)
		if it.NonDeck || it.Card.HasFlag(cardquery.FlagReference) {
			continue
		}
		if cardHas(it.Card, t.Field, want) {
			addSlots(st, counts, x.printBM(i), 1)
		}
	}
	return counts
}

// cardHas reports whether a card has a keyword (field keyword), a trait
// (field trait), or a counter type (field counter). An empty want matches
// any value.
func cardHas(c *card.Card, field, want string) bool {
	switch field {
	case FieldKeyword:
		for k := range c.Keywords {
			if want == "" || query.Normalize(k) == want {
				return true
			}
		}
	case FieldTrait:
		for _, tr := range c.Traits {
			if want == "" || query.Normalize(tr) == want {
				return true
			}
		}
	case FieldCounter:
		for _, v := range c.Counters {
			if want == "" || query.Normalize(v) == want {
				return true
			}
		}
	}
	return false
}

func addSlots(st *stop, counts []uint16, slots *roaring.Bitmap, w int) {
	it := slots.ManyIterator()
	buf := make([]uint32, 4096)
	for n := it.NextMany(buf); n > 0; n = it.NextMany(buf) {
		st.tick(n)
		for _, s := range buf[:n] {
			d := s / Stride
			if int(d) < len(counts) {
				counts[d] = uint16(min(int(counts[d])+w, 1<<16-1))
			}
		}
	}
}

// slotDecks returns the decks of the slots.
func (x *Index) slotDecks(st *stop, slots *roaring.Bitmap) *roaring.Bitmap {
	out := newDense(len(x.s.DeckIDs))
	it := slots.ManyIterator()
	buf := make([]uint32, 4096)
	for n := it.NextMany(buf); n > 0; n = it.NextMany(buf) {
		st.tick(n)
		for _, s := range buf[:n] {
			if d := s / Stride; int(d) < len(x.s.DeckIDs) {
				out.set(d)
			}
		}
	}
	return out.bitmap()
}

// sub matches a card subquery.
func (x *Index) sub(st *stop, n *query.Sub) *roaring.Bitmap {
	if key, ok := flagStat(n); ok {
		return x.statDecks(st, key, n.Matches)
	}
	slots := x.slots(st, n.Child)
	if n.Op == "" {
		return x.slotDecks(st, slots)
	}
	counts := make([]uint16, len(x.s.DeckIDs))
	addSlots(st, counts, slots, 1)
	return counted(st, counts, n.Matches)
}

// flagStat returns the deck stat of a count of one flag, such as
// card(is:maverick)>=2. The stat counts the same copies as the subquery,
// and reads one column in place of every card.
func flagStat(n *query.Sub) (string, bool) {
	t, ok := n.Child.(*query.Term)
	if n.Op == "" || !ok || t.Field != query.FlagField || t.Key != "" || t.Op != query.OpHas {
		return "", false
	}
	key, ok := countFlags[query.Normalize(t.Value.Text)]
	return key, ok
}

// slots returns the slot bitmap of a card subquery node. The caller must
// not change the result.
func (x *Index) slots(st *stop, n query.Node) *roaring.Bitmap {
	st.check()
	key := "s:" + (&query.Query{Root: n}).String()
	if v, ok := x.cache.get(key); ok {
		return v.(*roaring.Bitmap)
	}
	var bm *roaring.Bitmap
	if !hasSlotTerm(n) {
		bm = x.printMatch(st, n)
	} else {
		bm = x.slotNode(st, n)
	}
	x.cache.put(key, bm)
	return bm
}

func (x *Index) slotNode(st *stop, n query.Node) *roaring.Bitmap {
	switch n := n.(type) {
	case *query.And:
		return x.and(st, n.Children, x.allSlots, x.slots)
	case *query.Or:
		out := roaring.New()
		for _, c := range n.Children {
			out.Or(x.slots(st, c))
		}
		return out
	case *query.Not:
		return roaring.AndNot(x.allSlots, x.slots(st, n.Child))
	case *query.Term:
		if slotTerm(n) {
			return x.slotTermBM(st, n)
		}
	}
	return x.printMatch(st, n)
}

// slotTermBM matches is:legacy, is:unique, amber:, bonus:, or pair: on one
// copy.
func (x *Index) slotTermBM(st *stop, t *query.Term) *roaring.Bitmap {
	if t.Field == FieldPair {
		return x.pairSlots(st, t)
	}
	if t.Field == FieldBonus && t.Key == KeyOrder {
		return x.orderSlots(st, t)
	}
	if t.Field == query.FlagField {
		bm := x.s.Legacy
		if query.Normalize(t.Value.Text) == FlagUnique {
			bm = x.s.Unique
		}
		if t.Op == query.OpNe {
			return roaring.AndNot(x.allSlots, bm)
		}
		return bm
	}
	if t.Field == FieldAmber {
		return x.amberSlots(st, t.Key == PartPrinted, keyedOrNumber(t))
	}
	return x.levelsMatch(x.iconLevels(t.Key), keyedOrNumber(t))
}

// printMatch returns the slots of the prints that match a card query node.
func (x *Index) printMatch(st *stop, n query.Node) *roaring.Bitmap {
	match := x.cards.Match(&query.Query{Root: n})
	var bms []*roaring.Bitmap
	for i, it := range x.items {
		st.tick(unitsItem)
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

// keyedOrNumber returns the test of a term that can have a key or only a
// number.
func keyedOrNumber(t *query.Term) func(int) bool {
	if t.Key == "" {
		return numberPred(t)
	}
	return keyedPred(t)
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

// bonusLevels returns the slot bitmaps of the bonus icons of a kind, one
// per icon level, or of every kind for an empty icon. A slot is in one
// bitmap for each of its icons, so a walk of the bitmaps counts icons, not
// copies.
func (x *Index) bonusLevels(icon string) []*roaring.Bitmap {
	var out []*roaring.Bitmap
	for k, bms := range x.s.Bonus {
		if x.iconMatch(k, icon) {
			out = append(out, bms...)
		}
	}
	return out
}

// podBonusCounts returns, for each deck, the largest number of bonus icons
// of a kind in one pod. A card has at most one house icon, so for a house
// icon it is also the number of copies.
func (x *Index) podBonusCounts(st *stop, icon string) []uint16 {
	return x.podMax(st, x.bonusLevels(icon))
}

// podMax returns, for each deck, the largest count of one pod: the copies
// in one of the deck's three houses. Each bitmap adds 1 for each of its
// slots. A copy outside the three houses, such as a token, is in no pod.
func (x *Index) podMax(st *stop, slotSets []*roaring.Bitmap) []uint16 {
	pods := x.podCounts(st, slotSets)
	out := make([]uint16, len(x.s.DeckIDs))
	for d := range out {
		st.tick(1)
		out[d] = max(pods[d*3], pods[d*3+1], pods[d*3+2])
	}
	return out
}

// hasSub returns the card subquery of has:flag: card(is:flag).
func hasSub(flag string) *query.Sub {
	return &query.Sub{
		Field: FieldCard,
		Child: &query.Term{Field: query.FlagField, Op: query.OpHas, Value: query.Value{Text: flag}},
	}
}

// registeredDecks returns the decks whose registration time meets a date
// term. The column is in Unix seconds.
func (x *Index) registeredDecks(t *query.Term) *roaring.Bitmap {
	out := roaring.New()
	for d, n := range x.s.Seen {
		if query.DateMatch(int64(n), t) {
			out.Add(uint32(d))
		}
	}
	return out
}
