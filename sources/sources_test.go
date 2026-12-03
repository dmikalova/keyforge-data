package sources

import "testing"

func TestCovers(t *testing.T) {
	cs, err := Covers()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	n := 0
	for _, c := range cs {
		for _, id := range c.Decks {
			if seen[id] {
				t.Errorf("deck %s is in two covers", id)
			}
			seen[id] = true
			n++
		}
	}
	// 3,062 cover decks on 2026-12-02. A new set adds decks.
	if n < 3000 {
		t.Errorf("cover decks = %d, want at least 3000", n)
	}
}
