package mv

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

const feedPage = `{
  "count": 2,
  "data": [
    {"id": "d1", "expansion": 341, "_links": {"cards": ["c1", "c2", "c2"]}},
    {"id": "d2", "expansion": 341, "_links": {"cards": ["c1"]}}
  ],
  "_linked": {
    "cards": [
      {"id": "c1", "expansion": 341, "card_number": "001", "is_maverick": false},
      {"id": "c2", "expansion": 341, "card_number": "002", "is_maverick": true}
    ],
    "houses": [{"id": "Dis", "name": "Dis"}]
  }
}`

func TestParsePageKeepsRawObjects(t *testing.T) {
	p, err := ParsePage([]byte(feedPage))
	if err != nil {
		t.Fatal(err)
	}
	if p.Count != 2 || len(p.Decks) != 2 {
		t.Fatalf("count %d, decks %d", p.Count, len(p.Decks))
	}
	if got := p.Decks[0].CardIDs; len(got) != 3 {
		t.Errorf("deck card IDs = %v", got)
	}
	if len(p.Linked["houses"]) != 1 || p.Linked["houses"][0].ID != "Dis" {
		t.Errorf("houses = %v", p.Linked["houses"])
	}
	heads, err := p.Cards()
	if err != nil {
		t.Fatal(err)
	}
	if !heads["c2"].IsMaverick || heads["c1"].CardNumber != "001" {
		t.Errorf("heads = %v", heads)
	}
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func fastClient(url string) *Client {
	c := New(quiet())
	c.BaseURL = url + "/"
	c.Pacer.Pace = time.Millisecond
	c.Pacer.FirstBackoff = time.Millisecond
	return c
}

func TestGetRetriesThrottleAndRaisesPace(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if n.Add(1) <= 2 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, feedPage)
	}))
	defer srv.Close()
	c := fastClient(srv.URL)
	if _, err := c.Feed(context.Background(), FeedQuery{Expansion: 341, Page: 1}); err != nil {
		t.Fatal(err)
	}
	if n.Load() != 3 {
		t.Errorf("requests = %d, want 3", n.Load())
	}
	// Two throttles in a row are one block: the pace slows one time.
	if c.Pacer.Pace != 2*time.Second+time.Millisecond {
		t.Errorf("pace = %s, want two seconds more, one time", c.Pacer.Pace)
	}
}

func TestGetMapsLimitAndNotFound(t *testing.T) {
	for status, want := range map[int]error{
		http.StatusForbidden: ErrPastLimit,
		http.StatusNotFound:  ErrNotFound,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
		}))
		_, err := fastClient(srv.URL).Feed(context.Background(), FeedQuery{Page: 5001})
		srv.Close()
		if !errors.Is(err, want) {
			t.Errorf("status %d: err = %v, want %v", status, err, want)
		}
	}
}

func TestPacerCapsPaceAndBackoff(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	p := NewPacer()
	p.now = func() time.Time { return now }
	for range 60 {
		p.Throttled()
		now = now.Add(p.BurstWindow)
	}
	if p.Pace != p.MaxPace {
		t.Errorf("pace = %s, want %s", p.Pace, p.MaxPace)
	}
	b := p.backoff()
	var last time.Duration
	for range 10 {
		last = b.next()
	}
	if last != p.MaxBackoff || p.Longest != p.MaxBackoff {
		t.Errorf("last = %s, longest = %s, want %s", last, p.Longest, p.MaxBackoff)
	}
}

// TestBackoffDoublesPastAMinute checks that the waits after throttles in a
// row double from FirstBackoff past one minute, and that each request starts
// again at FirstBackoff. Master Vault sends no Retry-After header, and a
// retry every minute kept a block for hours.
func TestBackoffDoublesPastAMinute(t *testing.T) {
	p := NewPacer()
	b := p.backoff()
	want := []time.Duration{
		10 * time.Second, 20 * time.Second, 40 * time.Second, 80 * time.Second,
		160 * time.Second, 320 * time.Second, 640 * time.Second, 1280 * time.Second,
		2560 * time.Second, time.Hour, time.Hour,
	}
	for i, w := range want {
		if got := b.next(); got != w {
			t.Errorf("wait %d = %s, want %s", i, got, w)
		}
	}
	if got := p.backoff().next(); got != p.FirstBackoff {
		t.Errorf("a new backoff starts at %s, want %s", got, p.FirstBackoff)
	}
}

