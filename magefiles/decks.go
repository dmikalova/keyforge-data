//go:build mage

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
)

// deckIDsDst is the public download of the deck ID list.
const deckIDsDst = "gs://mklv-keyforge-cards-public/data/decks/deck-ids.json.gz"

// snapshotURL is the bucket prefix of the deck index snapshots.
const snapshotURL = "gs://mklv-keyforge-data/decks/index"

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

// snapshotDir is the local folder of the deck index snapshot.
const snapshotDir = "tmp/decks"

// Pull downloads the current deck index snapshot to tmp/decks, if it is not
// there yet, and removes the older local snapshots.
func (Decks) Pull() error {
	_, err := pullSnapshot()
	return err
}

// Variants prints the card variant counts of the current deck index: the
// variants by set, the cards with the most variants, and more. It also
// writes them to tmp/variant-stats.json.
func (Decks) Variants() error {
	path, err := pullSnapshot()
	if err != nil {
		return err
	}
	return kfdata("variant-stats", "-in", path, "-json", "tmp/variant-stats.json")
}

// Twins writes tmp/same-cards.md: the decks with the same cards, and the
// decks that are the same if an evil twin counts as its normal card. It
// reads the current snapshot, so it makes no Master Vault calls.
func (Decks) Twins() error {
	path, err := pullSnapshot()
	if err != nil {
		return err
	}
	return kfdata("same-cards", "-index", path, "-out", "tmp/same-cards.md")
}

func pullSnapshot() (string, error) {
	out, err := sh.Output("gcloud", "storage", "cat", snapshotURL+"/manifest.json")
	if err != nil {
		return "", err
	}
	var m struct {
		Object string `json:"object"`
	}
	if err := json.Unmarshal([]byte(out), &m); err != nil || m.Object == "" {
		return "", fmt.Errorf("decks: read the snapshot manifest: %w", err)
	}
	if err := os.MkdirAll(snapshotDir, 0o750); err != nil {
		return "", err
	}
	path := filepath.Join(snapshotDir, m.Object)
	if _, err := os.Stat(path); err == nil {
		fmt.Println("current snapshot:", path)
		return path, nil
	}
	if err := sh.RunV("gcloud", "storage", "cp", snapshotURL+"/"+m.Object, path); err != nil {
		return "", err
	}
	old, err := filepath.Glob(filepath.Join(snapshotDir, "*.kfdi.zst"))
	if err != nil {
		return "", err
	}
	for _, f := range old {
		if f != path {
			if err := os.Remove(f); err != nil {
				return "", err
			}
		}
	}
	return path, nil
}
