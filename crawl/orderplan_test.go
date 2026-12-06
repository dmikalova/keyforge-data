package crawl

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestFragments(t *testing.T) {
	got := slices.Sorted(maps.Keys(fragments("Ab Cdef-G")))
	want := []string{"cde", "cdef", "def"}
	if !slices.Equal(got, want) {
		t.Errorf("fragments = %v, want %v", got, want)
	}
}

// TestPlanFragmentsCoversOpenDecks checks that the plan gives a place to
// each deck without one, with slices that are not larger than the limit,
// and leaves out a deck whose name has no fragment.
func TestPlanFragmentsCoversOpenDecks(t *testing.T) {
	words := []string{"lamp", "river", "stone", "ember", "quill", "frost", "gale", "moth"}
	var decks []OrderDeck
	for i := range 200 {
		name := words[i%len(words)] + " " + words[(i/len(words))%len(words)] + strconv.Itoa(i)
		decks = append(decks, OrderDeck{ID: fmt.Sprintf("d%03d", i), Name: name, Placed: i%3 == 0})
	}
	decks = append(decks, OrderDeck{ID: "nofrag", Name: "A1 B2"})
	const limit = 60
	frags, left := PlanFragments(decks, limit)
	if !slices.Equal(left, []string{"nofrag"}) {
		t.Errorf("left = %v, want [nofrag]", left)
	}
	covered := map[string]bool{}
	for _, f := range frags {
		n := 0
		for _, d := range decks {
			if strings.Contains(strings.ToLower(d.Name), f.Search) {
				n++
				covered[d.ID] = true
			}
		}
		if n != f.Count || n > limit {
			t.Errorf("fragment %q: count %d, matches %d, limit %d", f.Search, f.Count, n, limit)
		}
	}
	for _, d := range decks {
		if !d.Placed && d.ID != "nofrag" && !covered[d.ID] {
			t.Errorf("deck %s (%s) has no fragment", d.ID, d.Name)
		}
	}
	again, _ := PlanFragments(decks, limit)
	if !slices.Equal(frags, again) {
		t.Error("the plan is not the same for the same decks")
	}
}

func TestPlanFragmentsNothingOpen(t *testing.T) {
	frags, left := PlanFragments([]OrderDeck{{ID: "a", Name: "lamp", Placed: true}}, 10)
	if frags != nil || left != nil {
		t.Errorf("plan = %v, %v, want nothing", frags, left)
	}
}
