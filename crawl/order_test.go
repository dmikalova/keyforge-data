package crawl

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
)

// TestOrderSlicesPlacesEveryDeck checks that the order crawl gives a place
// to each deck: an order row for a known deck, a feed record for a new
// deck. Both rows and records keep the name filter of their query.
func TestOrderSlicesPlacesEveryDeck(t *testing.T) {
	words := []string{"lamp", "river", "stone", "ember", "quill", "frost"}
	f := &fakeFeed{maxPages: 2, names: map[string]string{}}
	for i := range 90 {
		id := fmt.Sprintf("cota-%02d", i)
		f.decks = append(f.decks, fakeDeck{id, 341, []string{"Brobnar", "Dis", "Logos"}})
		f.names[id] = fmt.Sprintf("%s of %s %d", words[i%6], words[(i/6)%6], i)
	}
	srv := httptest.NewServer(f)
	defer srv.Close()

	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("order", ModeOrder)
	if err != nil {
		t.Fatal(err)
	}
	// The crawls know the first 60 decks, and the first 20 have a place.
	known := KnownMap{}
	for i := range 60 {
		known.Add(fmt.Sprintf("cota-%02d", i))
	}
	placed := map[string]bool{}
	for i := range 20 {
		placed[fmt.Sprintf("cota-%02d", i)] = true
	}
	plan := func(context.Context) (OrderPlan, error) {
		return testOrderPlan(t, store, c, f, placed)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := OrderConfig{MaxPages: 2, Known: known, Plan: plan}
	if err := OrderSlices(context.Background(), log, testClient(srv.URL), c, cfg); err != nil {
		t.Fatal(err)
	}
	rows, recs := orderPlaces(t, store, c)
	for i, d := range f.decks {
		switch {
		case i < 20:
		case i < 60 && rows[d.id] == "":
			t.Errorf("known deck %s has no order row", d.id)
		case i >= 60 && recs[d.id] == "":
			t.Errorf("new deck %s has no feed record", d.id)
		}
	}
	for i := range 60 {
		if id := fmt.Sprintf("cota-%02d", i); recs[id] != "" {
			t.Errorf("deck %s was known and got a feed record", id)
		}
	}
	st := OrderState{}
	if err := c.State(&st); err != nil {
		t.Fatal(err)
	}
	if !st.Done || st.Open != 0 {
		t.Errorf("state = done %v open %d, want done with no open decks", st.Done, st.Open)
	}
	if _, err := os.Stat(filepath.Join(c.Dir(), LeftFile)); !os.IsNotExist(err) {
		t.Errorf("left file: %v, want none", err)
	}
	if err := c.Close(nil, true); err != nil {
		t.Fatal(err)
	}
}

// testOrderPlan plans from the places that the order crawl stored.
func testOrderPlan(
	t *testing.T,
	store *raw.Store,
	c *raw.Crawl,
	f *fakeFeed,
	placed map[string]bool,
) (OrderPlan, error) {
	t.Helper()
	rows, recs := orderPlaces(t, store, c)
	var decks []OrderDeck
	for _, d := range f.decks {
		p := placed[d.id] || rows[d.id] != "" || recs[d.id] != ""
		decks = append(decks, OrderDeck{ID: d.id, Name: f.names[d.id], Placed: p})
	}
	plan := OrderPlan{}
	for _, d := range decks {
		if !d.Placed {
			plan.Open++
		}
	}
	frags, left := PlanFragments(decks, 2*2*mv.PageSize)
	for _, fr := range frags {
		plan.Slices = append(
			plan.Slices,
			OrderSlice{Expansion: 341, Search: fr.Search, Count: fr.Count},
		)
	}
	plan.Left = left
	return plan, nil
}

// orderPlaces returns the name filter of each order row and of each feed
// record of the order crawl, by deck.
func orderPlaces(t *testing.T, store *raw.Store, c *raw.Crawl) (rows, recs map[string]string) {
	t.Helper()
	if err := c.Checkpoint(nil); err != nil {
		t.Fatal(err)
	}
	rows, recs = map[string]string{}, map[string]string{}
	for r, err := range OrderRows(c.Dir()) {
		if err != nil {
			t.Fatal(err)
		}
		if r.Feed.Search == "" {
			t.Errorf("order row of %s has no search", r.Deck)
		}
		rows[r.Deck] = r.Feed.Search
	}
	for rec, err := range store.Records("order") {
		if err != nil {
			t.Fatal(err)
		}
		d, err := mv.ParseDeckObject(rec.Deck)
		if err != nil {
			t.Fatal(err)
		}
		if rec.Feed == nil || rec.Feed.Search == "" {
			t.Errorf("record of %s has no search", d.ID)
			continue
		}
		recs[d.ID] = rec.Feed.Search
	}
	return rows, recs
}
