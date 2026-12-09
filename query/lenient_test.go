package query

import (
	"testing"
)

// checkFixes checks that each query parses to the canonical form, and that
// the canonical form parses to the same AST.
func checkFixes(t *testing.T, s Schema, cases []struct{ in, want string }) {
	t.Helper()
	for _, c := range cases {
		q, err := Parse(c.in, s)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.in, err)
			continue
		}
		if got := q.String(); got != c.want {
			t.Errorf("Parse(%q).String() = %q, want %q", c.in, got, c.want)
			continue
		}
		again, err := Parse(q.String(), s)
		if err != nil {
			t.Errorf("Parse(%q): %v", q.String(), err)
			continue
		}
		if shape(again) != shape(q) || again.String() != q.String() {
			t.Errorf("round trip of %q: %s != %s", c.in, shape(again), shape(q))
		}
	}
}

func TestSpaceAroundTheOperator(t *testing.T) {
	checkFixes(t, registry(t), []struct{ in, want string }{
		{"h: dis", "house:dis"},
		{"h: dis t: creature", "house:dis and type:creature"},
		{`x: "steal 1"`, `text:"steal 1"`},
		{"p >= 3", "power>=3"},
		{"p>= 3", "power>=3"},
		{"p >=3", "power>=3"},
		{"p = x", "power=x"},
		{"h : dis", "house:dis"},
		{"k:assault >= 2", "keyword:assault>=2"},
		{"k:assault>= 2", "keyword:assault>=2"},
		{"k: assault", "keyword:assault"},
		{"is: gigantic", "is:gigantic"},
		{"sort: power troll", "troll sort:power"},
		// The space does not join a term, an operator, or a parenthesis.
		{"x: h:dis", "text: and house:dis"},
		{"x: or troll", "text: or troll"},
		{"(x:) troll", "text: and troll"},
		{"x:", "text:"},
		// A bare word that is not a field name stays a bare word.
		{"troll >= 3", "troll and >= and 3"},
	})
}

func TestMissingCloseParen(t *testing.T) {
	checkFixes(t, newDeckSchema(t), []struct{ in, want string }{
		{"(n:a or n:b", "name:a or name:b"},
		{"(n:a or n:b) and (s:aoa or s:wc", "(name:a or name:b) and (set:aoa or set:wc)"},
		{"card(h:dis", "card(house:dis)"},
		{"card(h:dis or (t:creature", "card(house:dis or type:creature)"},
		{"card(p>=5) and card(is:gigantic", "card(power>=5) and card(is:gigantic)"},
	})
}

func TestStrayCloseParen(t *testing.T) {
	checkFixes(t, newDeckSchema(t), []struct{ in, want string }{
		{"troll)", "troll"},
		{")troll", "troll"},
		{"card(h:dis))", "card(house:dis)"},
		{"card(h:dis)) s:aoa", "card(house:dis) and set:aoa"},
		{"(n:a or n:b)) s:wc", "(name:a or name:b) and set:wc"},
	})
}

func TestStrayAnd(t *testing.T) {
	checkFixes(t, registry(t), []struct{ in, want string }{
		{"and troll", "troll"},
		{"troll and", "troll"},
		{"troll and and h:dis", "troll and house:dis"},
		{"(and troll)", "troll"},
		{"troll or and h:dis", "troll or house:dis"},
		{" and sort:power", "sort:power"},
		{" and ", ""},
		{"and and", ""},
	})
}

func TestEmptyListValues(t *testing.T) {
	checkFixes(t, newDeckSchema(t), []struct{ in, want string }{
		{"card(is:gigantic,eviltwin,)", "card(is:gigantic,eviltwin)"},
		{"card(p>=5 is:gigantic,eviltwin,)", "card(power>=5 and is:gigantic,eviltwin)"},
		{"s:aoa,,wc", "set:aoa,wc"},
		{"s:,aoa", "set:aoa"},
		{"s:aoa,", "set:aoa"},
		{"card(k:elusive,,taunt)", "card(keyword:elusive,taunt)"},
	})
}

func TestNameTakesTheBareWords(t *testing.T) {
	checkFixes(t, newDeckSchema(t), []struct{ in, want string }{
		{"n:scrivener favian s:aoa", `name:"scrivener favian" and set:aoa`},
		{"name: scrivener favian", `name:"scrivener favian"`},
		{"n:a b c or n:d", `name:"a b c" or name:d`},
		{"n:a b (s:wc)", `name:"a b" and set:wc`},
		{"n:a b -s:wc", `name:"a b" and -set:wc`},
		{"n:a b and c", `name:"a b" and c`},
		{"n:a b card(h:dis)", `name:"a b" and card(house:dis)`},
		{"card(n:sp ft h:dis)", `card(name:"sp ft" and house:dis)`},
		{"card(n:a b p >= 3)", `card(name:"a b" and power>=3)`},
		// Only the words right after a name join it.
		{"a n:b", "a and name:b"},
		{`n:a "b c"`, `name:a and "b c"`},
		{`n:"a" b`, `name:"a" and b`},
		{"n=a b", `name="a b"`},
	})
}

func TestCanonValues(t *testing.T) {
	sets := [][]string{
		{"ageofascension", "AoA", "Age of Ascension"},
		{"menagerie", "Men", "Menagerie"},
		{"massmutation", "MM", "Mass Mutation"},
	}
	var values []string
	for _, g := range sets {
		values = append(values, g...)
	}
	s := deckSchema{fields: []FieldInfo{
		{Name: "name", Alias: "n", Kind: KindName, Bare: true},
		{Name: "set", Alias: "s", Kind: KindEnum, Values: values, Canon: CanonOf(sets...)},
	}}
	checkFixes(t, s, []struct{ in, want string }{
		{"s:men n:scrivener", "set:menagerie and name:scrivener"},
		{"set:MEN", "set:menagerie"},
		{"s:aoa,mm", "set:ageofascension,massmutation"},
		{`s:"age of ascension"`, "set:ageofascension"},
		// The code and the slug of one set are one match.
		{"s:me", "set:menagerie"},
		{"s:ma", "set:massmutation"},
	})
	if _, err := Parse("s:m", s); err == nil {
		t.Error(`Parse("s:m") is ok, want an error: two sets start with m`)
	}
}

func TestCanonOf(t *testing.T) {
	got := CanonOf([]string{"windsofexchange", "WoE", "Winds of Exchange"}, nil)
	for _, k := range []string{"woe", "windsofexchange"} {
		if got[k] != "windsofexchange" {
			t.Errorf("CanonOf()[%q] = %q, want windsofexchange", k, got[k])
		}
	}
	if keys := len(got); keys != 2 {
		t.Errorf("CanonOf() has %d keys, want 2", keys)
	}
}

func TestDirectivesAfterAnOr(t *testing.T) {
	r := registry(t)
	q, err := r.Parse("(h:dis or h:logos) sort:power")
	if err != nil {
		t.Fatal(err)
	}
	want := "(house:dis or house:logos) sort:power"
	if got := q.String(); got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
	again, err := r.Parse(want)
	if err != nil || again.String() != want || len(again.Directives) != 1 {
		t.Fatalf("Parse(%q) = %v, %v", want, again, err)
	}
}
