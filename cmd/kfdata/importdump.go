package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"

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
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *path == "" || *id == "" {
		return errors.New("usage: import-dump -db file -crawl id")
	}
	d, err := dump.Open(ctx, *path)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()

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
	err = d.Decks(ctx, func(rec raw.Record) error {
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
