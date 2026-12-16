package deckindex

import "testing"

func TestFieldHint(t *testing.T) {
	x := fixture(t)
	for in, want := range map[string]string{
		"accolades":         "accolade:",
		"accolade":          "accolade:",
		"house:dis keyword": "keyword:",
		"cards":             "card()",
		`"accolades"`:       "",
		"troll":             "",
		"t":                 "",
		"sort":              "",
		"accolade:":         "",
	} {
		q, err := x.Parse(in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", in, err)
		}
		if got := x.FieldHint(q); got != want {
			t.Errorf("FieldHint(%q) = %q, want %q", in, got, want)
		}
	}
	if x.FieldHint(nil) != "" {
		t.Error("FieldHint(nil) is not empty")
	}
}
