package packets

import (
	"strings"
	"testing"
)

// TestWriteReviewMarkdown checks the heading link, the packet lines and
// the deck list image of a deck.
func TestWriteReviewMarkdown(t *testing.T) {
	var b strings.Builder
	if err := reviewDetection().WriteReviewMarkdown(&b, 0); err != nil {
		t.Fatal(err)
	}
	want := "# Decks with 0 packets\n\n1 decks.\n" +
		"\n## [Bob \"Big\" B](https://decks.keyforge.cards/d/id-b)\n\n" +
		"- **Houses:** dis, mars\n- **Packets:** \n- **Possible:** P (0.50)\n" +
		"\n[![Bob \"Big\" B](https://decks.keyforge.cards/d/id-b/decklist.jpg)]" +
		"(https://decks.keyforge.cards/d/id-b)\n"
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
	b.Reset()
	if err := reviewDetection().WriteReviewMarkdown(&b, 3); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "- **Possible:** none\n") {
		t.Errorf("no possible packet:\n%s", b.String())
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
