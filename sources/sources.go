// Package sources holds the source files that the crawler needs at run
// time. The deck crawler image has no repository files, so the cover decks
// are embedded.
package sources

import (
	"embed"
	"encoding/json/v2"
	"errors"
	"io/fs"

	"github.com/dmikalova/keyforge-data/crawl"
	"github.com/dmikalova/keyforge-data/sets"
)

//go:embed mv/cover/*.json
var covers embed.FS

// Covers returns the cover deck IDs of all sets, in the order of sets.All.
// The cover decks of a set have every printing of the set that is not a
// maverick (kfdata cover). A set without a cover file is left out.
func Covers() ([]string, error) {
	var out []string
	for _, s := range sets.All {
		b, err := covers.ReadFile("mv/cover/" + s.Slug + ".json")
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var c crawl.Cover
		if err := json.Unmarshal(b, &c); err != nil {
			return nil, err
		}
		out = append(out, c.Decks...)
	}
	return out, nil
}

//go:embed registrations/counts.csv
var registrationCounts []byte

//go:embed registrations/anchors.csv
var registrationAnchors []byte

// RegistrationAnchors returns sources/registrations/anchors.csv: the start
// of each set in Master Vault, and other counts, each with its source.
func RegistrationAnchors() []byte { return registrationAnchors }

// RegistrationCounts returns sources/registrations/counts.csv: the deck count
// of each set at a time, for the dates model (ADR 0017).
func RegistrationCounts() []byte { return registrationCounts }
