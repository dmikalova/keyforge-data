package crawl

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
)

// TestReadSlicesPlacesTheSliceDecks checks that the read gives a place to
// each deck of the slice and to no other deck, and that a second run with
// one more slice reads only the new slice.
func TestReadSlicesPlacesTheSliceDecks(t *testing.T) {
	words := []string{"lamp", "river", "stone"}
	f := &fakeFeed{maxPages: 2, names: map[string]string{}}
	want := map[string][]string{}
	for i := range 75 {
		id := fmt.Sprintf("cota-%02d", i)
		f.decks = append(f.decks, fakeDeck{id, 341, []string{"Brobnar", "Dis", "Logos"}})
		f.names[id] = fmt.Sprintf("%s %d", words[i%3], i)
		want[words[i%3]] = append(want[words[i%3]], id)
	}
	srv := httptest.NewServer(f)
	defer srv.Close()
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("slices", ModeOrder)
	if err != nil {
		t.Fatal(err)
	}
	known := KnownMap{}
	for i := range 40 {
		known.Add(fmt.Sprintf("cota-%02d", i))
	}
	pages := 0
	cfg := OrderConfig{
		MaxPages: 2,
		Known:    known,
		Between:  func(context.Context) error { pages++; return nil },
	}
	read := func(list string) {
		t.Helper()
		sl, err := ParseSlices(list)
		if err != nil {
			t.Fatal(err)
		}
		log := slog.New(slog.NewTextHandler(io.Discard, nil))
		err = ReadSlices(context.Background(), log, testClient(srv.URL), c, sl, cfg)
		if err != nil {
			t.Fatal(err)
		}
	}
	check := func(word string) {
		t.Helper()
		if got := sliceOrder(t, store, c, word); !slices.Equal(got, want[word]) {
			t.Errorf("order of %q = %v, want %v", word, got, want[word])
		}
	}
	read("341/lamp")
	check("lamp")
	if got := sliceOrder(t, store, c, "river"); len(got) != 0 {
		t.Errorf("river decks have places before their slice: %v", got)
	}
	first := pages
	read("341/lamp,341/river")
	check("lamp")
	check("river")
	if pages-first != first {
		t.Errorf("second run read %d pages, want %d for the new slice only", pages-first, first)
	}
	if err := c.Close(nil, true); err != nil {
		t.Fatal(err)
	}
}

func sliceOrder(t *testing.T, store *raw.Store, c *raw.Crawl, search string) []string {
	t.Helper()
	got, err := SliceOrder(store, c.Manifest.ID, OrderSlice{Expansion: 341, Search: search})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestParseSlices(t *testing.T) {
	got, err := ParseSlices("341/arch,435/tion")
	want := []OrderSlice{{Expansion: 341, Search: "arch"}, {Expansion: 435, Search: "tion"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("ParseSlices = %v, %v, want %v", got, err, want)
	}
	if got, err := ParseSlices(""); err != nil || got != nil {
		t.Errorf("ParseSlices of an empty list = %v, %v, want none", got, err)
	}
	for _, bad := range []string{"arch", "341/", "cota/arch", "341/arch,"} {
		if _, err := ParseSlices(bad); err == nil {
			t.Errorf("ParseSlices(%q) gave no error", bad)
		}
	}
}

// TestFeedPosRank checks that the two orders of one query agree on the rank
// of a deck, also after the feed grew between them.
func TestFeedPosRank(t *testing.T) {
	asc := raw.FeedPos{Ordering: "date", Page: 3, Index: 4, Count: 100}
	desc := raw.FeedPos{Ordering: "-date", Page: 8, Index: 6, Count: 101}
	if a, d := asc.Rank(mv.PageSize), desc.Rank(mv.PageSize); a != 24 || d != 24 {
		t.Errorf("ranks = %d and %d, want 24", a, d)
	}
}
