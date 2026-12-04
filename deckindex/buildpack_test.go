package deckindex

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"strings"
	"testing"
	"time"
)

// randomDecks returns n deck fetches with repeats of the same decks: older
// and newer fetches, rebuilt decks, accolades with and without names, bonus
// icons, legacy cards, a zero time, and a card that the dataset lacks.
func randomDecks(n int) []Deck {
	r := rand.New(rand.NewPCG(1, 2))
	cards := []string{mvAccess, mvAccessE, mvTroll, mvTrollMav, mvPit, mvNew}
	houses := []string{"Brobnar", "Dis", "Logos", "Untamed"}
	icons := []string{"aember", "capture", "damage", "draw", "discard"}
	accolades := []string{"worlds", "nats", "store"}
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	pick := func(list []string, k int) []string {
		var out []string
		for range k {
			out = append(out, list[r.IntN(len(list))])
		}
		return out
	}
	out := make([]Deck, 0, n)
	for i := range n {
		id := fmt.Sprintf("bbbbbbbb-0000-4000-8000-%012d", r.IntN(n/3+1))
		d := Deck{
			ID:        id,
			Name:      fmt.Sprintf("Deck %d", i),
			Expansion: []int{341, 452, 479}[r.IntN(3)],
			Houses:    pick(houses, 3),
			Cards:     pick(cards, 30+r.IntN(8)),
			Fetched: day.Add(time.Duration(r.IntN(1_000_000)) * time.Second).
				Add(time.Duration(r.IntN(1e9))),
			Rebuilt: r.IntN(5) == 0,
		}
		if r.IntN(50) == 0 {
			d.Fetched = time.Time{}
		}
		if r.IntN(3) == 0 {
			d.Legacy = pick(cards, 1+r.IntN(2))
		}
		for range r.IntN(4) {
			d.Bonus = append(d.Bonus, Bonus{
				CardID: cards[r.IntN(len(cards))], Icons: pick(icons, r.IntN(3)),
			})
		}
		if r.IntN(4) == 0 {
			d.Accolades = pick(accolades, 1+r.IntN(2))
			if r.IntN(2) == 0 {
				d.AccoladeNames = []string{"Name of " + d.Accolades[0]}
			}
		}
		out = append(out, d)
	}
	return out
}

// TestPackedBuilderMatchesReference checks that the packed builder makes
// the same snapshot as the builder before it, for the same fetches.
func TestPackedBuilderMatchesReference(t *testing.T) {
	acc := map[string]Accolade{"worlds": {ID: "worlds", Name: "World Champion 2025"}}
	decks := randomDecks(3000)
	ref := newRefBuilder(fixtureDataset(), fixtureMVCards(), acc)
	b := NewBuilder(fixtureDataset(), fixtureMVCards(), acc)
	for _, d := range decks {
		ref.Add(d)
		b.Add(d)
	}
	if b.Len() != ref.Len() {
		t.Fatalf("Len %d, want %d", b.Len(), ref.Len())
	}
	want, err := ref.Build(9)
	if err != nil {
		t.Fatal(err)
	}
	got, err := b.Build(9)
	if err != nil {
		t.Fatal(err)
	}
	if got.Header().Version != want.Header().Version {
		t.Errorf("version %s, want %s", got.Header().Version, want.Header().Version)
	}
	if d := Diff(got, want); d != "" {
		t.Errorf("the packed build differs from the reference in its %s", d)
	}
	if _, err := b.Build(9); err == nil {
		t.Error("a second Build worked")
	}
}

// TestDiffSeesADifference checks that Diff is not blind.
func TestDiffSeesADifference(t *testing.T) {
	decks := randomDecks(300)
	a := NewBuilder(fixtureDataset(), fixtureMVCards(), nil)
	c := NewBuilder(fixtureDataset(), fixtureMVCards(), nil)
	for _, d := range decks {
		a.Add(d)
		c.Add(d)
	}
	d := decks[0]
	d.Fetched = d.Fetched.Add(365 * 24 * time.Hour)
	d.Bonus = append(d.Bonus, Bonus{CardID: mvTroll, Icons: []string{"damage"}})
	c.Add(d)
	xa, err := a.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	xc, err := c.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	if d := Diff(xa, xc); d == "" {
		t.Error("Diff found no difference between different decks")
	}
	if d := Diff(xa, xa); d != "" {
		t.Errorf("Diff of an index with itself: %s", d)
	}
}

// BenchmarkBuilderHeap reports the live heap of each deck in a builder, for
// the packed builder and the reference: go test -bench BuilderHeap -run ^$.
func BenchmarkBuilderHeap(b *testing.B) {
	decks := randomDecks(60_000)
	adders := map[string]func() (func(Deck), func() int){
		"packed": func() (func(Deck), func() int) {
			bl := NewBuilder(fixtureDataset(), fixtureMVCards(), nil)
			return bl.Add, bl.Len
		},
		"reference": func() (func(Deck), func() int) {
			bl := newRefBuilder(fixtureDataset(), fixtureMVCards(), nil)
			return bl.Add, bl.Len
		},
	}
	for name, mk := range adders {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				before := liveHeap()
				add, n := mk()
				for _, d := range decks {
					// A copy, as a parse of a record makes new strings.
					add(copyDeck(d))
				}
				b.ReportMetric(float64(liveHeap()-before)/float64(n()), "B/deck")
				runtime.KeepAlive(add)
			}
		})
	}
}

func liveHeap() uint64 {
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return ms.HeapAlloc
}

// copyDeck returns a deck with its own copy of each string.
func copyDeck(d Deck) Deck {
	cp := func(list []string) []string {
		out := make([]string, len(list))
		for i, s := range list {
			out[i] = strings.Clone(s)
		}
		return out
	}
	d.ID, d.Name = strings.Clone(d.ID), strings.Clone(d.Name)
	d.Houses, d.Cards, d.Legacy = cp(d.Houses), cp(d.Cards), cp(d.Legacy)
	d.Accolades, d.AccoladeNames = cp(d.Accolades), cp(d.AccoladeNames)
	bonus := make([]Bonus, len(d.Bonus))
	for i, bo := range d.Bonus {
		bonus[i] = Bonus{CardID: strings.Clone(bo.CardID), Icons: cp(bo.Icons)}
	}
	d.Bonus = bonus
	return d
}
