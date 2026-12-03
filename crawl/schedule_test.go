package crawl

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/raw"
)

// TestSchedulerOrder checks the order of the jobs: the queue before each
// step, the tail first, then the languages one at a time, and nothing more
// until the next tail.
func TestSchedulerOrder(t *testing.T) {
	f := &fakeMV{decks: [][]string{{"c1", "c2"}, {"c3"}, {"c1", "c4"}}}
	srv := httptest.NewServer(f)
	defer srv.Close()

	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	decks, err := store.OpenCrawl("decks", ModeDecks)
	if err != nil {
		t.Fatal(err)
	}
	locs, err := store.OpenCrawl("locales", ModeLocales)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	queued := 0
	s := &Scheduler{
		Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		Client:    testClient(srv.URL),
		Crawl:     decks,
		Known:     map[string]bool{},
		TailEvery: 10 * time.Minute,
		Queue:     func(context.Context) error { queued++; return nil },
		Locales: &Locales{
			Crawl: locs,
			Covers: []SetDecks{
				{Set: "a", Decks: []string{"deck-0"}},
				{Set: "b", Decks: []string{"deck-2"}},
			},
			Langs: []string{"de", "fr"},
		},
		Now: func() time.Time { return now },
	}
	ctx := context.Background()

	if err := s.Between(ctx); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"/api/decks/?links=cards&ordering=-date&page=1&page_size=10 en-us",
		"/api/decks/deck-0/?links=cards de-de",
		"/api/decks/deck-2/?links=cards de-de",
		"/api/decks/deck-0/?links=cards fr-fr",
		"/api/decks/deck-2/?links=cards fr-fr",
	}
	if !slices.Equal(f.requests, want) {
		t.Errorf("requests =\n%s\nwant\n%s",
			strings.Join(f.requests, "\n"), strings.Join(want, "\n"))
	}
	if len(s.Known) != 3 {
		t.Errorf("known = %d, want the 3 tailed decks", len(s.Known))
	}
	if queued < len(want) {
		t.Errorf("queue ran %d times, want at least one time for each step", queued)
	}

	// No tail is due and the languages are done: no request.
	f.requests = nil
	if err := s.Between(ctx); err != nil {
		t.Fatal(err)
	}
	if len(f.requests) != 0 {
		t.Errorf("requests = %q, want none", f.requests)
	}

	// The next tail reads one page and finds no new deck.
	now = now.Add(10 * time.Minute)
	if err := s.Between(ctx); err != nil {
		t.Fatal(err)
	}
	if len(f.requests) != 1 || !strings.Contains(f.requests[0], "ordering=-date&page=1") {
		t.Errorf("requests = %q, want one tail page", f.requests)
	}
}

// TestTailStopsAtTheCap checks that a tail round with no known deck reads
// at most tailMaxPages pages.
func TestTailStopsAtTheCap(t *testing.T) {
	f := &fakeMV{}
	for range (tailMaxPages + 5) * 10 {
		f.decks = append(f.decks, []string{"c1"})
	}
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
	if _, err := tailRound(
		context.Background(), testClient(srv.URL), c, KnownMap{}, DecksConfig{},
	); err != nil {
		t.Fatal(err)
	}
	if len(f.requests) != tailMaxPages {
		t.Errorf("pages = %d, want %d", len(f.requests), tailMaxPages)
	}
}

// TestLocalesResumes checks that a new Locales continues from the saved
// count of each language and set, and that a new set or a longer cover
// gets its decks.
func TestLocalesResumes(t *testing.T) {
	f := &fakeMV{decks: [][]string{{"c1"}, {"c2"}, {"c3"}, {"c4"}}}
	srv := httptest.NewServer(f)
	defer srv.Close()

	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("locales", ModeLocales)
	if err != nil {
		t.Fatal(err)
	}
	// German has all of set a. French has one deck of it.
	if err := c.Checkpoint(LocalesState{"de": {"a": 2}, "fr": {"a": 1}}); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	client := testClient(srv.URL)
	run := func(l *Locales) {
		for {
			more, err := l.Step(context.Background(), log, client)
			if err != nil {
				t.Fatal(err)
			}
			if !more {
				return
			}
		}
	}

	run(&Locales{
		Crawl: c,
		Covers: []SetDecks{
			{Set: "a", Decks: []string{"deck-0", "deck-1"}},
			{Set: "new", Decks: []string{"deck-3"}},
		},
		Langs: []string{"de", "fr"},
	})
	want := []string{
		"/api/decks/deck-3/?links=cards de-de",
		"/api/decks/deck-1/?links=cards fr-fr",
		"/api/decks/deck-3/?links=cards fr-fr",
	}
	if !slices.Equal(f.requests, want) {
		t.Errorf("requests = %q, want %q", f.requests, want)
	}

	// A later run with a longer cover of set a fetches only the new deck.
	f.requests = nil
	run(&Locales{
		Crawl: c,
		Covers: []SetDecks{
			{Set: "a", Decks: []string{"deck-0", "deck-1", "deck-2"}},
			{Set: "new", Decks: []string{"deck-3"}},
		},
		Langs: []string{"de"},
	})
	if want := []string{"/api/decks/deck-2/?links=cards de-de"}; !slices.Equal(f.requests, want) {
		t.Errorf("requests = %q, want %q", f.requests, want)
	}
}

// TestTailFromResumes checks that TailFrom returns the page to go on from
// when it stops at the page limit, and 0 when it reaches a page without a
// new deck.
func TestTailFromResumes(t *testing.T) {
	f := &fakeMV{}
	for range 35 {
		f.decks = append(f.decks, []string{"c1"})
	}
	srv := httptest.NewServer(f)
	defer srv.Close()
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("live", "live")
	if err != nil {
		t.Fatal(err)
	}
	known := KnownMap{}
	client := testClient(srv.URL)
	added, next, err := TailFrom(context.Background(), client, c, known, nil, 1, 2)
	if err != nil || added != 20 || next != 3 {
		t.Fatalf("first: added %d next %d err %v, want 20, 3", added, next, err)
	}
	added, next, err = TailFrom(context.Background(), client, c, known, nil, next, 10)
	if err != nil || added != 15 || next != 0 {
		t.Errorf(
			"second: added %d next %d err %v, want 15, 0 at the end of the feed",
			added,
			next,
			err,
		)
	}
}
