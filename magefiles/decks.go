//go:build mage

package main

import (
	"fmt"
	"os"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
)

// deckIDsDst is the public download of the deck ID list.
const deckIDsDst = "gs://mklv-keyforge-cards-public/data/decks/deck-ids.json.gz"

// deckIDsFile is the local copy of the deck ID list.
const deckIDsFile = "tmp/deck-ids.json.gz"

// Decks holds the targets for the deck catalog.
type Decks mg.Namespace

// IDs writes the deck IDs of the current deck index as a gzip JSON array and
// uploads it to the public bucket.
func (Decks) IDs() error {
	if err := os.MkdirAll("tmp", 0o750); err != nil {
		return err
	}
	if err := kfdata("deck-ids", "-out", deckIDsFile); err != nil {
		return err
	}
	if err := sh.RunV("gcloud", "storage", "cp",
		"--cache-control=public, max-age=3600",
		"--content-type=application/gzip",
		deckIDsFile, deckIDsDst); err != nil {
		return err
	}
	st, err := os.Stat(deckIDsFile)
	if err != nil {
		return err
	}
	fmt.Printf("%.1f MB at https://storage.googleapis.com/%s\n",
		float64(st.Size())/1e6, deckIDsDst[len("gs://"):])
	return nil
}
