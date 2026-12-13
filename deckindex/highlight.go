package deckindex

import (
	"context"
	"strconv"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/query"
)

// CardMatches returns, for each deck of ids, the slots (Copy.Slot) of the
// copies that a card condition of the query matches. A card condition is a
// card() subquery, or a deck term that counts cards: type:creature>=12,
// keyword:elusive, trait:giant, rarity:rare, bonus:capture and is:maverick.
// A condition under a NOT matches no copy. A deck without a matching copy,
// or an unknown ID, has no entry.
func (x *Index) CardMatches(
	ctx context.Context,
	src string,
	ids []string,
) (_ map[string][]int, err error) {
	q, err := x.Parse(src)
	if err != nil {
		return nil, err
	}

	conds := cardConds(q.Root, nil)
	if len(conds) == 0 {
		return nil, nil
	}

	x.mu.RLock()
	defer x.mu.RUnlock()

	st := newStop(ctx)

	defer func() {
		if e := stopErr(recover()); e != nil {
			err = e
		}
	}()

	sets := make([]*roaring.Bitmap, len(conds))
	for i, c := range conds {
		sets[i] = x.slots(st, c)
	}

	out := map[string][]int{}

	for _, id := range ids {
		key, ok := ParseID(id)
		if !ok {
			continue
		}

		d, ok := x.byID.find(x.s.DeckIDs, key)
		if !ok {
			continue
		}

		for i := range uint32(Stride) {
			slot := d*Stride + i
			if x.s.SlotPrint[slot] == 0 {
				continue
			}

			for _, s := range sets {
				if s.Contains(slot) {
					out[id] = append(out[id], int(i))

					break
				}
			}
		}
	}

	return out, nil
}

// cardConds adds the card conditions of n to out: the child of each card()
// and the card form of each deck term that counts cards. It skips a NOT.
func cardConds(n query.Node, out []query.Node) []query.Node {
	switch n := n.(type) {
	case *query.And:
		for _, c := range n.Children {
			out = cardConds(c, out)
		}
	case *query.Or:
		for _, c := range n.Children {
			out = cardConds(c, out)
		}
	case *query.Sub:
		if n.Field == FieldCard {
			out = append(out, n.Child)
		}
	case *query.Term:
		if c := cardCond(n); c != nil {
			out = append(out, c)
		}
	}

	return out
}

// cardCond returns the card condition of a deck term that counts cards, or
// nil: type:creature>=12 is card(type:creature), and is:maverick is
// card(is:maverick).
func cardCond(t *query.Term) query.Node {
	has := func(field, key string, v query.Value) query.Node {
		return &query.Term{Field: field, Key: key, Op: query.OpHas, Value: v, Pos: t.Pos}
	}

	switch {
	case t.Field == query.FlagField && t.Key == "" && t.Op == query.OpHas:
		flag := query.Normalize(t.Value.Text)
		if _, ok := countFlags[flag]; ok {
			return has(query.FlagField, "", query.Value{Text: flag})
		}
	case liftFields[t.Field] && t.Key != "":
		return has(t.Field, "", query.Value{Text: t.Key})
	case t.Field == FieldBonus && t.Key != "":
		one := query.Value{Text: strconv.Itoa(1), Num: 1}

		return &query.Term{Field: FieldBonus, Key: t.Key, Op: query.OpGe, Value: one, Pos: t.Pos}
	}

	return nil
}
