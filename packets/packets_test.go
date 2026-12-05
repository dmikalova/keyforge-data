package packets

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// TestHyperUpper checks the Fisher exact p-values against values that are
// easy to work out by hand.
func TestHyperUpper(t *testing.T) {
	cases := []struct {
		k, n, good, total int
		want              float64
	}{
		// Draw 1 of 10 with 3 good: P(X >= 1) = 3/10.
		{1, 1, 3, 10, 0.3},
		// Draw 2 of 4 with 2 good: P(X = 2) = 1/C(4,2) = 1/6.
		{2, 2, 2, 4, 1.0 / 6},
		// Draw 2 of 4 with 2 good: P(X >= 1) = 1 - P(X = 0) = 1 - 1/6.
		{1, 2, 2, 4, 5.0 / 6},
		{0, 5, 2, 10, 1},
		{3, 2, 5, 10, 0},
	}
	for _, c := range cases {
		if got := HyperUpper(c.k, c.n, c.good, c.total); !near(got, c.want, 1e-12) {
			t.Errorf(
				"HyperUpper(%d, %d, %d, %d) = %g, want %g",
				c.k,
				c.n,
				c.good,
				c.total,
				got,
				c.want,
			)
		}
	}
}

// TestBH checks the Benjamini-Hochberg q-values: the step-up order and the
// monotone minimum.
func TestBH(t *testing.T) {
	got := BH([]float64{0.01, 0.04, 0.03, 0.5}, 0)
	want := []float64{0.04, 0.16 / 3, 0.16 / 3, 0.5}
	for i := range want {
		if !near(got[i], want[i], 1e-12) {
			t.Fatalf("BH = %v, want %v", got, want)
		}
	}
	// More tests than p-values make the q-values larger.
	if q := BH([]float64{0.01}, 10); !near(q[0], 0.1, 1e-12) {
		t.Errorf("BH with m=10 = %v, want 0.1", q)
	}
}

func TestLiftAndLogRatio(t *testing.T) {
	if got := Lift(5, 10, 10, 100); !near(got, 5, 1e-12) {
		t.Errorf("Lift = %g, want 5", got)
	}
	if got := Lift(1, 0, 10, 100); got != 0 {
		t.Errorf("Lift of an empty set = %g, want 0", got)
	}
	if got := LogRatio(true, 0.5, 0.05); !near(got, math.Log(10), 1e-12) {
		t.Errorf("LogRatio present = %g", got)
	}
	if got := LogRatio(false, 0.5, 0.5); got != 0 {
		t.Errorf("LogRatio absent at equal rates = %g, want 0", got)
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

// synthetic makes decks with two of 30 packets each, and filler cards. A
// packet has two anchor cards, and every second packet also has one card
// of a pool of three.
func synthetic(n int) ([]Deck, map[int][]string) {
	rng := rand.New(rand.NewPCG(1, 2))
	const packets = 30
	truth := map[int][]string{}
	var decks []Deck
	for d := range n {
		dk := Deck{ID: fmt.Sprintf("00000000-0000-0000-0000-%012d", d)}
		a := rng.IntN(packets)
		b := (a + 1 + rng.IntN(packets-1)) % packets
		for _, i := range []int{a, b} {
			name := fmt.Sprintf("Packet%02d", i)
			truth[d] = append(truth[d], name)
			dk.Cards = append(
				dk.Cards,
				Copy{Title: name + " Anchor"},
				Copy{Title: name + " Second"},
			)
			if i%2 == 0 {
				dk.Cards = append(
					dk.Cards,
					Copy{Title: fmt.Sprintf("%s Pool %d", name, rng.IntN(3))},
				)
			}
		}
		for len(dk.Cards) < 36 {
			dk.Cards = append(dk.Cards, Copy{Title: fmt.Sprintf("Filler %d", rng.IntN(400))})
		}
		decks = append(decks, dk)
	}
	return decks, truth
}

// TestAnalyze checks the whole method on synthetic decks: the seeds name
// two packets, the analysis finds their decks, and the other packets come
// out as unknown packets.
func TestAnalyze(t *testing.T) {
	decks, truth := synthetic(4000)
	named := []string{"Packet00", "Packet01"}
	var seeds []Seed
	for d := range decks {
		for _, p := range truth[d] {
			if slices.Contains(named, p) && len(seeds) < 6 {
				seeds = append(seeds, Seed{Packet: p, Deck: decks[d].ID})
			}
		}
	}
	r := Analyze(decks, nil, seeds, DefaultOptions())
	byName := map[string]*Packet{}
	unknown := 0
	for _, p := range r.Packets {
		byName[p.Name] = p
		if !p.Known {
			unknown++
		}
	}
	for _, name := range named {
		p := byName[name]
		if p == nil {
			t.Fatalf("no packet %q", name)
		}
		want := 0
		for _, ps := range truth {
			if slices.Contains(ps, name) {
				want++
			}
		}
		if len(p.Decks) != want {
			t.Errorf("%s: %d decks, want %d", name, len(p.Decks), want)
		}
		if len(p.Anchors) != 2 {
			t.Errorf("%s: anchors %+v, want the 2 anchor cards", name, p.Anchors)
		}
	}
	if unknown != 28 {
		t.Errorf("got %d unknown packets, want 28", unknown)
	}
	for d := range decks {
		if got := len(r.Assigned(d)); got != 2 {
			t.Fatalf("deck %d has %d packets, want 2", d, got)
		}
	}
}

// TestPublished checks that the published model of a packet gives the
// log odds of the analysis in every deck.
func TestPublished(t *testing.T) {
	decks, truth := synthetic(4000)
	var seeds []Seed
	for d := range decks {
		for _, p := range truth[d] {
			if p == "Packet00" && len(seeds) < 6 {
				seeds = append(seeds, Seed{Packet: p, Deck: decks[d].ID})
			}
		}
	}
	seeds = append(seeds, Seed{Packet: "Lost", Deck: "missing"})
	r := Analyze(decks, nil, seeds, DefaultOptions())
	pub := r.Published()
	if len(pub) != 2 || pub[0].Name != "Lost" || pub[0].Confidence != "none" ||
		len(pub[0].Cards) != 0 {
		t.Fatalf("published: %+v", pub)
	}
	p := pub[1]
	idx := slices.IndexFunc(r.Packets, func(q *Packet) bool { return q.Name == p.Name })
	found := 0
	for d, dk := range decks {
		has := dk.PacketDeck()
		odds, ok := p.LogOdds(has)
		want := r.Post[d][idx]
		if ok != !math.IsInf(want, -1) || ok && math.Abs(odds-want) > 1e-3 {
			t.Fatalf("deck %d: odds %v %v, want %v", d, odds, ok, want)
		}
		if p.Has(has) {
			found++
		}
	}
	if found != p.Decks || found == 0 {
		t.Errorf("found %d decks, want %d", found, p.Decks)
	}
}

// TestHeldOut checks that the held-out run leaves out about 1 in n of the
// decks, and none for n = 0.
func TestHeldOut(t *testing.T) {
	held := 0
	for i := range 1000 {
		id := fmt.Sprintf("%08x-0000-4000-8000-000000000000", i)
		if heldOut(id, 5) {
			held++
		}
		if heldOut(id, 0) {
			t.Fatalf("%s: n = 0 leaves it out", id)
		}
	}
	if held < 150 || held > 250 {
		t.Errorf("%d of 1000 decks held out, want about 200", held)
	}
}
