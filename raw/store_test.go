package raw

import (
	"encoding/json/jsontext"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/mv"
)

func decks(from, n int) []mv.Deck {
	out := make([]mv.Deck, n)
	for i := range n {
		id := fmt.Sprintf("d%d", from+i)
		out[i] = mv.Deck{ID: id, Raw: jsontext.Value(fmt.Sprintf(`{"id":%q}`, id))}
	}
	return out
}

func count(t *testing.T, s *Store, id string) int {
	t.Helper()
	n := 0
	for _, err := range s.Records(id) {
		if err != nil {
			t.Fatal(err)
		}
		n++
	}
	return n
}

func TestCrawlShardsAndReadsBack(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.OpenCrawl("x", "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.WriteDecks("en", "feed", decks(0, ShardSize+5)); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(nil, true); err != nil {
		t.Fatal(err)
	}
	if got := len(c.Manifest.Shards); got != 2 {
		t.Errorf("shards = %d, want 2", got)
	}
	if got := count(t, s, "x"); got != ShardSize+5 {
		t.Errorf("records = %d, want %d", got, ShardSize+5)
	}
}

func TestCrawlDropsLinesAfterTheCheckpoint(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.OpenCrawl("x", "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.WriteDecks("en", "feed", decks(0, 3)); err != nil {
		t.Fatal(err)
	}
	if err := c.Checkpoint(map[string]int{"page": 1}); err != nil {
		t.Fatal(err)
	}
	// Two more decks and half a line reach the disk, but no checkpoint.
	if err := c.WriteDecks("en", "feed", decks(3, 2)); err != nil {
		t.Fatal(err)
	}
	if err := c.flush(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.open.WriteString(`{"fetched":`); err != nil {
		t.Fatal(err)
	}
	_ = c.open.Close()

	c, err = s.OpenCrawl("x", "test")
	if err != nil {
		t.Fatal(err)
	}
	var st map[string]int
	if err := c.State(&st); err != nil {
		t.Fatal(err)
	}
	if st["page"] != 1 {
		t.Errorf("state = %v, want page 1", st)
	}
	if got := count(t, s, "x"); got != 3 {
		t.Errorf("records = %d, want 3", got)
	}
	if err := c.Close(nil, true); err != nil {
		t.Fatal(err)
	}
}

func TestOpenCrawlRefusesAnotherMode(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.OpenCrawl("x", "a")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Close(nil, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.OpenCrawl("x", "b"); err == nil {
		t.Fatal("OpenCrawl with another mode did not fail")
	}
}

func TestPutLinkedKeepsEachVersionOnce(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	v1 := map[string][]mv.Object{"cards": {{ID: "c1", Raw: jsontext.Value(`{"id":"c1","p":1}`)}}}
	v2 := map[string][]mv.Object{"cards": {{ID: "c1", Raw: jsontext.Value(`{"id":"c1","p":2}`)}}}
	for _, l := range []map[string][]mv.Object{v1, v1, v2} {
		if _, err := s.PutLinked("en", l); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Linked("cards", "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(got["c1"]) != 2 {
		t.Errorf("versions = %d, want 2", len(got["c1"]))
	}
	files, err := filepath.Glob(filepath.Join(s.Root, "linked", "cards", "en", "c1", "*.tmp"))
	if err != nil || len(files) != 0 {
		t.Errorf("temporary files left: %v %v", files, err)
	}
	if _, err := os.Stat(filepath.Join(s.Root, "linked", "cards", "de")); err == nil {
		t.Error("a language directory exists with no objects")
	}
}

func TestLatestLinkedIsTheNewestVersion(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if b, err := s.LatestLinked("cards", "en", "c1"); err != nil || b != nil {
		t.Fatalf("missing object = %s, %v", b, err)
	}
	for i, p := range []string{"1", "2"} {
		raw := jsontext.Value(`{"id":"c1","p":` + p + `}`)
		if _, err := s.PutLinked(
			"en",
			map[string][]mv.Object{"cards": {{ID: "c1", Raw: raw}}},
		); err != nil {
			t.Fatal(err)
		}
		// Make the file times differ, so the order does not depend on the clock.
		path := filepath.Join(s.Root, "linked", "cards", "en", "c1", linkedHash(raw)+".json")
		at := time.Date(2026, 12, 1, i, 0, 0, 0, time.UTC)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	b, err := s.LatestLinked("cards", "en", "c1")
	if err != nil || string(b) != `{"id":"c1","p":2}` {
		t.Errorf("latest = %s, %v", b, err)
	}
}

func TestSinkGetsDecksAfterTheCheckpoint(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.OpenCrawl("x", "test")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	c.Sink = func(ws []Written) {
		for _, w := range ws {
			got = append(got, w.Deck.ID)
		}
	}
	if err := c.WriteDecks("en", "feed", decks(0, 3)); err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("the sink got %v before the checkpoint", got)
	}
	if err := c.Checkpoint(nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Checkpoint(nil); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0] != "d0" {
		t.Fatalf("the sink got %v, want d0 d1 d2 one time", got)
	}
	if err := c.Close(nil, false); err != nil {
		t.Fatal(err)
	}
}

// TestPutLinkedIgnoresTheSortOverride checks that the store keeps one
// version of a prophecy card for all decks: only the sort_override is
// different.
func TestPutLinkedIgnoresTheSortOverride(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	put := func(raw string) {
		t.Helper()
		l := map[string][]mv.Object{"cards": {{ID: "p1", Raw: jsontext.Value(raw)}}}
		if _, err := s.PutLinked("en", l); err != nil {
			t.Fatal(err)
		}
	}
	put(`{"id":"p1","card_title":"Bad Omen","sort_override":252128}`)
	put(`{"id":"p1","card_title":"Bad Omen","sort_override":901607}`)
	put(`{"id":"p1","card_title":"Bad Omen","sort_override": 5}`)
	got, err := s.Linked("cards", "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(got["p1"]) != 1 {
		t.Fatalf("versions = %d, want 1", len(got["p1"]))
	}
	if raw := string(
		got["p1"][0].Raw,
	); raw != `{"id":"p1","card_title":"Bad Omen","sort_override":252128}` {
		t.Errorf("stored %s, want the first object as received", raw)
	}
	put(`{"id":"p1","card_title":"Bad Omen!","sort_override":5}`)
	if got, err = s.Linked("cards", "en"); err != nil || len(got["p1"]) != 2 {
		t.Errorf("a changed title must add a version: %d %v", len(got["p1"]), err)
	}
}

// TestRecordKeepsTheProphecyOrder checks that a deck record keeps the
// prophecy order of the deck and its sort_override values.
func TestRecordKeepsTheProphecyOrder(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.OpenCrawl("x", "test")
	if err != nil {
		t.Fatal(err)
	}
	d := mv.Deck{
		ID:            "d1",
		Raw:           jsontext.Value(`{"id":"d1"}`),
		Prophecies:    []string{"p2", "p1"},
		ProphecySorts: []int{125616, 328150},
	}
	if err := c.WriteDecks("en", "deck", []mv.Deck{d}); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(nil, false); err != nil {
		t.Fatal(err)
	}
	for rec, err := range s.Records("x") {
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(rec.ProphecySorts, d.ProphecySorts) {
			t.Errorf("prophecy sorts %v, want %v", rec.ProphecySorts, d.ProphecySorts)
		}
		if !slices.Equal(rec.Prophecies, d.Prophecies) {
			t.Errorf("record prophecies %v, want %v", rec.Prophecies, d.Prophecies)
		}
	}
}
