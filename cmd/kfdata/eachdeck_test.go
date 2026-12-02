package main

import (
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/raw"
)

// TestEachDeckSkipsDumps checks that the crawler's reads skip a dump
// crawl, that the index build reads it, and that a record keeps its own
// fetch time.
func TestEachDeckSkipsDumps(t *testing.T) {
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fetched := time.Date(2026, 11, 4, 4, 0, 8, 0, time.UTC)
	for _, c := range []struct{ id, mode, source string }{
		{"decks", "decks", "feed"},
		{"dump-20261118", raw.ModeDump, raw.SourceDump},
	} {
		cr, err := store.OpenCrawl(c.id, c.mode)
		if err != nil {
			t.Fatal(err)
		}
		if err := cr.WriteRecord(raw.Record{
			Fetched: fetched, Locale: "en", Source: c.source,
			Deck: []byte(`{"id":"` + c.id + `"}`),
		}); err != nil {
			t.Fatal(err)
		}
		if err := cr.Close(nil, true); err != nil {
			t.Fatal(err)
		}
	}
	if mode, err := store.CrawlMode("dump-20261118"); err != nil || mode != raw.ModeDump {
		t.Fatalf("CrawlMode = %q, %v", mode, err)
	}
	for _, c := range []struct {
		dumps bool
		want  []string
	}{{false, []string{"feed"}}, {true, []string{"feed", raw.SourceDump}}} {
		var got []string
		err := eachDeck(store, c.dumps, func(rec raw.Record) error {
			if !rec.Fetched.Equal(fetched) {
				t.Errorf("fetched %s, want %s", rec.Fetched, fetched)
			}
			got = append(got, rec.Source)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(c.want) || got[0] != c.want[0] ||
			len(got) > 1 && got[1] != c.want[1] {
			t.Errorf("eachDeck(dumps %v) = %v, want %v", c.dumps, got, c.want)
		}
	}
}
