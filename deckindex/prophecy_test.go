package deckindex

import (
	"slices"
	"testing"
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
