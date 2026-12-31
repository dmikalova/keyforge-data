package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/dmikalova/keyforge-data/deckindex"
)

func TestApplyDates(t *testing.T) {
	var buf bytes.Buffer
	zw, err := zstd.NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(zw, "#id\testimate\tbound\trule\tmodel\n"+
		"aaaaaaaa-0000-0000-0000-000000000001\t1560587400\t3600\tdok\t1\n"+
		"aaaaaaaa-0000-0000-0000-0000000000ff\t1560587400\t0\tfetch\t1\n")
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "deck-dates.tsv.zst")
	if err := os.WriteFile(file, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	b := deckindex.NewBuilder(nil, nil, nil)
	b.Add(
		deckindex.Deck{
			ID:      "aaaaaaaa-0000-0000-0000-000000000001",
			Fetched: time.Unix(1700000000, 0),
		},
	)
	b.Add(
		deckindex.Deck{
			ID:      "aaaaaaaa-0000-0000-0000-000000000002",
			Fetched: time.Unix(1700000000, 0),
		},
	)
	// A file that is not there changes nothing, and an empty name is off.
	for _, src := range []string{"", filepath.Join(t.TempDir(), "none.zst")} {
		if err := applyDates(context.Background(), log, b, src); err != nil {
			t.Fatalf("applyDates(%q): %v", src, err)
		}
	}
	if err := applyDates(context.Background(), log, b, file); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"rows=2", "decks=1", "without=1", "no deck-dates file"} {
		if !bytes.Contains(logs.Bytes(), []byte(want)) {
			t.Errorf("log lacks %q: %s", want, logs.String())
		}
	}
}
