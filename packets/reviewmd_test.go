package packets

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
)

// TestWriteReviewMarkdown checks the heading link, the packet lines and
// the deck list image of a deck.
func TestWriteReviewMarkdown(t *testing.T) {
	var b strings.Builder
	if err := reviewDetection().WriteReviewMarkdown(&b, 0); err != nil {
		t.Fatal(err)
	}
	got := b.String()
	key := ""
	if i := strings.Index(got, "?v="); i >= 0 && len(got) >= i+13 {
		key = got[i+3 : i+13]
	}
	want := "# Decks with 0 packet candidates\n\n1 decks.\n" +
		"\n## [Bob \"Big\" B](https://decks.keyforge.cards/d/id-b)\n\n" +
		"- **Houses:** dis, mars\n- **Candidates:** \n- **Packets:** \n- **Possible:** P (0.50)\n" +
		"\n[![Bob \"Big\" B](https://decks.keyforge.cards/d/id-b/decklist.jpg?v=" + key + ")]" +
		"(https://decks.keyforge.cards/d/id-b)\n"
	if got != want || !isHex(key) {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	b.Reset()
	if err := reviewDetection().WriteReviewMarkdown(&b, 3); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "- **Possible:** none\n") {
		t.Errorf("no possible packet:\n%s", b.String())
	}
}

// TestPacketListRequired checks that a packet with a Sure card in the deck
// is marked required, and a packet without one is not.
func TestPacketListRequired(t *testing.T) {
	x := reviewDetection()
	x.Models[1].Cards = []card.PacketCard{{Title: "q1", Weight: 1, Sure: true}}
	x.Decks[1].Cards = []Copy{{Title: "q1"}}
	want := "P (1.50); Q (1.00, **required**)"
	if got := x.packetList(1, x.Assigned[1]); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestPacketListMarks checks the dropped mark of a candidate that the deck
// does not get and the guess mark of a packet that is not a candidate.
func TestPacketListMarks(t *testing.T) {
	x := reviewDetection()
	x.Candidates = [][]int{nil, {0, 1, 2}, {0}}
	x.Assigned = [][]int{nil, {0, 1}, {0, 1}}
	if got, want := x.packetList(
		1,
		x.Candidates[1],
	), "P (1.50); Q (1.00); R (0.00, **dropped**)"; got != want {
		t.Errorf("dropped: got %q, want %q", got, want)
	}
	if got, want := x.packetList(2, x.Assigned[2]), "P (2.00); Q (1.50, **guess**)"; got != want {
		t.Errorf("guess: got %q, want %q", got, want)
	}
}

// TestWriteTestMarkdown checks that only the decks with a missed or an
// extra packet are on the page, with their confirmed packets.
func TestWriteTestMarkdown(t *testing.T) {
	e := Eval{Packets: map[string]*PacketEval{
		"P": {Extra: []string{"id-a"}},
		"S": {Missed: []string{"id-a"}},
	}}
	seeds := []Seed{{Packet: "Q", Deck: "id-a"}, {Packet: "S", Deck: "id-a"}}
	var b strings.Builder
	if err := reviewDetection().WriteTestMarkdown(&b, e, seeds); err != nil {
		t.Fatal(err)
	}
	got := b.String()
	for _, want := range []string{
		"1 decks.\n",
		"## [Ann](https://decks.keyforge.cards/d/id-a)\n\n" +
			"- **Confirmed:** Q; S\n- **Missed:** S\n- **Extra:** P\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "id-b") || strings.Contains(got, "id-c") {
		t.Errorf("a deck without a difference is on the page:\n%s", got)
	}
}

// TestMdText checks the escape of the link text.
func TestMdText(t *testing.T) {
	if got := mdText(`a [b] \c`); got != `a \[b\] \\c` {
		t.Errorf("mdText = %q", got)
	}
}

// TestWriteKeyed checks that the cache key of the deck list images is the
// same for the same page and changes with the page.
func TestWriteKeyed(t *testing.T) {
	keyed := func(page string) string {
		var b strings.Builder
		if err := writeKeyed(&b, page); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	a, a2, c := keyed("x "+keyMark), keyed("x "+keyMark), keyed("y "+keyMark)
	if strings.Contains(a, keyMark) || len(a) != len("x ")+10 {
		t.Errorf("the key mark is not replaced: %q", a)
	}
	if a != a2 {
		t.Errorf("the same page has 2 keys: %q, %q", a, a2)
	}
	if a[2:] == c[2:] {
		t.Errorf("2 pages have the same key: %q", a)
	}
}

// isHex reports whether s is 10 lowercase hexadecimal digits.
func isHex(s string) bool {
	_, err := hex.DecodeString(s)
	return err == nil && len(s) == 10 && strings.ToLower(s) == s
}
