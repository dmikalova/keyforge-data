package deckindex

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/sets"
)

// The decks of the packet tests: two Menagerie decks, and a deck of
// another set with a confirmation that does not count.
const (
	deckMen1 = "dddddddd-0000-0000-0000-000000000001"
	deckMen2 = "dddddddd-0000-0000-0000-000000000002"
	deckMen3 = "dddddddd-0000-0000-0000-000000000003"
	deckAoA  = "dddddddd-0000-0000-0000-000000000004"
)

func packetFixture(t *testing.T) *Index {
	t.Helper()
	ds := fixtureDataset()
	men, _ := sets.BySlug(packetSet)
	ds.Sets = append(ds.Sets, men)
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	b := NewBuilder(ds, fixtureMVCards(), nil)
	for _, d := range []Deck{
		{ID: deckMen1, Name: "Men One", Expansion: men.Expansion, Cards: []string{mvTroll}},
		{ID: deckMen2, Name: "Men Two", Expansion: men.Expansion, Cards: []string{mvPit}},
		{ID: deckAoA, Name: "Ascension", Expansion: 341, Cards: []string{mvAccess}},
	} {
		d.Houses, d.Fetched = []string{"Brobnar", "Dis", "Logos"}, day
		b.Add(d)
	}
	x, err := b.Build(1)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

// TestPackets checks the packet field: a packet name, a group name, a deck
// of another set, the packets of a deck, and a new deck of Apply.
func TestPackets(t *testing.T) {
	t.Parallel()
	x := packetFixture(t)
	if got := ids(t, x, `packet:"capture chaos"`); got != nil {
		t.Errorf("before SetPackets: %v", got)
	}
	ps := []card.Packet{
		{Name: "Capture Chaos", Description: "All your opponent's Aember will captured."},
		{Name: "Leader: Saurus Rex"},
		{Name: "Bot Team"},
	}
	x.SetPackets(ps, map[string][]string{
		deckMen1: {"Capture Chaos", "Leader: Saurus Rex"},
		deckMen2: {"Bot Team"},
		deckMen3: {"Capture Chaos"},
		deckAoA:  {"Bot Team"},
	})
	for q, want := range map[string][]string{
		`packet:"capture chaos"`: {deckMen1},
		`packet:capture-chaos`:   {deckMen1},
		`packet:leader`:          {deckMen1},
		`packet:"bot team"`:      {deckMen2},
		`packet!=leader`:         {deckMen2, deckAoA},
	} {
		got := ids(t, x, q)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", q, got, want)
		}
	}
	got := x.DeckPackets(deckMen1)
	if len(got) != 2 || got[0].Name != "Capture Chaos" || got[0].Description == "" {
		t.Errorf("DeckPackets = %+v", got)
	}
	if got := x.DeckPackets(deckAoA); got != nil {
		t.Errorf("DeckPackets of another set = %+v", got)
	}
	men, _ := sets.BySlug(packetSet)
	x.Apply([]DeltaRow{{Seq: 2, Deck: Deck{
		ID: deckMen3, Name: "Men Three", Expansion: men.Expansion,
		Houses: []string{"Brobnar", "Dis", "Logos"}, Cards: []string{mvTroll},
		Fetched: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	}}})
	if got := ids(
		t,
		x,
		`packet:"capture chaos"`,
	); !slices.Equal(
		sorted(got),
		[]string{deckMen1, deckMen3},
	) {
		t.Errorf("after Apply: %v", got)
	}
}

func sorted(s []string) []string {
	slices.Sort(s)
	return s
}

// TestPacketDeck checks the part of a deck that the packet models read:
// the titles and traits of the deck cards, without the token creature.
func TestPacketDeck(t *testing.T) {
	t.Parallel()
	x := fixture(t)
	d, ok := x.byID.find(x.s.DeckIDs, mustID(t, deckA))
	if !ok {
		t.Fatal("no deck A")
	}
	pd := x.packetDeck(d)
	for _, title := range []string{"Troll", "Pitlord", "Library Access"} {
		if !pd.Cards[title] {
			t.Errorf("the deck has no %q", title)
		}
	}
	if pd.Copies["Troll"] != 2 || pd.Traits["giant"] != 1 || pd.Cards["No Such Card"] {
		t.Errorf("packet deck = %+v", pd)
	}
}

// TestPacketsInTheSnapshot checks that a build finds the packets of its
// dataset, that a write and a load keep them, and that the same packets do
// not change the loaded index.
func TestPacketsInTheSnapshot(t *testing.T) {
	t.Parallel()
	ds := fixtureDataset()
	men, _ := sets.BySlug(packetSet)
	ds.Sets = append(ds.Sets, men)
	ds.Packets = []card.Packet{
		{Name: "Capture Chaos", Description: "Capture.", Cards: []card.PacketCard{}},
		{Name: "Leader: Saurus Rex"},
	}
	ds.ConfirmedPackets = map[string][]string{
		deckMen1: {"Capture Chaos", "Leader: Saurus Rex", "Leader: Saurus Rex"},
		deckMen3: {"Capture Chaos"},
	}
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	deck := func(id string) Deck {
		return Deck{
			ID: id, Name: "Men", Expansion: men.Expansion, Cards: []string{mvTroll},
			Houses: []string{"Brobnar", "Dis", "Logos"}, Fetched: day,
		}
	}
	b := NewBuilder(ds, fixtureMVCards(), nil)
	b.Add(deck(deckMen1))
	b.Add(deck(deckMen2))
	x, err := b.Build(1)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	y, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{deckMen1, deckMen2} {
		var a, b []string
		for _, p := range x.DeckPackets(id) {
			a = append(a, p.Name)
		}
		for _, p := range y.DeckPackets(id) {
			b = append(b, p.Name)
		}
		if !slices.Equal(a, b) {
			t.Errorf("%s: the load has the packets %v, want %v", id, b, a)
		}
	}
	if got := y.DeckPackets(deckMen1); len(got) != 3 || got[0].Description != "Capture." {
		t.Errorf("packets = %+v, want 3", got)
	}
	if got := ids(t, y, `packet:leader`); !slices.Equal(got, []string{deckMen1}) {
		t.Errorf("packet:leader = %v", got)
	}
	m := y.packets
	y.SetPackets(ds.Packets, ds.ConfirmedPackets)
	if y.packets != m {
		t.Error("the same packets made a new model")
	}
	// A new deck of a delta gets its packets without SetPackets.
	d := deck(deckMen3)
	y.Apply([]DeltaRow{{Seq: 2, Deck: d}})
	if got := y.DeckPackets(deckMen3); len(got) != 1 {
		t.Errorf("packets of the new deck = %+v, want 1", got)
	}
	y.SetPackets(ds.Packets[1:], ds.ConfirmedPackets)
	if got := y.DeckPackets(deckMen3); y.packets == m || got != nil {
		t.Errorf("other packets did not replace the model: %+v", got)
	}
}
