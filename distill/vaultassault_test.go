package distill

import (
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/overrides"
)

// TestVaultAssault checks that the dataset has the Vault Assault cards of
// the overrides, by number, and that the cards change the dataset version.
func TestVaultAssault(t *testing.T) {
	in := []card.VaultAssaultCard{
		{Number: "VA04", Name: "Destruction"},
		{Number: "VA01", Name: "First Player"},
	}
	r := &run{in: Input{Overrides: map[string]Override{
		overrides.VaultAssaultFile: {VaultAssault: in},
	}}}
	d := r.dataset(nil)
	var got []string
	for _, c := range d.VaultAssault {
		got = append(got, c.Number)
	}
	if want := []string{"VA01", "VA04"}; !slices.Equal(got, want) {
		t.Errorf("vault assault numbers = %v, want %v", got, want)
	}
	if in[0].Number != "VA04" {
		t.Error("vault assault: the input order changed")
	}
	if empty := (&run{}).dataset(nil); empty.VaultAssault != nil || empty.Version == d.Version {
		t.Errorf(
			"without the file: cards %v, same version %v",
			empty.VaultAssault,
			empty.Version == d.Version,
		)
	}
}
