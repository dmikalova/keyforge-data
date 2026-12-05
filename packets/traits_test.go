package packets

import (
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/dmikalova/keyforge-data/overlay"
)

// TestNameMatch checks the plural endings and that a trait must be the
// whole packet name.
func TestNameMatch(t *testing.T) {
	cases := []struct {
		feature, packet string
		want            bool
	}{
		{"Moor Wolf", "Moor Wolves", true},
		{"Niffle Kong (token)", "Niffle Kong", true},
		{"Clock", "Clocks", true},
		{TraitFeature("bräkken", 3), "Bräkken", true},
		{TraitFeature("witch", 3), "Witches", true},
		{TraitFeature("weapon", 3), "Brobnar Weapons", false},
		{"Lawful", "Saurian Laws", false},
	}
	for _, c := range cases {
		if got := nameMatch(c.feature, c.packet); got != c.want {
			t.Errorf("nameMatch(%q, %q) = %v, want %v", c.feature, c.packet, got, c.want)
		}
	}
}

// TestFeatures checks the trait features of a deck: each title counts once,
// and the token creature does not count.
func TestFeatures(t *testing.T) {
	d := Deck{Cards: []Copy{
		{Title: "Vulka", Traits: []string{"giant", "bräkken"}},
		{Title: "Vulka", Traits: []string{"giant", "bräkken"}},
		{Title: "Ged Hammer", Traits: []string{"giant", "bräkken"}},
		{Title: "Harmal Atoon", Traits: []string{"giant", "bräkken"}},
		{Title: "Giant Token", Token: true, Traits: []string{"giant"}},
	}}
	f := d.Features()
	for _, want := range []string{"trait:bräkken 3+", "trait:giant 3+", "Giant Token (token)"} {
		if !slices.Contains(f, want) {
			t.Errorf("features %v: no %q", f, want)
		}
	}
	if slices.Contains(f, "trait:giant 4+") {
		t.Errorf("features %v: the token counts", f)
	}
	tr, n, ok := ParseTraitFeature("trait:bräkken 4+")
	if !ok || tr != "bräkken" || n != 4 {
		t.Errorf("parse: %q %d %v", tr, n, ok)
	}
	if _, _, ok := ParseTraitFeature("Vulka"); ok {
		t.Error("parse of a card title: want not ok")
	}
	pd := d.PacketDeck()
	if pd.Token != "Giant Token" || pd.Traits["bräkken"] != 3 || !pd.Cards["Vulka"] {
		t.Errorf("packet deck: %+v", pd)
	}
}

// TestAddRules checks that a group rule links each card to the others, a
// card rule links its cards to the With cards, and a rule that is not
// "Always" adds nothing.
func TestAddRules(t *testing.T) {
	rules := map[string][]string{"Shadys": {"Purse-a-phone"}}
	AddRules([]overlay.Rule{
		{
			Kind:  "fixed",
			Label: "Always together",
			With:  []string{"Shadys", "Purse-a-phone", "Boo!"},
		},
		{
			Kind:  "always",
			Label: "Always with",
			Cards: []string{"Niffle Kong"},
			With:  []string{"Niffle Ape"},
		},
		{Kind: "sometimes", Label: "Sometimes with", Cards: []string{"A"}, With: []string{"B"}},
	}, rules)
	want := map[string][]string{
		"Shadys":        {"Purse-a-phone", "Boo!"},
		"Purse-a-phone": {"Shadys", "Boo!"},
		"Boo!":          {"Shadys", "Purse-a-phone"},
		"Niffle Kong":   {"Niffle Ape"},
	}
	if len(rules) != len(want) {
		t.Errorf("rules: %v", rules)
	}
	for k, v := range want {
		if !slices.Equal(rules[k], v) {
			t.Errorf("rules[%q] = %v, want %v", k, rules[k], v)
		}
	}
}

// TestTraitLinks checks that the cards of a trait link to the trait feature
// of a packet with the trait name, and not to another packet.
func TestTraitLinks(t *testing.T) {
	var decks []Deck
	clock := []string{"clock"}
	for i := range 400 {
		d := Deck{ID: strconv.Itoa(i)}
		for j := range 30 {
			d.Cards = append(d.Cards, Copy{Title: fmt.Sprintf("Filler %d", (i*7+j*13)%300)})
		}
		if i%20 == 0 {
			for _, c := range []string{"Tick-Tock", "Chronometer", "Synchronizer"} {
				d.Cards = append(d.Cards, Copy{Title: c, Traits: clock})
			}
		}
		decks = append(decks, d)
	}
	r := &Result{m: newMatrix(decks, nil), opts: DefaultOptions()}
	b := []int{r.m.idx["Tick-Tock"], r.m.idx["Chronometer"]}
	if got := r.traitLinks(&Packet{Name: "Clocks", Known: true}, 0, b); len(got) != 1 ||
		r.m.names[got[0]] != "trait:clock 3+" {
		t.Errorf("Clocks: %v", got)
	}
	if got := r.traitLinks(&Packet{Name: "Saurian Laws", Known: true}, 0, b); len(got) != 0 {
		t.Errorf("Saurian Laws: %v", got)
	}
}
