package deckindex

import (
	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/query"
)

// FieldProphecy is the deck group of the prophecy cards (ADR 0015). A
// prophecy card has one prophecy on each side.
// prophecy("forge ahead" and "stars aligned") matches a deck with a
// prophecy card that has both. A name term matches a card when one of its
// sides matches. Only the decks of snapshot.ProphecyPairs can match.
const FieldProphecy = "prophecy"

// prophecySchema is the schema inside prophecy(): the name of a side.
type prophecySchema struct{}

var prophecyName = query.FieldInfo{Name: FieldName, Alias: "n", Kind: query.KindName, Bare: true}

func (prophecySchema) Field(name string) (query.FieldInfo, bool) {
	if name == prophecyName.Name || name == prophecyName.Alias {
		return prophecyName, true
	}
	return query.FieldInfo{}, false
}

func (prophecySchema) Fields() []query.FieldInfo { return []query.FieldInfo{prophecyName} }

// prophecy matches a prophecy() group. A count counts the prophecy cards.
func (x *Index) prophecy(st *stop, n *query.Sub) *roaring.Bitmap {
	cards := x.prophecyCards(st, n.Child)
	if n.Op == "" {
		return x.slotDecks(st, cards)
	}
	counts := make([]uint16, len(x.s.DeckIDs))
	addSlots(st, counts, cards, 1)
	return counted(st, counts, n.Matches)
}

// prophecyCards returns the first slot of each prophecy card that matches
// a node of a prophecy() group.
func (x *Index) prophecyCards(st *stop, n query.Node) *roaring.Bitmap {
	switch n := n.(type) {
	case *query.And:
		return x.and(
			st,
			n.Children,
			func() *roaring.Bitmap { return x.prophecyAll(st).Clone() },
			x.prophecyCards,
		)
	case *query.Or:
		out := roaring.New()
		for _, c := range n.Children {
			out.Or(x.prophecyCards(st, c))
		}
		return out
	case *query.Not:
		return roaring.AndNot(x.prophecyAll(st), x.prophecyCards(st, n.Child))
	case *query.Word:
		// A bare word is a name: the text of a prophecy is not searched.
		return x.prophecySides(st, &query.Term{
			Field: FieldName, Op: query.OpHas,
			Value: query.Value{Text: n.Text, Quoted: n.Quoted}, Pos: n.Pos,
		})
	case *query.Term:
		return x.prophecySides(st, n)
	}
	return roaring.New()
}

// prophecySides returns the first slot of each prophecy card with a side
// that matches the name term t.
func (x *Index) prophecySides(st *stop, t *query.Term) *roaring.Bitmap {
	sides := x.printMatch(st, t)
	out := roaring.New()
	x.eachPair(st, func(a, b uint32) {
		if sides.Contains(a) || sides.Contains(b) {
			out.Add(a)
		}
	})
	return out
}

// prophecyAll returns the first slot of every prophecy card.
func (x *Index) prophecyAll(st *stop) *roaring.Bitmap {
	out := roaring.New()
	x.eachPair(st, func(a, _ uint32) { out.Add(a) })
	return out
}

// pairProphecy rewrites the old card(x pair:y) to prophecy(x and y). It
// returns n when the card() is not one of the forms that it rewrites: a
// name and a pair term, or one pair term, without a count.
func pairProphecy(n *query.Sub) (query.Node, bool) {
	if n.Op != "" {
		return n, false
	}
	var pair *query.Term
	var other query.Node
	switch c := n.Child.(type) {
	case *query.Term:
		pair = c
	case *query.And:
		if len(c.Children) != 2 {
			return n, false
		}
		for _, ch := range c.Children {
			if t, ok := ch.(*query.Term); ok && t.Field == FieldPair {
				pair = t
				continue
			}
			other = ch
		}
	default:
		return n, false
	}
	if pair == nil || pair.Field != FieldPair || pair.Op != query.OpHas && pair.Op != query.OpEq ||
		other != nil && !isSideName(other) {
		return n, false
	}
	side := sideNode(pair)
	child := side
	if other != nil {
		child = &query.And{Children: []query.Node{other, side}, Pos: n.Pos}
	}
	return &query.Sub{Field: FieldProphecy, Child: child, Pos: n.Pos}, true
}

// isSideName reports whether a node of a card() is a name of one side: a
// bare word, or a name: or name= term.
func isSideName(n query.Node) bool {
	switch n := n.(type) {
	case *query.Word:
		return true
	case *query.Term:
		return n.Field == FieldName && (n.Op == query.OpHas || n.Op == query.OpEq)
	}
	return false
}

// sideNode returns the prophecy() node of a pair term: a quoted word for
// pair:, and a name= term for pair=.
func sideNode(t *query.Term) query.Node {
	if t.Op == query.OpHas {
		return &query.Word{Text: t.Value.Text, Quoted: true, Pos: t.Pos}
	}
	return &query.Term{Field: FieldName, Op: t.Op, Value: t.Value, Pos: t.Pos}
}
