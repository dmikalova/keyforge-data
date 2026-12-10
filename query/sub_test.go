package query

import (
	"strings"
	"testing"
)

// deckSchema is a deck language with a "card" subquery in the test card
// language, and a deck name field.
type deckSchema struct{ fields []FieldInfo }

func (s deckSchema) Field(name string) (FieldInfo, bool) {
	for _, f := range s.fields {
		if f.Name == name || f.Alias == name {
			return f, true
		}
	}
	return FieldInfo{}, false
}

func (s deckSchema) Fields() []FieldInfo { return s.fields }

func newDeckSchema(t *testing.T) deckSchema {
	t.Helper()
	return deckSchema{fields: []FieldInfo{
		{Name: "name", Alias: "n", Kind: KindName, Bare: true},
		{Name: "card", Kind: KindSub, Sub: registry(t)},
		{Name: "set", Alias: "s", Kind: KindEnum, Values: []string{"aoa", "wc"}},
	}}
}

func TestSubParse(t *testing.T) {
	s := newDeckSchema(t)
	cases := []struct {
		src, want string
	}{
		{`card("library access")`, `card("library access")`},
		{`card(h:dis t:creature)>=8`, `card(house:dis and type:creature)>=8`},
		{`-card(n:"key abduction") s:aoa`, `-card(name:"key abduction") and set:aoa`},
		{`card(p>=5)>=3 or card(h:logos)=0`, `card(power>=5)>=3 or card(house:logos)=0`},
		{`card(h:dis or h:logos)`, `card(house:dis or house:logos)`},
		// "card" without "(" right after it is a bare word.
		{`card`, `card`},
		{`card (n:x)`, `card and name:x`},
	}
	for _, c := range cases {
		q, err := Parse(c.src, s)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.src, err)
			continue
		}
		if got := q.String(); got != c.want {
			t.Errorf("Parse(%q).String() = %q, want %q", c.src, got, c.want)
		}
		again, err := Parse(q.String(), s)
		if err != nil {
			t.Errorf("Parse(%q): %v", q.String(), err)
			continue
		}
		if shape(again) != shape(q) {
			t.Errorf("round trip of %q: %s != %s", c.src, shape(again), shape(q))
		}
	}
}

func TestSubErrors(t *testing.T) {
	s := newDeckSchema(t)
	cases := []struct {
		src, want string
	}{
		{`card(set:aoa)`, `unknown field "set"`},
		{`card(h:dis)>=x`, `takes a count`},
		{`card(h:dis)abc`, `unexpected "abc"`},
	}
	for _, c := range cases {
		_, err := Parse(c.src, s)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("Parse(%q) = %v, want an error with %q", c.src, err, c.want)
		}
	}
}

func TestSubMatches(t *testing.T) {
	cases := []struct {
		op    Op
		count int
		n     int
		want  bool
	}{
		{"", 0, 0, false},
		{"", 0, 1, true},
		{OpGe, 3, 2, false},
		{OpGe, 3, 3, true},
		{OpEq, 0, 0, true},
		{OpLt, 2, 1, true},
	}
	for _, c := range cases {
		n := &Sub{Op: c.op, Count: c.count}
		if got := n.Matches(c.n); got != c.want {
			t.Errorf("Sub{%s %d}.Matches(%d) = %v, want %v", c.op, c.count, c.n, got, c.want)
		}
	}
}

func TestSubLiftsDirectives(t *testing.T) {
	s := newDeckSchema(t)
	s.fields = append(
		s.fields,
		FieldInfo{Name: "sort", Kind: KindDirective, Values: []string{"name", "power"}},
	)
	for _, c := range []struct{ src, want string }{
		{`card(h:dis sort:power)`, `card(house:dis) sort:power`},
		{`card(h:dis sort:power)>=2 s:aoa`, `card(house:dis)>=2 and set:aoa sort:power`},
		{`-card(sort:name)`, `sort:name`},
	} {
		q, err := Parse(c.src, s)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.src, err)
			continue
		}
		if got := q.String(); got != c.want {
			t.Errorf("Parse(%q).String() = %q, want %q", c.src, got, c.want)
		}
	}
	for _, src := range []string{`card(seed:1)`, `card(sort:random)`} {
		if _, err := Parse(src, s); err == nil {
			t.Errorf("Parse(%q): no error, want one: the outer search has no such directive", src)
		}
	}
}
