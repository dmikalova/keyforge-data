package main

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"github.com/dmikalova/keyforge-data/raw"
)

// TestProphecyPlan checks that the plan has the Prophetic Visions decks of
// every store, the dumps too, without the decks that have a record with
// the whole order.
func TestProphecyPlan(t *testing.T) {
	put := func(store *raw.Store, crawl, mode string, recs ...raw.Record) {
		t.Helper()
		c, err := store.OpenCrawl(crawl, mode)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range recs {
			if err := c.WriteRecord(r); err != nil {
				t.Fatal(err)
			}
		}
		if err := c.Close(nil, false); err != nil {
			t.Fatal(err)
		}
	}
	deck := func(id string, exp int, order ...string) raw.Record {
		return raw.Record{
			Source:     "feed",
			Deck:       []byte(`{"id":"` + id + `","expansion":` + strconv.Itoa(exp) + `}`),
			Prophecies: order,
		}
	}
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	live, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	put(
		store,
		"decks",
		"decks",
		deck(
			"pv-done",
			886,
		),
		deck("pv-open", 886),
		deck("other", 341),
		deck("pv-done", 886, "a", "b", "c", "d"),
		deck("pv-part", 886, "a", "b", "c"),
	)
	put(store, "dump-20261118", raw.ModeDump, deck("pv-dump", 886))
	put(live, "live-1", "live", deck("pv-live", 886))
	got, err := prophecyPlan([]*raw.Store{store, live})(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"pv-dump", "pv-live", "pv-open", "pv-part"}; !slices.Equal(got, want) {
		t.Errorf("plan %v, want %v", got, want)
	}
}
