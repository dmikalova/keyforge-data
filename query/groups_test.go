package query

import (
	"slices"
	"testing"
)

// TestKeyGroups checks that a key group of a keyed field matches the sum
// of its member keys: "en:house" finds a card with any house enhancement.
func TestKeyGroups(t *testing.T) {
	type item struct {
		name    string
		enhance map[string]int
	}
	r, err := NewRegistry([]Field[item]{{
		Name: "enhance", Alias: "en", Kind: KindKeyed,
		Values:    []string{"aember", "draw", "house", "brobnar", "dis"},
		Keyed:     func(i item) map[string]int { return i.enhance },
		KeyGroups: map[string][]string{"house": {"brobnar", "dis"}},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	items := []item{
		{"A", map[string]int{"aember": 2}},
		{"B", map[string]int{"brobnar": 1}},
		{"C", map[string]int{"dis": 1, "brobnar": 1, "draw": 1}},
		{"D", nil},
	}
	cases := []struct {
		in   string
		want []string
	}{
		{"en:house", []string{"B", "C"}},
		{"en:house>=2", []string{"C"}},
		{"en:house=0", []string{"A", "D"}},
		{"-en:house", []string{"A", "D"}},
		{"en:brobnar", []string{"B", "C"}},
		{"en:dis", []string{"C"}},
		// The total does not count a group twice.
		{"en>=3", []string{"C"}},
		{"en>=4", nil},
	}
	for _, c := range cases {
		q, err := r.Parse(c.in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", c.in, err)
		}
		match := r.Match(q)
		var got []string
		for _, i := range items {
			if match(i) {
				got = append(got, i.name)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q matches %v, want %v", c.in, got, c.want)
		}
	}
}