func TestNewPacerStartsSlow(t *testing.T) {
	p := NewPacer()
	if p.Pace != 10*time.Second || p.FirstBackoff != 10*time.Second || p.MaxBackoff != time.Hour {
		t.Errorf("pacer = %+v, want a 10s pace and a 10s to 1h backoff", p)
	}
}

func TestAccoladeAttribution(t *testing.T) {
	page := []byte(`{"count":2,"data":[
		{"id":"a","_links":{"cards":[],"accolades":["u1"]}},
		{"id":"b","_links":{"cards":[]}}],
		"_linked":{"accolades":[{"id":"World Champion","name":"World Champion"}]}}`)
	p, err := ParsePage(page)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Decks[0].Accolades; len(got) != 1 || got[0] != "World Champion" {
		t.Errorf("deck a accolades %v", got)
	}
	if got := p.Decks[1].Accolades; len(got) != 0 {
		t.Errorf("deck b accolades %v", got)
	}
	two := []byte(`{"count":2,"data":[
		{"id":"a","_links":{"cards":[],"accolades":["u1"]}},
		{"id":"b","_links":{"cards":[],"accolades":["u2"]}}],
		"_linked":{"accolades":[{"id":"X","name":"X"},{"id":"Y","name":"Y"}]}}`)
	if p, err = ParsePage(two); err != nil {
		t.Fatal(err)
	}
	if len(p.Decks[0].Accolades)+len(p.Decks[1].Accolades) != 0 {
		t.Error("two decks with accolades must get no names")
	}
	one := []byte(`{"data":{"id":"a","_links":{"cards":[],"accolades":["u1","u2"]}},
		"_linked":{"accolades":[{"id":"X","name":"X"},{"id":"Y","name":"Y"}]}}`)
	if p, err = ParseDeck(one); err != nil {
		t.Fatal(err)
	}
	if got := p.Decks[0].Accolades; len(got) != 2 {
		t.Errorf("single deck accolades %v", got)
	}
}

func TestPacerProbesFasterAndHoldsTheThrottledPace(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	p := NewPacer()
	p.now = func() time.Time { return now }
	succeed := func(n int) {
		for range n {
			p.Succeeded()
		}
	}
	succeed(p.ProbeAfter - 1)
	if p.Pace != 10*time.Second {
		t.Fatalf("pace = %s before ProbeAfter requests", p.Pace)
	}
	succeed(1)
	if p.Pace != 10*time.Second-p.Step {
		t.Fatalf("pace = %s, want one step faster", p.Pace)
	}
	// Probe down to 8s, then a throttle.
	succeed(p.ProbeAfter * 7)
	if p.Pace != 8*time.Second {
		t.Fatalf("pace = %s, want 8s", p.Pace)
	}
	p.Throttled()
	if p.Pace != 10*time.Second || p.Floor() != 8*time.Second+p.Step {
		t.Fatalf("after a throttle pace = %s floor = %s", p.Pace, p.Floor())
	}
	// The probes stop at the floor while the hold lasts.
	succeed(p.ProbeAfter * 100)
	if p.Pace != 8*time.Second+p.Step {
		t.Fatalf("pace = %s, want the floor", p.Pace)
	}
	// After the hold, the probes go on, down to MinPace.
	now = now.Add(p.Hold)
	succeed(p.ProbeAfter * 100)
	if p.Pace != p.MinPace {
		t.Fatalf("pace = %s, want %s", p.Pace, p.MinPace)
	}
}

// TestPacerLearnsFromRepeatedThrottles checks that each throttle soon after
// the last one doubles the hold and the margin, and that a quiet stretch
// takes a strike away.
func TestPacerLearnsFromRepeatedThrottles(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	p := NewPacer()
	p.now = func() time.Time { return now }
	p.Pace = 8 * time.Second
	p.Throttled()
	if p.Strikes() != 1 || p.Floor() != 8*time.Second+p.Step {
		t.Fatalf("strike 1: strikes %d floor %s", p.Strikes(), p.Floor())
	}
	now = now.Add(5 * time.Hour)
	p.Pace = 8 * time.Second
	p.Throttled()
	if p.Strikes() != 2 || p.Floor() != 8*time.Second+2*p.Step {
		t.Fatalf("strike 2: strikes %d floor %s", p.Strikes(), p.Floor())
	}
	// The hold of strike 2 is 12 hours.
	now = now.Add(11 * time.Hour)
	if p.Floor() == p.MinPace {
		t.Fatal("the floor ended before the doubled hold")
	}
	now = now.Add(2 * time.Hour)
	if p.Floor() != p.MinPace {
		t.Fatalf("floor %s after the hold", p.Floor())
	}
	// 13 quiet hours (more than 2 base holds of 6 hours) take one strike
	// away, and the new throttle adds one.
	p.Pace = 8 * time.Second
	p.Throttled()
	if p.Strikes() != 2 {
		t.Fatalf("after a quiet stretch strikes %d, want 2", p.Strikes())
	}
	for range 20 {
		now = now.Add(p.BurstWindow)
		p.Throttled()
	}
	if p.Floor() > p.MaxPace+p.MaxMargin {
		t.Fatalf("floor %s past the caps", p.Floor())
	}
}

