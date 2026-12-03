package sources

import "testing"

func TestCoverDecks(t *testing.T) {
	ids, err := CoverDecks()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			t.Errorf("deck %s is in two covers", id)
		}
		seen[id] = true
	}
	// 3,062 cover decks on 2026-12-02. A new set adds decks.
	if len(ids) < 3000 {
		t.Errorf("cover decks = %d, want at least 3000", len(ids))
	}
}
