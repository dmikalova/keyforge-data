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
	locs, err := store.OpenCrawl("locales", ModeRefresh)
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
			Decks: []string{"deck-0", "deck-2"},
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
	if !locs.Manifest.Done {
		t.Error("the locales crawl is not done")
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

// TestLocalesResumes checks that a new Locales continues from the saved
// count of each language.
func TestLocalesResumes(t *testing.T) {
	f := &fakeMV{decks: [][]string{{"c1"}, {"c2"}}}
	srv := httptest.NewServer(f)
	defer srv.Close()

	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("locales", ModeRefresh)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Checkpoint(RefreshState{"de": 2, "fr": 1}); err != nil {
		t.Fatal(err)
	}
	l := &Locales{Crawl: c, Decks: []string{"deck-0", "deck-1"}, Langs: []string{"de", "fr"}}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	client := testClient(srv.URL)
	for {
		more, err := l.Step(context.Background(), log, client)
		if err != nil {
			t.Fatal(err)
		}
		if !more {
			break
		}
	}
	if want := []string{"/api/decks/deck-1/?links=cards fr-fr"}; !slices.Equal(f.requests, want) {
		t.Errorf("requests = %q, want %q", f.requests, want)
	}
}
