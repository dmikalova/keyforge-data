// Package overlay is the format of the override files in overrides/. The
// overrides are the overlay layer: the curated data that distillation puts
// over the data from Master Vault. The dataset keeps the Master Vault data
// where it can, and the overlay corrects it, adds to it, or names it for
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
package overlay

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
)

// The names of the files that are not a set.
const (
	ThreadsFile         = "_threads"
	PacketsFile         = "_packets"
	ArtistsFile         = "_artists"
	LabelsFile          = "_labels"
	CommunityFile       = "_community"
	VaultAssaultFile    = "_vaultassault"
	CertainDarknessFile = "_certaindarkness"
)

// File is one override file. A section that a file does not use is empty.
type File struct {
	// Kinds maps a Master Vault house of houseless cards to its kind label,
	// for example "Skybeast" to "skybeast". A set file.
	Kinds map[string]string `json:"kinds,omitempty"`
	// KindPrefixes maps a collector number prefix to the kind label of the
	// houseless cards with that prefix, for example "S" to "Skybeast" in
	// Æmber Skies. Master Vault prints these cards in the house of the deck,
	// so the house does not name the kind. A set file.
	KindPrefixes map[string]string `json:"kindPrefixes,omitempty"`
	// Aliases maps a card title to extra names for name search. A set file.
	Aliases map[string][]string `json:"aliases,omitempty"`
	// Cards maps a collector number to corrections for that printing's card.
	// A set file.
	Cards map[string]CardFix `json:"cards,omitempty"`
	// Artists maps a collector number to the artist of the printing. Master
	// Vault has no artists. kfdata artists scan writes them. A set file.
	Artists map[string]string `json:"artists,omitempty"`
	// Architects maps a collector number to the architect of the printing
	// (Architects of the Crucible). A set file.
	Architects map[string]card.Architect `json:"architects,omitempty"`
	// GreyFrame lists the collector numbers whose Master Vault image has the
	// grey frame of a house-less maverick render although the card has a
	// house, for example The Grim Reaper in Menagerie. Distillation treats
	// the printing like a maverick-only printing: it shows the art of the
	// card's newest normal printing. kfdata check-art -write writes it. A set
	// file.
	GreyFrame []string `json:"greyFrame,omitempty"`
	// BlankArt lists the collector numbers whose Master Vault image has a
	// transparent art box, for example Mercy, Malkin Queen in Vault Masters
	// 2023. The image in the bucket is a kfdata fix-art composite, so only
	// this list keeps the error for the Master Vault report. A set file.
	BlankArt []string `json:"blankArt,omitempty"`
	// ArtDiffers maps a collector number to how its Master Vault art differs
	// from the art of the card's other printings: wrong art, a new crop, or a
	// lighter render. A set file.
	ArtDiffers map[string]string `json:"artDiffers,omitempty"`
	// BrokenImage maps a language and a collector number to the Master Vault
	// image URL of the printing that does not answer (403 or 404): Master
	// Vault lists the image, but does not host it. The Master Vault report
	// lists them. A set file.
	BrokenImage map[string]map[string]string `json:"brokenImage,omitempty"`
	// Unused maps a collector number that has no card to the reason, for
	// example a number that no deck has. The crawl does not wait for these
	// numbers (crawl.StopRule). A set file.
	Unused map[string]string `json:"unused,omitempty"`
	// Threads are curated threads of related cards. A curated thread wins
	// over a deck rule with the same cards or fewer. _threads.json.
	Threads []Thread `json:"threads,omitempty"`
	// Rules are the deck rules of related cards. _threads.json.
	Rules []Rule `json:"rules,omitempty"`
	// Notes are the notes of single cards. _threads.json.
	Notes []NoteRule `json:"notes,omitempty"`
	// KnownArtists are the artist names that the artist scan can choose.
	// _artists.json.
	KnownArtists []string `json:"knownArtists,omitempty"`
	// ArtistAliases maps another spelling of an artist to the artist name
	// that the printings use. _artists.json.
	ArtistAliases map[string]string `json:"artistAliases,omitempty"`
	// Labels are names for people, by kind and value, for example
	// "groups": {"anomaly": "Anomaly"}. They win over the names that the
	// Master Vault data gives. _labels.json.
	Labels map[string]map[string]string `json:"labels,omitempty"`
	// Packets are the known packets of the Menagerie set. _packets.json.
	Packets []card.Packet `json:"packets,omitempty"`
	// Confirmed are the packet names of the decks whose packets a person
	// confirmed, by deck ID: sources/packets/confirmed.tsv. _packets.json.
	Confirmed map[string][]string `json:"confirmed,omitempty"`
	// Community are the cards of the unofficial Community variant, by
	// number. They are not Master Vault cards. _community.json.
	Community []card.CommunityCard `json:"community,omitempty"`
	// VaultAssault are the cards of the Vault Assault variant, by number.
	// They are not Master Vault cards. _vaultassault.json.
	VaultAssault []card.VaultAssaultCard `json:"vaultAssault,omitempty"`
	// CertainDarkness are the cards of the Certain Darkness event set, by
	// number. They are not Master Vault cards. _certaindarkness.json.
	CertainDarkness []card.CertainDarknessCard `json:"certainDarkness,omitempty"`
}

