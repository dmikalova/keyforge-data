package crawl

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
)

// prophecyMV serves single-deck responses: "with" has a prophecy order,
// "part" has a part of one, "without" has none, and any other deck is not found.
type prophecyMV struct {
	requests []string
}

func (f *prophecyMV) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/decks/"), "/")
	f.requests = append(f.requests, id)
	sorts := map[string][4]string{
		"with":    {"2", "1", "4", "3"},
		"part":    {"2", "1", "null", "3"},
		"without": {"null", "null", "null", "null"},
	}
	s, ok := sorts[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	_, _ = fmt.Fprintf(
		w,
		`{"data":{"id":%q,"expansion":886,"_links":{"cards":["p1","p2","p3","p4"]}},
		"_linked":{"cards":[{"id":"p1","sort_override":%s},{"id":"p2","sort_override":%s},
		{"id":"p3","sort_override":%s},{"id":"p4","sort_override":%s}]}}`,
		id,
		s[0],
		s[1],
		s[2],
		s[3],
	)
}

// TestPropheciesFetchesThePlan checks that the prophecy backfill fetches
// each planned deck into the deck crawl with its order, and plans again
// only after PropheciesEvery, without the decks that Master Vault sent
// without an order.
func TestPropheciesFetchesThePlan(t *testing.T) {
	f := &prophecyMV{}
	srv := httptest.NewServer(f)
	defer srv.Close()
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("decks", ModeDecks)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	plans := 0
	p := &Prophecies{
		Crawl: c,
		Plan: func(context.Context) ([]string, error) {
			plans++
			return []string{"gone", "part", "with", "without"}, nil
		},
		Now: func() time.Time { return now },
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	client := testClient(srv.URL)
	ctx := context.Background()
	steps := 0
	for {
		more, err := p.Step(ctx, log, client)
		if err != nil {
			t.Fatal(err)
		}
		if !more {
			break
		}
		steps++
	}
	if steps != 4 || plans != 1 {
		t.Errorf("steps %d, plans %d, want 4 and 1", steps, plans)
	}
	got := map[string][]string{}
	for rec, err := range store.Records("decks") {
		if err != nil {
			t.Fatal(err)
		}
		if rec.Source != "deck" {
			t.Errorf("source %q", rec.Source)
		}
		d, err := mv.ParseDeckObject(rec.Deck)
		if err != nil {
			t.Fatal(err)
		}
		got[d.ID] = rec.Prophecies
	}
	if len(got) != 3 || !slices.Equal(got["with"], []string{"p2", "p1", "p4", "p3"}) ||
		!slices.Equal(got["part"], []string{"p2", "p1", "p4"}) || got["without"] != nil {
		t.Errorf("records %v", got)
	}

	// The next plan is after PropheciesEvery, with "part" again and without
	// "without".
	now = now.Add(PropheciesEvery)
	f.requests = nil
	for {
		more, err := p.Step(ctx, log, client)
		if err != nil {
			t.Fatal(err)
		}
		if !more {
			break
		}
	}
	if want := []string{"gone", "part", "with"}; plans != 2 || !slices.Equal(f.requests, want) {
		t.Errorf("plans %d, requests %v, want 2 and %v", plans, f.requests, want)
	}
	if err := c.Close(nil, false); err != nil {
		t.Fatal(err)
	}
}
