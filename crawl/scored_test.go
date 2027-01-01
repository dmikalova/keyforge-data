package crawl

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/raw"
)

func TestSliceListRoundTrip(t *testing.T) {
	want := []ListedSlice{
		{Expansion: 341, Search: "arch", Count: 900, Open: 5, Hours: 7, Pages: 91},
		{
			Expansion: 435, Houses: []string{"Dis", "Logos"}, Count: 20,
			Open: 3, Priority: 1, Hours: 99, Pages: 3,
		},
	}
	var buf bytes.Buffer
	if err := WriteSliceList(&buf, want); err != nil {
		t.Fatal(err)
	}
	var got []ListedSlice
	for s, err := range ReadSliceList(&buf) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, s)
	}
	if len(got) != 2 || got[0].Search != "arch" ||
		!slices.Equal(got[1].Houses, []string{"Dis", "Logos"}) ||
		got[1].Priority != 1 ||
		got[1].Hours != 99 ||
		got[0].Pages != 91 {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// scoredFeed is a feed of 60 decks: 30 with three houses, 30 with three
// others, with a name that has one of three words.
func scoredFeed() *fakeFeed {
	words := []string{"lamp", "river", "stone"}
	f := &fakeFeed{maxPages: 3, names: map[string]string{}}
	for i := range 60 {
		id := fmt.Sprintf("cota-%02d", i)
		h := []string{"Brobnar", "Dis", "Logos"}
		if i%2 == 1 {
			h = []string{"Dis", "Logos", "Mars"}
		}
		f.decks = append(f.decks, fakeDeck{id, 341, h})
		f.names[id] = fmt.Sprintf("%s %d", words[i%3], i)
	}
	return f
}

// TestScoredSlicesReadsTheListInBothOrders checks that the crawl reads each
// slice of the list, a house slice too, in both orders (the slice has more
// decks than one query), finishes a slice before a better one, and gives
// each deck a place.
func TestScoredSlicesReadsTheListInBothOrders(t *testing.T) {
	f := scoredFeed()
	srv := httptest.NewServer(f)
	defer srv.Close()
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("scored", ModeOrder)
	if err != nil {
		t.Fatal(err)
	}
	list := []ListedSlice{
		{Expansion: 341, Houses: []string{"Brobnar", "Dis", "Logos"}, Count: 30},
		{Expansion: 341, Search: "river", Count: 20},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The slice is idle when two calls of Between see no new request.
	last := -1
	cfg := ScoredConfig{
		MaxPages: 2,
		Known:    KnownMap{"cota-01": true},
		Between: func(context.Context) error {
			if f.requests == last {
				cancel()
			}
			last = f.requests
			return nil
		},
		List: func(context.Context) ([]ListedSlice, error) { return list, nil },
		Poll: time.Millisecond,
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	err = ScoredSlices(ctx, log, testClient(srv.URL), c, cfg)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ScoredSlices = %v, want the cancel of the test", err)
	}
	st := &OrderState{}
	if err := c.State(st); err != nil {
		t.Fatal(err)
	}
	if len(st.Order) != 2 || !st.Slices[st.Order[0]].Done || !st.Slices[st.Order[1]].Done {
		t.Fatalf("state = %v, want both slices done", st.Order)
	}
	if k := st.Order[0]; k != "341//Brobnar,Dis,Logos" {
		t.Errorf("first key = %q", k)
	}
	rows, recs := map[string]bool{}, map[string]bool{}
	if err := c.Checkpoint(nil); err != nil {
		t.Fatal(err)
	}
	for r, err := range OrderRows(c.Dir()) {
		if err != nil {
			t.Fatal(err)
		}
		rows[r.Deck] = true
	}
	for rec, err := range store.Records("scored") {
		if err != nil {
			t.Fatal(err)
		}
		recs[string(rec.Deck)] = true
	}
	// The 30 decks of the house slice have 2 pages each way at the limit of
	// 2 pages of 10: all 30 are read, 20 oldest first and 10 newest first.
	for i := 0; i < 60; i += 2 {
		id := fmt.Sprintf("cota-%02d", i)
		found := false
		for rec := range recs {
			if strings.Contains(rec, `"`+id+`"`) {
				found = true
			}
		}
		if !found {
			t.Errorf("deck %s of the house slice has no record", id)
		}
	}
	if !rows["cota-01"] {
		t.Error("the known deck cota-01 of the name slice has no order row")
	}
}

// TestScoredSlicesFinishesTheSliceItStarted checks that a restart goes on
// with the unfinished slice, and not with the first slice of a new list.
func TestScoredSlicesFinishesTheSliceItStarted(t *testing.T) {
	f := scoredFeed()
	srv := httptest.NewServer(f)
	defer srv.Close()
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("scored", ModeOrder)
	if err != nil {
		t.Fatal(err)
	}
	a := OrderSlice{Expansion: 341, Search: "lamp", Count: 20}
	b := OrderSlice{Expansion: 341, Search: "stone", Count: 20}
	st := &OrderState{}
	st.add([]OrderSlice{a})
	if err := c.Checkpoint(st); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	last := -1
	cfg := ScoredConfig{
		MaxPages: 2,
		Known:    KnownMap{},
		Between: func(context.Context) error {
			if f.requests == last {
				cancel()
			}
			last = f.requests
			return nil
		},
		Poll: time.Millisecond,
		// The new list has b first.
		List: func(context.Context) ([]ListedSlice, error) {
			return []ListedSlice{{OrderSlice: b}, {OrderSlice: a}}, nil
		},
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	_ = ScoredSlices(ctx, log, testClient(srv.URL), c, cfg)
	got := &OrderState{}
	if err := c.State(got); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Order, []string{"341/lamp", "341/stone"}) {
		t.Fatalf("order = %v, want lamp (unfinished) before stone", got.Order)
	}
}

func TestProbeHousesAsksOnce(t *testing.T) {
	f := scoredFeed()
	srv := httptest.NewServer(f)
	defer srv.Close()
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("scored", ModeOrder)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	for range 2 {
		if err := ProbeHouses(context.Background(), log, testClient(srv.URL), c, 341,
			[]string{"Brobnar", "Dis"}); err != nil {
			t.Fatal(err)
		}
	}
	if f.requests != 1 {
		t.Errorf("requests = %d, want 1", f.requests)
	}
	p, err := ReadProbe(c.Dir())
	if err != nil || p == nil || p.Count != 0 || p.Error == "" {
		// The fake feed matches a filter of two houses to no deck and sends 404.
		t.Fatalf("probe = %+v, %v; want a refusal", p, err)
	}
}
