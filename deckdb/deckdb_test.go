package deckdb

import (
	"bytes"
	"os"
	"regexp"
	"testing"
	"time"
)

// TestQueriesNameTheSchema checks that each query names the keyforge_data
// schema. The transaction pooler does not keep the search path of the URL,
// so a table without the schema is in public, which the role cannot use.
// An index takes the schema of its table, so its name has no schema.
func TestQueriesNameTheSchema(t *testing.T) {
	src, err := os.ReadFile("deckdb.go")
	if err != nil {
		t.Fatal(err)
	}
	bare := regexp.MustCompile(`(?i)\b(FROM|INTO|UPDATE|TABLE IF NOT EXISTS|ON)\s+(deck_\w+)`)
	for _, m := range bare.FindAllSubmatch(src, -1) {
		t.Errorf("%s %s has no schema", m[1], m[2])
	}
}

// TestMissingBackoff checks that a deck that Master Vault does not have
// leaves the queue for a wait that grows with each miss, and that a fetch
// of the deck ends the backoff.
func TestMissingBackoff(t *testing.T) {
	day := 24 * time.Hour
	done := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		status string
		misses int
		want   time.Duration
	}{
		{StatusDone, 0, RefreshEvery},
		{StatusFailed, 2, RefreshEvery},
		{StatusMissing, 0, RefreshEvery},
		{StatusMissing, 1, 7 * day},
		{StatusMissing, 2, 14 * day},
		{StatusMissing, 3, 28 * day},
		{StatusMissing, 5, 112 * day},
		{StatusMissing, 6, MissingMax},
		{StatusMissing, 1000, MissingMax},
	} {
		r := Request{Status: c.status, Misses: c.misses, Done: done}
		if got := r.Wait(); got != c.want {
			t.Errorf("%s with %d misses: wait %s, want %s", c.status, c.misses, got, c.want)
		}
		if !r.TooSoon(done.Add(c.want - time.Second)) {
			t.Errorf("%s with %d misses: taken before the wait ends", c.status, c.misses)
		}
		if r.TooSoon(done.Add(c.want)) {
			t.Errorf("%s with %d misses: refused after the wait", c.status, c.misses)
		}
	}
	queued := Request{Status: StatusQueued, Misses: 3, Done: done}
	if queued.TooSoon(done) {
		t.Error("a queued request is never too soon: Enqueue keeps it")
	}
	if (Request{Status: StatusMissing, Misses: 1}).TooSoon(done) {
		t.Error("a request without a done time is never too soon")
	}
}

func TestMissesAfter(t *testing.T) {
	for _, c := range []struct {
		cur    int
		status string
		want   int
	}{
		{0, StatusMissing, 1},
		{4, StatusMissing, 5},
		{4, StatusDone, 0},
		{4, StatusFailed, 4},
	} {
		if got := MissesAfter(c.cur, c.status); got != c.want {
			t.Errorf("MissesAfter(%d, %s) = %d, want %d", c.cur, c.status, got, c.want)
		}
	}
}

// TestFinishCountsMisses checks that the SQL of Finish counts the misses as
// MissesAfter does.
func TestFinishCountsMisses(t *testing.T) {
	src, err := os.ReadFile("deckdb.go")
	if err != nil {
		t.Fatal(err)
	}
	want := "misses = CASE $2 WHEN 'missing' THEN misses + 1 WHEN 'done' THEN 0 ELSE misses END"
	if !bytes.Contains(src, []byte(want)) {
		t.Errorf("Finish does not set the misses as MissesAfter: want %q", want)
	}
}

// TestBuildCursor checks that a build claims every row when no writer has
// unpushed rows, and stops before the unpushed rows otherwise.
func TestBuildCursor(t *testing.T) {
	since := func(v int64) *int64 { return &v }
	for _, c := range []struct {
		max   int64
		since *int64
		want  int64
	}{
		{100, nil, 100},
		{100, since(90), 90},
		{100, since(100), 100},
		{0, since(0), 0},
	} {
		if got := buildCursor(c.max, c.since); got != c.want {
			t.Errorf("buildCursor(%d, %v) = %d, want %d", c.max, c.since, got, c.want)
		}
	}
}
