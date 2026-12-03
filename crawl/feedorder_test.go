package crawl

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/raw"
)

func TestLogfmt(t *testing.T) {
	kv := logfmt(`time=2026-12-01T18:39:08.345Z level=INFO msg=page ` +
		`slice="worldscollide/Shadows,Star Alliance,Untamed" order=date page=1000 count=14991`)
	if kv["slice"] != "worldscollide/Shadows,Star Alliance,Untamed" || kv["page"] != "1000" ||
		kv["count"] != "14991" || kv["msg"] != "page" {
		t.Errorf("logfmt = %v", kv)
	}
}

// writePage writes one feed page of decks with one fetch time, as the crawl
// did before raw.Record.Feed.
func writePage(t *testing.T, c *raw.Crawl, at time.Time, exp int, ids ...string) {
	t.Helper()
	for _, id := range ids {
		d := fmt.Sprintf(`{"id":%q,"expansion":%d,"_links":{"cards":[]}}`, id, exp)
		if err := c.WriteRecord(raw.Record{
			Fetched: at, Locale: "en", Source: "feed", Deck: []byte(d),
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRecoverDeckOrder(t *testing.T) {
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("decks", ModeDecks)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	writePage(t, c, t0.Add(400*time.Microsecond), 341, "a", "b")
	writePage(t, c, t0.Add(10*time.Second), 800, "c", "d")
	// A page with no log line: the crawl stopped before it logged.
	writePage(t, c, t0.Add(20*time.Second), 800, "x")
	writePage(t, c, t0.Add(30*time.Second), 800, "e")
	if err := c.Close(nil, true); err != nil {
		t.Fatal(err)
	}
	log := strings.Join([]string{
		// The same millisecond as the fetch: the log has no finer time.
		`time=2026-11-30T12:00:00Z level=INFO msg=newest page=7 feed=3623335 decks=2`,
		`time=2026-11-30T12:00:10.5Z level=INFO msg=page slice=aemberskies order=date page=1000 count=57954 stored=4 decks=4`,
		`time=2026-11-30T12:00:30.5Z level=INFO msg="locale deck" locale=de`,
		`time=2026-11-30T12:00:30.5Z level=INFO msg=page slice="worldscollide/Dis,Logos,Untamed" order=-date page=3 count=16799 stored=5 decks=6`,
	}, "\n")
	got, rep, err := RecoverDeckOrder(store.Records("decks"), strings.NewReader(log))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"a -date 0 7 0 3623335", "b -date 0 7 1 3623335",
		"c date 800 1000 0 57954", "d date 800 1000 1 57954",
		"e -date 452 3 0 16799",
	}
	var s []string
	for _, o := range got {
		s = append(s, fmt.Sprintf("%s %s %d %d %d %d",
			o.Deck, o.Feed.Ordering, o.Feed.Expansion, o.Feed.Page, o.Feed.Index, o.Feed.Count))
	}
	if !slices.Equal(s, want) {
		t.Errorf("places =\n%s\nwant\n%s", strings.Join(s, "\n"), strings.Join(want, "\n"))
	}
	if len(rep.Unmatched) != 1 || rep.Pages != 3 {
		t.Errorf("report = %+v, want 3 pages and 1 unmatched", rep)
	}
	if got[4].Feed.Houses == nil || got[4].Feed.Houses[2] != "Untamed" {
		t.Errorf("houses = %v", got[4].Feed.Houses)
	}
}

func TestRecoverSetsOrder(t *testing.T) {
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("sets", ModeFeedSets)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	writePage(t, c, t0, 341, "a", "b")
	// The same page again after a restart.
	writePage(t, c, t0.Add(time.Minute), 341, "a", "b")
	writePage(t, c, t0.Add(2*time.Minute), 341, "c")
	writePage(t, c, t0.Add(3*time.Minute), 435, "z")
	if err := c.Close(nil, true); err != nil {
		t.Fatal(err)
	}
	// Age of Ascension read 5 pages but has 1 page of records: unmatched.
	st := FeedSetsState{
		"callofthearchons": {Page: 2, Count: 1300000},
		"ageofascension":   {Page: 5, Count: 741000},
	}
	got, rep, err := RecoverSetsOrder(store.Records("sets"), st)
	if err != nil {
		t.Fatal(err)
	}
	var s []string
	for _, o := range got {
		s = append(
			s,
			fmt.Sprintf("%s %d %d %d", o.Deck, o.Feed.Expansion, o.Feed.Page, o.Feed.Index),
		)
	}
	want := []string{"a 341 1 0", "b 341 1 1", "c 341 2 0"}
	if !slices.Equal(s, want) {
		t.Errorf("places = %q, want %q", s, want)
	}
	if rep.Pages != 2 || len(rep.Unmatched) != 1 {
		t.Errorf("report = %+v", rep)
	}
}
