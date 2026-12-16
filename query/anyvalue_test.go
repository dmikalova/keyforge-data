package query

import (
	"slices"
	"testing"
)

func anyRegistry(t *testing.T) *Registry[card] {
	t.Helper()
	r, err := NewRegistry([]Field[card]{
		{
			Name: "power", Alias: "p", Kind: KindNumber, AnyValue: true,
			Numbers: func(c card) []Num {
				if c.ctype != "creature" {
					return nil
				}
				return []Num{c.power}
			},
		},
		{
			Name: "armor", Kind: KindNumber, AnyValue: true,
			Numbers: func(c card) []Num { return []Num{{N: c.armor}} },
		},
		{
			Name: "enhance", Kind: KindKeyed, AnyValue: true,
			Values: []string{"aember", "capture"},
			Keyed:  func(c card) map[string]int { return c.enhance },
		},
		{
			Name: "text", Kind: KindText, AnyValue: true,
			Strings: func(c card) []string { return []string{c.text} },
		},
		{
			Name: "house", Kind: KindEnum, Values: []string{"brobnar"},
			Strings: func(c card) []string { return []string{c.house} },
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAnyValue(t *testing.T) {
	r := anyRegistry(t)
	cases := []struct {
		in   string
		want []string
	}{
		{"armor:", []string{"Krump"}},
		{"power:", []string{"Troll", "Urchin", "Krump", "Mimic Gel", "ANT1-10NY"}},
		{"enhance:", []string{"Anger"}},
		{"-enhance:", []string{"Troll", "Urchin", "Krump", "Mimic Gel", "ANT1-10NY"}},
	}
	for _, c := range cases {
		q, err := r.Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.in, err)
			continue
		}
		if q.String() != c.in {
			t.Errorf("Parse(%q).String() = %q", c.in, q.String())
		}
		match := r.Match(q)
		var got []string
		for _, cd := range cards {
			if match(cd) {
				got = append(got, cd.name)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q matches %v, want %v", c.in, got, c.want)
		}
	}
	// A field without AnyValue still wants a value.
	if _, err := r.Parse("house:"); err == nil {
		t.Error(`Parse("house:") = nil error`)
	}
}

func TestColonBeforeComparison(t *testing.T) {
	r := registry(t)
	for in, want := range map[string]string{
		"p:>=6":        "power>=6",
		"ar:<1":        "armor<1",
		"en:>=2":       "enhance>=2",
		"p:=3":         "power=3",
		"k:assault>=2": "keyword:assault>=2",
	} {
		q, err := r.Parse(in)
		if err != nil {
			t.Errorf("Parse(%q): %v", in, err)
			continue
		}
		if q.String() != want {
			t.Errorf("Parse(%q).String() = %q, want %q", in, q.String(), want)
		}
	}
	if _, err := r.Parse("h:>=2"); err == nil {
		t.Error(`Parse("h:>=2") = nil error`)
	}
}
