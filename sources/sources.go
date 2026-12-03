// Package sources holds the source files that the crawler needs at run
// time. The deck crawler image has no repository files, so the cover decks
// are embedded.
package sources

import (
	"embed"
	"encoding/json/v2"
	"errors"
	"io/fs"

	"github.com/dmikalova/keyforge-data/sets"
)

//go:embed mv/cover/*.json
var covers embed.FS

// CoverDecks returns the cover deck IDs of every set, in the order of
// sets.All. The cover decks of a set have every printing of the set that
// is not a maverick (kfdata cover).
func CoverDecks() ([]string, error) {
	var out []string
	for _, s := range sets.All {
		b, err := covers.ReadFile("mv/cover/" + s.Slug + ".json")
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var c struct {
			Decks []string `json:"decks"`
		}
		if err := json.Unmarshal(b, &c); err != nil {
			return nil, err
		}
		out = append(out, c.Decks...)
	}
	return out, nil
}
