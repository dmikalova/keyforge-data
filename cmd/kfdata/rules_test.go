package main

import (
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/distill"
	"github.com/dmikalova/keyforge-data/overrides"
)

func TestRuleLabel(t *testing.T) {
	cases := []struct {
		r    sheetRule
		want string
	}{
		{
			sheetRule{
				kind:  "always",
				pages: []string{"A"},
				note:  "this card always appears in a deck with:",
			},
			"Always with",
		},
		{
			sheetRule{
				kind:  "always",
				pages: []string{"A"},
				note:  "this card always appears in a deck with at least 2 copies of:",
			},
			"Always with",
		},
		{sheetRule{kind: "sometimes", pages: []string{"A"}}, "Sometimes with"},
		{
			sheetRule{kind: "fixed", note: "this card always appears in a deck with:"},
			"Always together",
		},
		{
			sheetRule{
				kind:  "fixed",
				pages: []string{"A"},
				note:  "this card always appears in a deck with one of the gigantic creatures:",
			},
			"Always with one of",
		},
		{
			sheetRule{
				kind: "others",
				note: "this card always appears in a deck with at least two other Sins:",
			},
			"Always with others",
		},
		{
			sheetRule{
				kind: "others",
				note: "this card always appears in a deck with at least one other Shard:",
			},
			"Always with another",
		},
		{
			sheetRule{kind: "variant", note: `Other "Dæmo-" variants of this card are:`},
			"Dæmo variants",
		},
		{
			sheetRule{kind: "variant", note: `Other "-Fiend" variants of this card are:`},
			"Fiend variants",
		},
		{sheetRule{kind: "variant", note: "Other variants of this card are:"}, "Variants"},
	}
	for _, c := range cases {
		if got := ruleLabel(c.r); got != c.want {
			t.Errorf("ruleLabel(%+v) = %q, want %q", c.r, got, c.want)
		}
	}
}

func TestImportRules(t *testing.T) {
	tsv := "meta\ttitle\t\t\n" +
		"Pages\tType\tCards\tText\n" +
		"•Faygin•\talways\t•Urchin•\tthis card always appears in a deck with at least 2 copies of:\n" +
		"•Theory or Conjecture•\tsometimes\t•Prof. Garwynne•Prof. Garwynne (Evil Twin)•\tthis card sometimes appears:\n" +
		"\tfixed\t•Scylla•Charybdis•\tthis card always appears in a deck with:\n" +
		"•Angry Mob•\tcopies\t\tThere are always at least 2 copies of this card in a deck.\n"
	rows, err := readSheet(strings.NewReader(tsv))
	if err != nil {
		t.Fatal(err)
	}
	cards := []card.Card{
		{
			Title: "Faygin",
		},
		{Title: "Urchin"},
		{Title: "Theory or Conjecture"},
		{Title: "Prof. Garwynne"},
		{Title: "Scylla"},
	}
	rules, missing := importRules(rows, cards)
	if len(rules) != 2 {
		t.Fatalf("rules = %+v, want 2 (the group with one known card is dropped)", rules)
	}
	if got := rules[1].With; len(got) != 2 || got[1] != "Prof. Garwynne (Evil Twin)" {
		t.Errorf("sometimes with = %q", got)
	}
	if len(missing) != 1 || missing[0] != "Charybdis" {
		t.Errorf("missing = %q, want Charybdis", missing)
	}
}

func TestMegaPair(t *testing.T) {
	for _, c := range []struct {
		titles []string
		want   bool
	}{
		{[]string{"Alaka", "Mega Alaka"}, true},
		{[]string{"Mega Narp", "Narp"}, true},
		{[]string{"Narp’s Brew", "Mega Narp"}, false},
		{[]string{"Dexus", "Sinestra"}, false},
	} {
		if got := megaPair(c.titles); got != c.want {
			t.Errorf("megaPair(%q) = %v, want %v", c.titles, got, c.want)
		}
	}
}

func TestNoteText(t *testing.T) {
	for _, c := range []struct{ kind, note, want string }{
		{"copies", "There are always at least 3 copies of this card in a deck. ", "Always 3+ copies"},
		{"house", "this card always appears in a deck with house Star Alliance.", "Always in a deck with Star Alliance"},
		{"house", "this card can appear in any house in Mass Mutation.", ""},
		{"houseswap", "this card belonged to house Sanctum prior to being in house Redemption:", "Was in Sanctum before Redemption"},
		{"special", "this card always appears in a deck with 2 or 3 legacy maverick artifacts.", "Always with 2 or 3 legacy maverick artifacts"},
		{"anomaly", "this card first appeared as an Anomaly in Worlds Collide:", ""},
	} {
		if got := noteText(c.kind, c.note); got != c.want {
			t.Errorf("noteText(%q) = %q, want %q", c.note, got, c.want)
		}
	}
}

// TestMergeSheet checks that the import adds only the new sheet entries and
// keeps the entries of the file.
func TestMergeSheet(t *testing.T) {
	kept := distill.Rule{
		Kind:  "always",
		Label: "Always with",
		Cards: []string{"A"},
		With:  []string{"B"},
	}
	curated := distill.Rule{Kind: "fixed", Label: "Always together", With: []string{"C", "D"}}
	added := distill.Rule{
		Kind:  "always",
		Label: "Always with",
		Cards: []string{"E"},
		With:  []string{"F"},
	}
	o := overrides.File{
		Rules: []distill.Rule{kept, curated},
		Notes: []distill.NoteRule{{Kind: "special", Title: "G", Text: "Edited note"}},
	}
	m := mergeSheet(&o, []distill.Rule{kept, added}, []distill.NoteRule{
		{Kind: "special", Title: "G", Text: "Sheet note"},
		{Kind: "copies", Title: "G", Text: "Always 2+ copies"},
	})
	if m.rules != 1 || m.notes != 1 || len(m.notInSheet) != 1 ||
		m.notInSheet[0].Label != curated.Label {
		t.Errorf("merged = %+v", m)
	}
	if len(o.Rules) != 3 || o.Rules[2].Cards[0] != "E" {
		t.Errorf("rules = %+v", o.Rules)
	}
	if len(o.Notes) != 2 || o.Notes[0].Text != "Edited note" || o.Notes[1].Kind != "copies" {
		t.Errorf("notes = %+v", o.Notes)
	}
}
