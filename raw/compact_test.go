package raw

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

// rec makes a record of a deck whose object has the given version.
func rec(id, version string, hours int, src string) Record {
	return Record{
		Fetched: t0.Add(time.Duration(hours) * time.Hour),
		Locale:  "en",
		Source:  src,
		Deck:    jsontext.Value(fmt.Sprintf(`{"id":%q,"v":%q}`, id, version)),
	}
}

// putCrawl writes the records into a crawl and closes it as done.
func putCrawl(t *testing.T, s *Store, id string, done bool, recs ...Record) {
	t.Helper()
	c, err := s.OpenCrawl(id, "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range recs {
		if err := c.WriteRecord(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Close(nil, done); err != nil {
		t.Fatal(err)
	}
}

func records(t *testing.T, s *Store, id string) []Record {
	t.Helper()
	var out []Record
	for r, err := range s.Records(id) {
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func places(t *testing.T, s *Store, id string) []Place {
	t.Helper()
	var out []Place
	for p, err := range ReadPlaces(filepath.Join(s.Root, "crawls", id)) {
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

func versions(rs []Record) []string {
	var out []string
	for _, r := range rs {
		out = append(out, string(r.Deck))
	}
	return out
}

func TestCompactKeepsTheNewestOfARunAndTheHistory(t *testing.T) {
	s, _ := Open(t.TempDir())
	first := rec("d1", "a", 1, "feed")
	first.Feed = &FeedPos{Ordering: "date", Page: 2, Index: 3, Count: 90}
	last := rec("d1", "a", 3, "deck")
	last.Accolades = []string{"acc"}
	last.Prophecies = []string{"p1", "p2"}
	last.ProphecySorts = []int{2, 1}
	putCrawl(t, s, "x", true,
		first,
		rec("d1", "a", 2, "feed"),
		rec("d1", "b", 4, "feed"),
		last,
		rec("d1", "a", 5, "feed"),
		rec("d2", "a", 1, "feed"),
	)
	st, err := s.Compact(CompactOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if st.Records != 6 || st.Kept != 4 || st.Repeats != 2 {
		t.Errorf("stats = %+v", st)
	}
	got := records(t, s, "x")
	// The run a (hours 1 to 3) gives the record of hour 3; b, the later a and
	// d2 stay. The records keep the order of the shard.
	if len(got) != 4 {
		t.Fatalf("records = %v", versions(got))
	}
	var hours []int
	for _, r := range got {
		hours = append(hours, int(r.Fetched.Sub(t0)/time.Hour))
	}
	if !slices.Equal(hours, []int{4, 3, 5, 1}) || len(got[1].Accolades) != 1 {
		t.Errorf("kept hours %v, records %+v", hours, got)
	}
	rows := places(t, s, "x")
	if len(rows) != 2 {
		t.Fatalf("places = %+v", rows)
	}
	if !rows[0].Removed || rows[0].Feed.Page != 2 || rows[0].Deck != "d1" {
		t.Errorf("first row = %+v", rows[0])
	}
	if !rows[1].Removed || rows[1].Placed() {
		t.Errorf("second row = %+v", rows[1])
	}
}

func TestCompactMovesAccoladesToTheNewestRecord(t *testing.T) {
	s, _ := Open(t.TempDir())
	old := rec("d1", "a", 1, "deck")
	old.Accolades = []string{"acc"}
	old.Prophecies = []string{"p1"}
	old.ProphecySorts = []int{7}
	putCrawl(t, s, "x", true, old, rec("d1", "a", 2, "feed"))
	if _, err := s.Compact(CompactOptions{}); err != nil {
		t.Fatal(err)
	}
	got := records(t, s, "x")
	if len(got) != 1 || got[0].Accolades[0] != "acc" || got[0].Prophecies[0] != "p1" ||
		got[0].ProphecySorts[0] != 7 || got[0].Source != "feed" {
		t.Errorf("records = %+v", got)
	}
	if string(got[0].Deck) != `{"id":"d1","v":"a"}` {
		t.Errorf("deck changed: %s", got[0].Deck)
	}
}

func TestCompactRemovesADumpRecordOfADeckWithAMasterVaultRecord(t *testing.T) {
	s, _ := Open(t.TempDir())
	putCrawl(t, s, "dump", true,
		rec("d1", "dump", 0, SourceDump),
		rec("d2", "dump", 0, SourceDump),
	)
	putCrawl(t, s, "live", false, rec("d1", "a", 5, "feed"))
	st, err := s.Compact(CompactOptions{Settle: 0})
	if err != nil {
		t.Fatal(err)
	}
	if st.Dumps != 1 {
		t.Errorf("stats = %+v", st)
	}
	got := records(t, s, "dump")
	if len(got) != 1 || string(got[0].Deck) != `{"id":"d2","v":"dump"}` {
		t.Errorf("dump records = %v", versions(got))
	}
	rows := places(t, s, "dump")
	if len(rows) != 1 || rows[0].Deck != "d1" || !rows[0].Removed ||
		!rows[0].Fetched.Equal(t0) {
		t.Errorf("places = %+v", rows)
	}
}

func TestCompactLeavesACrawlThatIsNotSettled(t *testing.T) {
	s, _ := Open(t.TempDir())
	putCrawl(t, s, "x", false, rec("d1", "a", 1, "feed"), rec("d1", "a", 2, "feed"))
	st, err := s.Compact(CompactOptions{Settle: time.Hour, Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if st.Repeats != 0 || len(records(t, s, "x")) != 2 {
		t.Errorf("stats = %+v", st)
	}
	st, err = s.Compact(CompactOptions{Settle: time.Hour, Now: time.Now().Add(2 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if st.Repeats != 1 || len(records(t, s, "x")) != 1 {
		t.Errorf("stats = %+v", st)
	}
}

func TestCompactKeepsARepeatWhenTheKeptRecordCannotTakeItsData(t *testing.T) {
	s, _ := Open(t.TempDir())
	old := rec("d1", "a", 1, "deck")
	old.Accolades = []string{"acc"}
	putCrawl(t, s, "old", true, old)
	putCrawl(t, s, "new", false, rec("d1", "a", 2, "feed"))
	st, err := s.Compact(CompactOptions{Settle: time.Hour, Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if st.Repeats != 0 || len(records(t, s, "old")) != 1 {
		t.Errorf("stats = %+v", st)
	}
}

func TestCompactFoldsTheOlderPlacesFilesAndRunsAgain(t *testing.T) {
	s, _ := Open(t.TempDir())
	putCrawl(t, s, "x", true, rec("d1", "a", 1, "feed"), rec("d1", "a", 2, "feed"))
	dir := filepath.Join(s.Root, "crawls", "x")
	row := `{"deck":"d1","fetched":"2026-12-01T00:00:00Z","feed":{"ordering":"date","page":1,"index":0,"count":5}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, LegacyPlacesFile), []byte(row), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, LegacyOrderDir), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, LegacyOrderDir, "2026-12-01.jsonl"),
		[]byte(row[:len(row)-2]+`,"x":1}`+"\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	before := places(t, s, "x")
	if _, err := s.Compact(CompactOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{LegacyPlacesFile, LegacyOrderDir} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			t.Errorf("%s is still there", f)
		}
	}
	after := places(t, s, "x")
	// The rows of the older files, and the row of the removed record.
	if len(before) != 2 || len(after) != 2 {
		t.Errorf("before %d rows, after %d rows", len(before), len(after))
	}
	first := slices.Clone(after)
	st, err := s.Compact(CompactOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if st.Repeats != 0 || len(places(t, s, "x")) != len(first) {
		t.Errorf("second run: %+v, %d rows", st, len(places(t, s, "x")))
	}
}

func TestCompactDryRunWritesNothing(t *testing.T) {
	s, _ := Open(t.TempDir())
	putCrawl(t, s, "x", true, rec("d1", "a", 1, "feed"), rec("d1", "a", 2, "feed"))
	st, err := s.Compact(CompactOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if st.Repeats != 1 || len(records(t, s, "x")) != 2 {
		t.Errorf("stats = %+v", st)
	}
}

func TestCompactRewritesAnOpenShardOfASettledCrawl(t *testing.T) {
	s, _ := Open(t.TempDir())
	putCrawl(t, s, "x", false, rec("d1", "a", 1, "feed"), rec("d1", "a", 2, "feed"))
	if _, err := s.Compact(CompactOptions{Settle: 0}); err != nil {
		t.Fatal(err)
	}
	if got := records(t, s, "x"); len(got) != 1 {
		t.Fatalf("records = %d", len(got))
	}
	b, err := os.ReadFile(filepath.Join(s.Root, "crawls", "x", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.OpenCrawl("x", "test")
	if err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	if c.Manifest.Decks != 1 || c.Manifest.Open != 0 || len(c.Manifest.Shards) != 1 {
		t.Errorf("manifest = %+v", c.Manifest)
	}
}

func TestCompactKeepsTheRecordsOfAClosedShardWithALeftoverOpenShard(t *testing.T) {
	s, _ := Open(t.TempDir())
	putCrawl(t, s, "x", true, rec("d1", "a", 1, "feed"))
	dir := filepath.Join(s.Root, "crawls", "x", "decks")
	// A crash after the compression and before the remove of the open shard.
	line, err := os.ReadFile(filepath.Join(dir, "00000.jsonl"))
	if err != nil {
		// Close(done) moved the open shard into 00000.jsonl.zst.
		line = nil
	}
	if line == nil {
		b, _ := json.Marshal(rec("d1", "a", 1, "feed"))
		line = make([]byte, len(append(b, '\n')))
		copy(line, append(b, '\n'))
	}
	if err := os.WriteFile(filepath.Join(dir, "00000.jsonl"), line, 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Compact(CompactOptions{}); err != nil {
		t.Fatal(err)
	}
	n := 0
	count := func(int, []byte) error { n++; return nil }
	if err := eachLine(filepath.Join(dir, "00000.jsonl.zst"), count); err != nil || n != 1 {
		t.Errorf("the closed shard has %d records, %v; want 1", n, err)
	}
}

func TestCompactIgnoresLinesThatTheManifestDoesNotCount(t *testing.T) {
	s, _ := Open(t.TempDir())
	putCrawl(t, s, "a", true, rec("d1", "a", 1, "feed"))
	putCrawl(t, s, "b", false)
	// The crawler wrote a line after its last checkpoint.
	b, _ := json.Marshal(rec("d1", "a", 2, "feed"))
	path := filepath.Join(s.Root, "crawls", "b", "decks", "00000.jsonl")
	if err := os.WriteFile(path, append(b, '\n'), 0o640); err != nil {
		t.Fatal(err)
	}
	st, err := s.Compact(CompactOptions{Settle: time.Hour, Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if st.Repeats != 0 || len(records(t, s, "a")) != 1 {
		t.Errorf("stats = %+v", st)
	}
}

func TestCompactLeavesACrawlThatACrawlerHoldsOpen(t *testing.T) {
	s, _ := Open(t.TempDir())
	c, err := s.OpenCrawl("x", "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []int{1, 2} {
		if err := c.WriteRecord(rec("d1", "a", h, "feed")); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Checkpoint(nil); err != nil {
		t.Fatal(err)
	}
	// A manifest as old as you like: the crawler still holds the crawl.
	st, err := s.Compact(CompactOptions{Settle: 0})
	if err != nil {
		t.Fatal(err)
	}
	if st.Repeats != 0 || st.Settled != 0 {
		t.Errorf("stats with the crawl open = %+v", st)
	}
	if err := c.Close(nil, false); err != nil {
		t.Fatal(err)
	}
	st, err = s.Compact(CompactOptions{Settle: 0})
	if err != nil {
		t.Fatal(err)
	}
	if st.Repeats != 1 {
		t.Errorf("stats after the close = %+v", st)
	}
}
