package packets

import (
	"math"
	"slices"
	"strings"
	"testing"
)

// reviewResult is a result of three decks with 0, 2 and 3 confident
// packets.
func reviewResult() *Result {
	none := math.Inf(-1)
	return &Result{
		m: &matrix{decks: []Deck{
			{ID: "id-b", Name: `Bob "Big" B`, Houses: []string{"dis", "mars"}},
			{ID: "id-a", Name: "Ann", Houses: []string{"logos"}},
			{ID: "id-c", Name: "Cid", Houses: []string{"sanctum"}},
		}},
		opts:    DefaultOptions(),
		Packets: []*Packet{{Name: "P"}, {Name: "Q"}, {Name: "R"}},
		Post: [][]float64{
			{1.0, none, none},
			{9, 8, none},
			{9, 8, 7},
		},
	}
}

// TestReviewCounts checks that the counts leave out 2.
func TestReviewCounts(t *testing.T) {
	if got := reviewResult().ReviewCounts(); !slices.Equal(got, []int{0, 3}) {
		t.Errorf("counts = %v, want [0 3]", got)
	}
}

// TestWriteReviewTSV checks the link formula, the quote escape and the
// packet columns.
func TestWriteReviewTSV(t *testing.T) {
	var b strings.Builder
	if err := reviewResult().WriteReviewTSV(&b, 0); err != nil {
		t.Fatal(err)
	}
	want := "Notes\tDeck\tHouses\tConfident\tPossible\n" +
		"\t=HYPERLINK" + `("https://decks.keyforge.cards/d/id-b","Bob ""Big"" B")` +
		"\tdis, mars\t\tP (1.0)\n"
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
	b.Reset()
	if err := reviewResult().WriteReviewTSV(&b, 3); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "\tP (9.0); Q (8.0); R (7.0)\t\n") {
		t.Errorf("3 packets:\n%s", b.String())
	}
}

// TestWritePacketsTSV checks the order of the packets and the card lists.
func TestWritePacketsTSV(t *testing.T) {
	r := reviewResult()
	r.Packets = []*Packet{
		{Name: "Z", Confidence: "low", Decks: []int{0}},
		{
			Name: "A", Description: "Text.", Confidence: "high", Decks: []int{0, 1},
			Seeds: []int{1}, Anchors: []CardStat{{Card: "Keyfrog", In: 2}},
			Optional: []CardStat{{Card: "X", In: 1}, {Card: "Y", In: 1}},
		},
	}
	var b strings.Builder
	if err := r.WritePacketsTSV(&b); err != nil {
		t.Fatal(err)
	}
	want := "Notes\tPacket\tDescription\tConfidence\tDecks\tConfirmed\tAnchors\tCore\tOptional\n" +
		"\tA\tText.\thigh\t2\t1\tKeyfrog (2)\t\tX (1); Y (1)\n" +
		"\tZ\t\tlow\t1\t0\t\t\t\n"
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}
