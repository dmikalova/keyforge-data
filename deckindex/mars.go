package deckindex

import "github.com/RoaringBitmap/roaring/v2"

// Martian Civil War splits Mars into two factions with their own house
// slots. A reader thinks of them as Mars outside that set.
const (
	marsHouse       = "mars"
	martianCivilWar = 892
)

// marsFactions are the house slugs of the Mars factions.
var marsFactions = map[string]bool{"elders": true, "ironyxrebels": true}

// marsDecks returns the decks with Mars or a Mars faction.
func (x *Index) marsDecks() *roaring.Bitmap {
	out := roaring.New()
	for i, h := range x.s.Houses {
		if h == marsHouse || marsFactions[h] {
			out.Or(x.houseBM[i])
		}
	}
	return out
}

// onlyMCW reports whether every deck of bm is a Martian Civil War deck. The
// house facet then shows the factions on their own.
func (x *Index) onlyMCW(bm *roaring.Bitmap) bool {
	mcw := x.setBM[martianCivilWar]
	return mcw != nil && !bm.IsEmpty() && bm.AndCardinality(mcw) == bm.GetCardinality()
}
