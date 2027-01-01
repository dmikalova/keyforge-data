package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/crawl"
	"github.com/dmikalova/keyforge-data/distill"
	"github.com/dmikalova/keyforge-data/raw"
	"github.com/dmikalova/keyforge-data/rawpush"
	"github.com/dmikalova/keyforge-data/sources"
)

// crawlDecks is the long-running command of the deck crawl service on den.
// One client serves the jobs in the order of crawl.Scheduler: the refresh
// queue, the new decks every -tail interval, the Prophetic Visions decks
// without the prophecy order (-prophecies), the cover decks in each
// language (-locales), the given name slices (crawl.ReadSlices, -slices),
// the full feed backfill (crawl.Decks), and then the order slices
// (crawl.OrderSlices, -order).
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
	first := fs.String(
		"slices",
		"",
		"name slices to read before the feed backfill, for example 341/arch,435/tion",
	)
	scored := fs.String(
		"scored",
		"",
		"file or gs:// URL of the scored slice list that the dates job writes; it replaces the feed backfill and -order",
	)
	scoredID := fs.String("scored-crawl", "scored", "crawl ID of the -scored slices")
	firstID := fs.String("slices-crawl", "slices", "crawl ID of the -slices")
	langs := fs.String(
		"locales",
		"",
		"languages of the cover decks to fetch before the feed backfill, for example de,fr, or all; empty turns it off",
	)
	prophecies := fs.Bool(
		"prophecies",
		true,
		"fetch each Prophetic Visions deck without the order of its prophecies before the backfills",
	)
	liveDir := fs.String(
		"live-dir",
		"",
		"a copy of the records of data.keyforge.cards, for the prophecy plan; the crawl does not write it",
	)
	public := fs.String(
		"public",
		distill.PublicBucket,
		"public bucket to copy new accolade images to; empty turns it off",
	)
	if err := fs.Parse(args); err != nil {
		return err
	}
	firstSlices, err := crawl.ParseSlices(*first)
	if err != nil {
		return err
	}
	if *push != "" {
		p, err := rawpush.New(ctx, *push, store.Root, log)
		if err != nil {
			return err
		}
		p.State = filepath.Join(store.Root, rawpush.StateFile)
		stop := pushLoop(ctx, log, p, *pushEvery)
		defer stop()
	}
	seeds, err := seedSlices(store, *seed)
	if err != nil {
		return err
	}
	covers, err := sources.Covers()
	if err != nil {
		return err
	}
	scan, err := scanStore(store, covers)
	if err != nil {
		return err
	}
	c, err := store.OpenCrawl(*id, crawl.ModeDecks)
	if err != nil {
		return err
	}
	log.Info("crawl", "id", *id, "dir", c.Dir(), "decks", c.Manifest.Decks)
	locales, err := openLocales(log, store, *langs, scan.cards)
	if err != nil {
		return errors.Join(err, c.Close(nil, false))
	}
	client := pacedClient(log, store.Root)
	sched := &crawl.Scheduler{
		Log: log, Client: client, Crawl: c, Known: scan.known, TailEvery: *tail,
		Locales: locales,
	}
	if *prophecies {
		stores, err := planStores(store, *liveDir)
		if err != nil {
			return errors.Join(err, c.Close(nil, false), closeLocales(locales))
		}
		sched.Prophecies = &crawl.Prophecies{Crawl: c, Plan: prophecyPlan(stores)}
	}
	if feed := openDeckFeed(ctx, log, store, client, c); feed != nil {
		defer feed.db.Close()
		if *public != "" {
			sink, err := openGCSSink(ctx, *public)
			if err != nil {
				return errors.Join(err, c.Close(nil, false), closeLocales(locales))
			}
			feed.images = sink
		}
		c.Sink = feed.sink
		if *queue {
			sched.Queue = feed.serve
		}
	}
	log.Info("tail", "known", len(scan.known), "every", *tail)
	if len(firstSlices) > 0 {
		err = readSlices(ctx, log, store, client, *firstID, firstSlices, crawl.OrderConfig{
			Between: sched.Between, Known: crawl.KnownMap(scan.known),
		})
	}
	if err == nil && *scored != "" {
		err = runScored(
			ctx, log, store, client, *scoredID, *scored, scan.known, scan.houses, sched.Between,
		)
	} else if err == nil {
		cfg := crawl.DecksConfig{Houses: scan.houses, Seed: seeds, Between: sched.Between}
		err = crawl.Decks(ctx, log, client, c, cfg)
	}
	if err == nil && *scored == "" && *order != "" {
		err = runOrder(ctx, log, store, client, *order, scan.known, sched.Between)
	}
	if err == nil {
		err = sched.Run(ctx)
	}
	return errors.Join(err, c.Close(nil, false), closeLocales(locales))
}

