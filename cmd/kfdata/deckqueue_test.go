package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/deckdb"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/mv"
)

// TestFetchMarksABadDeckIDMissing checks that a deck ID that Master Vault
// does not have ends as missing after one request, so the queue drops it.
// Master Vault answers such an ID with 404 and an "Internal server error"
// body (seen on 2026-12-03 for 00000000-0000-4000-8000-000000000001).
func TestFetchMarksABadDeckIDMissing(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"detail":"Internal server error","code":0}`)
	}))
	defer srv.Close()
	log := slog.New(slog.DiscardHandler)
	c := mv.New(log)
	c.BaseURL = srv.URL + "/"
	c.Pacer.Pace = time.Millisecond
	f := &deckFeed{log: log, client: c}
	status, err := f.fetch(context.Background(), "00000000-0000-4000-8000-000000000001")
	if err != nil {
		t.Fatal(err)
	}
	if status != deckdb.StatusMissing {
		t.Errorf("status = %q, want %q", status, deckdb.StatusMissing)
	}
	if n := calls.Load(); n != 1 {
		t.Errorf("Master Vault requests = %d, want 1: a missing deck is not retried", n)
	}
}

// TestLearnAccolades checks that the accolade objects of a fetch give a
// name to an accolade ID that the feed did not know before.
func TestLearnAccolades(t *testing.T) {
	f := &deckFeed{log: slog.New(slog.DiscardHandler), unknown: map[string]bool{"a1": true}}
	if got := f.accoladesOf([]string{"a1"}); got[0].Name != deckindex.UnknownAccolade {
		t.Fatalf("before: %q, want unknown", got[0].Name)
	}
	f.learn(
		[]mv.Object{
			{ID: "o1", Raw: []byte(`{"id":"a1","name":"Vault Tour 2026","image":"x.png"}`)},
		},
	)
	if got := f.accoladesOf([]string{"a1"}); got[0].Name != "Vault Tour 2026" {
		t.Errorf("after: %q, want the fetched name", got[0].Name)
	}
}