// CardFix corrects a Master Vault mistake.
type CardFix struct {
	Power *card.Power `json:"power,omitempty"`
	Armor *int        `json:"armor,omitempty"`
	// Note says why, for people.
	Note string `json:"note,omitempty"`
}

// Thread is a curated thread of related cards. Distillation adds a Related
// entry with the thread's label to each card in it.
type Thread struct {
	Label  string   `json:"label"`
	Titles []string `json:"titles"`
}

// Rule is a deck rule of related cards, for example "Faygin always appears
// in a deck with at least 2 copies of Urchin".
//
//   - A rule with Cards adds a Related entry with the label and the With
//     cards to each of the Cards.
//   - A rule without Cards is a group: each of the With cards gets the
//     others.
//
// A rule does not add an entry that an earlier thread of the card already
// has: the curated threads win.
type Rule struct {
	// Kind is the rule type of the source, for example "always".
	Kind  string   `json:"kind"`
	Label string   `json:"label"`
	Cards []string `json:"cards,omitempty"`
	With  []string `json:"with"`
}

// NoteRule is a note about one card: "Plague Rat: Always 3+ copies". A
// title can end in " (Evil Twin)", " (Anomaly)", or a house in parentheses
// for the card of that house: "Armageddon Cloak (Redemption)".
type NoteRule struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// IsSet reports whether a file name is a set file, not one of the shared
// files.
func IsSet(name string) bool {
	return !strings.HasPrefix(name, "_")
}

// Load reads one file. A missing file is an empty File. An unknown field is
// an error, so that a misspelled section does not go unseen.
func Load(dir, name string) (File, error) {
	var f File
	b, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(b, &f, json.RejectUnknownMembers(true)); err != nil {
		return f, fmt.Errorf("%s.json: %w", name, err)
	}
	return f, nil
}

// LoadAll reads every file in dir, by name without ".json". A missing
// directory is an empty map.
func LoadAll(dir string) (map[string]File, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	out := map[string]File{}
	for _, p := range files {
		name := strings.TrimSuffix(filepath.Base(p), ".json")
		f, err := Load(dir, name)
		if err != nil {
			return nil, err
		}
		out[name] = f
	}
	return out, nil
}

// Save writes one file with sorted keys and one entry per line, so that
// the diffs stay small.
func Save(dir, name string, f File) error {
	b, err := json.Marshal(
		f,
		json.Deterministic(true),
		jsontext.Multiline(true),
		jsontext.WithIndent("  "),
	)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0o600)
}

// Update reads one file, changes it, and writes it.
func Update(dir, name string, change func(*File)) error {
	f, err := Load(dir, name)
	if err != nil {
		return err
	}
	change(&f)
	return Save(dir, name, f)
}
