package packets

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
)

// testRules parses rule files from text.
func testRules(t *testing.T, list, cards, sources string) (*Rules, error) {
	t.Helper()
	tl, err := parseTable(strings.NewReader(list), PacketListFile, "packet", "pool_min")
	if err != nil {
		t.Fatal(err)
	}
	tc, err := parseTable(strings.NewReader(cards), PacketCardsFile, "packet", "card", "role")
	if err != nil {
		t.Fatal(err)
	}
	ts, err := parseTable(strings.NewReader(sources), CardSourcesFile, "card", "source")
	if err != nil {
		t.Fatal(err)
	}
	return parseRules(tl, tc, ts)
}

const (
	testList = "packet\tdescription\tpool_min\ttitular\tnote\textra\n" +
		"Pennys for Aember\tPennies.\t\t\tanalysis\tx\n" +
		"Dark Æmber Vault\t\t2\t\t\n" +
		"Leader\t\t1\tyes\t\n" +
		"Bräkken\t\t3\t\t\n"
	testCards = "note\tpacket\tcard\trole\tlegacy\n" +
		"analysis\tPennys for Æmber\tBad Penny\tanchor\t\n" +
		"\tPennys for Æmber\tRad Penny\tcore\t\n" +
		"\tPennys for Æmber\tOne Last Job\tcore\t\n" +
		"\tDark Æmber Vault\tDark Æmber Vault\tanchor\t\n" +
		"\tDark Æmber Vault\tRad Penny\tpool\tno\n" +
		"\tDark Æmber Vault\tTrimble\tpool\t\n" +
		"\tDark Æmber Vault\tSnarette\tpool\tOnly\n" +
		"\tLeader\tEldest Bear\tanchor\t\n" +
		"\tBräkken\tHallafest\tcore\t\n" +
		"\tBräkken\tBräkken\ttrait\t\n" +
		"\tBräkken\tMiasma\tignore\t\n"
	testSources = "card\tsource\tnote\n" +
		"Bad Penny\tpacket\t\n" +
		"Rad Penny\tpacket\t\n" +
		"Snarette\tpacket\t\n" +
		"Dark Æmber Vault\tpool\t\n"
)

// TestReadRules checks the columns in any order, the extra columns, the
// canonical packet names and the roles.
func TestReadRules(t *testing.T) {
	r, err := testRules(t, testList, testCards, testSources)
	if err != nil {
		t.Fatal(err)
	}
	p := r.Packet("Pennys for Æmber")
	if p == nil || p.Description != "Pennies." || len(p.Rows) != 3 || p.Rows[0].Note != "analysis" {
		t.Fatalf("Pennys: %+v", p)
	}
	if d := r.Packet("Dark Æmber Vault"); d.PoolMin != 2 || d.Rows[3].Legacy != LegacyOnly {
		t.Errorf("Dark Æmber Vault: %+v", d)
	}
	if !r.Titular()["Leader"] || len(r.Titular()) != 1 {
		t.Errorf("titular: %v", r.Titular())
	}
	if got := r.Ignored()["Bräkken"]; !slices.Equal(got, []string{"Miasma"}) {
		t.Errorf("ignored: %v", got)
	}
	if r.Sources["Bad Penny"].Source != SourcePacket {
		t.Errorf("sources: %v", r.Sources)
	}
}

// TestReadRulesErrors checks the errors of bad rows.
func TestReadRulesErrors(t *testing.T) {
	cases := map[string][3]string{
		"not in":       {testList, testCards + "\tNope\tX\tcore\t\n", testSources},
		"role":         {testList, testCards + "\tLeader\tX\tmaybe\t\n", testSources},
		"legacy":       {testList, testCards + "\tLeader\tX\tcore\tsure\n", testSources},
		"twice":        {testList, testCards + "\tLeader\tEldest Bear\tcore\t\n", testSources},
		"mixes":        {testList, testCards + "\tBräkken\tX\tpool\t\n", testSources},
		"not a number": {testList + "Clocks\t\tthree\t\t\n", testCards, testSources},
		"source":       {testList, testCards, testSources + "X\tmaybe\t\n"},
	}
	for want, c := range cases {
		if _, err := testRules(
			t,
			c[0],
			c[1],
			c[2],
		); err == nil ||
			!strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v", want, err)
		}
	}
}

// testDeck returns a deck with one copy of each title. A title that starts
// with "L:" is a legacy copy, and "T:" a token creature.
func testDeck(id string, titles ...string) Deck {
	d := Deck{ID: id, Name: id}
	for _, t := range titles {
		c := Copy{Title: t}
		switch {
		case strings.HasPrefix(t, "L:"):
			c.Title, c.Legacy = t[2:], true
		case strings.HasPrefix(t, "T:"):
			c.Title, c.Token = t[2:], true
		}
		if strings.HasPrefix(c.Title, "Bräkken") || c.Title == "Hallafest" {
			c.Traits = []string{"bräkken"}
		}
		d.Cards = append(d.Cards, c)
	}
	return d
}

