package distill

import (
	"cmp"
	"slices"

	"github.com/dmikalova/keyforge-data/card"
)

// certainDarkness returns the Certain Darkness cards of
// overrides/_certaindarkness.json, by number. The cards are override data
// only: no Master Vault card has them.
func certainDarkness(in []card.CertainDarknessCard) []card.CertainDarknessCard {
	if len(in) == 0 {
		return nil
	}
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b card.CertainDarknessCard) int {
		return cmp.Compare(a.Number, b.Number)
	})
	return out
}
