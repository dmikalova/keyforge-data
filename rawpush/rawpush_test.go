package rawpush

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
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

// TestIsStoreFile checks that a push copies the records, manifests and
// shards, and not the Go files, backups or the push state of a store root.
func TestIsStoreFile(t *testing.T) {
	for rel, want := range map[string]bool{
		"linked/cards/en/x/abc.json":     true,
		"crawls/a/decks/00000.jsonl":     true,
		"crawls/a/decks/00001.jsonl.zst": true,
		"pacer.json":                     true,
		"store.go":                       false,
		"pacer.json.bak-20261211":        false,
		"crawls/a/decks/00000.jsonl.tmp": false,
		StateFile:                        false,
		"crawls/a/.hidden.json":          false,
	} {
		if got := isStoreFile(rel); got != want {
			t.Errorf("isStoreFile(%q) = %v, want %v", rel, got, want)
		}
	}
}

// TestState checks that a push uses a new state of its own destination
// instead of a listing, and lists again for an old or a foreign state.
func TestState(t *testing.T) {
	root := t.TempDir()
	p := &Pusher{Prefix: "raw/mv", Root: root, State: filepath.Join(root, StateFile)}
	objs := map[string]remote{"raw/mv/pacer.json": {size: 3, crc32c: 7}}
	if err := p.saveState(objs, time.Now()); err != nil {
		t.Fatal(err)
	}
	got, _, err := p.objects(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got["raw/mv/pacer.json"] != objs["raw/mv/pacer.json"] || len(got) != 1 {
		t.Errorf("objects = %v, want the state", got)
	}

	if err := p.saveState(objs, time.Now().Add(-stateMaxAge-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if st, ok := p.loadState(); !ok || time.Since(st.ListedAt) < stateMaxAge {
		t.Errorf("old state = %v, %v", st.ListedAt, ok)
	}

	other := &Pusher{Prefix: "raw/mv-live", Root: root, State: p.State}
	if _, ok := other.loadState(); ok {
		t.Error("a pusher of another prefix used the state")
	}
	if _, ok := (&Pusher{Prefix: "raw/mv"}).loadState(); ok {
		t.Error("a pusher without State loaded a state")
	}
}

func TestIsStale(t *testing.T) {
	cases := map[string]bool{
		"crawls/decks/decks/00004.jsonl":         true,
		"crawls/decks/decks/00003.jsonl.zst":     false,
		"crawls/decks/feed-order.jsonl":          true,
		"crawls/slices/order/2026-12-31.jsonl":   true,
		"crawls/slices/places.jsonl":             false,
		"crawls/slices/manifest.json":            false,
		"linked/cards/en/x/order/abc.jsonl":      false,
		"crawls/decks/decks/x/feed-order.jsonl":  false,
		"crawls/decks/order/2026-12-31.json.bak": false,
	}
	for rel, want := range cases {
		if got := isStale(rel); got != want {
			t.Errorf("isStale(%q) = %v, want %v", rel, got, want)
		}
	}
}

func TestIsStoreFileSkipsADotDirectory(t *testing.T) {
	if isStoreFile(".fold/crawls/x/manifest.json") || !isStoreFile("crawls/x/manifest.json") {
		t.Error("a dot directory is not part of the store")
	}
}
