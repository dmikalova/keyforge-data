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
		// Legacy "only": a card without a legacy copy does not count.
		{"Dark Æmber Vault", testDeck("e", "Trimble", "Snarette"), 0},
		{"Dark Æmber Vault", testDeck("f", "Trimble", "L:Snarette"), 0.75},
		// A trait row: 3 titles with the trait, Hallafest among them.
		{"Bräkken", testDeck("g", "Hallafest", "Bräkken A", "Bräkken B", "Miasma"), 1},
		{"Bräkken", testDeck("h", "Hallafest", "Bräkken A"), 0.5},
	}
	for _, c := range cases {
		x := Detect([]Deck{c.deck}, r)
		i := slices.IndexFunc(r.Packets, func(p *RulePacket) bool { return p.Name == c.packet })
		if got := x.Scores[0][i]; math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s in %s: score %v, want %v", c.packet, c.deck.ID, got, c.want)
		}
	}
}

// TestDetect checks the packets of the decks, the deck counts and the
// published models, in the order of the names.
func TestDetect(t *testing.T) {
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
	want := [][]string{
		{"Pennys for Æmber"},
		{"Dark Æmber Vault", "Pennys for Æmber"},
		{"Dark Æmber Vault", "Leader"},
		{"Dark Æmber Vault", "Pennys for Æmber"},
		{"Bräkken", "Leader"},
		nil,
	}
	for d := range decks {
		if got := x.Names(d); !slices.Equal(got, want[d]) {
			t.Errorf("deck %s: %v, want %v", decks[d].ID, got, want[d])
		}
	}
	pub := x.Published()
	if len(pub) != 4 || pub[0].Name != "Bräkken" || pub[0].Confidence != "medium" ||
		pub[3].Confidence != "high" || math.Abs(pub[1].MinScore-Enough) > 1e-9 || math.Abs(pub[1].Fill-Fill) > 1e-9 ||
		pub[2].Decks != 2 {
		t.Fatalf("published: %+v", pub)
	}
	for d, dk := range decks {
		if got := card.DeckPackets(pub, dk.PacketDeck()); !slices.Equal(got, x.Assigned[d]) {
			t.Errorf("deck %s: published %v, detection %v", dk.ID, got, x.Assigned[d])
		}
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

// TestReadRulesHouseMax checks the optional house and max columns, and the
// order of the packets by name.
func TestReadRulesHouseMax(t *testing.T) {
	list := "packet\tdescription\tpool_min\ttitular\thouse\tmax\n" +
		"Leader\t\t\tyes\t\t2\n" +
		"Dis Damage\t\t1\t\tDis\t\n"
	cards := "packet\tcard\trole\tlegacy\n" +
		"Leader\tEldest Bear\tanchor\t\n" +
		"Dis Damage\tMaleficorn\tcore\t\n"
	r, err := testRules(t, list, cards, "card\tsource\n")
	if err != nil {
		t.Fatal(err)
	}
	if r.Packets[0].Name != "Dis Damage" || r.Packets[0].House != "dis" || r.Packets[1].Max != 2 {
		t.Errorf("packets: %+v %+v", r.Packets[0], r.Packets[1])
	}
	if _, err := testRules(
		t,
		strings.Replace(list, "\t2\n", "\ttwo\n", 1),
		cards,
		"card\tsource\n",
	); err == nil ||
		!strings.Contains(err.Error(), "max") {
		t.Errorf("bad max: err = %v", err)
	}
}

// TestMemberRow checks that a member row records a card of the packet, but
// adds nothing to the rule model.
func TestMemberRow(t *testing.T) {
	list := "packet\tdescription\tpool_min\ttitular\n" +
		"Rocket Tezzy\t\t\t\n"
	cards := "packet\tcard\trole\tlegacy\n" +
		"Rocket Tezzy\tRocket Boots\tanchor\t\n" +
		"Rocket Tezzy\tTezmal\tmember\t\n"
	r, err := testRules(t, list, cards, "card\tsource\n")
	if err != nil {
		t.Fatal(err)
	}
	if !r.Packets[0].Has("Tezmal") {
		t.Errorf("rows: %+v", r.Packets[0].Rows)
	}
	x := Detect([]Deck{{ID: "a", Cards: []Copy{{Title: "Tezmal"}}}}, r)
	// The model lists the member card, so the sites show it in the packet,
	// but with no weight.
	if m := x.Models[0].Cards; len(m) != 2 || m[0].Title != "Rocket Boots" ||
		m[1].Title != "Tezmal" || m[1].Weight != 0 {
		t.Errorf("model: %+v", x.Models[0].Cards)
	}
	if got := x.Names(0); len(got) != 0 {
		t.Errorf("a deck with only Tezmal: %v", got)
	}
}

// TestEvaluateUnconfirmed checks the extra packets of a deck with fewer than
// 2 confirmed packets: they fill the open slots as unconfirmed, and only the
// rest are extra.
func TestEvaluateUnconfirmed(t *testing.T) {
	seeds := []Seed{
		{Packet: "A", Deck: "1"},
		{Packet: "A", Deck: "2"},
		{Packet: "Leader", Deck: "3"},
	}
	found := map[string][]string{
		// A slot is open for B.
		"1": {"A", "B"},
		// A is missed, so it fills one slot: B is unconfirmed, D is extra.
		"2": {"B", "D"},
		// Leader twice fills both slots: X is extra.
		"3": {"Leader", "Leader", "X"},
	}
	e := Evaluate(seeds, func(id string) ([]string, bool) {
		f, ok := found[id]
		return f, ok
	}, func(string) bool { return true })
	if e.Total != (Score{TP: 2, FN: 1, FP: 2, Unconfirmed: 2}) {
		t.Errorf("total %+v", e.Total)
	}
	if b := e.Packets["B"]; !slices.Equal(b.Unconfirmed, []string{"1", "2"}) || len(b.Extra) != 0 {
		t.Errorf("B: %+v", b)
	}
	if d, x := e.Packets["D"], e.Packets["X"]; !slices.Equal(d.Extra, []string{"2"}) ||
		!slices.Equal(x.Extra, []string{"3"}) {
		t.Errorf("D: %+v, X: %+v", d, x)
	}
}

// TestImpliedSeeds checks that a confirmed deck with the Keyraken house
// also has the Keyraken packet.
func TestImpliedSeeds(t *testing.T) {
	seeds := []Seed{
		{Packet: "A", Deck: "1"},
		{Packet: "Keyraken", Deck: "2"},
		{Packet: "A", Deck: "3"},
	}
	decks := []Deck{
		{ID: "1", Houses: []string{"keyraken", "logos", "mars"}},
		{ID: "2", Houses: []string{"keyraken", "logos", "mars"}},
		{ID: "3", Houses: []string{"dis", "logos", "mars"}},
		{ID: "4", Houses: []string{"keyraken", "logos", "mars"}},
	}
	got := impliedSeeds(seeds, decks)
	want := append(slices.Clone(seeds), Seed{Packet: "Keyraken", Deck: "1"})
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// TestWeakRow checks the weak rows: 2 weak cards and 1 core card fill a
// deck with fewer than 2 packets, but they are not enough alone.
func TestWeakRow(t *testing.T) {
	list := "packet\tdescription\tpool_min\ttitular\n" +
		"Total Exhaustion\t\t\t\n" +
		"Keyraken\t\t\t\n" +
		"Varad\t\t\t\n"
	cards := "packet\tcard\trole\tlegacy\n" +
		"Total Exhaustion\tSparkfist\tcore\t\n" +
		"Total Exhaustion\tDirge of the Deep\tweak\t\n" +
		"Total Exhaustion\tAzure Basin Outpost\tweak\t\n" +
		"Keyraken\tLegendary Keyraken\tanchor\t\n" +
		"Varad\tVarad\tanchor\t\n"
	r, err := testRules(t, list, cards, "card\tsource\nLegendary Keyraken\tpacket\nVarad\tpacket\n")
	if err != nil {
		t.Fatal(err)
	}
	deck := func(id string, titles ...string) Deck {
		d := Deck{ID: id}
		for _, c := range titles {
			d.Cards = append(d.Cards, Copy{Title: c})
		}
		return d
	}
	x := Detect([]Deck{
		deck("fill", "Legendary Keyraken", "Sparkfist", "Dirge of the Deep", "Azure Basin Outpost"),
		deck("one weak", "Legendary Keyraken", "Sparkfist", "Dirge of the Deep"),
		deck(
			"full",
			"Legendary Keyraken",
			"Varad",
			"Sparkfist",
			"Dirge of the Deep",
			"Azure Basin Outpost",
		),
	}, r)
	te := slices.IndexFunc(
		r.Packets,
		func(p *RulePacket) bool { return p.Name == "Total Exhaustion" },
	)
	weak := func(c card.PacketCard) bool {
		return len(c.AnyOf) == 2 && c.Min == weakMin && math.Abs(c.Weight-weakWeight) < 1e-9
	}
	if m := x.Models[te]; !slices.ContainsFunc(m.Cards, weak) {
		t.Errorf("model: %+v", m.Cards)
	}
	// 1 weak card adds nothing to the score: the deck gets Total Exhaustion
	// only from the guess of the last step, not from its rules.
	if a, b := x.Scores[0][te], x.Scores[1][te]; a != 0.75 || b != 0.5 {
		t.Errorf("scores: fill %v, one weak %v; want 0.75, 0.5", a, b)
	}
	for d, want := range [][]string{
		{"Keyraken", "Total Exhaustion"},
		{"Keyraken", "Total Exhaustion"},
		{"Keyraken", "Varad"},
	} {
		if got := x.Names(d); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", x.Decks[d].ID, got, want)
		}
	}
	if got := x.Strict[1]; len(got) != 1 {
		t.Errorf("one weak: strict %v, want only Keyraken", got)
	}
}
