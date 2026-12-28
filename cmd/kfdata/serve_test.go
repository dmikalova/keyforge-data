package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/crawl"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/raw"
	"github.com/dmikalova/keyforge-data/rawpush"
)

// TestCatalogKnown checks the known decks of the tail: the snapshot IDs by
// binary search, and the decks added after it.
func TestCatalogKnown(t *testing.T) {
	const a, b, c = "00000000-0000-4000-8000-000000000003", "00000000-0000-4000-8000-000000000001",
		"00000000-0000-4000-8000-000000000002"
	ka, _ := deckindex.ParseID(a)
	kb, _ := deckindex.ParseID(b)
	k := &catalogKnown{}
	k.reset("v1", 7, [][16]byte{ka, kb})
	if !k.Has(a) || !k.Has(b) || k.Has(c) || k.Has("not an id") {
		t.Errorf("Has: a %v b %v c %v", k.Has(a), k.Has(b), k.Has(c))
	}
	k.Add(c)
	if !k.Has(c) || k.len() != 3 {
		t.Errorf("after Add: has c %v, len %d", k.Has(c), k.len())
	}
}

// TestOwnDecks checks which decks of the store have a feed place: from the
// record, from a place row, or none.
func TestOwnDecks(t *testing.T) {
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("live-1", liveMode)
	if err != nil {
		t.Fatal(err)
	}
	for id, pos := range map[string]*raw.FeedPos{
		"feed": {Ordering: "-date", Page: 1}, "rowed": nil, "single": nil,
	} {
		rec := raw.Record{Locale: "en", Deck: []byte(`{"id":"` + id + `"}`), Feed: pos}
		if err := c.WriteRecord(rec); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Checkpoint(nil); err != nil {
		t.Fatal(err)
	}
	row := `{"deck":"rowed","fetched":"2026-12-28T00:00:00Z","feed":{"ordering":"-date","page":1,"index":2,"count":9}}`
	path := filepath.Join(c.Dir(), crawl.FeedOrderFile)
	if err := os.WriteFile(path, []byte(row+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ownDecks(store)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"feed": true, "rowed": true, "single": false}
	if !maps.Equal(got, want) {
		t.Errorf("ownDecks = %v, want %v", got, want)
	}
}

// TestLoadSecrets checks that the config secret fills the environment
// without replacing a set variable.
func TestLoadSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(
		path,
		[]byte(`{"KFDATA_TEST_A":"from-file","KFDATA_TEST_B":"from-file"}`),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KFDATA_TEST_B", "set")
	if err := loadSecrets(path); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("KFDATA_TEST_A") != "from-file" || os.Getenv("KFDATA_TEST_B") != "set" {
		t.Errorf("A %q B %q", os.Getenv("KFDATA_TEST_A"), os.Getenv("KFDATA_TEST_B"))
	}
	_ = os.Unsetenv("KFDATA_TEST_A")
	if err := loadSecrets(filepath.Join(t.TempDir(), "none.json")); err != nil {
		t.Errorf("a missing file: %v", err)
	}
}

// TestAuthorizeDenies checks that /run needs a Google ID token.
func TestAuthorizeDenies(t *testing.T) {
	callers := []string{"scheduler@example.iam.gserviceaccount.com"}
	for _, h := range []string{"", "Bearer not-a-token", "Basic abc"} {
		r := httptest.NewRequest("POST", "/run", nil)
		if h != "" {
			r.Header.Set("Authorization", h)
		}
		if err := authorize(r, callers); err == nil {
			t.Errorf("authorization %q was accepted", h)
		}
	}
	if got := splitList(" a@x , ,b@y"); len(got) != 2 || got[1] != "b@y" {
		t.Errorf("splitList = %q", got)
	}
}

// TestResumeObjects checks the files that the load pulls: the pacer state,
// the backlog page, and each crawl with a recent file, whole.
func TestResumeObjects(t *testing.T) {
	cutoff := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	old, recent := cutoff.Add(-time.Hour), cutoff.Add(time.Hour)
	objs := []rawpush.Object{
		{Rel: "pacer.json", Updated: old},
		{Rel: "tail.json", Updated: old},
		{Rel: "linked/cards/en/x/abc.json", Updated: recent},
		{Rel: "crawls/old/manifest.json", Updated: old},
		{Rel: "crawls/old/decks/00000.jsonl", Updated: old},
		{Rel: "crawls/new/manifest.json", Updated: recent},
		{Rel: "crawls/new/decks/00000.jsonl.zst", Updated: old},
		{Rel: "crawls/new/decks/00001.jsonl", Updated: recent},
		{Rel: "crawls/", Updated: recent},
	}
	var got []string
	for _, o := range resumeObjects(objs, cutoff) {
		got = append(got, o.Rel)
	}
	want := []string{
		"pacer.json", "tail.json", "crawls/new/manifest.json",
		"crawls/new/decks/00000.jsonl.zst", "crawls/new/decks/00001.jsonl",
	}
	if !slices.Equal(got, want) {
		t.Errorf("resumeObjects = %q, want %q", got, want)
	}
	if n := len(resumeObjects(objs, time.Time{})); n != 7 {
		t.Errorf("without a cutoff: %d objects, want 7", n)
	}
}

// TestServeDuringLoad checks the calls before the load ends: /health
// answers, and /run and /ready answer 503 with Retry-After and a JSON error.
func TestServeDuringLoad(t *testing.T) {
	a := newDataApp(slog.New(slog.DiscardHandler), nil)
	a.authorize = func(*http.Request) error { return nil }
	a.wait = 10 * time.Millisecond
	h := a.routes()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/health", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("/health: %d", rec.Code)
	}
	for _, r := range []*http.Request{
		httptest.NewRequest("POST", "/run?tail=1", nil),
		httptest.NewRequest("GET", "/ready", nil),
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s: %d, want 503", r.URL.Path, rec.Code)
		}
		if got := rec.Header().Get("Retry-After"); got != strconv.Itoa(retryAfter) {
			t.Errorf("%s: Retry-After %q", r.URL.Path, got)
		}
		var body loadingError
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error != "loading" {
			t.Errorf("%s: body %q, err %v", r.URL.Path, rec.Body.String(), err)
		}
	}
}

// TestRunDeniedDuringLoad checks that the caller check comes before the
// wait for the load.
func TestRunDeniedDuringLoad(t *testing.T) {
	a := newDataApp(slog.New(slog.DiscardHandler), []string{"a@example.com"})
	rec := httptest.NewRecorder()
	a.routes().ServeHTTP(rec, httptest.NewRequest("POST", "/run", nil))
	if rec.Code != http.StatusForbidden {
		t.Errorf("/run without a token: %d, want 403", rec.Code)
	}
}

// TestLoadRetries checks that a failed load is tried again, and that a call
// that waits gets the service when the load ends.
func TestLoadRetries(t *testing.T) {
	a := newDataApp(slog.New(slog.DiscardHandler), nil)
	want := &dataService{crawl: &raw.Crawl{}, known: &catalogKnown{}}
	var calls atomic.Int32
	go a.load(t.Context(), func(context.Context) (*dataService, error) {
		if calls.Add(1) == 1 {
			return nil, errors.New("the bucket is down")
		}
		return want, nil
	})
	if got := a.service(t.Context(), 10*time.Second); got != want {
		t.Fatalf("service = %p, want %p", got, want)
	}
	if n := calls.Load(); n != 2 {
		t.Errorf("%d loads, want 2", n)
	}
	rec := httptest.NewRecorder()
	a.routes().ServeHTTP(rec, httptest.NewRequest("GET", "/ready", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("/ready after the load: %d", rec.Code)
	}
}
