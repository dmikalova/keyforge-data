package distill

import (
	"cmp"
	"slices"

	"github.com/dmikalova/keyforge-data/card"
)

// community returns the Community cards of overrides/_community.json, by
// number. The cards are override data only: no Master Vault card has them.
func community(in []card.CommunityCard) []card.CommunityCard {
	if len(in) == 0 {
		return nil
	}
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b card.CommunityCard) int {
		return cmp.Compare(a.Number, b.Number)
	})
	return out
}
