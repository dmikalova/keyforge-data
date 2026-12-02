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
	"github.com/dmikalova/keyforge-data/rawpush"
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
	push := fs.String(
		"push",
		"",
		"gs://bucket/prefix to copy the raw store to, for example gs://mklv-keyforge-cards/raw/mv",
	)
	pushEvery := fs.Duration("push-every", time.Hour, "time between the copies to the bucket")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *push != "" {
		p, err := rawpush.New(ctx, *push, store.Root, log)
		if err != nil {
			return err
		}
		stop := pushLoop(ctx, log, p, *pushEvery)
		defer stop()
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
	client := pacedClient(log, store.Root)
	cfg := crawl.DecksConfig{Houses: houses, Seed: seeds}
	if feed := openDeckFeed(ctx, log, store, client, c); feed != nil {
		defer feed.db.Close()
		c.Sink = feed.sink
		cfg.Between = feed.serve
	}
	if err := crawl.Decks(ctx, log, client, c, cfg); err != nil {
		return errors.Join(err, c.Close(nil, false))
	}
	known, err := knownDecks(store)
	if err != nil {
		return errors.Join(err, c.Close(nil, false))
	}
	log.Info("tail", "known", len(known), "every", *tail)
	err = crawl.Tail(ctx, log, client, c, known, *tail, cfg.Between)
	return errors.Join(err, c.Close(nil, false))
}

// deckHouses returns the houses of the stored decks of each expansion. The
// stored decks have every house of a set: the set crawl read thousands of
// decks of each set.
func deckHouses(store *raw.Store) (map[int][]string, error) {
	seen := map[int]map[string]bool{}
	err := eachDeck(store, false, func(rec raw.Record) error {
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
	err := eachDeck(store, false, func(rec raw.Record) error {
		d, err := mv.ParseDeckObject(rec.Deck)
		if err != nil {
			return err
		}
		out[d.ID] = true
		return nil
	})
	return out, err
}

// eachDeck calls fn with every deck record of the stored crawls. With dumps
// false it skips the dump crawls (raw.ModeDump): the crawler plans and
// tails from its own fetches. The index build reads the dumps too.
func eachDeck(store *raw.Store, dumps bool, fn func(raw.Record) error) error {
	ids, err := store.Crawls()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if !dumps {
			mode, err := store.CrawlMode(id)
			if err != nil {
				return err
			}
			if mode == raw.ModeDump {
				continue
			}
		}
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

// pushLoop copies the raw store to the bucket now and every interval. The
// returned function stops the loop and makes a last copy, so the bucket has
// the state that the crawl saved when it stopped.
func pushLoop(
	ctx context.Context,
	log *slog.Logger,
	p *rawpush.Pusher,
	every time.Duration,
) func() {
	loopCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	pushOnce := func(ctx context.Context) {
		n, err := p.Push(ctx)
		if err != nil {
			log.Error("push", "err", err, "uploaded", n)
			return
		}
		log.Info("push", "uploaded", n)
	}
	go func() {
		defer close(done)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			pushOnce(loopCtx)
			select {
			case <-loopCtx.Done():
				return
			case <-t.C:
			}
		}
	}()
	return func() {
		cancel()
		<-done
		last, cancelLast := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
		defer cancelLast()
		pushOnce(last)
	}
}

// pushCmd copies the raw store to a bucket once.
func pushCmd(ctx context.Context, log *slog.Logger, store *raw.Store, args []string) error {
	if len(args) != 1 {
		return errors.New("push needs one gs://bucket/prefix")
	}
	p, err := rawpush.New(ctx, args[0], store.Root, log)
	if err != nil {
		return err
	}
	n, err := p.Push(ctx)
	log.Info("push", "uploaded", n)
	return err
}
