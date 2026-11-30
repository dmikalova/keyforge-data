package rawpush

import "testing"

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