// TestScore checks the evidence of the roles, the pool minimum, the trait
// rows, and the legacy column.
func TestScore(t *testing.T) {
	r, err := testRules(t, testList, testCards, testSources)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		packet string
		deck   Deck
		want   float64
	}{
		// A packet-only anchor: 0.75 + 0.25.
		{"Pennys for Æmber", testDeck("a", "L:Bad Penny"), 1},
		// A packet-only core card and a pool core card.
		{"Pennys for Æmber", testDeck("b", "L:Rad Penny", "One Last Job"), 1.25},
		// A pool anchor and 1 of 2 pool cards: legacy "no" gives no extra.
		{"Dark Æmber Vault", testDeck("c", "Dark Æmber Vault", "L:Rad Penny"), 0.75},
		// 2 pool cards.
		{"Dark Æmber Vault", testDeck("d", "Dark Æmber Vault", "L:Rad Penny", "Trimble"), 1.25},
		// Legacy "only": a copy that is not a legacy copy does not count.
		{"Dark Æmber Vault", testDeck("e", "Trimble", "Snarette"), 0},
		{"Dark Æmber Vault", testDeck("f", "Trimble", "L:Snarette"), 0.75},
		// A trait row: 3 titles with the trait, Hallafest among them.
		{"Bräkken", testDeck("g", "Hallafest", "Bräkken A", "Bräkken B", "Miasma"), 1},
		{"Bräkken", testDeck("h", "Hallafest", "Bräkken A"), 0.5},
	}
	for _, c := range cases {
		if got := r.Score(r.Packet(c.packet), newRuleDeck(c.deck)); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s in %s: score %v, want %v", c.packet, c.deck.ID, got, c.want)
		}
	}
}

// TestAssign checks that a titular packet and a packet with a score of
// Fill only fill a deck up to 2 packets, best first.
func TestAssign(t *testing.T) {
	r := &Rules{Packets: []*RulePacket{
		{Name: "A"}, {Name: "B"}, {Name: "C"}, {Name: "Leader", Titular: true},
	}}
	cases := []struct {
		scores []float64
		want   []int
	}{
		{[]float64{1, 1.5, 1, 2}, []int{1, 0, 2}},
		{[]float64{1, 0.75, 0, 1}, []int{0, 3}},
		{[]float64{1, 0.75, 0, 0}, []int{0, 1}},
		{[]float64{0.75, 0.5, 0.75, 0.75}, []int{0, 2}},
		{[]float64{0.5, 0, 0, 0}, nil},
	}
	for _, c := range cases {
		if got := r.Assign(c.scores); !slices.Equal(got, c.want) {
			t.Errorf("%v: got %v, want %v", c.scores, got, c.want)
		}
	}
}

// TestPublishedRules checks that the published rule models give the
// packets of the rules in every deck (card.DeckPackets).
func TestPublishedRules(t *testing.T) {
	r, err := testRules(t, testList, testCards, testSources)
	if err != nil {
		t.Fatal(err)
	}
	decks := []Deck{
		testDeck("a", "L:Bad Penny"),
		testDeck("b", "L:Rad Penny", "One Last Job", "Dark Æmber Vault", "Trimble"),
		testDeck("c", "Dark Æmber Vault", "L:Rad Penny", "Eldest Bear"),
		testDeck("d", "Dark Æmber Vault", "L:Snarette", "Trimble", "L:Bad Penny", "Eldest Bear"),
		testDeck("e", "Hallafest", "Bräkken A", "Bräkken B", "Eldest Bear", "T:Blorb"),
		testDeck("f", "Trimble"),
	}
	x := Detect(decks, r)
	pub := x.Published()
	if len(pub) != 4 || pub[0].Name != "Bräkken" || pub[0].Confidence != "medium" ||
		pub[3].Confidence != "high" || pub[1].MinScore < Enough || pub[1].Fill < Fill {
		t.Fatalf("published: %+v", pub)
	}
	for d, dk := range decks {
		var got []string
		for _, i := range card.DeckPackets(pub, dk.PacketDeck()) {
			got = append(got, pub[i].Name)
		}
		want := x.Names(d)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("deck %s: published %v, rules %v", dk.ID, got, want)
		}
	}
	if pub[2].Decks != 2 {
		t.Errorf("Leader decks = %d, want 2", pub[2].Decks)
	}
}

// TestEvaluate checks the found, missed, extra and unmodelled labels.
func TestEvaluate(t *testing.T) {
	seeds := []Seed{
		{Packet: "A", Deck: "1"}, {Packet: "B", Deck: "1"},
		{Packet: "A", Deck: "2"}, {Packet: "C", Deck: "2"},
		{Packet: "A", Deck: "gone"},
	}
	found := map[string][]string{"1": {"A", "B"}, "2": {"B"}}
	e := Evaluate(seeds, func(id string) ([]string, bool) {
		f, ok := found[id]
		return f, ok
	}, func(n string) bool { return n != "C" })
	if e.Total != (Score{TP: 2, FN: 1, FP: 1, Unmodelled: 1}) {
		t.Errorf("total %+v", e.Total)
	}
	if a := e.Packets["A"]; a.Confirmed != 2 || a.Found != 1 ||
		!slices.Equal(a.Missed, []string{"2"}) {
		t.Errorf("A: %+v", a)
	}
	if b := e.Packets["B"]; !slices.Equal(b.Extra, []string{"2"}) {
		t.Errorf("B: %+v", b)
	}
	var w strings.Builder
	if err := e.Write(&w); err != nil || !strings.Contains(w.String(), "C\t1\t0\t0\t0\tno rules") {
		t.Errorf("write: %v\n%s", err, w.String())
	}
}
