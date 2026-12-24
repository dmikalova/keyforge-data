package distill

import (
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/overrides"
)

// TestCertainDarkness checks that the dataset has the Certain Darkness cards
// of the overrides, by number, and that the cards change the dataset version.
func TestCertainDarkness(t *testing.T) {
	in := []card.CertainDarknessCard{
		{Number: "004", Name: "Crawling Chaos"},
		{Number: "001", Name: "Seething Corruption"},
	}
	r := &run{in: Input{Overrides: map[string]Override{
		overrides.CertainDarknessFile: {CertainDarkness: in},
	}}}
	d := r.dataset(nil)
	var got []string
	for _, c := range d.CertainDarkness {
		got = append(got, c.Number)
	}
	if want := []string{"001", "004"}; !slices.Equal(got, want) {
		t.Errorf("certain darkness numbers = %v, want %v", got, want)
	}
	if in[0].Number != "004" {
		t.Error("certain darkness: the input order changed")
	}
	if empty := (&run{}).dataset(nil); empty.CertainDarkness != nil ||
		empty.Version == d.Version {
		t.Errorf(
			"without the file: cards %v, same version %v",
			empty.CertainDarkness,
			empty.Version == d.Version,
		)
	}
}
