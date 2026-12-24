// Package overrides holds the override files of the sets. The kfdata image
// has no repository files, so the files are embedded for the parts that
// kfdata needs at run time.
//
// The override files in overrides/ hold the curated data that distillation
// puts over the data from Master Vault. The dataset keeps the Master Vault
// data where it can, and the overrides correct it, add to it, or name it for
// people (ADR 0008).
//
// Every file in overrides/ is one File in JSON:
//
//   - <set>.json has the data of one set, by set slug: card fixes, artists,
//     architects, houseless kinds, and name aliases.
//   - _threads.json has all the links of related cards: the curated
//     threads, the deck rules, and the card notes. Distillation reads the
//     links only from this file. People edit it. kfdata threads add adds a
//     thread. kfdata threads rules adds the new rules and notes of the
//     Archon Arcana sheet, and keeps the entries that are in the file.
//   - _packets.json has the known packets of the Menagerie set. kfdata
//     packets writes it. Do not edit it.
//   - _artists.json has the known artists and the artist aliases.
//   - _labels.json has the names for people of the data values.
//   - _community.json has the cards of Community, an unofficial variant by
//     Bad Penny Press. People edit it.
//   - _vaultassault.json has the cards of Vault Assault, an official variant
//     by Ghost Galaxy. People edit it.
//   - _certaindarkness.json has the cards of Certain Darkness, an official
//     event set by Ghost Galaxy. People edit it.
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
