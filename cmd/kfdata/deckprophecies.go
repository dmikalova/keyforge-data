package main

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"io"
	"iter"
	"log/slog"
	"os"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/deckstore"
)

// prophecyRow is one deck of the deck-prophecies file.
type prophecyRow struct {
	ID         string   `json:"id"`
	Prophecies []string `json:"prophecies"`
	Ordered    bool     `json:"ordered"`
}

// deckPropheciesCmd writes the decks with prophecies of the current index
// snapshot to a gzip file with one JSON array.
func deckPropheciesCmd(ctx context.Context, log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("deck-prophecies", flag.ContinueOnError)
	index := fs.String("index", defaultIndex, "gs:// URL of the deck index manifest")
	out := fs.String("out", "", "gzip file to write")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *out == "" {
		return errors.New("deck-prophecies needs -out")
	}
	s, err := deckstore.Open(ctx, *index)
	if err != nil {
		return err
	}
	x, m, err := s.Load(ctx)
	if err != nil {
		return err
	}
	f, err := os.Create(*out)
	if err != nil {
		return err
	}
	decks, unordered, err := writeProphecies(f, x.ProphecyDecks())
	if err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	log.Info("deck prophecies", "decks", decks, "unordered", unordered,
		"built", m.Built, "out", *out)
	return nil
}

// writeProphecies writes one deck per line. It returns the number of decks
// and the number of decks without the Master Vault order.
func writeProphecies(
	f io.Writer, seq iter.Seq[deckindex.ProphecyDeck],
) (decks, unordered int, err error) {
	zw, err := gzip.NewWriterLevel(f, gzip.BestCompression)
	if err != nil {
		return 0, 0, err
	}
	w := bufio.NewWriter(zw)
	_, _ = w.WriteString("[")
	for d := range seq {
		row := prophecyRow{ID: d.ID, Ordered: d.Ordered}
		for _, c := range d.Prophecies {
			row.Prophecies = append(row.Prophecies, c.Title)
		}
		line, err := json.Marshal(row)
		if err != nil {
			return 0, 0, err
		}
		if decks > 0 {
			_, _ = w.WriteString(",\n")
		}
		_, _ = w.Write(line)
		decks++
		if !d.Ordered {
			unordered++
		}
	}
	_, _ = w.WriteString("]\n")
	if err := w.Flush(); err != nil {
		return 0, 0, err
	}
	return decks, unordered, zw.Close()
}
