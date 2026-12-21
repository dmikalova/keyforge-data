package cardquery

import (
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
)

// TestTypes checks that type: finds a reference card by its kind and a
// token creature by "token creature", and that each card has one type.
func TestTypes(t *testing.T) {
	t.Parallel()

	items := []*Item{
		{Card: &card.Card{Title: "Anger", Type: "action"}},
		{Card: &card.Card{Title: "Troll", Type: "creature"}},
		{Card: &card.Card{Title: "Stars Aligned", Type: "reference", Group: "prophecy"}},
		{Card: &card.Card{Title: "Artificer", Type: "reference", Group: "archonpower"}},
		{Card: &card.Card{Title: "The Tide", Type: "reference", Group: "thetide"}},
		{
			Card: &card.Card{
				Title: "Berserker",
				Type:  "creature",
				Flags: []string{FlagTokenCreature},
			},
		},
	}

	reg, err := New(items, nil, func(string) []string { return nil })
	if err != nil {
		t.Fatal(err)
	}

	for src, want := range map[string][]string{
		"type:prophecy":         {"Stars Aligned"},
		`type:"archon power"`:   {"Artificer"},
		"type:tide":             {"The Tide"},
		`type:"token creature"`: {"Berserker"},
		"type:creature":         {"Troll"},
		"type:action":           {"Anger"},
	} {
		q, err := reg.Parse(src)
		if err != nil {
			t.Errorf("%s: %v", src, err)

			continue
		}

		match := reg.Match(q)

		var got []string

		for _, it := range items {
			if match(it) {
				got = append(got, it.Card.Title)
			}
		}

		if len(got) != len(want) {
			t.Errorf("%s = %q, want %q", src, got, want)

			continue
		}

		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%s = %q, want %q", src, got, want)

				break
			}
		}
	}
}

// TestHouselessPrint checks that an anomaly printing of a card with a house
// shows no house, and that MVError finds its Master Vault maverick flag.
func TestHouselessPrint(t *testing.T) {
	t.Parallel()

	c := &card.Card{Title: "Ecto-Charge", House: "geistoid"}
	anomaly := &card.Printing{Set: "windsofexchange", Number: "A11", House: card.HouseNone}
	plain := &card.Printing{Set: "draconianmeasures", Number: "071"}
	if !HouselessPrint(c, anomaly) || HouselessPrint(c, plain) || HouselessPrint(c, nil) {
		t.Error("houseless print")
	}
	if !HouselessPrint(&card.Card{Title: "Ghostform"}, nil) {
		t.Error("houseless card")
	}
	it := &Item{Card: c, Printing: anomaly, MVMaverick: true, DeckHouse: "staralliance"}
	if !MVError(it) {
		t.Error("an anomaly flagged maverick is no Master Vault error")
	}
}

// TestPrintings checks an item that stands for every printing of a card:
// a printing field or flag matches if any printing matches.
func TestPrintings(t *testing.T) {
	t.Parallel()

	aoa := &card.Printing{Set: "ageofascension", Number: "1", Rarity: "Common"}
	toc := &card.Printing{
		Set: "tokensofchange", Number: "200", Rarity: "Rare", House: "redemption",
		Anomaly: true,
	}
	items := []*Item{{
		Card:      &card.Card{Title: "Troll", Type: "creature", House: "brobnar"},
		FirstSet:  "ageofascension",
		Printings: []*card.Printing{aoa, toc},
	}}

	reg, err := New(items, []string{"ageofascension", "tokensofchange"},
		func(s string) []string { return []string{s} })
	if err != nil {
		t.Fatal(err)
	}

	for src, want := range map[string]bool{
		"set:ageofascension":               true,
		"set:tokensofchange":               true,
		"rarity:rare":                      true,
		"house:redemption":                 true,
		"house:brobnar":                    true,
		"number:200":                       true,
		"is:reprint":                       true,
		"is:anomaly":                       true,
		"set:tokensofchange rarity:common": true,
		"is:errata":                        false,
	} {
		q, err := reg.Parse(src)
		if err != nil {
			t.Errorf("%s: %v", src, err)

			continue
		}

		if got := reg.Match(q)(items[0]); got != want {
			t.Errorf("%s = %t, want %t", src, got, want)
		}
	}
}

// TestArchitect checks that is:architect finds a card with an Architects of
// the Crucible printing, also an architect who is not known.
func TestArchitect(t *testing.T) {
	t.Parallel()

	napping := &card.Card{Title: "Caught You Napping", Printings: []card.Printing{
		{Set: "aoa"},
		{Set: "dm", Architect: &card.Architect{Kind: card.ArchitectPublic, Name: "dmikalova"}},
	}}
	dragons := &card.Card{Title: "DRAGONS!!!", Printings: []card.Printing{
		{Set: "dm", Architect: &card.Architect{Kind: card.ArchitectUnknown}},
	}}
	anger := &card.Card{Title: "Anger", Printings: []card.Printing{{Set: "cota"}}}

	var items []*Item

	for _, c := range []*card.Card{napping, dragons, anger} {
		it := &Item{Card: c}
		for i := range c.Printings {
			it.Printings = append(it.Printings, &c.Printings[i])
		}

		items = append(items, it)
	}

	reg, err := New(items, nil, func(string) []string { return nil })
	if err != nil {
		t.Fatal(err)
	}

	q, err := reg.Parse("is:architect")
	if err != nil {
		t.Fatal(err)
	}

	match := reg.Match(q)

	var got []string

	for _, it := range items {
		if match(it) {
			got = append(got, it.Card.Title)
		}
	}

	if len(got) != 2 || got[0] != napping.Title || got[1] != dragons.Title {
		t.Errorf("is:architect = %q, want the 2 architect cards", got)
	}
}

// TestCounter checks that counter:<type> finds the cards that name the
// counter, and that a bare counter: finds every card with a counter.
func TestCounter(t *testing.T) {
	t.Parallel()

	items := []*Item{
		{Card: &card.Card{Title: "Wretched Doll", Counters: []string{"doom"}}},
		{Card: &card.Card{Title: "Election", Counters: []string{"nay", "yea"}}},
		{Card: &card.Card{Title: "Anger"}},
	}

	reg, err := New(items, nil, func(string) []string { return nil })
	if err != nil {
		t.Fatal(err)
	}

	for src, want := range map[string][]string{
		"counter:doom": {"Wretched Doll"},
		"counter:Yea":  {"Election"},
		"counter:":     {"Wretched Doll", "Election"},
		"-counter:":    {"Anger"},
	} {
		q, err := reg.Parse(src)
		if err != nil {
			t.Errorf("%s: %v", src, err)

			continue
		}

		match := reg.Match(q)

		var got []string

		for _, it := range items {
			if match(it) {
				got = append(got, it.Card.Title)
			}
		}

		if !slices.Equal(got, want) {
			t.Errorf("%s = %q, want %q", src, got, want)
		}
	}

	if _, err := reg.Parse("counter:bogus"); err == nil {
		t.Error("counter:bogus parses, want an unknown value error")
	}
}
