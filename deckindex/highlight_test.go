package deckindex

import (
	"context"
	"maps"
	"slices"
	"testing"
)

func TestCardMatches(t *testing.T) {
	x := fixture(t)
	ids := []string{deckA, deckB, deckC, "not-an-id"}

	titles := func(id string, slots []int) []string {
		v, ok := x.Deck(id)
		if !ok {
			t.Fatalf("no deck %s", id)
		}

		var out []string

		for _, c := range v.Cards {
			if slices.Contains(slots, c.Slot) {
				out = append(out, c.Card.Title)
			}
		}

		slices.Sort(out)

		return out
	}

	cases := []struct {
		q    string
		a, b []string
	}{
		{"card(n:troll)", []string{"Troll", "Troll"}, []string{"Troll"}},
		{"type:action", []string{"Library Access", "Library Access"}, []string{"Library Access"}},
		{"counter:doom", []string{"Pitlord"}, []string{"Pitlord", "Pitlord"}},
		{"counter:", []string{"Pitlord"}, []string{"Pitlord", "Pitlord"}},
		{
			"type:creature>=2 card(n:pitlord)",
			[]string{"Pitlord", "Troll", "Troll"},
			[]string{"Pitlord", "Pitlord", "Troll"},
		},
		{"is:maverick", nil, []string{"Troll"}},
		{"bonus:capture", []string{"Library Access"}, nil},
		{"house:dis or card(n:pitlord)", []string{"Pitlord"}, []string{"Pitlord", "Pitlord"}},
		{"-card(n:troll)", nil, nil},
		{"house:dis", nil, nil},
	}

	for _, c := range cases {
		got, err := x.CardMatches(context.Background(), c.q, ids)
		if err != nil {
			t.Fatalf("%s: %v", c.q, err)
		}

		for _, id := range slices.Sorted(maps.Keys(got)) {
			if id != deckA && id != deckB {
				t.Errorf("%s: unexpected deck %s", c.q, id)
			}
		}

		if a := titles(deckA, got[deckA]); !slices.Equal(a, c.a) {
			t.Errorf("%s: deck A %v, want %v", c.q, a, c.a)
		}

		if b := titles(deckB, got[deckB]); !slices.Equal(b, c.b) {
			t.Errorf("%s: deck B %v, want %v", c.q, b, c.b)
		}
	}

	if _, err := x.CardMatches(context.Background(), "card(", ids); err == nil {
		t.Error("bad query: no error")
	}
}
