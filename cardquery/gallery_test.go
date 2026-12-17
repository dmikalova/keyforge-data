package cardquery

import (
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
)

// TestGallerySyntax checks the gallery query forms that card() must also
// read: the group flags, is:errata with its old name, a bare field, and
// field:>=n (ADR 0015).
func TestGallerySyntax(t *testing.T) {
	t.Parallel()

	items := []*Item{
		{Card: &card.Card{Title: "Anger", House: "brobnar", Aember: 1}},
		{
			Card:     &card.Card{Title: "Bumpsy", House: "brobnar", Aember: 2},
			Printing: &card.Printing{Text: "new text"},
		},
		{Card: &card.Card{Title: "Stars Aligned", Type: "reference", Group: "prophecy"}},
		{Card: &card.Card{Title: "The Tide", Type: "reference", Group: "thetide"}},
		{Card: &card.Card{Title: "Lone", Type: "creature"}},
	}

	reg, err := New(items, nil, func(string) []string { return nil })
	if err != nil {
		t.Fatal(err)
	}

	for src, want := range map[string][]string{
		"is:prophecy":  {"Stars Aligned"},
		"is:thetide":   {"The Tide"},
		"is:houseless": {"Lone"},
		"is:errata":    {"Bumpsy"},
		"is:changed":   {"Bumpsy"},
		"amber:":       {"Anger", "Bumpsy"},
		"a:>=2":        {"Bumpsy"},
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
}

// TestRarityAndGroup checks that rarity takes only the printed rarities
// and that there is no group field: the is: flags find those cards.
func TestRarityAndGroup(t *testing.T) {
	t.Parallel()

	items := []*Item{
		{
			Card:     &card.Card{Title: "Anger", House: "brobnar"},
			Printing: &card.Printing{Rarity: "Rare"},
		},
		{
			Card:     &card.Card{Title: "Odd", House: "logos"},
			Printing: &card.Printing{Rarity: "Anomaly"},
		},
	}

	reg, err := New(items, nil, func(string) []string { return nil })
	if err != nil {
		t.Fatal(err)
	}

	if _, err := reg.Parse("r:rare"); err != nil {
		t.Errorf("r:rare: %v", err)
	}

	for _, src := range []string{"r:anomaly", "group:houseless", "g:prophecy"} {
		if _, err := reg.Parse(src); err == nil {
			t.Errorf("%s parses, want an error", src)
		}
	}
}
