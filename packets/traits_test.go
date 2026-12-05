package packets

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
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

// TestReadRules checks that a rule goes both ways.
func TestReadRules(t *testing.T) {
	dir := t.TempDir()
	body := "card\twith\tnote\nShadys\tPurse-a-phone, Boo!\tnote\n"
	if err := os.WriteFile(filepath.Join(dir, RulesFile), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	rules := map[string][]string{"Shadys": {"Purse-a-phone"}}
	if err := ReadRules(dir, rules); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rules["Shadys"], []string{"Purse-a-phone", "Boo!"}) ||
		!slices.Equal(rules["Boo!"], []string{"Shadys"}) {
		t.Errorf("rules: %v", rules)
	}
	seeds, err := ReadSeedDir(dir)
	if err != nil || len(seeds) != 0 {
		t.Errorf("the rules file is not a seed file: %v %v", seeds, err)
	}
	if err := ReadRules(t.TempDir(), rules); err != nil {
		t.Errorf("missing file: %v", err)
	}
}
