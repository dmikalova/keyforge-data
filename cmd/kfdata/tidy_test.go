package main

import (
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/raw"
	"github.com/dmikalova/keyforge-data/rawpush"
)

func TestLiveCrawlsGroupsByCrawl(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	got := liveCrawls([]rawpush.Object{
		{Rel: "pacer.json"},
		{Rel: "crawls/b/manifest.json", Updated: t0},
		{Rel: "crawls/a/manifest.json", Updated: t0},
		{Rel: "crawls/a/decks/00000.jsonl", Updated: t0.Add(time.Hour)},
		{Rel: "linked/cards/en/x/y.json"},
	})
	if len(got) != 2 || got[0].id != "a" || len(got[0].objects) != 2 ||
		!got[0].updated.Equal(t0.Add(time.Hour)) {
		t.Errorf("crawls = %+v", got)
	}
}

func TestPlaceCrawlAndCompareWithTheBucket(t *testing.T) {
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(store.Root, foldStage)
	body := []byte(`{"id":"live-1"}` + "\n")
	rel := "crawls/live-1/manifest.json"
	if err := os.MkdirAll(filepath.Join(stage, "crawls", "live-1"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, filepath.FromSlash(rel)), body, 0o640); err != nil {
		t.Fatal(err)
	}
	c := liveCrawl{id: "live-1", objects: []rawpush.Object{{
		Rel: rel, Size: int64(len(body)),
		CRC32C: crc32.Checksum(body, crc32.MakeTable(crc32.Castagnoli)),
	}}}
	if ok, err := sameAsBucket(store, c); err != nil || ok {
		t.Fatalf("before the move: ok=%v err=%v", ok, err)
	}
	if err := placeCrawl(store, stage, c); err != nil {
		t.Fatal(err)
	}
	if ok, err := sameAsBucket(store, c); err != nil || !ok {
		t.Fatalf("after the move: ok=%v err=%v", ok, err)
	}
	ids, err := store.Crawls()
	if err != nil || len(ids) != 1 || ids[0] != "live-1" {
		t.Errorf("crawls = %v, %v", ids, err)
	}
	if err := os.WriteFile(
		filepath.Join(store.Root, filepath.FromSlash(rel)),
		[]byte("x"),
		0o640,
	); err != nil {
		t.Fatal(err)
	}
	if ok, _ := sameAsBucket(store, c); ok {
		t.Error("a changed file is the same as the bucket")
	}
}

func TestUntilNext(t *testing.T) {
	now := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		at   string
		want time.Duration
	}{
		{"", 24 * time.Hour},
		{"04:00", 18 * time.Hour},
		{"12:30", 2*time.Hour + 30*time.Minute},
	} {
		got, err := untilNext(now, 24*time.Hour, c.at)
		if err != nil || got != c.want {
			t.Errorf("untilNext(%q) = %v, %v; want %v", c.at, got, err, c.want)
		}
	}
	if _, err := untilNext(now, time.Hour, "noon"); err == nil {
		t.Error("a bad time is accepted")
	}
}
