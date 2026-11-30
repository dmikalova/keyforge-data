package derive

import "testing"

// TestStripReminders checks that the keyword reminder texts go, and that
// other text in parentheses and a reminder with another number stay.
func TestStripReminders(t *testing.T) {
	cases := []struct{ in, want string }{
		{
			"Elusive. (The first time this creature is attacked each turn, no damage is dealt.)\nReap: Draw a card.",
			"Elusive.\nReap: Draw a card.",
		},
		{
			"Play: Exalt Eruption 3 times. (Place 3 Æmber from the common supply on this creature.)",
			"Play: Exalt Eruption 3 times.",
		},
		{
			"Play: Exalt Eruption 3 times. (Place 2 Æmber from the common supply on this creature.)",
			"Play: Exalt Eruption 3 times. (Place 2 Æmber from the common supply on this creature.)",
		},
		{
			"Play: Exalt a friendly creature. (Place 1 Æmber from the common supply on that creature.)",
			"Play: Exalt a friendly creature.",
		},
		{
			"Hazardous 3. (Before this creature is attacked, deal 3 damage to the attacking enemy.)",
			"Hazardous 3.",
		},
		{
			"Play: Capture 2 Æmber. (Move 2 Æmber from your opponent’s pool to this creature.)",
			"Play: Capture 2 Æmber.",
		},
		{
			"Play: Steal 1 Æmber. (Move 1 Æmber from your opponent’s pool to your pool.)",
			"Play: Steal 1 Æmber.",
		},
		{
			"Action: A friendly creature captures 1 Æmber for each friendly Shard. (Move 1 Æmber from your opponent’s pool to a friendly creature.)",
			"Action: A friendly creature captures 1 Æmber for each friendly Shard.",
		},
		{"Treachery. (This card enters play under your opponent's control.)", "Treachery."},
		{
			"Play: Gain 1 Æmber for each card (including this one).",
			"Play: Gain 1 Æmber for each card (including this one).",
		},
	}
	for _, c := range cases {
		if got := StripReminders(c.in); got != c.want {
			t.Errorf("StripReminders(%q) =\n%q, want\n%q", c.in, got, c.want)
		}
	}
}
