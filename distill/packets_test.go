package distill

import (
	"testing"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/overlay"
)

// TestPackets checks that distillation sorts the packets by name and makes
// a problem of a packet card that no card has.
func TestPackets(t *testing.T) {
	r := &run{in: Input{Overrides: map[string]Override{
		overlay.PacketsFile: {Packets: []card.Packet{
			{Name: "Zed", Confidence: "none"},
			{Name: "Kaspara", Confidence: "high", Cards: []card.PacketCard{
				{Title: "Kaspara", Signature: true, In: 0.99, Out: 0.001},
				{Title: "Nobody", In: 0.5, Out: 0.01},
				{Trait: "bräkken", Min: 3, In: 0.9, Out: 0.01},
				{AnyOf: []string{"Kaspara", "Ghost"}, Min: 1, In: 0.8, Out: 0.001},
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
