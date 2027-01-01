package dates

import (
	"fmt"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/crawl"
)

// sliceDeck makes an open deck with a bound of hours, from after 2019-06-01
// unless old is set.
func sliceDeck(i int, set int, name, houses string, hours int64, old bool) (Deck, Date) {
	latest := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	if old {
		latest = time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	d := Date{Latest: latest.Unix(), Earliest: latest.Unix() - hours*3600, Estimate: latest.Unix()}
	return Deck{ID: fmt.Sprint("d", i), Set: set, Name: name, Houses: houses}, d
}

func sliceInput(decks []Deck, dates []Date) (*Input, *Result) {
	return &Input{Decks: decks}, &Result{Dates: dates}
}

func smallConfig() SliceConfig {
	return SliceConfig{Limit: 20, MinCount: 2, PerGroup: 10, PerSet: 50}
}

func TestPlanSlicesOrdersByHoursForEachPage(t *testing.T) {
	var decks []Deck
	var ds []Date
	add := func(set int, houses string, n int, hours int64, old bool) {
		for range n {
			d, date := sliceDeck(len(decks), set, "x", houses, hours, old)
			decks, ds = append(decks, d), append(ds, date)
		}
	}
	add(341, "A,B,C", 10, 100, false) // 1000 h, 2 pages
	add(341, "A,B,D", 10, 400, false) // 4000 h, 2 pages
	add(341, "A,C,D", 10, 400, true)  // a place cannot change the old bound
	in, res := sliceInput(decks, ds)
	// The set has 30 decks: more than the limit of 20, so the plan reads
	// the three house slices. Names are all "x", so no fragment exists.
	got := PlanSlices(in, res, smallConfig())
	if len(got) != 3 {
		t.Fatalf("slices = %+v, want 3", got)
	}
	want := []string{"A,B,D", "A,B,C", "A,C,D"}
	for i, w := range want {
		if h := joinHouses(got[i]); h != w {
			t.Errorf("slice %d = %s, want %s (%+v)", i, h, w, got)
		}
	}
	if got[0].Hours != 4000 || got[0].Open != 10 || got[0].Pages != 2 {
		t.Errorf("first slice = %+v, want 4000 hours, 10 open, 2 pages", got[0])
	}
	if got[2].Hours != 0 {
		t.Errorf("old slice has %d hours, want 0: the second key orders it", got[2].Hours)
	}
}

func joinHouses(s crawl.ListedSlice) string {
	out := ""
	for i, h := range s.Houses {
		if i > 0 {
			out += ","
		}
		out += h
	}
	return out
}

func TestPlanSlicesSkipsDecksThatHaveAPlace(t *testing.T) {
	var decks []Deck
	var ds []Date
	for i := range 10 {
		d, date := sliceDeck(i, 341, "x", "A,B,C", 50, false)
		d.Placed = i < 10 // all placed
		decks, ds = append(decks, d), append(ds, date)
	}
	in, res := sliceInput(decks, ds)
	if got := PlanSlices(in, res, smallConfig()); len(got) != 0 {
		t.Fatalf("slices = %+v, want none: every deck has a place", got)
	}
}

func TestPlanSlicesSplitsALargeGroupByName(t *testing.T) {
	var decks []Deck
	var ds []Date
	names := []string{"lamp", "river", "stone", "ember", "quill"}
	for i := range 45 {
		d, date := sliceDeck(
			i,
			341,
			fmt.Sprintf("%s of %s", names[i%5], names[(i/5)%5]),
			"A,B,C",
			10,
			false,
		)
		decks, ds = append(decks, d), append(ds, date)
	}
	in, res := sliceInput(decks, ds)
	got := PlanSlices(in, res, smallConfig())
	if len(got) == 0 {
		t.Fatal("no slices")
	}
	seen := map[int]bool{}
	for _, s := range got {
		if s.Search == "" && len(s.Houses) == 0 {
			t.Errorf("slice %+v is the whole set, which is over the limit", s)
		}
		if s.Count > 20 || s.Count < 2 {
			t.Errorf("slice %+v has a count out of [2, 20]", s)
		}
		seen[s.Open] = true
	}
	// The decks that one slice reaches give nothing to the next: the open
	// decks of all slices together are not more than the decks of the set.
	total := 0
	for _, s := range got {
		total += s.Open
	}
	if total > 45 {
		t.Errorf("slices reach %d open decks, want at most 45", total)
	}
}

func TestPlanSlicesPutsThePriorityWindowFirst(t *testing.T) {
	var decks []Deck
	var ds []Date
	for i := range 6 {
		d, date := sliceDeck(i, 341, "x", "A,B,C", 1000, false)
		if i >= 3 {
			d.Houses = "A,B,D"
			date.Estimate = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Unix()
		}
		decks, ds = append(decks, d), append(ds, date)
	}
	in, res := sliceInput(decks, ds)
	cfg := smallConfig()
	cfg.Limit = 3
	cfg.PriorityFrom = time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	cfg.PriorityTo = time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	got := PlanSlices(in, res, cfg)
	if len(got) != 2 || joinHouses(got[0]) != "A,B,D" || got[0].Priority != 3 {
		t.Fatalf("slices = %+v, want the slice with the priority decks first", got)
	}
}

func TestPlanSlicesPairsOnlyWhenAccepted(t *testing.T) {
	var decks []Deck
	var ds []Date
	for i, h := range []string{"A,B,C", "A,B,D", "A,C,D", "B,C,D"} {
		for j := range 8 {
			d, date := sliceDeck(i*8+j, 341, "x", h, 10, false)
			decks, ds = append(decks, d), append(ds, date)
		}
	}
	in, res := sliceInput(decks, ds)
	cfg := smallConfig()
	cfg.Limit = 16
	cfg.Pairs = true
	pairs := 0
	for _, s := range PlanSlices(in, res, cfg) {
		if len(s.Houses) == 2 {
			pairs++
		}
	}
	if pairs == 0 {
		t.Error("no slice of two houses with Pairs on")
	}
	cfg.Pairs = false
	for _, s := range PlanSlices(in, res, cfg) {
		if len(s.Houses) == 2 {
			t.Errorf("slice %+v has two houses with Pairs off", s)
		}
	}
	// A and B are in 16 decks.
	for _, tc := range []struct {
		probe crawl.HousesProbe
		want  bool
	}{
		{crawl.HousesProbe{Expansion: 341, Houses: []string{"A", "B"}, Count: 16}, true},
		{crawl.HousesProbe{Expansion: 341, Houses: []string{"A", "B"}, Count: 0}, false},
		{crawl.HousesProbe{Expansion: 341, Houses: []string{"A", "B"}, Count: 24}, false},
		{crawl.HousesProbe{Expansion: 341, Houses: []string{"A", "B"}, Error: "status 400"}, false},
	} {
		if got, _ := PairsAccepted(in, &tc.probe); got != tc.want {
			t.Errorf("PairsAccepted(%+v) = %v, want %v", tc.probe, got, tc.want)
		}
	}
	if ok, _ := PairsAccepted(in, nil); ok {
		t.Error("PairsAccepted of no probe is true")
	}
}