// TestPacerRestore checks that a restored pacer keeps the learned pace, the
// floor, and the strikes, so a restart does not probe a throttled pace.
func TestPacerRestore(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	p := NewPacer()
	p.now = func() time.Time { return now }
	p.Pace = 14 * time.Second
	p.Throttled()
	now = now.Add(p.BurstWindow)
	p.Throttled()
	saved := p.State()

	q := NewPacer()
	q.now = func() time.Time { return now.Add(time.Hour) }
	q.Restore(saved)
	if q.Pace != p.Pace || q.Strikes() != 2 || q.Floor() != p.Floor() {
		t.Errorf("restored pace %s floor %s strikes %d, want %s %s 2",
			q.Pace, q.Floor(), q.Strikes(), p.Pace, p.Floor())
	}

	// A pace below a floor that holds goes up to the floor.
	low := saved
	low.Pace = 5 * time.Second
	q.Restore(low)
	if q.Pace != q.Floor() {
		t.Errorf("pace %s, want the floor %s", q.Pace, q.Floor())
	}

	// After the hold, the floor is gone, and the next throttle counts the
	// quiet time against the strikes.
	q.now = func() time.Time { return now.Add(30 * 24 * time.Hour) }
	q.Restore(saved)
	if q.Floor() != q.MinPace {
		t.Errorf("floor %s after the hold, want %s", q.Floor(), q.MinPace)
	}
	q.Throttled()
	if q.Strikes() != 1 {
		t.Errorf("strikes = %d after a quiet month, want 1", q.Strikes())
	}
}

// TestClientReportsLearned checks that a throttle sends the pacer state to
// Learned, one time for the request.
func TestClientReportsLearned(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n++
		if n <= 2 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, `{"data":[],"_linked":{}}`)
	}))
	defer srv.Close()
	c := New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	c.BaseURL = srv.URL + "/"
	c.Pacer.Pace = time.Millisecond
	c.Pacer.FirstBackoff = time.Millisecond
	var got []PacerState
	c.Learned = func(s PacerState) { got = append(got, s) }
	if _, err := c.Feed(context.Background(), FeedQuery{Page: 1}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Strikes != 1 {
		t.Errorf("learned = %+v, want one state with 1 strike", got)
	}
}

// TestClientCountsEveryAnswer checks that Counted gets each answer, and which
// ones are throttles.
func TestClientCountsEveryAnswer(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n++
		if n <= 2 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, `{"data":[],"_linked":{}}`)
	}))
	defer srv.Close()
	c := New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	c.BaseURL = srv.URL + "/"
	c.Pacer.Pace = time.Millisecond
	c.Pacer.FirstBackoff = time.Millisecond
	requests, throttles := 0, 0
	c.Counted = func(throttled bool) {
		requests++
		if throttled {
			throttles++
		}
	}
	if _, err := c.Feed(context.Background(), FeedQuery{Page: 1}); err != nil {
		t.Fatal(err)
	}
	if requests != 3 || throttles != 2 {
		t.Errorf("counted %d requests and %d throttles, want 3 and 2", requests, throttles)
	}
}

// TestPacerCountsABurstOnce checks that the throttles of one block slow the
// pace and add a strike one time, and that a throttle after BurstWindow
// counts again. On 2026-12-04, 5 throttles in 3 minutes took the pace from
// 15 to 45 seconds.
func TestPacerCountsABurstOnce(t *testing.T) {
	now := time.Date(2026, 12, 4, 8, 8, 0, 0, time.UTC)
	p := NewPacer()
	p.now = func() time.Time { return now }
	p.Pace = 15 * time.Second
	for range 5 {
		p.Throttled()
		now = now.Add(40 * time.Second)
	}
	if p.Pace != 17250*time.Millisecond || p.Strikes() != 1 {
		t.Fatalf("after a burst pace %s strikes %d, want 17.25s and 1", p.Pace, p.Strikes())
	}
	now = now.Add(p.BurstWindow)
	p.Throttled()
	if p.Strikes() != 2 || p.Pace <= 17250*time.Millisecond {
		t.Fatalf("after the window pace %s strikes %d, want slower and 2", p.Pace, p.Strikes())
	}
}

