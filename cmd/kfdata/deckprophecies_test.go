package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/deckindex"
)

// TestWriteProphecies checks the format of the deck-prophecies file.
func TestWriteProphecies(t *testing.T) {
	t.Parallel()

	decks := []deckindex.ProphecyDeck{
		{
			ID:         "a",
			Prophecies: []*card.Card{{Title: "Stars Aligned"}, {Title: "Bad Omen"}},
			Ordered:    true,
		},
		{ID: "b", Prophecies: []*card.Card{{Title: "Overreach"}}},
	}
	var buf bytes.Buffer
	n, unordered, err := writeProphecies(&buf, slices.Values(decks))
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 || unordered != 1 {
		t.Errorf("decks = %d, unordered = %d, want 2 and 1", n, unordered)
	}
	zr, err := gzip.NewReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"id":"a","prophecies":["Stars Aligned","Bad Omen"],"ordered":true},
{"id":"b","prophecies":["Overreach"],"ordered":false}]
`
	if string(got) != want {
		t.Errorf("file = %s, want %s", got, want)
	}
}
