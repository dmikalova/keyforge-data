package overrides

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
)

// vaultAssaultNumber is the form of a Vault Assault card number: VA and 2
// digits.
var vaultAssaultNumber = regexp.MustCompile(`^VA[0-9]{2}$`)

// The lowest and the highest initiative of a boon.
const (
	minInitiative = 1
	maxInitiative = 6
)

// vaultAssault checks the Vault Assault cards: each card has a unique
// number, the required fields, a known type, an initiative for a boon only,
// and an image path in the vaultassault group.
func (l *linter) vaultAssault(cards []card.VaultAssaultCard) {
	seen := map[string]bool{}
	for _, c := range cards {
		if !vaultAssaultNumber.MatchString(c.Number) {
			l.add(
				VaultAssaultFile,
				true,
				"vault assault card %q: the number is not like VA01",
				c.Number,
			)
		}
		if seen[c.Number] {
			l.add(VaultAssaultFile, true, "vault assault card %s is in the file twice", c.Number)
		}
		seen[c.Number] = true
		for _, f := range []struct{ name, value string }{
			{"name", c.Name}, {"text", c.Text}, {"artist", c.Artist}, {"image", c.Image},
		} {
			if strings.TrimSpace(f.value) == "" {
				l.add(VaultAssaultFile, true, "vault assault card %s has no %s", c.Number, f.name)
			}
		}
		if !slices.Contains(card.VaultAssaultTypes, c.Type) {
			l.add(
				VaultAssaultFile,
				true,
				"vault assault card %s: %q is not a type",
				c.Number,
				c.Type,
			)
		}
		boon := c.Type == "boon"
		if boon && (c.Initiative < minInitiative || c.Initiative > maxInitiative) ||
			!boon && c.Initiative != 0 {
			l.add(VaultAssaultFile, true,
				"vault assault card %s: initiative %d, want %d to %d for a boon only",
				c.Number, c.Initiative, minInitiative, maxInitiative)
		}
		prefix := "vaultassault/" + strings.ToLower(c.Number) + "-"
		if c.Image != "" &&
			(!strings.HasPrefix(c.Image, prefix) || !strings.HasSuffix(c.Image, ".webp")) {
			l.add(VaultAssaultFile, true, "vault assault card %s: image %q is not %s",
				c.Number, c.Image, fmt.Sprintf("%s<name>.webp", prefix))
		}
	}
}
