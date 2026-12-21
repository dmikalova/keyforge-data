package derive

import (
	"maps"
	"slices"
	"testing"
)

func TestCardKeywords(t *testing.T) {
	cases := []struct {
		text string
		want map[string]int
	}{
		{"", map[string]int{}},
		{"Elusive.", map[string]int{"elusive": 0}},
		{"Elusive. Skirmish.", map[string]int{"elusive": 0, "skirmish": 0}},
		{"Taunt.\u000bPlay: Gain 1 Æmber.", map[string]int{"taunt": 0}},
		{"Assault 3. Hazardous 2.", map[string]int{"assault": 3, "hazardous": 2}},
		{
			"Skirmish. (When you use this creature to fight, it is dealt no damage in return.)\u000bReap: Draw a card.",
			map[string]int{"skirmish": 0},
		},
		{"Deploy, elusive.", map[string]int{"deploy": 0, "elusive": 0}},
		{"Splash-attack 3.", map[string]int{"splash-attack": 3}},
		{
			"Play: A friendly creature gains elusive for the remainder of the turn.",
			map[string]int{},
		},
		{"Alpha. Play: Steal 1 Æmber. Taunt.", map[string]int{"alpha": 0}},
		{"Assault X.", map[string]int{}},
		{"Entrench.\u000bReap: Gain 1 Æmber.", map[string]int{"entrench": 0}},
	}
	for _, c := range cases {
		if got := CardKeywords(c.text); !maps.Equal(got, c.want) {
			t.Errorf("CardKeywords(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

func TestEnhance(t *testing.T) {
	cases := []struct {
		text string
		want map[string]int
	}{
		{"Elusive.", nil},
		{"Enhance \uF360\uF360\uF361.", map[string]int{"aember": 2, "damage": 1}},
		{"Enhance \uF36F\uF560\uF36E.", map[string]int{"capture": 1, "draw": 1}},
		{"Enhance <A><R>.", map[string]int{"aember": 1, "draw": 1}},
		{"Enhance AAD.", map[string]int{"aember": 2, "damage": 1}},
		{"Enhance APT.", map[string]int{"aember": 1, "capture": 1}},
		{"Enhance \uF37A\uF37D.", map[string]int{"dis": 1, "logos": 1}},
		// Conrad Fisique (DM 034) and Ria Bevy Gress (DM 155): the +1 power icon.
		{"Enhance \uF360\uF392\uF392.", map[string]int{"aember": 1, "power": 2}},
		{"Enhance \uF392\uF392\uF392.", map[string]int{"power": 3}},
		{"Enhance \uF360.\u000bEnhance \uF361.", map[string]int{"aember": 1, "damage": 1}},
		{"Play: Enhance cards in your deck.", nil},
	}
	for _, c := range cases {
		if got := Enhance(c.text); !maps.Equal(got, c.want) {
			t.Errorf("Enhance(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

func TestCardAbilities(t *testing.T) {
	cases := []struct {
		text string
		want []string
	}{
		{"Play: Gain 1 Æmber.", []string{"play"}},
		{"Elusive.\u000bFight/Reap: Draw a card.", []string{"fight", "reap"}},
		{"Play/After Fight/After Reap: Steal 1.", []string{"play", "fight", "reap"}},
		{"Before Fight: Deal 2 damage.", []string{"beforefight"}},
		{"Taunt. Destroyed: Return it to hand.", []string{"destroyed"}},
		{"Leaves Play: Purge it.", []string{"leavesplay"}},
		{"This creature gains, “Fight/Reap: Draw a card.”", []string{"fight", "reap"}},
		{"Play: Draw a card.\nFate: Discard a card.", []string{"play", "fate"}},
		{"Each creature gains elusive.", nil},
	}
	for _, c := range cases {
		if got := CardAbilities(c.text); !slices.Equal(got, c.want) {
			t.Errorf("CardAbilities(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

func TestCounters(t *testing.T) {
	cases := []struct {
		text string
		want []string
	}{
		{"Action: Put a doom counter on a creature.", []string{"doom"}},
		{"Play: Put 3 hatch counters on Extrematode Infection.", []string{"hatch"}},
		{"Reap: Put an ignorance counter on an enemy creature.", []string{"ignorance"}},
		{
			"Put a Yea or a Nay counter on Election. If Election has 6 Yea counters",
			[]string{"nay", "yea"},
		},
		{"Move half the time counters (rounding up) to Synchronizer.", []string{"time"}},
		{"Give a creature two +1 power counters. Ward a creature.", nil},
		{"Remove each +1 power counter. If one or more counters are removed", nil},
		{"Also swap all Æmber, damage, counters, and upgrades.", nil},
	}
	for _, c := range cases {
		if got := Counters(c.text); !slices.Equal(got, c.want) {
			t.Errorf("Counters(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

func TestDisplay(t *testing.T) {
	for in, want := range map[string]string{
		"Play: Gain 1A.":                                                   "Play: Gain 1 Æmber.",
		"Reap: Deal 2 to a creature.":                                     "Reap: Deal 2 damage to a creature.",
		"Reap: Capture 1<A>.":                                              "Reap: Capture 1 Æmber.",
		"Deal 2D to a creature.":                                           "Deal 2 damage to a creature.",
		"Deal 3<D> to each enemy creature.\r":                              "Deal 3 damage to each enemy creature.",
		"If your opponent has more <A> than you":                           "If your opponent has more Æmber than you",
		"Enhance .":                                                      "Enhance Æmber damage.",
		"Taunt.\u000bReap: Gain 1A.":                                       "Taunt.\nReap: Gain 1 Æmber.",
		"Archive 2 cards. Ready A. Vinda.":                                 "Archive 2 cards. Ready A. Vinda.",
		"\uF566 After you raise the tide, ready it.":                       "{tide} After you raise the tide, ready it.",
		"Enhance \uF360\uF392\uF392.":                                      "Enhance Æmber power power.",
		"After a player forges a key, they lose all of their remaining A.": "After a player forges a key, they lose all of their remaining Æmber.",
		"Your A cannot be stolen.":                                         "Your Æmber cannot be stolen.",
		"The player loses half their A (rounding down).":                   "The player loses half their Æmber (rounding down).",
		"Draw 2 cards for each A lost.":                                    "Draw 2 cards for each Æmber lost.",
		"Destroy each creature with A on it.":                              "Destroy each creature with Æmber on it.",
		"If you have more A than your opponent":                            "If you have more Æmber than your opponent",
		"Action: A friendly creature captures 1A.":                         "Action: A friendly creature captures 1 Æmber.",
	} {
		if got := Display(in); got != want {
			t.Errorf("Display(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"“They said they’d bring it right back.” <softreturn>—Squire<nonbreak>Alys": "“They said they’d bring it right back.”\n—Squire\u00a0Alys",
		"Play: Return 2\u202fenemy creatures.\r\n":                                  "Play: Return 2 enemy creatures.",
		// Master Vault ends some texts with zero-width characters, so the
		// same text of two printings compared as different.
		"each enemy creature.\ufeff\ufeff": "each enemy creature.",
		"Fight/\u200bReap:":                "Fight/Reap:",
		"non\u2011Star Alliance":           "non-Star Alliance",
		"Gain 1<nonbreak><A>.":             "Gain 1\u00a0<A>.",
	} {
		if got := Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
	if got := Display("Gain 1<nonbreak><A>."); got != "Gain 1 Æmber." {
		t.Errorf("Display with a non-breaking space = %q", got)
	}
}

func TestFlavor(t *testing.T) {
	want := "“Remember me.”\n—Squire Duma"
	for _, in := range []string{
		"“Remember me.” - Squire Duma",
		"“Remember me.” – Squire Duma",
		"“Remember me.” –Squire Duma",
		"“Remember me.”—Squire Duma",
		"“Remember me.” <softreturn>—Squire Duma",
	} {
		if got := Flavor(in); got != want {
			t.Errorf("Flavor(%q) = %q, want %q", in, got, want)
		}
	}
	// Master Vault sometimes types a closing mark at the start of a quote
	// and an opening mark at its end.
	for in, want := range map[string]string{
		"”Loudness: 8/10.” – Thom":          "“Loudness: 8/10.”\n—Thom",
		"“It worked!“\n”What do you mean?”": "“It worked!”\n“What do you mean?”",
		"“Frane, hand me the—“":             "“Frane, hand me the—”",
		"(”Quiet.”)":                        "(“Quiet.”)",
		"—Quixo the\u00a0”Adventurer”":      "—Quixo the\u00a0“Adventurer”",
		"Term for “avalanche.”":             "Term for “avalanche.”",
		"“A ‘test’ of ”will” and wit.”":     "“A ‘test’ of “will” and wit.”",
	} {
		if got := Flavor(in); got != want {
			t.Errorf("Flavor(%q) = %q, want %q", in, got, want)
		}
	}
	if got := Flavor("A well-known fact."); got != "A well-known fact." {
		t.Errorf("Flavor changed a hyphen: %q", got)
	}
}

// TestEnhanceKeys checks the keys of the enhance field: the icons, the
// house group, and every house that Enhance can give.
func TestEnhanceKeys(t *testing.T) {
	keys := EnhanceKeys()
	for _, k := range []string{"aember", "discard", "power", EnhanceHouse, "brobnar", "staralliance"} {
		if !slices.Contains(keys, k) {
			t.Errorf("EnhanceKeys() = %v has no %q", keys, k)
		}
	}
	houses := EnhanceGroups()[EnhanceHouse]
	if len(houses) != 15 || slices.Contains(houses, "aember") || !slices.IsSorted(houses) {
		t.Errorf("house group = %v", houses)
	}
	if m := Enhance("Enhance ."); m["brobnar"] != 1 || m["dis"] != 1 {
		t.Errorf("house enhance = %v", m)
	}
}
