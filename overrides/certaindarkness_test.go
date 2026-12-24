package overrides

import (
	"os"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/dmikalova/keyforge-data/card"
)

// goodRazor returns a Certain Darkness creature that passes every check.
func goodRazor() card.CertainDarknessCard {
	return card.CertainDarknessCard{
		Number: "003", Name: "Black Razor", Type: "creature", Traits: []string{"nothing"},
		Power: 3, Rarity: "uncommon", Text: "Skirmish. Splash-attack 3.",
		Artist: "Arthur Magalhaes", Image: "certaindarkness/003-black-razor.webp",
	}
}

// TestLintCertainDarkness checks the Certain Darkness cards: unique numbers,
// the required fields, the type, the rarity, the stats of a creature, and
// the image path.
func TestLintCertainDarkness(t *testing.T) {
	action := goodRazor()
	action.Number, action.Type, action.Power, action.Aember = "001", "action", 0, 1
	action.Image = "certaindarkness/001-seething-corruption.webp"
	twice := goodRazor()
	bad := card.CertainDarknessCard{
		Number: "8", Type: "token", Rarity: "special", Power: 2, Image: "cd/x.png",
	}
	weak := goodRazor()
	weak.Number, weak.Power, weak.Image = "002", 0, "certaindarkness/002-x.webp"
	files := map[string]File{
		CertainDarknessFile: {CertainDarkness: []card.CertainDarknessCard{
			goodRazor(), action, twice, bad, weak,
		}},
		LabelsFile: {CertainDarkness: []card.CertainDarknessCard{goodRazor()}},
	}
	var got []string
	for _, f := range Lint(files, nil) {
		got = append(got, f.String())
	}
	want := []string{
		`error: _certaindarkness.json: certain darkness card 003 is in the file twice`,
		`error: _certaindarkness.json: certain darkness card "8": the number is not like 001`,
		`error: _certaindarkness.json: certain darkness card 8 has no name`,
		`error: _certaindarkness.json: certain darkness card 8 has no text`,
		`error: _certaindarkness.json: certain darkness card 8 has no artist`,
		`error: _certaindarkness.json: certain darkness card 8: "token" is not a type`,
		`error: _certaindarkness.json: certain darkness card 8: "special" is not a rarity`,
		`error: _certaindarkness.json: certain darkness card 8: power 2 and armor 0, want power for a creature only`,
		`error: _certaindarkness.json: certain darkness card 8: image "cd/x.png" is not certaindarkness/8-<name>.webp`,
		`error: _certaindarkness.json: certain darkness card 002: power 0 and armor 0, want power for a creature only`,
		`error: _labels.json: the Certain Darkness cards belong in _certaindarkness.json`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("Lint =\n%s\nwant\n%s", join(got), join(want))
	}
}

// TestLintCertainDarknessImages checks that each Certain Darkness card image
// is in the art directory.
func TestLintCertainDarknessImages(t *testing.T) {
	missing := goodRazor()
	missing.Number, missing.Image = "004", "certaindarkness/004-crawling-chaos.webp"
	files := map[string]File{
		CertainDarknessFile: {CertainDarkness: []card.CertainDarknessCard{goodRazor(), missing}},
	}
	art := fstest.MapFS{"certaindarkness/003-black-razor.webp": {Data: []byte("webp")}}
	var got []string
	for _, f := range LintImages(files, art) {
		got = append(got, f.String())
	}
	want := []string{
		`error: _certaindarkness.json: certain darkness card 004: no image file certaindarkness/004-crawling-chaos.webp`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("LintImages =\n%s\nwant\n%s", join(got), join(want))
	}
}

// TestCertainDarknessFile checks that overrides/_certaindarkness.json has
// the 7 cards, passes the lint, and that each card image is in assets/art.
func TestCertainDarknessFile(t *testing.T) {
	f, err := Load("../overrides", CertainDarknessFile)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(f.CertainDarkness); n != 7 {
		t.Fatalf("_certaindarkness.json has %d cards, want 7", n)
	}
	files := map[string]File{CertainDarknessFile: f}
	findings := append(Lint(files, nil), LintImages(files, os.DirFS("../assets/art"))...)
	for _, x := range findings {
		t.Error(x)
	}
}
