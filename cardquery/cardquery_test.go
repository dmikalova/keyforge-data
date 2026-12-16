package cardquery

import (
	"testing"

	"github.com/dmikalova/keyforge-data/card"
)

// TestTypes checks that type: finds a reference card by its kind and a
// token creature by "token creature", and that type:reference still finds
// every reference card.
func TestTypes(t *testing.T) {
	t.Parallel()

	items := []*Item{
		{Card: &card.Card{Title: "Anger", Type: "action"}},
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
		"type:reference":        {"Stars Aligned", "Artificer", "The Tide"},
		"type:creature":         {"Berserker"},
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
