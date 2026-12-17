package deckindex

import (
	"bytes"
	"context"
	"testing"
	"time"
)

// TestUnique checks the unique copies. A variant is the card, the printed
// house and the bonus icons in printed order, in any set.
func TestUnique(t *testing.T) {
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	b := NewBuilder(fixtureDataset(), fixtureMVCards(), nil)
	add := func(id string, cards []string, bonus ...Bonus) {
		b.Add(Deck{
			ID: id, Name: id, Expansion: 341, Houses: []string{"Brobnar", "Dis", "Logos"},
			Cards: cards, Bonus: bonus, Fetched: day,
		})
	}
	// Deck 1: a Troll in another house (a maverick), a Pitlord with house
	// and capture icons, and two copies of Library Access.
	add("11111111-0000-4000-8000-000000000001",
		[]string{mvTroll, mvTrollMav, mvPit, mvAccess, mvAccess},
		Bonus{CardID: mvPit, Icons: []string{"capture", "brobnar"}})
	// Deck 2: a Troll, and a Pitlord with the same icons in another Master
	// Vault order: the card prints the house icon first, so it is the same.
	add("22222222-0000-4000-8000-000000000002",
		[]string{mvTroll, mvPit},
		Bonus{CardID: mvPit, Icons: []string{"brobnar", "capture"}})
	// Deck 3: a Pitlord with two capture icons, which no other copy has.
	add("33333333-0000-4000-8000-000000000003",
		[]string{mvTroll, mvPit},
		Bonus{CardID: mvPit, Icons: []string{"capture", "capture"}})
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	// The maverick Troll and the Pitlord with two captures are unique. The
	// two copies of Library Access in one deck are not.
	if n := x.s.Unique.GetCardinality(); n != 2 {
		t.Errorf("unique copies %d, want 2", n)
	}
	for q, want := range map[string]int{
		"is:unique":                        2,
		"is:unique>=2":                     0,
		"card(is:unique name:troll)":       1,
		"card(is:unique bonus:capture>=2)": 1,
		"card(is:unique name:library)":     0,
		"-is:unique":                       1,
	} {
		res, err := x.Search(context.Background(), q, 0, 0)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		if res.Total != want {
			t.Errorf("%s: %d decks, want %d", q, res.Total, want)
		}
	}
	v, _ := x.Deck("33333333-0000-4000-8000-000000000003")
	n := 0
	for _, c := range v.Cards {
		if c.Unique {
			n++
		}
	}
	if n != 1 {
		t.Errorf("deck 3 has %d unique copies, want 1", n)
	}
	q, err := x.Parse("uniques>=2")
	if err != nil || q.String() != "card(is:unique)>=2" {
		t.Errorf("uniques>=2 reads as %v, %v", q, err)
	}
	// The unique copies survive a write and a load.
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	y, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if !y.s.Unique.Equals(x.s.Unique) || y.stat(statUniques).at(0) != x.stat(statUniques).at(0) {
		t.Error("the load lost the unique copies")
	}
}
