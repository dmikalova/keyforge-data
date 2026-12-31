package main

import (
	"path/filepath"
	"testing"
	"time"
)

func TestRequestStatsCountPerDayAndSurviveARestart(t *testing.T) {
	root := t.TempDir()
	s := openRequestStats(root)
	now := time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	s.add(false)
	s.add(true) // a throttle saves at once
	now = now.Add(2 * time.Minute)
	s.add(false)

	days, err := readRequestStats(filepath.Join(root, requestsFile))
	if err != nil {
		t.Fatal(err)
	}
	if d := days["2026-12-31"]; d == nil || d.Requests != 2 || d.Throttles != 1 {
		t.Fatalf("2026-12-31 = %+v, want 2 requests and 1 throttle", d)
	}
	// The third answer is the next day, and a long time after the last save.
	if d := days["2027-01-01"]; d == nil || d.Requests != 1 {
		t.Fatalf("2027-01-01 = %+v, want 1 request", d)
	}
	again := openRequestStats(root)
	if again.days["2026-12-31"].Requests != 2 {
		t.Fatalf("a restart lost the counts: %+v", again.days)
	}
}
