package overlay

import (
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
)

// communityNumber is the form of a Community card number: 3 digits, and a
// suffix for a card with more than one version ("061-1").
var communityNumber = regexp.MustCompile(`^[0-9]{3}(-[0-9])?$`)

// firstCommunityYear is the year of the first set of Community cards.
const firstCommunityYear = 2025

// community checks the Community cards: each card has a unique number, the
// required fields, a known rarity, and an image path in the community group.
func (l *linter) community(cards []card.CommunityCard) {
	seen := map[string]bool{}
	for _, c := range cards {
		if !communityNumber.MatchString(c.Number) {
			l.add(
				CommunityFile,
				true,
				"community card %q: the number is not like 001 or 061-1",
				c.Number,
			)
		}
		if seen[c.Number] {
			l.add(CommunityFile, true, "community card %s is in the file twice", c.Number)
		}
		seen[c.Number] = true
		for _, f := range []struct{ name, value string }{
			{"name", c.Name}, {"text", c.Text}, {"skip", c.Skip}, {"image", c.Image},
		} {
			if strings.TrimSpace(f.value) == "" {
				l.add(CommunityFile, true, "community card %s has no %s", c.Number, f.name)
			}
		}
		if c.Year < firstCommunityYear {
			l.add(CommunityFile, true, "community card %s: year %d is before %d",
				c.Number, c.Year, firstCommunityYear)
		}
		if !slices.Contains(card.CommunityRarities, c.Rarity) {
			l.add(CommunityFile, true, "community card %s: %q is not a rarity", c.Number, c.Rarity)
		}
		if c.Image != "" && (!strings.HasPrefix(c.Image, "community/"+c.Number+"-") ||
			!strings.HasSuffix(c.Image, ".webp")) {
			l.add(
				CommunityFile,
				true,
				"community card %s: image %q is not community/%s-<name>.webp",
				c.Number,
				c.Image,
				c.Number,
			)
		}
		if (c.LoreEntry == 0) != (c.Lore == "") {
			l.add(
				CommunityFile,
				true,
				"community card %s: a lore card needs the lore entry and the lore",
				c.Number,
			)
		}
	}
}

// LintImages checks that the image of each Community card and each Vault
// Assault card is in art, the assets/art directory that mage art:publish
// uploads (ADR 0010).
func LintImages(files map[string]File, art fs.FS) []Finding {
	l := &linter{}
	for _, c := range files[CommunityFile].Community {
		if c.Image == "" {
			continue
		}
		if _, err := fs.Stat(art, c.Image); err != nil {
			l.add(CommunityFile, true, "community card %s: no image file %s", c.Number, c.Image)
		}
	}
	for _, c := range files[VaultAssaultFile].VaultAssault {
		if c.Image == "" {
			continue
		}
		if _, err := fs.Stat(art, c.Image); err != nil {
			l.add(
				VaultAssaultFile,
				true,
				"vault assault card %s: no image file %s",
				c.Number,
				c.Image,
			)
		}
	}
	return l.out
}
