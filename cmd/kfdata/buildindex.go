package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/deckdb"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/deckstore"
	"github.com/dmikalova/keyforge-data/raw"
)

// defaultDataset is the pointer to the current card dataset.
const defaultDataset = "https://storage.googleapis.com/mklv-keyforge-cards-public/" + card.LatestPath

// deltaKeep is how long a deck_delta row stays after a snapshot has it. A
// service boots from the newest snapshot, so a few hours are enough.
const deltaKeep = 3 * time.Hour

// buildIndex builds the deck index from every crawl in the raw store
// (ADR 0009) and publishes it to the bucket, or writes it to a file.
func buildIndex(ctx context.Context, log *slog.Logger, store *raw.Store, args []string) error {
	fs := flag.NewFlagSet("build-index", flag.ContinueOnError)
	out := fs.String("out", "", "gs://bucket/prefix to publish to, or a local file")
	dataset := fs.String(
		"dataset",
		defaultDataset,
		"card dataset: a latest.json URL, or a local file",
	)
	maxDecks := fs.Int("max", 0, "stop after this many deck records, for a test build")
	every := fs.Duration("every", 0, "build again after this time, until the process stops")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *out == "" {
		return errors.New("build-index needs -out")
	}
	if *every <= 0 {
		return buildOnce(ctx, log, store, *out, *dataset, *maxDecks)
	}
	for {
		// A failed build is logged. The next build tries again, and the
		// service keeps the snapshot that it has.
		if err := buildOnce(ctx, log, store, *out, *dataset, *maxDecks); err != nil {
			log.Error("build-index", "err", err)
		}
		debug.FreeOSMemory()
		t := time.NewTimer(*every)
		select {
		case <-ctx.Done():
			t.Stop()
			return nil
		case <-t.C:
		}
	}
}

// buildOnce builds and publishes the index one time.
func buildOnce(
	ctx context.Context,
	log *slog.Logger,
	store *raw.Store,
	out, dataset string,
	maxDecks int,
) error {
	start := time.Now()
	var db *deckdb.DB
	var seq int64
	if url := os.Getenv(deckdb.URLEnv); url != "" {
		var err error
		if db, err = deckdb.Open(ctx, url); err != nil {
			return err
		}
		defer db.Close()
		if err := db.Migrate(ctx); err != nil {
			return err
		}
		// Read the cursor before the raw store: every row up to it is in
		// the raw store, because the crawler writes the store first.
		if seq, err = db.MaxSeq(ctx); err != nil {
			return err
		}
	}
	ds, err := loadDataset(ctx, dataset)
	if err != nil {
		return err
	}
	mvCards, err := linkedCards(store)
	if err != nil {
		return err
	}
	accolades, err := linkedAccolades(store)
	if err != nil {
		return err
	}
	b := deckindex.NewBuilder(ds, mvCards, accolades)
	records := 0
	err = eachDeck(store, true, func(rec raw.Record) error {
		d, err := deckindex.ParseDeck(rec.Deck, rec.Fetched)
		if err != nil {
			return err
		}
		d.AccoladeNames = rec.Accolades
		d.Rebuilt = rec.Source == raw.SourceDump
		b.Add(d)
		records++
		if maxDecks > 0 && records >= maxDecks {
			return errStop
		}
		return nil
	})
	if errors.Is(err, errStop) {
		err = nil
	}
	if err != nil {
		return err
	}
	x, err := b.Build(seq)
	if err != nil {
		return err
	}
	h := x.Header()
	log.Info("index built", "decks", h.Decks, "records", records, "version", h.Version,
		"deltaSeq", seq, "took", time.Since(start).Round(time.Millisecond))
	if err := publish(ctx, log, x, out); err != nil {
		return err
	}
	if db != nil {
		n, err := db.PruneDelta(ctx, seq, deltaKeep)
		if err != nil {
			return err
		}
		log.Info("delta pruned", "rows", n)
	}
	return nil
}

func publish(ctx context.Context, log *slog.Logger, x *deckindex.Index, out string) error {
	if !strings.HasPrefix(out, "gs://") {
		f, err := os.Create(out)
		if err != nil {
			return err
		}
		if err := x.Write(f); err != nil {
			_ = f.Close()
			return err
		}
		return f.Close()
	}
	s, err := deckstore.Open(ctx, out)
	if err != nil {
		return err
	}
	m, changed, err := s.Publish(ctx, x)
	if err != nil {
		return err
	}
	log.Info("index published", "object", m.Object, "bytes", m.Bytes, "changed", changed)
	return nil
}

// loadDataset reads the card dataset from a latest.json URL or a file.
func loadDataset(ctx context.Context, src string) (*card.Dataset, error) {
	var b []byte
	var err error
	if strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "http://") {
		b, err = httpGet(ctx, src)
		if err != nil {
			return nil, err
		}
		var latest card.Latest
		if err := json.Unmarshal(b, &latest); err == nil && latest.URL != "" {
			if b, err = httpGet(ctx, latest.URL); err != nil {
				return nil, err
			}
		}
	} else if b, err = os.ReadFile(src); err != nil {
		return nil, err
	}
	var ds card.Dataset
	if err := json.Unmarshal(b, &ds); err != nil {
		return nil, fmt.Errorf("decode dataset: %w", err)
	}
	return &ds, nil
}

func httpGet(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// linkedCards returns the newest stored version of each card object.
func linkedCards(store *raw.Store) (map[string]deckindex.MVCard, error) {
	linked, err := store.Linked("cards", "en")
	if err != nil {
		return nil, err
	}
	out := make(map[string]deckindex.MVCard, len(linked))
	for id, versions := range linked {
		v := newest(versions)
		c, err := deckindex.ParseMVCard(v.Raw)
		if err != nil {
			return nil, fmt.Errorf("card %s: %w", id, err)
		}
		out[id] = c
	}
	return out, nil
}

// linkedAccolades returns the newest stored version of each accolade.
func linkedAccolades(store *raw.Store) (map[string]deckindex.Accolade, error) {
	linked, err := store.Linked("accolades", "en")
	if err != nil {
		return nil, err
	}
	out := make(map[string]deckindex.Accolade, len(linked))
	for id, versions := range linked {
		a, err := deckindex.ParseAccolade(newest(versions).Raw)
		if err != nil {
			return nil, fmt.Errorf("accolade %s: %w", id, err)
		}
		if a.ID == "" {
			a.ID = id
		}
		out[a.ID] = a
	}
	return out, nil
}

func newest(versions []raw.LinkedVersion) raw.LinkedVersion {
	best := versions[0]
	for _, v := range versions[1:] {
		if v.ModTime.After(best.ModTime) {
			best = v
		}
	}
	return best
}

// errStop ends the read of the raw store early.
var errStop = errors.New("stop")
