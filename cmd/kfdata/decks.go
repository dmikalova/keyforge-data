package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/crawl"
	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
	"github.com/dmikalova/keyforge-data/rawpush"
	"github.com/dmikalova/keyforge-data/sources"
)

// crawlDecks is the long-running command of the deck crawl service on den.
// One client serves the jobs in the order of crawl.Scheduler: the refresh
// queue, the new decks every -tail interval, the cover decks in each
// language (-locales), the full feed backfill (crawl.Decks), and then the
// order slices (crawl.OrderSlices, -order).
func crawlDecks(ctx context.Context, log *slog.Logger, store *raw.Store, args []string) error {
	fs := flag.NewFlagSet("crawl-decks", flag.ContinueOnError)
	id := fs.String("crawl", "decks", "crawl ID")
	seed := fs.String(
		"seed",
		"",
		"crawl-sets crawl whose set pages the deck crawl does not read again",
	)
	tail := fs.Duration(
		"tail",
		10*time.Minute,
		"time between the reads of the new decks; 0 turns them off, for a host that only backfills",
	)
	push := fs.String(
		"push",
		"",
		"gs://bucket/prefix to copy the raw store to, for example gs://mklv-keyforge-cards/raw/mv",
	)
	pushEvery := fs.Duration("push-every", time.Hour, "time between the copies to the bucket")
	queue := fs.Bool(
		"queue",
		true,
		"serve the refresh queue; false when data.keyforge.cards serves it",
	)
	order := fs.String(
		"order",
		"order",
		"crawl ID of the order slices after the feed backfill; empty turns them off",
	)
	langs := fs.String(
		"locales",
		strings.Join(crawl.BackfillLangs, ","),
		"languages of the cover decks to fetch before the feed backfill; empty turns it off",
	)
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
	known, err := knownDecks(store)
	if err != nil {
		return errors.Join(err, c.Close(nil, false))
	}
	locales, err := openLocales(log, store, *langs)
	if err != nil {
		return errors.Join(err, c.Close(nil, false))
	}
	client := pacedClient(log, store.Root)
	sched := &crawl.Scheduler{
		Log: log, Client: client, Crawl: c, Known: known, TailEvery: *tail, Locales: locales,
	}
	if feed := openDeckFeed(ctx, log, store, client, c); feed != nil {
		defer feed.db.Close()
		c.Sink = feed.sink
		if *queue {
			sched.Queue = feed.serve
		}
	}
	log.Info("tail", "known", len(known), "every", *tail)
	cfg := crawl.DecksConfig{Houses: houses, Seed: seeds, Between: sched.Between}
	err = crawl.Decks(ctx, log, client, c, cfg)
	if err == nil && *order != "" {
		err = runOrder(ctx, log, store, client, *order, known, sched.Between)
	}
	if err == nil {
		err = sched.Run(ctx)
	}
	return errors.Join(err, c.Close(nil, false), closeLocales(locales))
}

// openLocales opens the language backfill (crawl.Locales) in the crawl
// "locales". It returns nil when langs is empty.
func openLocales(log *slog.Logger, store *raw.Store, langs string) (*crawl.Locales, error) {
	if langs == "" {
		return nil, nil
	}
	lc, err := store.OpenCrawl("locales", crawl.ModeLocales)
	if err != nil {
		return nil, err
	}
	covers, err := sources.Covers()
	if err != nil {
		return nil, errors.Join(err, lc.Close(nil, false))
	}
	log.Info("locales", "langs", langs, "sets", len(covers))
	return &crawl.Locales{Crawl: lc, Covers: covers, Langs: strings.Split(langs, ",")}, nil
}

// closeLocales closes the language backfill crawl if it is open.
func closeLocales(l *crawl.Locales) error {
	if l == nil {
		return nil
	}
	return l.Crawl.Close(nil, false)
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
