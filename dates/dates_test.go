package dates

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2024, 3, 4, 10, 0, 0, 0, time.UTC)

// deck makes a deck of set 341 with a DoK number, a DoK date (minutes after
// t0, or a negative number for none) and a first fetch long after.
func deck(id string, seq int64, dokMin int) Deck {
	d := Deck{ID: id, Set: 341, Seq: seq, Fetch: t0.AddDate(0, 1, 0)}
	if dokMin >= 0 {
		d.DoK = t0.Add(time.Duration(dokMin) * time.Minute)
	}
	return d
}

func TestFeedOrderMovesTheDeckNotTheOrder(t *testing.T) {
	in := &Input{
		Decks: []Deck{deck("a", 1, 0), deck("b", 2, 1), deck("c", 3, 2), deck("d", 4, 3)},
		// Master Vault has c before b.
		Queries: [][]int32{{0, 2, 1, 3}},
	}
	seqs, violations := sequences(in)
	got := ""
	for _, i := range seqs[341] {
		got += in.Decks[i].ID
	}
	if got != "acbd" || violations != 0 {
		t.Fatalf("sequence = %s, violations %d; want acbd, 0", got, violations)
	}
}

func TestDeckWithoutPlaceGoesByFirstFetch(t *testing.T) {
	late := deck("x", 0, -1)
	late.Fetch = t0.Add(90 * time.Second)
	in := &Input{Decks: []Deck{deck("a", 1, 0), deck("b", 2, 1), deck("c", 3, 2), late}}
	seqs, _ := sequences(in)
	got := ""
	for _, i := range seqs[341] {
		got += in.Decks[i].ID
	}
	// a (0 min) and b (1 min) are before the fetch of x at 1.5 min.
	if got != "abxc" {
		t.Fatalf("sequence = %s, want abxc", got)
	}
}

func TestLatestIsTheEarliestOfDateFetchAndLaterDecks(t *testing.T) {
	// b was imported late: the deck after it has an earlier date.
	in := &Input{Decks: []Deck{deck("a", 1, 0), deck("b", 2, 600), deck("c", 3, 5)}}
	res := Run(in)
	if got := res.Dates[1].Latest; got != t0.Add(5*time.Minute).Unix() {
		t.Fatalf("latest of b = %v, want the date of c", time.Unix(got, 0).UTC())
	}
	if res.Dates[1].Rule != RuleOrder {
		t.Fatalf("rule of b = %v, want order", res.Dates[1].Rule)
	}
}

func TestAnchorCapsAndFloors(t *testing.T) {
	in := &Input{
		Decks: []Deck{deck("a", 1, -1), deck("b", 2, -1), deck("c", 3, -1), deck("d", 4, -1)},
	}
	in.Anchors = []Anchor{
		{At: t0, Set: 341, Count: 1},
		{At: t0.Add(24 * time.Hour), Set: 341, Count: 3},
	}
	res := Run(in)
	a, b, c, d := res.Dates[0], res.Dates[1], res.Dates[2], res.Dates[3]
	if a.Latest != t0.Unix() || a.Estimate > t0.Unix() {
		t.Errorf("a = %+v, want latest at the first anchor", a)
	}
	if b.Earliest != t0.Unix() || b.Latest != t0.Add(24*time.Hour).Unix() {
		t.Errorf("b = %+v, want between the anchors", b)
	}
	if b.Rule != RuleRank || c.Rule != RuleRank {
		t.Errorf("rules %v %v, want rank for a long bound", b.Rule, c.Rule)
	}
	if d.Earliest != t0.Add(24*time.Hour).Unix() {
		t.Errorf("d earliest = %v, want the second anchor", time.Unix(d.Earliest, 0).UTC())
	}
	if b.Estimate > c.Estimate || b.Estimate < b.Earliest || c.Estimate > c.Latest {
		t.Errorf("estimates %d %d out of order or bound", b.Estimate, c.Estimate)
	}
}

