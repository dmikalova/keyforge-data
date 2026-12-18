package deckindex

import (
	"slices"
	"testing"
	"time"
)

const (
	twinBaseDeck = "bbbbbbbb-0000-0000-0000-000000000001"
	twinEvil     = "bbbbbbbb-0000-0000-0000-000000000002"
	twinAlone    = "bbbbbbbb-0000-0000-0000-000000000003"
	twinWoE      = "bbbbbbbb-0000-0000-0000-000000000004"
	twinWoEBase  = "bbbbbbbb-0000-0000-0000-000000000005"
	twinOtherSet = "bbbbbbbb-0000-0000-0000-000000000006"
	twinLate     = "bbbbbbbb-0000-0000-0000-000000000007"
	twinLangBase = "bbbbbbbb-0000-0000-0000-000000000008"
	twinLang     = "bbbbbbbb-0000-0000-0000-000000000009"
	twinKo       = "bbbbbbbb-0000-0000-0000-000000000010"
	twinRuBase   = "bbbbbbbb-0000-0000-0000-000000000011"
	twinRu       = "bbbbbbbb-0000-0000-0000-000000000012"
	twinZhBase   = "bbbbbbbb-0000-0000-0000-000000000013"
	twinZh       = "bbbbbbbb-0000-0000-0000-000000000014"
)

func twinIndex(t *testing.T) *Index {
	t.Helper()
	b := NewBuilder(fixtureDataset(), fixtureMVCards(), nil)
	at := time.Unix(100, 0)
	for _, d := range []Deck{
		{ID: twinBaseDeck, Name: "Pastoral Estelle", Expansion: darkTidings},
		{ID: twinEvil, Name: "Evil Twin of Pastoral Estelle", Expansion: darkTidings},
		{ID: twinAlone, Name: "Myrddin Tetraprong’s Evil Twin", Expansion: darkTidings},
		{ID: twinWoE, Name: "Twin of Announcer Brightkin", Expansion: windsOfExchange},
		{ID: twinWoEBase, Name: "Announcer Brightkin", Expansion: windsOfExchange},
		{ID: twinLangBase, Name: "Jacques “Gredin”, soldat du cachot", Expansion: darkTidings},
		{ID: twinLang, Name: "Le Double Maléfique de jacques “Gredin”, soldat du cachot", Expansion: darkTidings},
		{ID: twinKo, Name: "70세기 기술자, 루딤플의 사악한 분신", Expansion: darkTidings},
		{ID: twinZhBase, Name: "来自博物馆的海克提·塔加特", Expansion: darkTidings, Cards: []string{mvAccess}},
		{ID: twinZh, Name: "邪恶博物馆的海克提·塔加特", Expansion: darkTidings, Cards: []string{mvAccess}},
		// A Russian twin pairs by its cards: the base name is in another case.
		{ID: twinRuBase, Name: "Бархатный Каспер Крузо", Expansion: darkTidings, Cards: []string{mvPit}},
		{ID: twinRu, Name: "Двойник Бархатного Каспера Крузо", Expansion: darkTidings, Cards: []string{mvPit}},
		// A deck of another set with the name of a twin is not a twin.
		{ID: twinOtherSet, Name: "Beatrix’s Evil Twin", Expansion: 928},
	} {
		d.Houses, d.Fetched = []string{"Brobnar", "Dis"}, at
		if d.Cards == nil {
			d.Cards = []string{mvTroll}
		}
		b.Add(d)
	}
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func twinIDs(x *Index, id string) []string {
	var out []string
	for _, s := range x.Twins(id) {
		out = append(out, s.ID)
	}
	return out
}

// TestTwins checks that the deck names pair the twin decks of Dark Tidings
// and Winds of Exchange, and that is:twin finds a twin deck without its
// base deck.
func TestTwins(t *testing.T) {
	t.Parallel()

	x := twinIndex(t)
	got := ids(t, x, `is:twin`)
	slices.Sort(got)
	want := []string{
		twinBaseDeck, twinEvil, twinAlone, twinWoE, twinWoEBase, twinLangBase, twinLang, twinKo,
		twinRuBase, twinRu, twinZhBase, twinZh,
	}
	if !slices.Equal(got, want) {
		t.Errorf("is:twin = %v, want %v", got, want)
	}
	for id, want := range map[string][]string{
		twinBaseDeck: {twinEvil},
		twinEvil:     {twinBaseDeck},
		twinWoE:      {twinWoEBase},
		twinWoEBase:  {twinWoE},
		twinAlone:    nil,
		twinLang:     {twinLangBase},
		twinKo:       nil,
		twinRu:       {twinRuBase},
		twinRuBase:   {twinRu},
		twinZh:       {twinZhBase},
		twinOtherSet: nil,
	} {
		if got := twinIDs(x, id); !slices.Equal(got, want) {
			t.Errorf("Twins(%s) = %v, want %v", id, got, want)
		}
	}
}

// TestTwinsApply checks that a delta row of a base deck pairs it with the
// twin deck that waits for it.
func TestTwinsApply(t *testing.T) {
	t.Parallel()

	x := twinIndex(t)
	x.Apply([]DeltaRow{{Seq: 1, Deck: Deck{
		ID: twinLate, Name: "Myrddin Tetraprong", Expansion: darkTidings,
		Houses: []string{"Brobnar"}, Cards: []string{mvTroll}, Fetched: time.Unix(200, 0),
	}}})
	if got := twinIDs(x, twinAlone); !slices.Equal(got, []string{twinLate}) {
		t.Errorf("Twins(alone) = %v", got)
	}
	if got := twinIDs(x, twinLate); !slices.Equal(got, []string{twinAlone}) {
		t.Errorf("Twins(late) = %v", got)
	}
	if got := ids(t, x, `is:twin -is:twin`); len(got) != 0 {
		t.Errorf("is:twin -is:twin = %v", got)
	}
	if !slices.Contains(ids(t, x, `is:twin`), twinLate) {
		t.Error("is:twin misses the new base deck")
	}
}
