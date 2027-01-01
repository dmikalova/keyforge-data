package deckindex

import (
	"bytes"
	"slices"
	"testing"
	"time"
)

// registeredFixture has deck A fetched before deck B, and then gives A a
// later registration time than B.
func registeredFixture(t *testing.T) *Index {
	t.Helper()
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	b := NewBuilder(fixtureDataset(), fixtureMVCards(), nil)
	b.Add(Deck{ID: deckA, Name: "Alpha", Expansion: 341, Fetched: day})
	b.Add(Deck{ID: deckB, Name: "Beta", Expansion: 341, Fetched: day.Add(time.Hour)})
	if !b.SetRegistered(deckA, time.Date(2019, 6, 15, 8, 30, 0, 0, time.UTC)) ||
		!b.SetRegistered(deckB, time.Date(2019, 5, 31, 23, 0, 0, 0, time.UTC)) {
		t.Fatal("SetRegistered did not find the decks")
	}
	if b.SetRegistered("00000000-0000-0000-0000-000000000000", day) {
		t.Error("SetRegistered found a deck that was not added")
	}
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func TestRegisteredOrderAndFilter(t *testing.T) {
	x := registeredFixture(t)
	cases := []struct {
		q    string
		want []string
	}{
		// The default order and sort:registered put the newest registration
		// first, also when the fetch order is the other way.
		{``, []string{deckA, deckB}},
		{`sort:registered`, []string{deckA, deckB}},
		{`sort:seen`, []string{deckA, deckB}},
		{`sort:-registered`, []string{deckB, deckA}},
		{`sort:-seen`, []string{deckB, deckA}},
		{`registered>=2019-06`, []string{deckA}},
		{`registered>2019-05`, []string{deckA}},
		{`registered<2019-06`, []string{deckB}},
		{`registered<=2019-06`, []string{deckA, deckB}},
		{`registered:2019-05`, []string{deckB}},
		{`registered=2019-06-15`, []string{deckA}},
		{`registered>=2019-06-15T09`, nil},
		{`registered>=2019-06-15T08`, []string{deckA}},
		{`registered:2019-05..2019-06`, []string{deckA, deckB}},
		{`registered:2019-06..2019-06`, []string{deckA}},
		{`registered!=2019-06`, []string{deckB}},
		{`-registered>=2019-06`, []string{deckB}},
		{`registered>=2020`, nil},
	}
	for _, c := range cases {
		if got := ids(t, x, c.q); !slices.Equal(got, c.want) {
			t.Errorf("Search(%q) = %v, want %v", c.q, got, c.want)
		}
	}
	// The index keeps the hour of the registration time.
	v, _ := x.Deck(deckA)
	if want := time.Date(2019, 6, 15, 8, 0, 0, 0, time.UTC); !v.Registered.Equal(want) {
		t.Errorf("registered = %s, want %s", v.Registered, want)
	}
}

func TestRegisteredCanon(t *testing.T) {
	x := registeredFixture(t)
	for in, want := range map[string]string{
		"sort:seen":          "sort:registered",
		"sort:-seen":         "sort:-registered",
		"order:asc":          "sort:-registered",
		"registered>=2019-6": "",
	} {
		q, err := x.Parse(in)
		if want == "" {
			if err == nil {
				t.Errorf("Parse(%q) has no error", in)
			}
			continue
		}
		if err != nil || q.String() != want {
			t.Errorf("Parse(%q) = %v, %v; want %q", in, q, err, want)
		}
	}
}

// TestRegisteredRoundTrip checks that the column survives a write and a load.
func TestRegisteredRoundTrip(t *testing.T) {
	x := registeredFixture(t)
	buf := new(bytes.Buffer)
	if err := x.Write(buf); err != nil {
		t.Fatal(err)
	}
	y, err := Load(buf)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(t, y, `registered<2019-06`); !slices.Equal(got, []string{deckB}) {
		t.Errorf("loaded filter = %v", got)
	}
}
