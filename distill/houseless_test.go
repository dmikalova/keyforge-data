package distill

import (
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/card"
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

// TestHouselessPrintingJoinsHouseCard checks that a card that one set prints
// in the house of the deck and other sets print in a house is one card:
// Clone Home is Mars in Winds of Exchange and houseless in Martian Civil
// War.
func TestHouselessPrintingJoinsHouseCard(t *testing.T) {
	d, _ := Run(Input{
		Cards: [][]byte{
			obj(
				"w1",
				`"card_title":"Clone Home","house":"Mars","card_type":"Action","rarity":"Rare","card_number":"153","expansion":600`,
			),
			obj(
				"m1",
				`"card_title":"Clone Home","house":"Mars","card_type":"Action","rarity":"Rare","card_number":"001","expansion":892`,
			),
			obj(
				"m2",
				`"card_title":"Clone Home","house":"Elders","card_type":"Action","rarity":"Rare","card_number":"001","expansion":892`,
			),
		},
		Now: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
	})
	if len(d.Cards) != 1 {
		t.Fatalf("cards: %+v", d.Cards)
	}
	c := find(t, d, "clonehome-mars")
	if c.House != "mars" || c.Group != "" || c.HasFlag(FlagHouseless) || len(c.Printings) != 2 ||
		c.Printings[0].House != "" || c.Printings[1].Set != "martiancivilwar" ||
		c.Printings[1].House != card.HouseNone {
		t.Errorf("clone home: %+v", c)
	}
}
