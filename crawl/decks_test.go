package crawl

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
)

// fakeFeed serves a deck feed with the expansion, houses, and ordering
// filters, and a page limit.
type fakeFeed struct {
	decks []fakeDeck // oldest first
	// names are the deck names by ID, for the search filter.
	names    map[string]string
	maxPages int
	requests int
}

type fakeDeck struct {
	id        string
	expansion int
	houses    []string
}

func (f *fakeFeed) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.requests++
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page > f.maxPages {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	exp, _ := strconv.Atoi(q.Get("expansion"))
	var houses []string
	if h := q.Get("houses"); h != "" {
		houses = strings.Split(h, ",")
		slices.Sort(houses)
	}
	var match []fakeDeck
	for _, d := range f.decks {
		if exp != 0 && d.expansion != exp {
			continue
		}
		if houses != nil && !slices.Equal(d.houses, houses) {
			continue
		}
		s := strings.ToLower(q.Get("search"))
		if s != "" && !strings.Contains(strings.ToLower(f.names[d.id]), s) {
			continue
		}
		match = append(match, d)
	}
	if q.Get("ordering") == "-date" {
		slices.Reverse(match)
	}
	start := (page - 1) * mv.PageSize
	if start >= len(match) {
		http.NotFound(w, r)
		return
	}
	var data []string
	for _, d := range match[start:min(start+mv.PageSize, len(match))] {
		data = append(data, fmt.Sprintf(
			`{"id":%q,"name":%q,"expansion":%d,"_links":{"cards":[],"houses":[%q,%q,%q]}}`,
			d.id, f.names[d.id], d.expansion, d.houses[0], d.houses[1], d.houses[2],
		))
	}
	_, _ = fmt.Fprintf(w, `{"count":%d,"data":[%s],"_linked":{}}`,
		len(match), strings.Join(data, ","))
}

// TestDecksReadsEveryDeck checks the split into house slices, the newest-first
// pages past the limit, and the newest decks.
func TestDecksReadsEveryDeck(t *testing.T) {
	houses := []string{"Brobnar", "Dis", "Logos", "Mars"}
	f := &fakeFeed{maxPages: 3}
	// 120 decks in Call of the Archons, more than two queries of 30. The
	// houses Brobnar, Dis, Logos get 45 decks: more than one query.
	for i := range 120 {
		h := []string{"Brobnar", "Dis", "Logos"}
		if i%8 >= 3 {
			h = slices.Delete(slices.Clone(houses), i%3, i%3+1)
		}
		f.decks = append(f.decks, fakeDeck{fmt.Sprintf("cota-%d", i), 341, h})
	}
	// 15 decks in Age of Ascension: one slice.
	for i := range 15 {
		f.decks = append(f.decks, fakeDeck{fmt.Sprintf("aoa-%d", i), 435, houses[:3]})
	}
	srv := httptest.NewServer(f)
	defer srv.Close()

	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("d1", ModeDecks)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := DecksConfig{
		MaxPages: 3,
		Houses:   map[int][]string{341: houses},
		Rand:     rand.New(rand.NewPCG(1, 2)),
	}
	if err := Decks(context.Background(), log, testClient(srv.URL), c, cfg); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(nil, true); err != nil {
		t.Fatal(err)
	}

	got := map[string]bool{}
	for rec, err := range store.Records("d1") {
		if err != nil {
			t.Fatal(err)
		}
		d, err := mv.ParseDeckObject(rec.Deck)
		if err != nil {
			t.Fatal(err)
		}
		got[d.ID] = true
	}
	for _, d := range f.decks {
		if !got[d.id] {
			t.Errorf("deck %s not stored", d.id)
		}
	}

	st := DecksState{}
	if err := c.State(&st); err != nil {
		t.Fatal(err)
	}
	if !st.Slices["callofthearchons"].Split {
		t.Error("Call of the Archons is not split")
	}
	bdl := st.Slices["callofthearchons/Brobnar,Dis,Logos"]
	if bdl == nil || !bdl.Done || bdl.Desc == 0 || bdl.Short {
		t.Errorf("Brobnar,Dis,Logos = %+v, want done with newest-first pages", bdl)
	}
	for _, key := range st.Order {
		if !st.Slices[key].Done {
			t.Errorf("slice %s not done", key)
		}
	}
}

