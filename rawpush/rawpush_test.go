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

// TestIsCreateOnly checks the paths that a push uploads with a "does not
// exist" precondition instead of a listing.
func TestIsCreateOnly(t *testing.T) {
	p := &Pusher{Prefix: "raw/mv-live", CreateOnly: "linked/"}
	for rel, want := range map[string]bool{
		"linked/cards/en/x/abc.json":  true,
		"crawls/a/decks/00000.jsonl":  false,
		"pacer.json":                  false,
		"linkedish/cards/en/abc.json": false,
	} {
		if got := p.isCreateOnly(rel); got != want {
			t.Errorf("isCreateOnly(%q) = %v, want %v", rel, got, want)
		}
	}
	if got := p.rel("raw/mv-live/linked/x.json"); got != "linked/x.json" {
		t.Errorf("rel = %q", got)
	}
	if (&Pusher{}).isCreateOnly("linked/x.json") {
		t.Error("a pusher without CreateOnly has create-only paths")
	}
}
