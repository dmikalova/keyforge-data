package main

import (
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/deckstore"
)

// defaultIndex is the manifest of the deck index that decks.keyforge.cards
// serves.
const defaultIndex = "gs://mklv-keyforge-data/decks/index/manifest.json"

// deckIDsCmd writes the deck IDs of the current index snapshot to a gzip file
// with one JSON array of UUID strings.
func deckIDsCmd(ctx context.Context, log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("deck-ids", flag.ContinueOnError)
	index := fs.String("index", defaultIndex, "gs:// URL of the deck index manifest")
	out := fs.String("out", "", "gzip file to write")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *out == "" {
		return errors.New("deck-ids needs -out")
	}
	s, err := deckstore.Open(ctx, *index)
	if err != nil {
		return err
	}
	h, ids, err := s.LoadIDs(ctx)
	if err != nil {
		return err
	}
	f, err := os.Create(*out)
	if err != nil {
		return err
	}
	if err := writeIDs(f, ids); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	log.Info("deck ids", "decks", len(ids), "built", h.Built, "out", *out)
	return nil
}

func writeIDs(f *os.File, ids [][16]byte) error {
	zw, err := gzip.NewWriterLevel(f, gzip.BestCompression)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(zw)
	_, _ = w.WriteString("[")
	for i, id := range ids {
		if i > 0 {
			_, _ = w.WriteString(",\n")
		}
		_, _ = w.WriteString(`"` + deckindex.FormatID(id) + `"`)
	}
	_, _ = w.WriteString("]\n")
	if err := w.Flush(); err != nil {
		return err
	}
	return zw.Close()
}