func TestDoKThatKeptUpGivesShortBound(t *testing.T) {
	in := &Input{Decks: []Deck{deck("a", 1, 0), deck("b", 2, 10), deck("c", 3, 200)}}
	res := Run(in)
	for i, d := range res.Dates {
		if d.Bound() > ShortBound || d.Estimate != d.Latest {
			t.Errorf("deck %d = %+v, want a short bound and the latest as estimate", i, d)
		}
	}
	// c comes after a gap of 190 minutes with no burst: DoK kept up, so the
	// bound is the lag and not the gap.
	if res.Dates[2].Bound() != keptUpLag {
		t.Errorf("bound of c = %v, want %v", res.Dates[2].Bound(), keptUpLag)
	}
}

func TestBurstAfterAGapHasALongBound(t *testing.T) {
	var decks []Deck
	// 60 decks in 60 minutes, then a gap of 5 hours, then 200 decks within a
	// minute: DoK read the decks of the gap.
	for i := range 60 {
		decks = append(decks, deck(fmt.Sprintf("a%03d", i), int64(i+1), i))
	}
	for i := range 200 {
		d := deck(fmt.Sprintf("b%03d", i), int64(100+i), 360)
		d.DoK = d.DoK.Add(time.Duration(i) * 250 * time.Millisecond)
		decks = append(decks, d)
	}
	res := Run(&Input{Decks: decks})
	first, last := res.Dates[60], res.Dates[259]
	if first.Bound() < 4*time.Hour {
		t.Errorf("first deck of the burst has bound %v, want about the gap", first.Bound())
	}
	if first.Rule != RuleRank {
		t.Errorf("rule = %v, want rank", first.Rule)
	}
	if first.Estimate >= last.Estimate {
		t.Errorf("the burst is not spread: %d %d", first.Estimate, last.Estimate)
	}
	for i := 1; i < len(res.Dates); i++ {
		if res.Dates[i].Estimate < res.Dates[i-1].Estimate {
			t.Fatalf("estimate %d is before estimate %d", i, i-1)
		}
	}
}

func TestEstimatesStayInTheirBoundsAndInOrder(t *testing.T) {
	var decks []Deck
	for i := range 500 {
		d := deck(fmt.Sprintf("d%04d", i), int64(i+1), -1)
		if i%7 == 0 {
			d.DoK = t0.Add(time.Duration(i) * time.Hour)
		}
		decks = append(decks, d)
	}
	in := &Input{Decks: decks, Anchors: []Anchor{
		{At: t0, Set: 341, Count: 100}, {At: t0.Add(1000 * time.Hour), Set: 341, Count: 400},
	}}
	res := Run(in)
	prev := int64(0)
	for _, i := range res.Sets[341] {
		d := res.Dates[i]
		if d.Estimate < d.Earliest || d.Estimate > d.Latest || d.Estimate < prev {
			t.Fatalf("deck %d: %+v after %d", i, d, prev)
		}
		prev = d.Estimate
	}
}

func TestSpreadFollowsTheProfile(t *testing.T) {
	var w [168]float64
	for h := range w {
		w[h] = 1
	}
	// Monday 2024-03-04: the first 12 hours of the day have no weight.
	for h := range 12 {
		w[h] = 0.0001
	}
	day := time.Date(2024, 3, 4, 0, 0, 0, 0, time.UTC).Unix()
	got := spread(&w, day, day+24*3600, 10)
	if got[0] < day+12*3600 {
		t.Errorf("first deck at hour %v, want after noon", (got[0]-day)/3600)
	}
	for i := 1; i < len(got); i++ {
		if got[i] < got[i-1] {
			t.Fatal("not in order")
		}
	}
}

