package deckindex

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/card"
)

// TestProphecyOrder checks that the prophecies keep the Master Vault order
// after the other cards of their house, and that the other cards sort by
// title.
func TestProphecyOrder(t *testing.T) {
	t.Parallel()

	copies := []deckCopy{
		{house: 3, title: "The Cards Will Tell", prophecy: 1},
		{house: 0, title: "Zorg"},
		{house: 3, title: "Look How Far You've Come", prophecy: 2},
		{house: 3, title: "Archon Power"},
		{house: 3, title: "Stars Aligned", prophecy: 3},
		{house: 0, title: "Anger"},
		{house: 3, title: "Heads, I Win", prophecy: 4},
	}
	slices.SortStableFunc(copies, compareCopies)

	got := make([]string, len(copies))
	for i, c := range copies {
		got[i] = c.title
	}

	want := []string{
		"Anger", "Zorg", "Archon Power",
		"The Cards Will Tell", "Look How Far You've Come", "Stars Aligned", "Heads, I Win",
	}
	if !slices.Equal(got, want) {
		t.Errorf("order = %q, want %q", got, want)
	}
}

// TestProphecyOrderInDeck checks that a built deck lists its prophecies in
// the order of the Master Vault card list, not in title order.
func TestProphecyOrderInDeck(t *testing.T) {
	t.Parallel()

	ds := fixtureDataset()
	cards := fixtureMVCards()
	titles := []string{"Trust Your Feelings", "Heads, I Win", "Stars Aligned", "It Only Gets Worse"}

	var ids []string

	for i, title := range titles {
		id := fmt.Sprintf("22222222-0000-0000-0000-00000000000%d", i)
		ds.Cards = append(ds.Cards, card.Card{
			ID: fmt.Sprintf("prophecy-%d", i), Title: title, Type: "reference",
			Flags: []string{"reference"}, Group: "prophecy",
			Printings: []card.Printing{{
				Set: "ageofascension", Number: fmt.Sprintf("P%02d", 20-i), Rarity: "Special",
				MVIDs: []string{id},
			}},
		})
		cards[id] = MVCard{ID: id, House: "Prophecy", IsNonDeck: true}
		ids = append(ids, id)
	}

	b := NewBuilder(ds, cards, nil)
	b.Add(Deck{
		ID: deckA, Name: "A", Expansion: 341, Houses: []string{"Brobnar"},
		Cards: append([]string{mvTroll}, ids...), Fetched: time.Unix(100, 0),
	})

	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}

	v, _ := x.Deck(deckA)

	var got []string

	for _, c := range v.Cards {
		if c.Card.Group == "prophecy" {
			got = append(got, c.Card.Title)
		}
	}

	if !slices.Equal(got, titles) {
		t.Errorf("prophecies = %q, want %q", got, titles)
	}
}
