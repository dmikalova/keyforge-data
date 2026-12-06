package deckindex

import "testing"

// TestAccoladeImagePath checks the bucket path of an accolade image copy.
func TestAccoladeImagePath(t *testing.T) {
	for in, want := range map[string]string{
		AccoladeSource + "TDVN2026.png":           "images/accolades/TDVN2026.webp",
		AccoladeSource + "Ascended_Archon.png":    "images/accolades/Ascended_Archon.webp",
		AccoladeSource + "VT26-Contender":         "images/accolades/VT26-Contender.webp",
		AccoladeSource + "a/b.png":                "",
		AccoladeSource + "../x.png":               "",
		AccoladeSource + ".png":                   "",
		"https://example.test/accolades/TDVN.png": "",
		"": "",
	} {
		got, ok := AccoladeImagePath(in)
		if got != want || ok != (want != "") {
			t.Errorf("AccoladeImagePath(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
}
