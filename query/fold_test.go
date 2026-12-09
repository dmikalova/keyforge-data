package query

import (
	"strings"
	"testing"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// foldSlow is Fold without the ASCII paths.
func foldSlow(s string) string {
	s = foldReplacer.Replace(s)
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	if folded, _, err := transform.String(t, s); err == nil {
		s = folded
	}
	return strings.ToLower(s)
}

// TestFoldASCIIPaths checks that the ASCII paths of Fold give the same
// text as the full transform.
func TestFoldASCIIPaths(t *testing.T) {
	for _, s := range []string{
		"", "Library Access", "TROLL", "It’s Coming...", "Ø-zone—now", "Æmber",
		"Señor", "“Lion” Bautrem", "a" + string(rune(0x00a0)) + "b", "x" + string(rune(0x200b)) + "y", "Dr. Verokter", "Ålesund",
	} {
		if got, want := Fold(s), foldSlow(s); got != want {
			t.Errorf("Fold(%q) = %q, want %q", s, got, want)
		}
	}
}
