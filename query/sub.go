package query

import (
	"fmt"
	"strconv"
	"strings"
)

// KindSub is a subquery field: "card(<card query>)>=2". The field's Sub
// schema names the fields inside the parentheses. A deck query uses it to
// ask for the cards of a deck with the card query language.
const KindSub Kind = KindDirective + 1

// Sub is a subquery term: a field, a query in the field's own schema, and
// an optional count. "card(h:dis t:creature)>=8" has the field "card", the
// child "h:dis t:creature", the operator ">=", and the count 8. Without an
// operator the term asks for 1 or more matches.
type Sub struct {
	// Field is the field's full name.
	Field string
	// Child is the subquery.
	Child Node
	// Op is the count operator. It is empty without a count.
	Op Op
	// Count is the count that Op compares.
	Count int
	Pos   Span
}

// Span returns the part of the query that the subquery comes from.
func (n *Sub) Span() Span { return n.Pos }

func (*Sub) node() {}

// Matches reports whether a count of matches satisfies the term. Without an
// operator, 1 or more matches satisfy it.
func (n *Sub) Matches(count int) bool {
	if n.Op == "" {
		return count >= 1
	}
	return compare(count, n.Op, n.Count)
}

func formatSub(n *Sub) string {
	s := n.Field + "(" + format(n.Child, precOr) + ")"
	if n.Op != "" {
		s += string(n.Op) + strconv.Itoa(n.Count)
	}
	return s
}

// subStart reports whether the word token t starts a subquery: a subquery
// field name with "(" right after it.
func (p *parser) subStart(t token) (FieldInfo, bool) {
	if t.anyQuoted {
		return FieldInfo{}, false
	}
	next := p.peek()
	if next.kind != tokLParen || next.pos.Start != t.pos.End {
		return FieldInfo{}, false
	}
	f, ok := p.lookup(t.text)
	if !ok || f.Kind != KindSub || f.Sub == nil {
		return FieldInfo{}, false
	}
	return f, true
}

// sub parses the rest of a subquery after its field name: "(" query ")"
// and an optional count right after the ")". It lifts the directives of the
// subquery out to the outer query, where they must be valid directives.
func (p *parser) sub(t token, f FieldInfo, depth int) (Node, error) {
	n, err := p.subTerm(t, f, depth)
	if err != nil {
		return nil, err
	}
	var dirs []Directive
	n.Child = liftDirectives(n.Child, &dirs)
	var out []Node
	// A subquery of only directives asks nothing, so the term goes.
	if n.Child != nil {
		out = append(out, n)
	}
	for _, d := range dirs {
		dn, err := p.outerDirective(d)
		if err != nil {
			return nil, err
		}
		out = append(out, dn)
	}
	if len(out) == 1 {
		return out[0], nil
	}
	return &And{Children: out, Pos: spanOf(out)}, nil
}

// outerDirective checks a directive of a subquery against the outer schema.
func (p *parser) outerDirective(d Directive) (Node, error) {
	f, ok := p.lookup(d.Name)
	if !ok || f.Kind != KindDirective {
		return nil, &Error{Pos: d.Pos, Msg: d.Name + ": is not a directive of the outer search"}
	}
	val, sign := d.Value, ""
	if f.Signed {
		if rest, ok := strings.CutPrefix(val, "-"); ok {
			val, sign = rest, "-"
		}
	}
	v, err := enumValue(token{pos: d.Pos}, f, val)
	if err != nil {
		return nil, err
	}
	d.Name, d.Value = f.Name, sign+v
	return &directiveNode{d}, nil
}

func (p *parser) subTerm(t token, f FieldInfo, depth int) (*Sub, error) {
	open := p.next()
	if depth >= maxDepth {
		return nil, &Error{Pos: open.pos, Msg: "too many nested parentheses"}
	}
	outer := p.schema
	p.schema = f.Sub
	child, err := p.or(depth + 1)
	p.schema = outer
	if err != nil {
		return nil, err
	}
	closing, ok := p.closeParen()
	if !ok {
		return nil, &Error{Pos: open.pos, Msg: `"(" has no matching ")"`}
	}
	n := &Sub{Field: f.Name, Child: child, Pos: Span{t.pos.Start, closing.pos.End}}
	next := p.peek()
	if next.kind != tokWord || next.pos.Start != closing.pos.End || next.anyQuoted {
		return n, nil
	}
	op, w := readOp(next.text)
	if w == 0 {
		return nil, &Error{Pos: next.pos, Msg: fmt.Sprintf("unexpected %q", next.text)}
	}
	count, err := strconv.Atoi(next.text[w:])
	if err != nil || count < 0 {
		return nil, &Error{
			Pos: next.pos,
			Msg: fmt.Sprintf("%s() takes a count like >=2, not %q", f.Name, next.text),
		}
	}
	p.next()
	n.Op, n.Count = op, count
	n.Pos.End = next.pos.End
	return n, nil
}
