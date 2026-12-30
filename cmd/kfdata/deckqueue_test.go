package main

import (
	"context"
	"encoding/json/jsontext"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/deckdb"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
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

// TestWithoutProphecyOrder checks that only the Prophetic Visions decks
// without a whole prophecy order go to the queue.
func TestWithoutProphecyOrder(t *testing.T) {
	got := withoutProphecyOrder([]mv.Deck{
		{ID: "pv", Expansion: 886},
		{ID: "pv-ordered", Expansion: 886, Prophecies: []string{"p1", "p2", "p3", "p4"}},
		{ID: "pv-part", Expansion: 886, Prophecies: []string{"p1"}},
		{ID: "cota", Expansion: 341},
	})
	if want := []string{"pv", "pv-part"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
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

// TestCardsOfSendsACardOnce checks that the feed sends the stored object of
// each card with the first deck that has it, and not again.
func TestCardsOfSendsACardOnce(t *testing.T) {
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	obj := mv.Object{ID: "c1", Raw: jsontext.Value(`{"id":"c1"}`)}
	if _, err := store.PutLinked("en", map[string][]mv.Object{"cards": {obj}}); err != nil {
		t.Fatal(err)
	}
	f := &deckFeed{log: slog.New(slog.DiscardHandler), store: store, sent: map[string]bool{}}
	cards, ids := f.cardsOf([]string{"c1", "c1", "c2"})
	if len(cards) != 1 || string(cards[0]) != `{"id":"c1"}` || len(ids) != 1 {
		t.Fatalf("first deck: cards %s, ids %v", cards, ids)
	}
	if cards, _ := f.cardsOf([]string{"c1"}); len(cards) != 0 {
		t.Errorf("second deck: cards %s, want none", cards)
	}
}
