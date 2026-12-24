package distill

import (
	"testing"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/overrides"
)

// TestPackets checks that distillation sorts the packets by name and makes
// a problem of a packet card that no card has.
func TestPackets(t *testing.T) {
	r := &run{in: Input{Overrides: map[string]Override{
		overrides.PacketsFile: {Packets: []card.Packet{
			{Name: "Zed", Confidence: "none"},
			{Name: "Kaspara", Confidence: "high", MinScore: 1, Cards: []card.PacketCard{
				{Title: "Kaspara", Weight: 1},
				{Title: "Nobody", Weight: 0.5},
				{Trait: "bräkken", Min: 3, Weight: 0.5},
				{AnyOf: []string{"Kaspara", "Ghost"}, Min: 1, Weight: 0.5},
			}},
		}},
	}}}
	got := r.packets([]card.Card{{Title: "Kaspara"}})
	if len(got) != 2 || got[0].Name != "Kaspara" || got[1].Name != "Zed" {
		t.Fatalf("packets: %+v", got)
	}
	// The list feature is a problem only for its title that no card has.
	if len(r.problems) != 2 || r.problems[0].Kind != ProblemPacketCard ||
		r.problems[0].Title != "Nobody" || r.problems[0].Detail != "Kaspara" ||
		r.problems[1].Title != "Ghost" || r.problems[1].Detail != "Kaspara" {
		t.Errorf("problems: %+v", r.problems)
	}
	if (&run{}).packets(nil) != nil {
		t.Error("packets without the file: want nil")
	}
}
