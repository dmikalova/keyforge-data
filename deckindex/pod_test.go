package deckindex

import (
	"slices"
	"testing"
)

// TestPodGroup checks pod() of ADR 0015. The fixture pods: deck A has 16
// power in Brobnar (2 Trolls) and 9 in Dis; deck B has 26 power in Dis (the
// maverick Troll and 2 Pitlords).
func TestPodGroup(t *testing.T) {
	x := fixture(t)
	for _, c := range []struct {
		q    string
		want []string
	}{
		{`pod(power>=16)`, []string{deckB, deckA}},
		{`pod(power>=17)`, []string{deckB}},
		{`pod(p=9)`, []string{deckA}},
		{`pod(card(n:troll) power>=20)`, []string{deckB}},
		{`pod(n:troll power>=20)`, []string{deckB}},
		{`pod(troll power>=16)`, []string{deckB, deckA}},
		// house: is the house of the card: the maverick Troll of deck B is
		// a Brobnar card in the Dis pod. deckhouse: is the house of the pod.
		{`pod(h:brobnar power>=16)`, []string{deckB, deckA}},
		{`pod(dh:brobnar power>=16)`, []string{deckA}},
		{`pod(-n:troll power>=9)`, []string{deckA}},
		{`pod(t:creature>=3)`, []string{deckB}},
		{`pod(card(t:creature)>=2)`, []string{deckB, deckA}},
		{`pod(armor>=2)`, []string{deckB}},
		{`pod(amber>=2)`, []string{deckA}},
		{`pod(bonus:capture>=2)`, []string{deckA}},
		{`pod(card(bonus:capture)>=2)`, nil},
		{`pod(power>=16 or amber>=2)`, []string{deckB, deckA}},
		{`-pod(power>=20)`, []string{deckA}},
	} {
		if got := ids(t, x, c.q); !slices.Equal(got, c.want) {
			t.Errorf("%s = %v, want %v", c.q, got, c.want)
		}
	}

	for _, c := range []struct {
		in, want string
		aliases  []string
	}{
		{`pod(t:creature)>=2`, `pod(card(type:creature)>=2)`, []string{oldPodAlias}},
		{`pod(aember>=1)>=2`, `pod(card(amber>=1)>=2)`, []string{oldPodAlias, "aember"}},
		{`pod(power>=16)`, `pod(power>=16)`, nil},
		{`pod(card(trait:giant) power>=20)`, `pod(card(trait:giant) and power>=20)`, nil},
	} {
		q, err := x.Parse(c.in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", c.in, err)
		}
		if got := q.String(); got != c.want {
			t.Errorf("Parse(%q) = %q, want %q", c.in, got, c.want)
		}
		if !slices.Equal(q.Aliases, c.aliases) {
			t.Errorf("Parse(%q) aliases = %v, want %v", c.in, q.Aliases, c.aliases)
		}
	}
	if _, err := x.Parse(`pod(nofield:x)>=2`); err == nil {
		t.Error("an unknown field parses in the old pod()")
	}
}

// TestPodSort checks sort:pod(q).stat: the stat of the best pod that meets
// q, and podbonus: as an alias.
func TestPodSort(t *testing.T) {
	x := fixture(t)
	for _, c := range []struct {
		q    string
		want []string
	}{
		{`sort:pod().power`, []string{deckB, deckA}},
		{`sort:-pod().power`, []string{deckA, deckB}},
		// Deck A: the best pod with no Troll has 9 power. Deck B: its only
		// pod with power has the Troll, so 0.
		{`sort:pod(-n:troll).power`, []string{deckA, deckB}},
		{`sort:pod(card(n:troll)).power`, []string{deckB, deckA}},
		{`sort:pod().amber`, []string{deckA, deckB}},
		{`sort:pod().type:creature`, []string{deckB, deckA}},
		{`sort:pod().bonus:capture`, []string{deckA, deckB}},
		{`podbonus:capture>=2`, []string{deckA}},
		{`podbonus>=1`, []string{deckA}},
	} {
		if got := ids(t, x, c.q); !slices.Equal(got, c.want) {
			t.Errorf("%s = %v, want %v", c.q, got, c.want)
		}
	}

	for _, c := range []struct{ in, want string }{
		{`sort:podbonus:capture`, `sort:pod().bonus:capture`},
		{`sort:-podbonus:capture`, `sort:-pod().bonus:capture`},
		{`podbonus:capture>=2`, `pod(bonus:capture>=2)`},
		{`sort:pod(card(trait:giant) power>=20).P`, `sort:pod(card(trait:giant) and power>=20).power`},
		{`sort:pod().aember`, `sort:pod().amber`},
		{`sort:pod().t:Creature`, `sort:pod().type:creature`},
		{`troll sort:pod().power limit:3`, `troll sort:pod().power limit:3`},
	} {
		q, err := x.Parse(c.in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", c.in, err)
		}
		if got := q.String(); got != c.want {
			t.Errorf("Parse(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	for _, in := range []string{
		`sort:pod`, `sort:pod()`, `sort:pod().name`, `sort:pod().power:3`, `sort:pod().type`,
		`sort:pod().type:nope`, `sort:pod(sort:name).power`, `sort:pod(nofield:x).power`,
	} {
		if _, err := x.Parse(in); err == nil {
			t.Errorf("Parse(%q) has no error", in)
		}
	}
	if keys := x.SortKeys(); !slices.Contains(keys, "pod().bonus:capture") ||
		slices.Contains(keys, "podbonus:capture") || slices.Contains(keys, "pod") {
		t.Errorf("SortKeys = %v", keys)
	}
	q, err := x.Parse(`sort:pod(card(n:troll)).power`)
	if err != nil {
		t.Fatal(err)
	}
	if got := OrderOf(q).Name(); got != `pod(card(name:troll)).power` {
		t.Errorf("Name = %q", got)
	}
}
