package derive

import (
	"maps"
	"testing"
)

// TestGrantedKeywords checks the keywords that ability text gives a
// creature, with their numbers.
func TestGrantedKeywords(t *testing.T) {
	cases := []struct {
		text string
		want map[string]int
	}{
		{"While fighting, Nizak gains invulnerable.", map[string]int{"invulnerable": 0}},
		{
			"Each friendly creature gains elusive and skirmish.",
			map[string]int{"elusive": 0, "skirmish": 0},
		},
		{"It gets +2 power and gains taunt.", map[string]int{"taunt": 0}},
		{
			"This creature gains assault 2, hazardous 3, and splash-attack 1.",
			map[string]int{"assault": 2, "hazardous": 3, "splash-attack": 1},
		},
		{"Each creature in the battleline gain skirmish.", map[string]int{"skirmish": 0}},
		{
			"Each Witch creature gains skirmish, elusive, poison, and “Destroyed: …”",
			map[string]int{"skirmish": 0, "elusive": 0, "poison": 0},
		},
		// Losing or not gaining a keyword does not count.
		{"Each creature loses elusive, taunt, poison, and skirmish.", map[string]int{}},
		{"Each creature loses and cannot gain elusive, skirmish, and taunt.", map[string]int{}},
		{"While Zomok is attacking, ignore taunt, elusive, and invulnerable.", map[string]int{}},
		// Reminder text does not count.
		{
			"Taunt. (This creature’s neighbors cannot be attacked unless they gain taunt.)",
			map[string]int{},
		},
		// A keyword sentence is not a grant.
		{"Elusive. Assault 2.", map[string]int{}},
	}
	for _, c := range cases {
		if got := GrantedKeywords(c.text); !maps.Equal(got, c.want) {
			t.Errorf("GrantedKeywords(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}
