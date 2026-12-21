package packets

import (
	"slices"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
)

// reviewDetection is a detection of three decks with 0, 2 and 3 packets.
// Bob has 2 cards of P, so P is possible, and 1 normal card of S, so S is
// not.
func reviewDetection() *Detection {
	model := func(titles ...string) card.Packet {
		var p card.Packet
		for _, t := range titles {
			p.Cards = append(p.Cards, card.PacketCard{Title: t, Weight: 0.25})
		}
		return p
	}
	return &Detection{
		Rules:  &Rules{Packets: []*RulePacket{{Name: "P"}, {Name: "Q"}, {Name: "R"}, {Name: "S"}}},
		Models: []card.Packet{model("p1", "p2"), model("q1"), model("r1"), model("s1")},
		Decks: []Deck{
			{
				ID: "id-b", Name: `Bob "Big" B`, Houses: []string{"dis", "mars"},
				Cards: []Copy{{Title: "p1"}, {Title: "p2"}, {Title: "s1"}},
			},
			{ID: "id-a", Name: "Ann", Houses: []string{"logos"}},
			{ID: "id-c", Name: "Cid", Houses: []string{"sanctum"}},
		},
		Scores: [][]float64{
			{0.5, 0, 0, 0.5},
			{1.5, 1, 0, 0},
			{2, 1.5, 1, 0},
		},
		Assigned: [][]int{nil, {0, 1}, {0, 1, 2}},
	}
}

// TestReviewCounts checks that the counts leave out 2.
func TestReviewCounts(t *testing.T) {
	if got := reviewDetection().ReviewCounts(); !slices.Equal(got, []int{0, 3}) {
		t.Errorf("counts = %v, want [0 3]", got)
	}
}

// TestWriteReviewTSV checks the link formula, the quote escape and the
// packet columns.
func TestWriteReviewTSV(t *testing.T) {
	var b strings.Builder
	if err := reviewDetection().WriteReviewTSV(&b, 0); err != nil {
		t.Fatal(err)
	}
	want := "Notes\tDeck\tHouses\tConfident\tPossible\n" +
		"\t=HYPERLINK" + `("https://decks.keyforge.cards/d/id-b","Bob ""Big"" B")` +
		"\tdis, mars\t\tP (0.50)\n"
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
	b.Reset()
	if err := reviewDetection().WriteReviewTSV(&b, 3); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "\tP (2.00); Q (1.50); R (1.00)\t\n") {
		t.Errorf("3 packets:\n%s", b.String())
	}
}

// TestWritePacketsTSV checks the order of the packets, the test columns
// and the card lists with their sources.
func TestWritePacketsTSV(t *testing.T) {
	x := &Detection{
		Rules: &Rules{
			Packets: []*RulePacket{
				{Name: "Z", Titular: true, Rows: []RuleRow{{Card: "Y", Role: RoleCore}}},
				{Name: "A", Description: "Text.", PoolMin: 1, Rows: []RuleRow{
					{Card: "Keyfrog", Role: RoleAnchor},
					{Card: "X", Role: RolePool},
					{Card: "Miasma", Role: RoleIgnore},
				}},
			},
			Sources: map[string]CardSource{
				"Keyfrog": {Source: SourcePacket},
				"X":       {Source: SourcePool},
			},
		},
		Decks: []Deck{
			{ID: "1", Cards: []Copy{{Title: "Keyfrog"}, {Title: "X"}}},
			{ID: "2", Cards: []Copy{{Title: "Keyfrog"}, {Title: "Y"}}},
		},
		Assigned: [][]int{{1}, {1, 0}},
	}
	e := Eval{Packets: map[string]*PacketEval{"A": {Confirmed: 2, Found: 1, Missed: []string{"3"}}}}
	var b strings.Builder
	if err := x.WritePacketsTSV(&b, e); err != nil {
		t.Fatal(err)
	}
	want := "Notes\tPacket\tDescription\tConfidence\tTitular\tPool min\tDecks\tConfirmed\tMissed\t" +
		"Extra\tAnchors\tCore\tPool\tWeak\tMember\tIgnore\n" +
		"\tA\tText.\thigh\t\t1\t2\t2\t1\t0\tKeyfrog (2, packet)\t\tX (1, pool)\t\t\tMiasma (0)\n" +
		"\tZ\t\tlow\tyes\t0\t1\t0\t0\t0\t\tY (1)\t\t\t\t\n"
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}

// TestTypical checks the nearest-rank 25th percentile of the scores of the
// decks with a packet, and 0 for a packet without decks.
func TestTypical(t *testing.T) {
	x := &Detection{
		Scores:   [][]float64{{0.75, 0}, {1.5, 0}, {2, 0}, {3, 0}, {9, 0}},
		Assigned: [][]int{{0}, {0}, {0}, {0}, nil},
	}
	if got := x.typical(0); got != 0.75 {
		t.Errorf("typical(0) = %v, want 0.75", got)
	}
	if got := x.typical(1); got != 0 {
		t.Errorf("typical(1) = %v, want 0", got)
	}
}
