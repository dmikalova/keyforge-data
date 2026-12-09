package deckindex

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"
)

// laterCtx is a context that is done after its first `live` calls of Err.
type laterCtx struct {
	context.Context
	live  int32
	calls atomic.Int32
}

func (c *laterCtx) Err() error {
	if c.calls.Add(1) > c.live {
		return context.Canceled
	}
	return nil
}

func TestStopTick(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var nilStop *stop
	nilStop.tick(stopEvery)
	nilStop.check()

	st := newStop(ctx)
	st.tick(stopEvery - 1) // under the interval: no check yet

	err := func() (err error) {
		defer func() {
			if e := stopErr(recover()); e != nil {
				err = e
			}
		}()
		st.tick(1)
		return nil
	}()
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("tick at the interval: got %v, want context.Canceled", err)
	}
}

func TestStopErrPanicsAgain(t *testing.T) {
	defer func() {
		if p := recover(); p != "other" {
			t.Fatalf("got panic %v, want the other panic", p)
		}
	}()
	func() {
		defer func() { _ = stopErr(recover()) }()
		panic("other")
	}()
}

// bigFixture returns an index with more decks than stopEvery, so a scan of
// the names checks the context during the scan.
func bigFixture(t *testing.T) *Index {
	t.Helper()
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	b := NewBuilder(fixtureDataset(), fixtureMVCards(), nil)
	for i := range stopEvery + 1000 {
		b.Add(Deck{
			ID:        fmt.Sprintf("bbbbbbbb-0000-0000-0000-%012d", i),
			Name:      fmt.Sprintf("Deck %d", i),
			Expansion: 341,
			Houses:    []string{"Brobnar", "Dis", "Logos"},
			Cards:     []string{mvTroll},
			Fetched:   day,
		})
	}
	x, err := b.Build(1)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

// TestSearchStopsInTheScan checks that a search whose context ends during a
// scan stops with the context error, and keeps no part of its result: the
// same search after it finds the deck. A deep page of sort:name walks the
// name order, and an index without the name ranks sorts the names.
func TestSearchStopsInTheScan(t *testing.T) {
	x := bigFixture(t)
	noRanks := bigFixture(t)
	noRanks.byName = nameOrder{}

	cases := []struct {
		x      *Index
		q      string
		offset int
	}{
		{x, `"deck 66000"`, 0},
		{x, "sort:name", stopEvery},
		{noRanks, "sort:name", 0},
		{x, "card(troll)", 0},
	}
	for _, c := range cases {
		q := c.q
		// The first check, at the start of the match, passes. The next
		// one, in the scan, ends the search.
		ctx := &laterCtx{Context: context.Background(), live: 1}
		if _, err := c.x.Search(ctx, q, c.offset, 10); !errors.Is(err, context.Canceled) {
			t.Fatalf("Search(%q) with a context that ends: got %v, want context.Canceled", q, err)
		}
		if ctx.calls.Load() < 2 {
			t.Fatalf("Search(%q) did not check the context during the scan", q)
		}
	}

	r, err := x.Search(context.Background(), `"deck 66000"`, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if r.Total != 1 || r.Decks[0].Name != "Deck 66000" {
		t.Fatalf(`Search("deck 66000") after a stop: total %d, %v`, r.Total, r.Decks)
	}

	r, err = x.Search(context.Background(), "sort:name", 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if r.Total != stopEvery+1000 || r.Decks[0].Name != "Deck 0" {
		t.Fatalf("Search(sort:name) after a stop: total %d, %v", r.Total, r.Decks)
	}
}

func TestSearchDoneContext(t *testing.T) {
	x := fixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := x.Search(ctx, "", 0, 10); !errors.Is(err, context.Canceled) {
		t.Fatalf("Search with a done context: got %v, want context.Canceled", err)
	}
}
