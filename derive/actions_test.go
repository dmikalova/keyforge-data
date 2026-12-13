package derive

import (
	"slices"
	"testing"
)

// TestKeywordActions checks the keyword actions and the haunted condition
// that the ability text uses.
func TestKeywordActions(t *testing.T) {
	cases := []struct {
		text string
		want []string
	}{
		{"Play: Capture 2 Æmber.", []string{"capture"}},
		{"Reap: A friendly creature captures 1 Æmber.", []string{"capture"}},
		{"Play: Steal 1<A>. Heal 3 damage from a creature.", []string{"heal", "steal"}},
		{"Play: Exalt a friendly creature.", []string{"exalt"}},
		{"Play: Graft an action card from your hand onto Infomancer.", []string{"graft"}},
		{"Play: If you are haunted, draw a card.", []string{"haunted"}},
		{
			"After Fight: If you are overwhelmed, destroy an enemy creature.",
			[]string{"overwhelmed"},
		},
		// A reminder in parentheses is not ability text.
		{"Elusive. (Move 1 Æmber from your opponent’s pool to your pool.)", nil},
		{"Elusive.\u000bReap: Gain 1 Æmber.", nil},
		// "Healthy" is not heal, and "captured" is the captured Æmber.
		{"Each creature with captured Æmber gets +1 power. Healthy creatures", nil},
	}
	for _, c := range cases {
		if got := KeywordActions(c.text); !slices.Equal(got, c.want) {
			t.Errorf("KeywordActions(%q) = %v, want %v", c.text, got, c.want)
		}
	}
	names := KeywordNames()
	for _, k := range []string{"alpha", "capture", "exalt", "graft", "haunted", "heal", "steal", "versatile", "entrench", "overwhelmed"} {
		if !slices.Contains(names, k) {
			t.Errorf("KeywordNames() = %v has no %q", names, k)
		}
	}
	// A keyword action is not a keyword sentence.
	if got := CardKeywords("Steal. Taunt."); len(got) != 0 {
		t.Errorf("CardKeywords(%q) = %v", "Steal. Taunt.", got)
	}
}
