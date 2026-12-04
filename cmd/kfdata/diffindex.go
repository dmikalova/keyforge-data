package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/dmikalova/keyforge-data/deckindex"
)

// diffIndex loads two snapshot files and reports whether they have the same
// content, apart from the build time. It checks a change of the build
// against the snapshot of the build before it.
func diffIndex(args []string) error {
	if len(args) != 2 {
		return errors.New("diff-index needs two snapshot files")
	}
	var xs [2]*deckindex.Index
	for i, path := range args {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		xs[i], err = deckindex.Load(f)
		_ = f.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	if d := deckindex.Diff(xs[0], xs[1]); d != "" {
		return fmt.Errorf("the snapshots differ in their %s", d)
	}
	fmt.Printf("same content: %d decks, version %s\n", xs[0].Header().Decks,
		xs[0].Header().Version)
	return nil
}
