package query

import (
	"slices"
	"testing"
)

// TestAtLeast pins that ":" before a number on a count means that number or
// more, and that the canonical form writes it as ">=".
func TestAtLeast(t *testing.T) {
	r := registry(t)
	cases := []struct {
		in, canon string
		want      []string
	}{
		{"en:2", "enhance>=2", []string{"Anger"}},
		{"en:3", "enhance>=3", nil},
		{"en:capture:1", "enhance:capture>=1", []string{"Anger"}},
		{"k:assault:1", "keyword:assault>=1", []string{"Krump"}},
		{"k:assault:3", "keyword:assault>=3", nil},
		{"k:assault=2", "keyword:assault=2", []string{"Krump"}},
		{"k:assault:2..4", "keyword:assault:2..4", []string{"Krump"}},
		{"p:3", "power:3", []string{"ANT1-10NY"}},
	}
	for _, c := range cases {
		q, err := r.Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.in, err)
			continue
		}
		if q.String() != c.canon {
			t.Errorf("Parse(%q).String() = %q, want %q", c.in, q.String(), c.canon)
		}
		if got := names(t, r, c.in); !slices.Equal(got, c.want) {
			t.Errorf("%q = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestAtLeastNumber(t *testing.T) {
	r, err := NewRegistry([]Field[card]{{
		Name: "armor", Kind: KindNumber, AtLeast: true,
		Numbers: func(c card) []Num { return []Num{{N: c.armor}} },
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{
		"armor:2":    "armor>=2",
		"armor=2":    "armor=2",
		"armor:1..3": "armor:1..3",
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
}
