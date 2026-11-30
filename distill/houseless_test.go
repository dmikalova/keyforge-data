package distill

import (
	"testing"
	"time"
)

// TestReprintKeepsKindGroup checks that a skybeast keeps the group
// skybeast when a later set reprints it with a plain number in the house
// of the deck (Crucible Clash 328).
func TestReprintKeepsKindGroup(t *testing.T) {
	d, _ := Run(Input{
		Cards: [][]byte{
			obj(
				"s1",
				`"card_title":"Akugyo","house":"Brobnar","card_type":"Creature","power":"5","rarity":"Special","card_number":"S01","expansion":800`,
			),
			obj(
				"c1",
				`"card_title":"Akugyo","house":"Brobnar","card_type":"Creature","power":"5","rarity":"Special","card_number":"328","expansion":918`,
			),
			obj(
				"c2",
				`"card_title":"Akugyo","house":"Mars","card_type":"Creature","power":"5","rarity":"Special","card_number":"328","expansion":918`,
			),
		},
		Overrides: map[string]Override{
			"aemberskies": {KindPrefixes: map[string]string{"S": "Skybeast"}},
		},
		Now: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
	})
	c := find(t, d, "akugyo-none")
	if c.Group != "skybeast" || len(c.Printings) != 2 {
		t.Errorf("akugyo: group %q, %d printings", c.Group, len(c.Printings))
	}
}
