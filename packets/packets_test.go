package packets

import (
	"math"
	"strings"
	"testing"
)

// TestPoissonUpper checks the Poisson upper tail against values that are
// easy to work out by hand.
func TestPoissonUpper(t *testing.T) {
	cases := []struct {
		k    int
		mu   float64
		want float64
	}{
		{0, 2, 1},
		{1, 2, 1 - math.Exp(-2)},
		{2, 1, 1 - 2*math.Exp(-1)},
		{3, 0, 0},
	}
	for _, c := range cases {
		if got := poissonUpper(c.k, c.mu); math.Abs(got-c.want) > 1e-12 {
			t.Errorf("poissonUpper(%d, %g) = %g, want %g", c.k, c.mu, got, c.want)
		}
	}
}

func TestFoldAndCanonical(t *testing.T) {
	cases := map[string]string{
		"Dark AEmber Vault":   "Dark Æmber Vault",
		"Sark Aember Vault":   "Dark Æmber Vault",
		"Dark Æmber Vault":    "Dark Æmber Vault",
		"Pennys for Aember":   "Pennys for Æmber",
		"Thing From the Deep": "Thing from the Deep",
		" GenKA ":             "GenKA",
	}
	for in, want := range cases {
		if got := Canonical(in); got != want {
			t.Errorf("Canonical(%q) = %q, want %q", in, got, want)
		}
	}
	if got := Fold("Shĭgzisŏ Buggy"); got != "shigziso buggy" {
		t.Errorf("Fold = %q", got)
	}
	if got := Fold("It’s Coming…"); got != "its coming" {
		t.Errorf("Fold = %q", got)
	}
}

func TestReadSeeds(t *testing.T) {
	in := "packet\tdeck_id\tdescription\tcards_guess\n" +
		"Tangaika, Leader\thttps://x/deck-details/AA5668FF-B1BD-4851-9828-623C581E086C\t\t\n" +
		"Treachery\tb0160d50-46ac-4b2c-aea0-207323be8553\tTreat.\tCurse of Confusion\n"
	seeds, err := ReadSeeds(strings.NewReader(in), "f.tsv")
	if err != nil {
		t.Fatal(err)
	}
	if len(seeds) != 3 {
		t.Fatalf("got %d seeds, want 3: %+v", len(seeds), seeds)
	}
	if seeds[0].Packet != "Tangaika" || seeds[1].Packet != "Leader" {
		t.Errorf("packets = %q, %q", seeds[0].Packet, seeds[1].Packet)
	}
	if seeds[0].Deck != "aa5668ff-b1bd-4851-9828-623c581e086c" {
		t.Errorf("deck = %q", seeds[0].Deck)
	}
	if seeds[2].Deck != "b0160d50-46ac-4b2c-aea0-207323be8443" {
		t.Errorf("the typo correction did not apply: %q", seeds[2].Deck)
	}
	if _, err := ReadSeeds(strings.NewReader("h\nX\tno id\n"), "f.tsv"); err == nil {
		t.Error("want an error for a row without a deck ID")
	}
}
