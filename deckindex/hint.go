package deckindex

import (
	"strings"

	"github.com/dmikalova/keyforge-data/query"
)

// FieldHint returns the field that a bare word of the query names, such as
// "accolade:" for the word accolades, or "". A page that finds no deck
// shows it as "Did you mean accolade:?" (ADR 0015).
func (x *Index) FieldHint(q *query.Query) string {
	if q == nil {
		return ""
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	for _, w := range topWords(q.Root) {
		if w.Quoted {
			continue
		}
		word := strings.ToLower(w.Text)
		for _, name := range []string{word, strings.TrimSuffix(word, "s")} {
			// An alias such as "t" or "h" is too short to read as a field.
			f, ok := x.schema.Field(name)
			if !ok || f.Name != name || f.Hidden || f.Kind == query.KindDirective {
				continue
			}
			if f.Kind == query.KindSub {
				return f.Name + "()"
			}
			return f.Name + ":"
		}
	}
	return ""
}

// topWords returns the bare words of the top AND of a query.
func topWords(n query.Node) []*query.Word {
	switch n := n.(type) {
	case *query.Word:
		return []*query.Word{n}
	case *query.And:
		var out []*query.Word
		for _, c := range n.Children {
			if w, ok := c.(*query.Word); ok {
				out = append(out, w)
			}
		}
		return out
	}
	return nil
}
