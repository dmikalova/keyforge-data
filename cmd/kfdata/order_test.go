package main

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/crawl"
	"github.com/dmikalova/keyforge-data/raw"
)

// TestOrderDecksPlaces checks the places that the order plan reads: a feed
// record with a place, a row of the feed-order file, and an order row. A
// dump deck and a feed record without a place have no place.
func TestOrderDecksPlaces(t *testing.T) {
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	deck := func(id string) []byte {
		return []byte(`{"id":"` + id + `","name":"Name ` + id + `","expansion":341}`)
	}
	pos := &raw.FeedPos{Expansion: 341, Ordering: "date", Page: 1, Count: 9}
	for _, c := range []struct {
		crawl, mode string
		recs        []raw.Record
	}{
		{"decks", crawl.ModeDecks, []raw.Record{
			{Source: "feed", Deck: deck("fed"), Feed: pos},
			{Source: "feed", Deck: deck("old")},
			{Source: "feed", Deck: deck("recovered")},
			{Source: "feed", Deck: deck("rowed")},
		}},
		{"dump", raw.ModeDump, []raw.Record{{Source: raw.SourceDump, Deck: deck("dumped")}}},
		{"order", crawl.ModeOrder, nil},
	} {
		cr, err := store.OpenCrawl(c.crawl, c.mode)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range c.recs {
			r.Locale = "en"
			if err := cr.WriteRecord(r); err != nil {
				t.Fatal(err)
			}
		}
		if err := cr.Close(nil, true); err != nil {
			t.Fatal(err)
		}
	}
	row := func(id string) []byte {
		b, err := json.Marshal(crawl.FeedOrder{Deck: id, Fetched: time.Now(), Feed: *pos})
		if err != nil {
			t.Fatal(err)
		}
		return append(b, '\n')
	}
	dir := filepath.Join(store.Root, "crawls")
	write := func(path string, b []byte) {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0o640); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "decks", crawl.FeedOrderFile), row("recovered"))
	write(filepath.Join(dir, "order", crawl.OrderDir, "2026-12-06.jsonl"), row("rowed"))

	bySet, err := orderDecks(store, "order")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"dumped":    false,
		"fed":       true,
		"old":       false,
		"recovered": true,
		"rowed":     true,
	}
	got := map[string]bool{}
	for _, d := range bySet[341] {
		got[d.ID] = d.Placed
		if d.Name != "Name "+d.ID {
			t.Errorf("deck %s name %q", d.ID, d.Name)
		}
	}
	if len(got) != len(want) {
		t.Errorf("decks = %v, want %v", got, want)
	}
	for id, p := range want {
		if got[id] != p {
			t.Errorf("deck %s placed %v, want %v", id, got[id], p)
		}
	}
}
