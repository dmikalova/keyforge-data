package query

import (
	"strings"
	"testing"
)

// TestFieldPrefix checks that a prefix of one field name names the field,
// and that a prefix of more than one name, or of one letter, does not.
func TestFieldPrefix(t *testing.T) {
	r := anyRegistry(t)
	for src, want := range map[string]string{
		"enh:aember": "enhance:aember",
		"pow>=3":     "power>=3",
		"ARM=1":      "armor=1",
		"ho:brobnar": "house:brobnar",
	} {
		q, err := Parse(src, r)
		if err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		if got := q.String(); got != want {
			t.Errorf("%s = %q, want %q", src, got, want)
		}
	}

	r2, err := NewRegistry([]Field[card]{
		{Name: "power", Kind: KindNumber, Numbers: func(card) []Num { return nil }},
		{Name: "pod", Kind: KindNumber, Numbers: func(card) []Num { return nil }},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(
		"po>=1",
		r2,
	); err == nil ||
		!strings.Contains(err.Error(), "more than one field") {
		t.Errorf("po>=1: %v, want more than one field", err)
	}
	if _, err := Parse("e:aember", r); err == nil {
		t.Error("a one-letter prefix names a field")
	}
}
