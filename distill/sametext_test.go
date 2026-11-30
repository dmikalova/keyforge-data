package distill

import "testing"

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
	}
	for _, c := range cases {
		if got := sameText(c.a, c.b); got != c.want {
			t.Errorf("sameText(%q, %q) = %t, want %t", c.a, c.b, got, c.want)
		}
	}
}
