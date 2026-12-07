// Package overrides holds the override files of the sets. The kfdata image
// has no repository files, so the files are embedded for the parts that
// kfdata needs at run time.
package overrides

import (
	"embed"
	"encoding/json/v2"
	"fmt"
	"io/fs"
)

//go:embed *.json
var files embed.FS

// BrokenImageURLs returns the Master Vault image URLs that do not work, from
// the brokenImage section of each set file. The image fill skips them.
func BrokenImageURLs() (map[string]bool, error) {
	names, err := fs.Glob(files, "*.json")
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, name := range names {
		b, err := files.ReadFile(name)
		if err != nil {
			return nil, err
		}
		var f struct {
			BrokenImage map[string]map[string]string `json:"brokenImage"`
		}
		if err := json.Unmarshal(b, &f); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		for _, byNumber := range f.BrokenImage {
			for _, u := range byNumber {
				out[u] = true
			}
		}
	}
	return out, nil
}