// TestDecksResplitsADoneSlice checks that a set slice that a crawl with a
// higher page limit read whole, and stopped at the limit, is split and read
// again in house slices. It also checks that each record has its place in
// the feed query.
func TestDecksResplitsADoneSlice(t *testing.T) {
	houses := []string{"Brobnar", "Dis", "Logos", "Mars"}
	f := &fakeFeed{maxPages: 3}
	for i := range 80 {
		h := slices.Delete(slices.Clone(houses), i%4, i%4+1)
		f.decks = append(f.decks, fakeDeck{fmt.Sprintf("cota-%d", i), 341, h})
	}
	srv := httptest.NewServer(f)
	defer srv.Close()

	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("d1", ModeDecks)
	if err != nil {
		t.Fatal(err)
	}
	// The state of a crawl that read 30 of the 80 decks in each order and
	// called the slice done.
	err = c.Checkpoint(DecksState{
		Newest: 3, NewestDone: true,
		Order: []string{"callofthearchons"},
		Slices: map[string]*SliceState{"callofthearchons": {
			Expansion: 341, Count: 80, Asc: 3, AscDone: true, Desc: 3, Stored: 60,
			Short: true, Done: true,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := DecksConfig{
		MaxPages: 3,
		Houses:   map[int][]string{341: houses},
		Rand:     rand.New(rand.NewPCG(1, 2)),
	}
	if err := Decks(context.Background(), log, testClient(srv.URL), c, cfg); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(nil, true); err != nil {
		t.Fatal(err)
	}

	got := map[string]bool{}
	for rec, err := range store.Records("d1") {
		if err != nil {
			t.Fatal(err)
		}
		d, err := mv.ParseDeckObject(rec.Deck)
		if err != nil {
			t.Fatal(err)
		}
		got[d.ID] = true
		if p := rec.Feed; p == nil || p.Page < 1 || p.Expansion != 341 || len(p.Houses) != 3 ||
			p.Count == 0 || p.Ordering == "" {
			t.Errorf("deck %s feed place = %+v", d.ID, p)
		}
	}
	for _, d := range f.decks {
		if !got[d.id] {
			t.Errorf("deck %s not stored", d.id)
		}
	}
	st := DecksState{}
	if err := c.State(&st); err != nil {
		t.Fatal(err)
	}
	if cota := st.Slices["callofthearchons"]; !cota.Split || cota.Short {
		t.Errorf("Call of the Archons = %+v, want split and not short", cota)
	}
}

// TestDecksSeedSkipsReadPages checks that a set that an earlier crawl read to
// the end costs only one request.
func TestDecksSeedSkipsReadPages(t *testing.T) {
	f := &fakeFeed{maxPages: 3}
	for i := range 15 {
		f.decks = append(f.decks, fakeDeck{fmt.Sprintf("aoa-%d", i), 435, []string{"A", "B", "C"}})
	}
	srv := httptest.NewServer(f)
	defer srv.Close()

	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("d1", ModeDecks)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := DecksConfig{
		MaxPages: 3,
		Seed: map[string]SliceState{
			"ageofascension": {Asc: 2, Count: 15, Stored: 15, AscDone: true},
		},
		Rand: rand.New(rand.NewPCG(1, 2)),
	}
	ctx := context.Background()
	if err := Decks(ctx, log, testClient(srv.URL), c, cfg); err != nil {
		t.Fatal(err)
	}
	st := DecksState{}
	if err := c.State(&st); err != nil {
		t.Fatal(err)
	}
	if aoa := st.Slices["ageofascension"]; !aoa.Done || aoa.Asc != 2 || aoa.Desc != 1 {
		t.Errorf("ageofascension = %+v, want done after one newest-first page", aoa)
	}
}