func TestFileRoundTrip(t *testing.T) {
	in := &Input{Decks: []Deck{deck("a", 1, 0), deck("b", 2, 1)}}
	res := Run(in)
	var buf bytes.Buffer
	if err := Write(&buf, in, res); err != nil {
		t.Fatal(err)
	}
	var rows []Row
	for r, err := range Read(&buf) {
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, r)
	}
	if len(rows) != 2 || rows[0].ID != "a" || rows[0].Estimate != res.Dates[0].Estimate ||
		rows[0].Rule != RuleDoK || rows[0].Model != ModelVersion {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestReadCountsAndProgress(t *testing.T) {
	a, err := ReadCounts(strings.NewReader(
		"observed_at,set,total,source\n2018-11-18T09:00:00Z,callofthearchons,75360,weekly-sheet\n" +
			"2018-11-18T09:00:00Z,other,5,weekly-sheet\n"))
	if err != nil || len(a) != 1 || a[0].Set != 341 || a[0].Count != 75360 {
		t.Fatalf("anchors = %+v, %v", a, err)
	}
	rows := []Progress{
		{
			Date:       "2026-12-01",
			Decks:      1000,
			FeedPlaces: 100,
			Records:    200,
			ShortBound: 5,
			BoundHours: 9,
			Requests:   7,
		},
	}
	rows = AddProgress(
		rows,
		Progress{Date: "2026-12-02", Decks: 1000, FeedPlaces: 200, Records: 300},
	)
	rows = AddProgress(
		rows,
		Progress{Date: "2026-12-02", Decks: 1000, FeedPlaces: 300, Records: 400},
	)
	if len(rows) != 2 || rows[1].FeedPlaces != 300 {
		t.Fatalf("a second run of a day must replace the row: %+v", rows)
	}
	var buf bytes.Buffer
	if err := WriteProgress(&buf, rows); err != nil {
		t.Fatal(err)
	}
	back, err := ReadProgress(&buf)
	if err != nil || len(back) != 2 || back[0] != rows[0] {
		t.Fatalf("round trip = %+v, %v", back, err)
	}
	end, ok := EndDate(rows, 7)
	// 200 places in a day: 700 left, 4 days.
	if !ok || end.Format(time.DateOnly) != "2026-12-06" {
		t.Fatalf("end = %v, %v", end, ok)
	}
}

func TestNewDecksOfAFeedQueryGoToTheEndOfTheSet(t *testing.T) {
	x, y := deck("x", 0, -1), deck("y", 0, -1)
	x.Fetch = time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	y.Fetch = x.Fetch
	a, b := deck("a", 1000, 0), deck("b", 2000, 1)
	in := &Input{Decks: []Deck{a, b, x, y}, Queries: [][]int32{{2, 3}}}
	res := Run(in)
	got := ""
	for _, i := range res.Sets[341] {
		got += in.Decks[i].ID
	}
	if got != "abxy" {
		t.Fatalf("sequence = %s, want abxy", got)
	}
	if d := res.Dates[2]; d.Estimate < res.Dates[1].Estimate || d.Latest != x.Fetch.Unix() {
		t.Errorf("x = %+v, want after b and at most the first fetch", d)
	}
}

func TestACountAboveOurDecksCapsNothing(t *testing.T) {
	in := &Input{
		Decks:   []Deck{deck("a", 1, 0), deck("b", 2, 1)},
		Anchors: []Anchor{{At: t0.AddDate(-4, 0, 0), Set: 341, Count: 5000}},
	}
	res := Run(in)
	for i, d := range res.Dates {
		if d.Latest != in.Decks[i].DoK.Unix() {
			t.Errorf("deck %d latest = %v, want its DoK date", i, time.Unix(d.Latest, 0))
		}
	}
}

func TestReadAnchors(t *testing.T) {
	a, err := ReadAnchors(strings.NewReader(
		"set,at,count,source,note\n" +
			"callofthearchons,2018-11-15T14:00:00Z,0,user,\"floor, 9am\"\n" +
			"callofthearchons,2018-11-16T14:00:00Z,30000,user,about\n"))
	if err != nil || len(a) != 2 || a[0].Count != 0 || a[1].Count != 30000 || a[0].Set != 341 {
		t.Fatalf("anchors = %+v, %v", a, err)
	}
	if _, err := ReadAnchors(
		strings.NewReader("set,at,count,source,note\nnosuchset,2018-11-15T14:00:00Z,0,x,\n"),
	); err == nil {
		t.Fatal("an unknown set must be an error")
	}
}

func TestStartAnchorIsAFloor(t *testing.T) {
	in := &Input{Decks: []Deck{deck("a", 1, -1), deck("b", 2, 600)}}
	// Without a start row the set starts 14 days before its release.
	base := Run(in).Dates[0].Earliest
	floor := t0.Add(-time.Hour)
	in.Anchors = []Anchor{{At: floor, Set: 341, Count: 0, Start: true}}
	got := Run(in).Dates[0].Earliest
	if got != floor.Unix() || got <= base {
		t.Fatalf("earliest = %v, want the start row %v (model 1 gave %v)",
			time.Unix(got, 0).UTC(), floor, time.Unix(base, 0).UTC())
	}
}
