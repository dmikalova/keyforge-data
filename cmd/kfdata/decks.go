package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"log/slog"
	"slices"
	"time"

	"github.com/dmikalova/keyforge-data/crawl"
	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
)

// crawlDecks reads every deck of the feed (crawl.Decks), and then reads the
// new decks every -tail interval until it stops. It is the long-running
// command of the deck crawl service on den.
func crawlDecks(ctx context.Context, log *slog.Logger, store *raw.Store, args []string) error {
	fs := flag.NewFlagSet("crawl-decks", flag.ContinueOnError)
	id := fs.String("crawl", "decks", "crawl ID")
	seed := fs.String(
		"seed",
		"",
		"crawl-sets crawl whose set pages the deck crawl does not read again",
	)
	tail := fs.Duration("tail", 10*time.Minute, "time between the reads of the new decks")
	if err := fs.Parse(args); err != nil {
		return err
	}
	houses, err := deckHouses(store)
	if err != nil {
		return err
	}
	seeds, err := seedSlices(store, *seed)
	if err != nil {
		return err
	}
	c, err := store.OpenCrawl(*id, crawl.ModeDecks)
	if err != nil {
		return err
	}
	log.Info("crawl", "id", *id, "dir", c.Dir(), "decks", c.Manifest.Decks)
	client := mv.New(log)
	cfg := crawl.DecksConfig{Houses: houses, Seed: seeds}
	if err := crawl.Decks(ctx, log, client, c, cfg); err != nil {
		return errors.Join(err, c.Close(nil, false))
	}
	known, err := knownDecks(store)
	if err != nil {
		return errors.Join(err, c.Close(nil, false))
	}
	log.Info("tail", "known", len(known), "every", *tail)
	err = crawl.Tail(ctx, log, client, c, known, *tail)
	return errors.Join(err, c.Close(nil, false))
}

// deckHouses returns the houses of the stored decks of each expansion. The
// stored decks have every house of a set: the set crawl read thousands of
// decks of each set.
func deckHouses(store *raw.Store) (map[int][]string, error) {
	seen := map[int]map[string]bool{}
	err := eachDeck(store, func(rec raw.Record) error {
		var d struct {
			Expansion int `json:"expansion"`
			Links     struct {
				Houses []string `json:"houses"`
			} `json:"_links"`
		}
		if err := json.Unmarshal(rec.Deck, &d); err != nil {
			return err
		}
		if seen[d.Expansion] == nil {
			seen[d.Expansion] = map[string]bool{}
		}
		for _, h := range d.Links.Houses {
			seen[d.Expansion][h] = true
		}
		return nil
	})
	out := map[int][]string{}
	for exp, hs := range seen {
		for h := range hs {
			out[exp] = append(out[exp], h)
		}
		slices.Sort(out[exp])
	}
	return out, err
}

// knownDecks returns the IDs of every stored deck.
func knownDecks(store *raw.Store) (map[string]bool, error) {
	out := map[string]bool{}
	err := eachDeck(store, func(rec raw.Record) error {
		d, err := mv.ParseDeckObject(rec.Deck)
		if err != nil {
			return err
		}
		out[d.ID] = true
		return nil
	})
	return out, err
}

func eachDeck(store *raw.Store, fn func(raw.Record) error) error {
	ids, err := store.Crawls()
	if err != nil {
		return err
	}
	for _, id := range ids {
		for rec, err := range store.Records(id) {
			if err != nil {
				return err
			}
			if err := fn(rec); err != nil {
				return err
			}
		}
	}
	return nil
}

// seedSlices returns the set pages that a crawl-sets crawl read, by set
// slug. The crawl read each set oldest first from page 1.
func seedSlices(store *raw.Store, id string) (map[string]crawl.SliceState, error) {
	if id == "" {
		return nil, nil
	}
	c, err := store.OpenCrawl(id, crawl.ModeFeedSets)
	if err != nil {
		return nil, err
	}
	state := crawl.FeedSetsState{}
	err = c.State(&state)
	out := map[string]crawl.SliceState{}
	for slug, st := range state {
		out[slug] = crawl.SliceState{
			Asc:     st.Page,
			Count:   st.Count,
			Stored:  st.Stored,
			AscDone: st.Reason == "out of decks",
		}
	}
	return out, errors.Join(err, c.Close(nil, false))
}
