package deckindex

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/query"
)

// The fields of the user terms. A user term matches decks by the data of the
// person who searches: the decks that they marked as theirs (is:mine), the
// decks with one of their tags (tag:), the decks with a text in their
// note (note:) and the values of their custom fields (my.wins>=3). The user: term matches the decks that another person marked
// as theirs, when that person shares their decks. The index does not hold this data. The caller of SearchFor
// gives the decks of each user term.
const (
	FieldTag  = "tag"
	FieldNote = "note"
	FieldUser = "user"
	// FlagMine is the deck flag of the decks that the person marked as
	// theirs.
	FlagMine = "mine"
)

// UserTerm is one user term of a query.
type UserTerm struct {
	// Field is query.FlagField for is:mine, FieldTag, FieldNote,
	// FieldUser, or the my. name of a custom field, such as "my.wins".
	Field string
	// Value is FlagMine for is:mine, and the text of the term for tag:,
	// note:, user: and a custom field.
	Value string
	// Op is the operator of a custom field term. The other terms leave it
	// empty.
	Op query.Op
	// Num is the number of a custom field compare, such as 3 in my.wins>=3.
	Num int
	// Count is true for a custom field compare with <, <=, > or >=. Then
	// the field must be a number field.
	Count bool
}

// The custom deck fields of a person (ADR 0015): my.<key>.
const (
	// MyPrefix starts the name of a private field in a query.
	MyPrefix = query.MyPrefix
	// MaxFieldName is the most characters of the key of a custom field.
	MaxFieldName = 32
)

// reservedFields are the my. keys that a custom field cannot take.
var reservedFields = []string{"tag", "tags", "note", "notes"}

// CustomFieldName reports whether key can be the search key of a custom
// field: 1 to MaxFieldName characters for which query.NameRune is true, in
// lower case, and not a built-in my. field. FieldKey makes a key from a name.
func CustomFieldName(key string) bool {
	if key == "" || utf8.RuneCountInString(key) > MaxFieldName ||
		slices.Contains(reservedFields, key) || strings.ToLower(key) != key {
		return false
	}
	for _, r := range key {
		if !query.NameRune(r) {
			return false
		}
	}
	return true
}

// FieldKey returns the search key of the name of a custom field: the name
// in lower case, with _ for each run of characters that a query name cannot
// have, such as a space. "Box Spot" is box_spot, and the search reads it as
// my.box_spot. The key is "" for a name without a letter, digit or symbol.
func FieldKey(name string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(name) {
		if !query.NameRune(r) || r == '_' {
			gap = b.Len() > 0
			continue
		}
		if gap {
			b.WriteByte('_')
			gap = false
		}
		b.WriteRune(r)
	}
	return b.String()
}

// customField returns the field info of a my. field name, such as
// "my.wins". A custom field takes text (my.location:"box 3", my.location:)
// and a number compare (my.wins>=3).
func customField(name string) (query.FieldInfo, bool) {
	rest, ok := strings.CutPrefix(name, MyPrefix)
	if ok && rest == query.MyLocation+query.MyStatus {
		// The status of the copies of the Location field: text, no count.
		return query.FieldInfo{Name: name, Kind: query.KindText}, true
	}
	if !ok || !CustomFieldName(rest) {
		return query.FieldInfo{}, false
	}
	return query.FieldInfo{Name: name, Kind: query.KindText, Counted: true}, true
}

// UserDecks returns the IDs of the decks that a user term matches. A deck
// ID that the index does not have does not match.
type UserDecks func(ctx context.Context, t UserTerm) ([]string, error)

// UserTerms returns the user terms of a query, once each, in query order.
// A card subquery has no user terms.
func UserTerms(q *query.Query) []UserTerm {
	if q == nil {
		return nil
	}
	var out []UserTerm
	var walk func(query.Node)
	walk = func(n query.Node) {
		switch n := n.(type) {
		case *query.And:
			for _, c := range n.Children {
				walk(c)
			}
		case *query.Or:
			for _, c := range n.Children {
				walk(c)
			}
		case *query.Not:
			walk(n.Child)
		case *query.Term:
			if t, ok := userTerm(n); ok && !slices.Contains(out, t) {
				out = append(out, t)
			}
		}
	}
	walk(q.Root)
	return out
}

// userTerm returns the user term of a query term.
func userTerm(t *query.Term) (UserTerm, bool) {
	switch t.Field {
	case FieldMyTag, FieldTag:
		return UserTerm{Field: FieldTag, Value: t.Value.Text}, true
	case FieldMyNote, FieldNote:
		return UserTerm{Field: FieldNote, Value: t.Value.Text}, true
	case FieldUser:
		if t.Value.Text == userMe {
			return UserTerm{Field: query.FlagField, Value: FlagMine}, true
		}
		return UserTerm{Field: t.Field, Value: t.Value.Text}, true
	case query.FlagField:
		if query.Normalize(t.Value.Text) == FlagMine {
			return UserTerm{Field: query.FlagField, Value: FlagMine}, true
		}
	default:
		if _, ok := customField(t.Field); ok {
			count := t.Op == query.OpLt || t.Op == query.OpLe || t.Op == query.OpGt ||
				t.Op == query.OpGe
			return UserTerm{
				Field: t.Field, Value: t.Value.Text, Op: t.Op, Num: t.Value.Num, Count: count,
			}, true
		}
	}
	return UserTerm{}, false
}

// hasUserTerm reports whether a node has a user term.
func hasUserTerm(n query.Node) bool {
	switch n := n.(type) {
	case *query.And:
		return slices.ContainsFunc(n.Children, hasUserTerm)
	case *query.Or:
		return slices.ContainsFunc(n.Children, hasUserTerm)
	case *query.Not:
		return hasUserTerm(n.Child)
	case *query.Term:
		_, ok := userTerm(n)
		return ok
	}
	return false
}

// userDecks asks for the decks of each user term of a query. It runs before
// the search takes the read lock, so a slow lookup does not hold up a delta
// apply. A nil user matches no deck.
func userDecks(ctx context.Context, q *query.Query, user UserDecks) (map[UserTerm][]string, error) {
	terms := UserTerms(q)
	if len(terms) == 0 {
		return nil, nil
	}
	out := make(map[UserTerm][]string, len(terms))
	for _, t := range terms {
		if user == nil {
			out[t] = nil
			continue
		}
		ids, err := user(ctx, t)
		if err != nil {
			return nil, err
		}
		out[t] = ids
	}
	return out, nil
}

// deckSet returns the bitmap of the decks with the IDs. The caller holds the
// read lock.
func (x *Index) deckSet(ids []string) *roaring.Bitmap {
	bm := roaring.New()
	for _, id := range ids {
		key, ok := ParseID(id)
		if !ok {
			continue
		}
		if d, ok := x.byID.find(x.s.DeckIDs, key); ok {
			bm.Add(d)
		}
	}
	return bm
}