// openLocales opens the language backfill (crawl.Locales) in the crawl
// "locales", with the cards of the cover decks. It returns nil when langs
// is empty.
func openLocales(
	log *slog.Logger,
	store *raw.Store,
	langs string,
	decks map[string][]string,
) (*crawl.Locales, error) {
	if langs == "" {
		return nil, nil
	}
	if langs == "all" {
		langs = strings.Join(crawl.BackfillLangs, ",")
	}
	lc, err := store.OpenCrawl("locales", crawl.ModeLocales)
	if err != nil {
		return nil, err
	}
	log.Info("locales", "langs", langs, "cover decks", len(decks))
	return &crawl.Locales{
		Crawl: lc, Store: store, Decks: decks, Langs: strings.Split(langs, ","),
	}, nil
}

// closeLocales closes the language backfill crawl if it is open.
func closeLocales(l *crawl.Locales) error {
	if l == nil {
		return nil
	}
	return l.Crawl.Close(nil, false)
}

// storeScan is what the deck crawler reads from the stored decks at start,
// in one pass (scanStore).
type storeScan struct {
	// known are the IDs of the stored decks.
	known map[string]bool
	// houses are the houses of the stored decks of each expansion. The
	// stored decks have every house of a set: the set crawl read thousands
	// of decks of each set.
	houses map[int][]string
	// cards are the card object IDs of each wanted deck, each ID once.
	cards map[string][]string
}

// scanStore reads the stored decks of the crawls, without the dumps
// (eachDeck), and the cards of the wanted decks.
func scanStore(store *raw.Store, wanted []string) (storeScan, error) {
	s := storeScan{
		known:  map[string]bool{},
		houses: map[int][]string{},
		cards:  map[string][]string{},
	}
	want := map[string]bool{}
	for _, id := range wanted {
		want[id] = true
	}
	seen := map[int]map[string]bool{}
	err := eachDeck(store, false, func(rec raw.Record) error {
		var d struct {
			ID        string `json:"id"`
			Expansion int    `json:"expansion"`
			Links     struct {
				Houses []string `json:"houses"`
				Cards  []string `json:"cards"`
			} `json:"_links"`
		}
		if err := json.Unmarshal(rec.Deck, &d); err != nil {
			return err
		}
		s.known[d.ID] = true
		if seen[d.Expansion] == nil {
			seen[d.Expansion] = map[string]bool{}
		}
		for _, h := range d.Links.Houses {
			seen[d.Expansion][h] = true
		}
		if want[d.ID] && s.cards[d.ID] == nil {
			s.cards[d.ID] = slices.Compact(slices.Sorted(slices.Values(d.Links.Cards)))
		}
		return nil
	})
	for exp, hs := range seen {
		s.houses[exp] = slices.Sorted(maps.Keys(hs))
	}
	return s, err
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
	p.State = filepath.Join(store.Root, rawpush.StateFile)
	n, err := p.Push(ctx)
	log.Info("push", "uploaded", n)
	return err
}
