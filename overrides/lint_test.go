package overrides

import (
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
)

func TestLint(t *testing.T) {
	cards := []card.Card{
		{Title: "Picaroon", Printings: []card.Printing{{Set: "massmutation", Number: "028"}}},
		{Title: "Urchin", Printings: []card.Printing{{Set: "callofthearchons", Number: "320"}}},
		{Title: "Faygin", Printings: []card.Printing{{Set: "callofthearchons", Number: "301"}}},
	}
	zero := 0
	files := map[string]File{
		ArtistsFile: {
			KnownArtists:  []string{"Brolken"},
			ArtistAliases: map[string]string{"Brolkn": "Brolken", "Nobody": "Nobody Else"},
		},
		"massmutation": {
			Cards:   map[string]CardFix{"028": {Armor: &zero}, "999": {Note: "no fix"}},
			Artists: map[string]string{"028": "Brolkn"},
		},
		"notaset": {},
		ThreadsFile: {
			Threads: []Thread{
				{Label: "Pair", Titles: []string{"Faygin", "Urchin"}},
				{Label: "Same", Titles: []string{"Urchin", "Faygin"}},
				{Label: "Lonely", Titles: []string{"Faygin", "Missing Card"}},
			},
			Notes: []NoteRule{
				{Kind: "copies", Title: "Urchin (Shadows)", Text: "Always 2+ copies"},
			},
			Rules: []Rule{
				{
					Kind:  "always",
					Label: "Always with",
					Cards: []string{"Faygin"},
					With:  []string{"Urchin", "Zealot"},
				},
			},
		},
	}
	var got []string
	for _, f := range Lint(files, cards) {
		got = append(got, f.String())
	}
	want := []string{
		`error: _artists.json: alias "Nobody" names "Nobody Else", which is not a known artist`,
		`error: _threads.json: threads "Pair" and "Same" have the same cards`,
		`error: _threads.json: thread "Lonely": no card has the title "Missing Card"`,
		`error: _threads.json: thread "Lonely" links fewer than 2 cards`,
		`error: _threads.json: rule: no card has the title "Zealot"`,
		`error: massmutation.json: card fix 999: no printing has this number`,
		`error: massmutation.json: card fix 999 changes nothing`,
		`error: massmutation.json: artist of 028 is "Brolkn", an alias of "Brolken"`,
		`error: notaset.json: "notaset" is not a set slug`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("Lint =\n%s\nwant\n%s", join(got), join(want))
	}
}

func join(s []string) string {
	out := ""
	for _, x := range s {
		out += "  " + x + "\n"
	}
	return out
}

func TestLintArtistNames(t *testing.T) {
	const nfd = "Albert Fernández"
	files := map[string]File{
		ArtistsFile: {
			KnownArtists: []string{
				"Albert Fernández", nfd,
				"Angel Adonis Chavez", "Angelo Adonis Chavez",
				"David Kegg", "David Keen",
				"Jo Li", "Jo Lu",
			},
		},
	}
	var got []string
	for _, f := range Lint(files, nil) {
		got = append(got, f.String())
	}
	want := []string{
		`error: _artists.json: artist "` + nfd + `" is not in Unicode NFC form`,
		`error: _artists.json: known artists "Albert Fernández" and "` + nfd + `" are the same name`,
		`warning: _artists.json: known artists "Angel Adonis Chavez" and "Angelo Adonis Chavez" ` +
			`are very similar: if they are one artist, make one an alias`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("Lint =\n%s\nwant\n%s", join(got), join(want))
	}
}

// TestLintCreaturePower checks that every creature-like card has power, a
// number or X. Token creatures, gigantic creatures, and evil twins have
// the type creature in the dataset.
func TestLintCreaturePower(t *testing.T) {
	p := func(s string) *card.Power {
		var pw card.Power
		if err := pw.UnmarshalText([]byte(s)); err != nil {
			t.Fatal(err)
		}
		return &pw
	}
	cards := []card.Card{
		{Title: "Troll", Type: "creature", Power: p("8"),
			Printings: []card.Printing{{Set: "callofthearchons", Number: "046"}}},
		{Title: "Picaroon", Type: "creature", Power: p("X"),
			Printings: []card.Printing{{Set: "massmutation", Number: "028"}}},
		{Title: "Grumpus", Type: "creature", Flags: []string{"tokencreature"},
			Printings: []card.Printing{
				{Set: "windsofexchange", Number: "T01"},
				{Set: "menagerie", Number: "T02"},
			}},
		{Title: "Anger", Type: "action",
			Printings: []card.Printing{{Set: "callofthearchons", Number: "001"}}},
	}
	var got []string
	for _, f := range Lint(map[string]File{}, cards) {
		got = append(got, f.String())
	}
	want := []string{
		`error: menagerie.json: creature "Grumpus" (T02) has no power: add a card fix with the power`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("Lint =\n%s\nwant\n%s", join(got), join(want))
	}
}

// TestLintArchitects checks the kinds of the architects, and that only a
// public architect has a name.
func TestLintArchitects(t *testing.T) {
	cards := []card.Card{{
		Title: "Caught You Napping",
		Printings: []card.Printing{
			{Set: "draconianmeasures", Number: "138"},
			{Set: "draconianmeasures", Number: "189"},
			{Set: "draconianmeasures", Number: "190"},
			{Set: "draconianmeasures", Number: "191"},
			{Set: "draconianmeasures", Number: "192"},
		},
	}}
	files := map[string]File{
		"draconianmeasures": {Architects: map[string]card.Architect{
			"138": {Kind: card.ArchitectUnknown},
			"189": {Kind: card.ArchitectPublic, Name: "dmikalova"},
			"190": {Kind: card.ArchitectPublic},
			"191": {Kind: card.ArchitectAnonymous, Name: "Secret"},
			"192": {Kind: "famous"},
			"999": {Kind: card.ArchitectUnknown},
		}},
	}
	var got []string
	for _, f := range Lint(files, cards) {
		got = append(got, f.String())
	}
	want := []string{
		`error: draconianmeasures.json: architect of 190 is public but has no name`,
		`error: draconianmeasures.json: architect of 191 is anonymous but has a name`,
		`error: draconianmeasures.json: architect of 192 has the kind "famous"`,
		`error: draconianmeasures.json: architect of 999: no printing has this number`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("Lint =\n%s\nwant\n%s", join(got), join(want))
	}
}