// TestPacerCountsALongBlockOnce checks the block of 2026-12-12: a throttle
// every few minutes for 35 minutes is one strike, because the window starts
// at the last throttle, not at the last counted one. Before, it made 5
// strikes and took the pace from 15 to 41 seconds.
func TestPacerCountsALongBlockOnce(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 53, 0, 0, time.UTC)
	p := NewPacer()
	p.now = func() time.Time { return now }
	p.Pace = 15 * time.Second
	for range 12 {
		p.Throttled()
		now = now.Add(3 * time.Minute)
	}
	if p.Strikes() != 1 || p.Pace != 17250*time.Millisecond {
		t.Fatalf("after a long block pace %s strikes %d, want 17.25s and 1", p.Pace, p.Strikes())
	}
}

// TestPacerComesDownFromASlowPace checks that the step is a 40th of a slow
// pace: from 40 to 15 seconds takes under a day of requests.
func TestPacerComesDownFromASlowPace(t *testing.T) {
	p := NewPacer()
	p.MinPace = 15 * time.Second
	p.Pace = 40 * time.Second
	var spent time.Duration
	for p.Pace > p.MinPace {
		spent += p.Pace
		p.Succeeded()
	}
	if spent > 24*time.Hour {
		t.Errorf("40s to 15s took %s of requests, want under a day", spent)
	}
}

// TestPacerRestoreShortensAnOldHold checks that a state saved with the old
// doubled hold (4 days at 5 strikes) gets the linear hold (30 hours).
func TestPacerRestoreShortensAnOldHold(t *testing.T) {
	last := time.Date(2026, 12, 12, 11, 27, 40, 0, time.UTC)
	p := NewPacer()
	p.now = func() time.Time { return last.Add(31 * time.Hour) }
	p.Restore(PacerState{
		Pace: 40620 * time.Millisecond, Floor: 40620 * time.Millisecond,
		FloorUntil: last.Add(96 * time.Hour), Strikes: 5, LastThrottle: last,
	})
	if p.Floor() != p.MinPace {
		t.Errorf("floor %s 31 hours after 5 strikes, want %s", p.Floor(), p.MinPace)
	}
}

// TestProphecyOrder checks the prophecy order of a single-deck response of a
// Prophetic Visions deck. testdata/deck-pv.json has the shape of a keyteki
// fixture (test/fixtures/master-vault/decks), with fewer card objects.
func TestProphecyOrder(t *testing.T) {
	body, err := os.ReadFile("testdata/deck-pv.json")
	if err != nil {
		t.Fatal(err)
	}
	p, err := ParseDeck(body)
	if err != nil {
		t.Fatal(err)
	}
	cards, err := p.Cards()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, id := range p.Decks[0].Prophecies {
		got = append(got, cards[id].CardNumber)
	}
	// The sort_override values: P04 131162, P02 252128, P21 901607, P03
	// 947649.
	want := []string{"P04", "P02", "P21", "P03"}
	if !slices.Equal(got, want) {
		t.Errorf("prophecies %v, want %v", got, want)
	}
	sorts := p.Decks[0].ProphecySorts
	if len(sorts) != len(want) || !slices.IsSorted(sorts) {
		t.Errorf("prophecy sorts %v, want %d values in order", sorts, len(want))
	}
}

// TestFeedPageHasNoProphecyOrder checks that a feed page gives no deck a
// prophecy order: its card objects are shared by its decks.
func TestFeedPageHasNoProphecyOrder(t *testing.T) {
	page := []byte(`{"count":1,"data":[{"id":"a","_links":{"cards":["p1","p2"]}}],
		"_linked":{"cards":[{"id":"p1","sort_override":2},{"id":"p2","sort_override":1}]}}`)
	p, err := ParsePage(page)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Decks[0].Prophecies; got != nil {
		t.Errorf("feed deck prophecies %v", got)
	}
}

// TestProphecyOrderNeedsSortOverride checks that a deck without a
// sort_override on its cards has no prophecy order.
func TestProphecyOrderNeedsSortOverride(t *testing.T) {
	one := []byte(`{"data":{"id":"a","_links":{"cards":["c1"]}},
		"_linked":{"cards":[{"id":"c1","sort_override":null},{"id":"x","sort_override":5}]}}`)
	p, err := ParseDeck(one)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Decks[0].Prophecies; got != nil {
		t.Errorf("prophecies %v", got)
	}
}
