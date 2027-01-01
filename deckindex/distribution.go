package deckindex

import (
	"github.com/dmikalova/keyforge-data/query"
)

// Distribution returns the number of decks with each value of a countable
// field: out[n] is the number of decks with the value n. The field is a
// query field that takes a number compare, such as "power", "amber",
// "type:creature", "bonus:draw", "keyword:assault" or "card(ability:fight)".
// One pass over the index gets all the values, where a search per value
// reads the index once for each. ok is false for a field without a count.
func (x *Index) Distribution(field string) (out []int, ok bool) {
	q, err := x.Parse(field + ">=0")
	if err != nil {
		return nil, false
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	vals, ok := x.values(q.Root)
	if !ok {
		return nil, false
	}
	if vals == nil {
		return []int{len(x.s.DeckIDs)}, true
	}
	for _, n := range vals {
		for int(n) >= len(out) {
			out = append(out, 0)
		}
		out[n]++
	}
	return out, true
}

// values returns the value of each deck for a count node of a query, such
// as the "power>=0" of the field "power". A nil slice with ok means a stat
// that no deck has: every deck has 0. The caller holds the read lock.
func (x *Index) values(n query.Node) ([]uint16, bool) {
	switch n := n.(type) {
	case *query.Sub:
		if n.Field == FieldPod || n.Op == "" {
			return nil, false
		}
		if key, ok := flagStat(n); ok {
			return x.statValues(key), true
		}
		counts := make([]uint16, len(x.s.DeckIDs))
		addSlots(nil, counts, x.slots(nil, n.Child), 1)
		return counts, true
	case *query.Term:
		return x.termValues(n)
	}
	return nil, false
}

// termValues returns the value of each deck for a count term.
func (x *Index) termValues(t *query.Term) ([]uint16, bool) {
	switch t.Field {
	case query.FlagField:
		if key, ok := countFlags[t.Key]; ok {
			return x.statValues(key), true
		}
		return nil, false
	case FieldType:
		if t.Key != "" {
			return x.statValues(statType + query.Normalize(t.Key)), true
		}
	case FieldRarity:
		if t.Key != "" {
			return x.statValues(statRarity + query.Normalize(t.Key)), true
		}
	case FieldBonus:
		if t.Key == "" {
			return x.statValues(statBonus), true
		}
		return x.bonusCounts(nil, t.Key), true
	case FieldKeyword, FieldTrait:
		if t.Key != "" {
			return x.cardCounts(nil, t), true
		}
	case FieldCounter:
		return x.cardCounts(nil, t), true
	case FieldAccolade:
		return x.statValues(statAccolades), true
	}
	if t.Field == FieldAmber && t.Key == "" {
		return x.amberTotals(nil).values(), true
	}
	for _, f := range numberFields {
		if t.Field == f.name {
			return x.statValues(f.stat), true
		}
	}
	return nil, false
}

// statValues returns the values of a stat column, or nil for a stat that
// no deck has.
func (x *Index) statValues(key string) []uint16 {
	col := x.statCol(key)
	if col == nil {
		return nil
	}
	return col.values()
}
