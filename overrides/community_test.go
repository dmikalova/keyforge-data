package overrides

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/dmikalova/keyforge-data/card"
)

// goodCommunity returns a Community card that passes every check.
func goodCommunity() card.CommunityCard {
	return card.CommunityCard{
		Number: "001", Name: "KeyForge", Year: 2025, Rarity: "common",
		Text: "This card has no effect.", Skip: "This card cannot be skipped.",
		Image: "community/001-keyforge.webp",
	}
}

// TestLintCommunity checks the Community cards: unique numbers, the
// required fields, the rarity, the image path, and the lore fields.
func TestLintCommunity(t *testing.T) {
	ok := goodCommunity()
	bingo := goodCommunity()
	bingo.Number, bingo.Rarity, bingo.Image = "061-1", "special", "community/061-1-keyforge-bingo.webp"
	twice := goodCommunity()
	bad := card.CommunityCard{
		Number:    "61",
		Year:      2024,
		Rarity:    "mythic",
		Image:     "logo/x.png",
		LoreEntry: 1,
	}
	lore := goodCommunity()
	lore.Number, lore.Image, lore.Lore = "074", "community/074-spire.webp", "All attempts failed."
	files := map[string]File{
		CommunityFile: {Community: []card.CommunityCard{ok, bingo, twice, bad, lore}},
		LabelsFile:    {Community: []card.CommunityCard{ok}},
	}
	var got []string
	for _, f := range Lint(files, nil) {
		got = append(got, f.String())
	}
	want := []string{
		`error: _community.json: community card 001 is in the file twice`,
		`error: _community.json: community card "61": the number is not like 001 or 061-1`,
		`error: _community.json: community card 61 has no name`,
		`error: _community.json: community card 61 has no text`,
		`error: _community.json: community card 61 has no skip`,
		`error: _community.json: community card 61: year 2024 is before 2025`,
		`error: _community.json: community card 61: "mythic" is not a rarity`,
		`error: _community.json: community card 61: image "logo/x.png" is not community/61-<name>.webp`,
		`error: _community.json: community card 61: a lore card needs the lore entry and the lore`,
		`error: _community.json: community card 074: a lore card needs the lore entry and the lore`,
		`error: _labels.json: the community cards belong in _community.json`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("Lint =\n%s\nwant\n%s", join(got), join(want))
	}
}

// TestLintImages checks that each Community card image is in the art
// directory.
func TestLintImages(t *testing.T) {
	ok := goodCommunity()
	missing := goodCommunity()
	missing.Number, missing.Image = "002", "community/002-community.webp"
	noImage := goodCommunity()
	noImage.Number, noImage.Image = "003", ""
	files := map[string]File{
		CommunityFile: {Community: []card.CommunityCard{ok, missing, noImage}},
	}
	art := fstest.MapFS{"community/001-keyforge.webp": {Data: []byte("webp")}}
	var got []string
	for _, f := range LintImages(files, art) {
		got = append(got, f.String())
	}
	want := []string{
		`error: _community.json: community card 002: no image file community/002-community.webp`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("LintImages =\n%s\nwant\n%s", join(got), join(want))
	}
}

// TestLoadCommunity checks that the community section loads, and that the
// loader rejects an unknown field of a Community card.
func TestLoadCommunity(t *testing.T) {
	dir := t.TempDir()
	if err := Save(
		dir,
		CommunityFile,
		File{Community: []card.CommunityCard{goodCommunity()}},
	); err != nil {
		t.Fatal(err)
	}
	f, err := Load(dir, CommunityFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Community) != 1 || f.Community[0] != goodCommunity() {
		t.Errorf("Load = %+v", f.Community)
	}
	bad := `{"community": [{"number": "001", "skipCost": "1"}]}`
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir, "bad"); err == nil {
		t.Error("Load of an unknown community field: want an error")
	}
}
