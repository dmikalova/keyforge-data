package overrides

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/dmikalova/keyforge-data/card"
)

// goodBoon returns a Vault Assault boon that passes every check.
func goodBoon() card.VaultAssaultCard {
	return card.VaultAssaultCard{
		Number: "VA04", Name: "Destruction", Type: "boon", Initiative: 3,
		Text: "Reveal: Destroy both chosen cards.", Artist: "Daniel Cotter",
		Image: "vaultassault/va04-destruction.webp",
	}
}

// TestLintVaultAssault checks the Vault Assault cards: unique numbers, the
// required fields, the type, the initiative, and the image path.
func TestLintVaultAssault(t *testing.T) {
	ok := goodBoon()
	title := goodBoon()
	title.Number, title.Type, title.Initiative = "VA01", "title", 0
	title.Image = "vaultassault/va01-first-player.webp"
	twice := goodBoon()
	bad := card.VaultAssaultCard{Number: "VA4", Type: "hero", Initiative: 7, Image: "va/x.png"}
	titled := title
	titled.Number, titled.Initiative, titled.Image = "VA08", 2, "vaultassault/va08-x.webp"
	files := map[string]File{
		VaultAssaultFile: {VaultAssault: []card.VaultAssaultCard{ok, title, twice, bad, titled}},
		LabelsFile:       {VaultAssault: []card.VaultAssaultCard{ok}},
	}
	var got []string
	for _, f := range Lint(files, nil) {
		got = append(got, f.String())
	}
	want := []string{
		`error: _vaultassault.json: vault assault card VA04 is in the file twice`,
		`error: _vaultassault.json: vault assault card "VA4": the number is not like VA01`,
		`error: _vaultassault.json: vault assault card VA4 has no name`,
		`error: _vaultassault.json: vault assault card VA4 has no text`,
		`error: _vaultassault.json: vault assault card VA4 has no artist`,
		`error: _vaultassault.json: vault assault card VA4: "hero" is not a type`,
		`error: _vaultassault.json: vault assault card VA4: initiative 7, want 1 to 6 for a boon only`,
		`error: _vaultassault.json: vault assault card VA4: image "va/x.png" is not vaultassault/va4-<name>.webp`,
		`error: _vaultassault.json: vault assault card VA08: initiative 2, want 1 to 6 for a boon only`,
		`error: _labels.json: the Vault Assault cards belong in _vaultassault.json`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("Lint =\n%s\nwant\n%s", join(got), join(want))
	}
}

// TestLintVaultAssaultImages checks that each Vault Assault card image is
// in the art directory.
func TestLintVaultAssaultImages(t *testing.T) {
	ok := goodBoon()
	missing := goodBoon()
	missing.Number, missing.Image = "VA05", "vaultassault/va05-authority.webp"
	files := map[string]File{
		VaultAssaultFile: {VaultAssault: []card.VaultAssaultCard{ok, missing}},
	}
	art := fstest.MapFS{"vaultassault/va04-destruction.webp": {Data: []byte("webp")}}
	var got []string
	for _, f := range LintImages(files, art) {
		got = append(got, f.String())
	}
	want := []string{
		`error: _vaultassault.json: vault assault card VA05: no image file vaultassault/va05-authority.webp`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("LintImages =\n%s\nwant\n%s", join(got), join(want))
	}
}
