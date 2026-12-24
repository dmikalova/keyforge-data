package distill

import (
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/overrides"
)

// TestCommunity checks that the dataset has the Community cards of the
// overlay, by number, and that the cards change the dataset version.
func TestCommunity(t *testing.T) {
	in := []card.CommunityCard{
		{Number: "061-2", Name: "KeyForge Bingo"},
		{Number: "001", Name: "KeyForge"},
		{Number: "061-1", Name: "KeyForge Bingo"},
	}
	r := &run{in: Input{Overrides: map[string]Override{
		overrides.CommunityFile: {Community: in},
	}}}
	d := r.dataset(nil)
	var got []string
	for _, c := range d.Community {
		got = append(got, c.Number)
	}
	if want := []string{"001", "061-1", "061-2"}; !slices.Equal(got, want) {
		t.Errorf("community numbers = %v, want %v", got, want)
	}
	if in[0].Number != "061-2" {
		t.Error("community: the input order changed")
	}
	empty := (&run{}).dataset(nil)
	if empty.Community != nil {
		t.Errorf("community without the file = %v, want nil", empty.Community)
	}
	if empty.Version == d.Version {
		t.Error("the Community cards do not change the dataset version")
	}
}
