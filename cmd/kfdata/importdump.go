package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/dmikalova/keyforge-data/dump"
	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
)

// importDump writes the decks of a dump file as records of a crawl, and
// the card objects that the raw store does not have yet. The records have
// the source raw.SourceDump. An import starts over: run it into a new crawl
// ID.
func importDump(ctx context.Context, log *slog.Logger, store *raw.Store, args []string) error {
	fs := flag.NewFlagSet("import-dump", flag.ContinueOnError)
	path := fs.String("db", "", "the dump file (SQLite)")
	id := fs.String("crawl", "", "the crawl ID of the import, for example dump-20261118")
	idsPath := fs.String("ids", "", "a file of deck IDs: import only these decks (readIDs)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *path == "" || *id == "" {
		return errors.New("usage: import-dump -db file -crawl id [-ids file]")
	}
	d, err := dump.Open(ctx, *path)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	var keep func(string) bool
	if *idsPath != "" {
		ids, err := readIDs(*idsPath)
		if err != nil {
			return err
		}
		keep = func(id string) bool { return ids[id] }
	}

	added, err := importCards(ctx, store, d)
	if err != nil {
		return err
	}
	log.Info("cards", "added", added)

	c, err := store.OpenCrawl(*id, raw.ModeDump)
	if err != nil {
		return err
	}
	if c.Manifest.Decks > 0 {
		return errors.Join(
			errors.New("import-dump: the crawl has records already; use a new crawl ID"),
			c.Close(nil, false),
		)
	}
	n := 0
	err = d.DecksWhere(ctx, keep, func(rec raw.Record) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		n++
		if n%250000 == 0 {
			log.Info("decks", "n", n)
		}
		return c.WriteRecord(rec)
	})
	if err != nil {
		return errors.Join(err, c.Close(nil, false))
	}
	log.Info("decks", "n", n, "crawl", *id, "latest", d.Latest())
	return c.Close(nil, true)
}

// importCards stores the card objects of the dump that the raw store does
// not have. A stored object stays as Master Vault sent it.
func importCards(ctx context.Context, store *raw.Store, d *dump.Dump) (int, error) {
	have, err := store.Linked("cards", "en")
	if err != nil {
		return 0, err
	}
	cards, err := d.Cards(ctx)
	if err != nil {
		return 0, err
	}
	var add []mv.Object
	for _, c := range cards {
		if _, ok := have[c.ID]; !ok {
			add = append(add, c)
		}
	}
	return store.PutLinked("en", map[string][]mv.Object{"cards": add})
}

// readIDs reads a file of deck IDs: the first tab-separated field of each
// line. It skips empty lines and lines that start with "#".
func readIDs(path string) (map[string]bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for line := range strings.Lines(string(b)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		id, _, _ := strings.Cut(line, "\t")
		ids[strings.ToLower(strings.TrimSpace(id))] = true
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("%s: no deck IDs", path)
	}
	return ids, nil
}
