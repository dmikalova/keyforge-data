package rawpush

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsOpenShard(t *testing.T) {
	cases := map[string]bool{
		"raw/mv/crawls/decks/decks/00004.jsonl":     true,
		"raw/mv/crawls/decks/decks/00003.jsonl.zst": false,
		"raw/mv/crawls/decks/manifest.json":         false,
		"raw/mv/linked/cards/en/x/abc.json":         false,
		"raw/mv/linked/cards/en/x/abc.jsonl":        false,
	}
	for name, want := range cases {
		if got := isOpenShard(name); got != want {
			t.Errorf("isOpenShard(%q) = %v, want %v", name, got, want)
		}
	}
}

// TestHasCrawl checks that the stale delete sees only the crawls of the
// local store: another writer of the prefix keeps its open shards.
func TestHasCrawl(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "crawls", "mine", "decks"), 0o750); err != nil {
		t.Fatal(err)
	}
	p := &Pusher{Prefix: "raw/mv-live", Root: root}
	for name, want := range map[string]bool{
		"raw/mv-live/crawls/mine/decks/00000.jsonl":   true,
		"raw/mv-live/crawls/theirs/decks/00000.jsonl": false,
		"raw/mv-live/pacer.json":                      false,
	} {
		if got := p.hasCrawl(name); got != want {
			t.Errorf("hasCrawl(%q) = %v, want %v", name, got, want)
		}
	}
}
