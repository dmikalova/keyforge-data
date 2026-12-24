package distill

import (
	"cmp"
	"slices"

	"github.com/dmikalova/keyforge-data/card"
)

// vaultAssault returns the Vault Assault cards of
// overrides/_vaultassault.json, by number. The cards are override data only:
// no Master Vault card has them.
func vaultAssault(in []card.VaultAssaultCard) []card.VaultAssaultCard {
	if len(in) == 0 {
		return nil
	}
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b card.VaultAssaultCard) int {
		return cmp.Compare(a.Number, b.Number)
	})
	return out
}
