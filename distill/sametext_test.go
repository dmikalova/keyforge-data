package distill

import (
	"testing"

	"github.com/dmikalova/keyforge-data/card"
)

// TestSameText checks the card texts that count as one text, so that the
// printing is not a changed printing.
func TestSameText(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"Reap: Gain 1 Æmber.", "Reap: Gain 1 Æmber.", true},
		{"Reap: Gain 1 Æmber.", "Reap: Gain 1\nÆmber.", true},
		{"Reap: Gain 1 Æmber.", "After Reap: Gain 1 Æmber.", true},
		{"Fight: Draw a card.", "After Fight: Draw a card.", true},
		{"Play/Fight/Reap: Steal 1 Æmber.", "Play/After Fight/After Reap: Steal 1 Æmber.", true},
		{"Elusive.\nFight: Draw a card.", "Elusive. After Fight: Draw a card.", true},
		{"Reap: Gain 1 Æmber.", "Reap: Gain 2 Æmber.", false},
		{"Before Fight: Draw a card.", "Fight: Draw a card.", false},
		// A printing that adds or drops keyword reminder text is the same text.
		{
			"Elusive.\nReap: Draw a card.",
			"Elusive. (The first time this creature is attacked each turn, no damage is dealt.)\nReap: Draw a card.",
			true,
		},
		{
			"Play: Exalt Eruption 2 times.",
			"Play: Exalt Eruption 2 times. (Place 2 Æmber from the common supply on this creature.)",
			true,
		},
		// Other text in parentheses is rules text.
		{
			"Play: Gain 1 Æmber for each card (including this one).",
			"Play: Gain 1 Æmber for each card.",
			false,
		},
		{
			"Play: Gain 1 Æmber for each card (rounding down).",
			"Play: Gain 1 Æmber for each card (rounding up).",
			false,
		},
	}
	for _, c := range cases {
		if got := sameText(c.a, c.b); got != c.want {
			t.Errorf("sameText(%q, %q) = %t, want %t", c.a, c.b, got, c.want)
		}
	}
}

// TestDatasetPrintingText checks which printing texts the dataset keeps: a
// changed text as Text, a reworded text as Wording, and no copy of the same
// text.
func TestDatasetPrintingText(t *testing.T) {
	newest := "Play/After Fight/After Reap: Use a friendly Star Alliance card."
	c := &card.Card{ID: "exchange-officer", Text: newest, Printings: []card.Printing{
		{
			Set:    "mass-mutation",
			Number: "341",
			Text:   "Play/Fight/Reap: Use a friendly Star Alliance card.",
		},
		{Set: "menagerie", Number: "599", Text: newest},
		{
			Set:    "grim-reminders",
			Number: "224",
			Text:   "Play/After Fight/After Reap:\nUse a friendly Star Alliance card.",
		},
		{
			Set:    "vault-masters-2023",
			Number: "282",
			Text:   "Play: Use a friendly Star Alliance card.",
		},
	}}
	d := (&run{}).dataset(map[string]*card.Card{c.ID: c})
	got := d.Cards[0].Printings
	want := []struct{ text, wording string }{
		{"", "Play/Fight/Reap: Use a friendly Star Alliance card."},
		{"", ""},
		{"", ""},
		{"Play: Use a friendly Star Alliance card.", ""},
	}
	for i, w := range want {
		if got[i].Text != w.text || got[i].Wording != w.wording {
			t.Errorf("printing %s: text %q wording %q, want %q and %q",
				got[i].Set, got[i].Text, got[i].Wording, w.text, w.wording)
		}
	}
	if s := d.Cards[0].PrintedText(&got[0]); s != want[0].wording {
		t.Errorf("PrintedText = %q, want the Mass Mutation wording", s)
	}
	if s := d.Cards[0].PrintedText(&got[1]); s != newest {
		t.Errorf("PrintedText = %q, want the card text", s)
	}
}
