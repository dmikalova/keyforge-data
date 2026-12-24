package overrides

import (
	"regexp"
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
)

// certainDarknessNumber is the form of a Certain Darkness card number: 3
// digits.
var certainDarknessNumber = regexp.MustCompile(`^[0-9]{3}$`)

// certainDarkness checks the Certain Darkness cards: each card has a unique
// number, the required fields, a known type and rarity, power for a creature
// only, and an image path in the certaindarkness group.
func (l *linter) certainDarkness(cards []card.CertainDarknessCard) {
	seen := map[string]bool{}
	for _, c := range cards {
		if !certainDarknessNumber.MatchString(c.Number) {
			l.add(
				CertainDarknessFile,
				true,
				"certain darkness card %q: the number is not like 001",
				c.Number,
			)
		}
		if seen[c.Number] {
			l.add(
				CertainDarknessFile,
				true,
				"certain darkness card %s is in the file twice",
				c.Number,
			)
		}
		seen[c.Number] = true
		l.certainDarknessFields(c)
		prefix := card.CertainDarknessSlug + "/" + c.Number + "-"
		if c.Image != "" &&
			(!strings.HasPrefix(c.Image, prefix) || !strings.HasSuffix(c.Image, ".webp")) {
			l.add(
				CertainDarknessFile,
				true,
				"certain darkness card %s: image %q is not %s<name>.webp",
				c.Number,
				c.Image,
				prefix,
			)
		}
	}
}

// certainDarknessFields checks the required fields, the type, the rarity,
// and that only a creature has power and armor.
func (l *linter) certainDarknessFields(c card.CertainDarknessCard) {
	for _, f := range []struct{ name, value string }{
		{"name", c.Name}, {"text", c.Text}, {"artist", c.Artist}, {"image", c.Image},
	} {
		if strings.TrimSpace(f.value) == "" {
			l.add(CertainDarknessFile, true, "certain darkness card %s has no %s", c.Number, f.name)
		}
	}
	if !slices.Contains(card.CertainDarknessTypes, c.Type) {
		l.add(CertainDarknessFile, true, "certain darkness card %s: %q is not a type",
			c.Number, c.Type)
	}
	if !slices.Contains(card.CertainDarknessRarities, c.Rarity) {
		l.add(CertainDarknessFile, true, "certain darkness card %s: %q is not a rarity",
			c.Number, c.Rarity)
	}
	creature := c.Type == "creature"
	if creature && c.Power < 1 || !creature && (c.Power != 0 || c.Armor != 0) {
		l.add(CertainDarknessFile, true,
			"certain darkness card %s: power %d and armor %d, want power for a creature only",
			c.Number, c.Power, c.Armor)
	}
}
