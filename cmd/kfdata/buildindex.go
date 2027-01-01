package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/dates"
	"github.com/dmikalova/keyforge-data/deckdb"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/deckstore"
	"github.com/dmikalova/keyforge-data/distill"
	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
	"github.com/dmikalova/keyforge-data/rawpush"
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
	live := fs.String(
		"live",
		"",
		"bucket prefix of the records of data.keyforge.cards, to pull and read",
	)
	liveDir := fs.String("live-dir", "/data/live", "local copy of -live")
	public := fs.String(
		"public",
		"",
		"public bucket to copy the accolade images to, such as "+distill.PublicBucket,
	)
	roll := fs.String(
		"roll",
		"",
		"Cloud Run service to roll a new revision of after a new index, such as "+
			"projects/p/locations/us-west1/services/keyforge-decks",
	)
	rollEvery := fs.Duration("roll-every", 24*time.Hour, "the least time between two rolls")
	datesFile := fs.String(
		"dates",
		defaultDates,
		"file or gs:// URL of the deck-dates file (ADR 0017), or empty for the first fetch of each deck",
	)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *out == "" {
		return errors.New("build-index needs -out")
	}
	src := buildSource{store: store, dates: *datesFile}
	if *public != "" {
		sink, err := openGCSSink(ctx, *public)
		if err != nil {
			return err
		}
		src.images = sink
	}
	if *live != "" {
		ls, err := raw.Open(*liveDir)
		if err != nil {
			return err
		}
		p, err := rawpush.New(ctx, *live, *liveDir, log)
		if err != nil {
			return err
		}
		src.live, src.pull = ls, p
	}
	if *roll != "" {
		r, err := newReviser(ctx, *roll, *rollEvery)
		if err != nil {
			return err
		}
		src.roll = r
	}
	if *every <= 0 {
		return buildOnce(ctx, log, src, *out, *dataset, *maxDecks)
	}
	for {
		// A failed build is logged. The next build tries again, and the
		// service keeps the snapshot that it has.
		if err := buildOnce(ctx, log, src, *out, *dataset, *maxDecks); err != nil {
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

// buildSource is where the build reads the decks: the raw store, and the
// records of data.keyforge.cards that it pulls from a bucket.
type buildSource struct {
	store *raw.Store
	live  *raw.Store
	pull  *rawpush.Pusher
	// images is the public bucket of the accolade image copies, or nil.
	images accoladeSink
	// dates is the deck-dates file, or empty.
	dates string
	// roll rolls a new revision of the service that reads the index, or is
	// nil.
	roll *reviser
}

// stores returns the stores to read.
func (s buildSource) stores() []*raw.Store {
	if s.live == nil {
		return []*raw.Store{s.store}
	}
	return []*raw.Store{s.store, s.live}
}

// buildOnce builds and publishes the index one time.
func buildOnce(
	ctx context.Context,
	log *slog.Logger,
	src buildSource,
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
		// Read the cursor before the raw store and the pull: every row up
		// to it is in the raw store, because the crawler writes the store
		// first, or in the bucket, because the cursor stops before the
		// rows that data.keyforge.cards has not pushed.
		if seq, err = db.BuildCursor(ctx); err != nil {
			return err
		}
	}
	// Pull after the cursor: data.keyforge.cards pushes its records after it
	// writes their deck_delta rows, and a row that this build misses stays
	// for the next build.
	if src.pull != nil {
		n, err := src.pull.Pull(ctx)
		if err != nil {
			log.Error("pull the records of data.keyforge.cards", "err", err)
		}
		log.Info("live pulled", "files", n)
	}
	ds, err := loadDataset(ctx, dataset)
	if err != nil {
		return err
	}
	mvCards, accolades, err := linkedAll(src.stores())
	if err != nil {
		return err
	}
	b := deckindex.NewBuilder(ds, mvCards, accolades)
	records := 0
	var total mvTotal
	err = eachDeckIn(src.stores(), func(rec raw.Record) error {
		total.see(rec)
		d, err := deckindex.ParseDeck(rec.Deck, rec.Fetched)
		if err != nil {
			return err
		}
		d.AccoladeNames = rec.Accolades
		d.Prophecies = mv.WholeOrder(rec.Prophecies)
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
	if err := applyPlaces(src.stores(), b, &total); err != nil {
		return err
	}
	log.Info("records read", "records", records, "decks", b.Len(), "heapMiB", liveHeapMiB(),
		"took", time.Since(start).Round(time.Millisecond))
	if err := applyDates(ctx, log, b, src.dates); err != nil {
		return err
	}
	x, err := b.Build(seq)
	if err != nil {
		return err
	}
	h := x.Header()
	log.Info(
		"index built",
		"decks",
		h.Decks,
		"records",
		records,
		"version",
		h.Version,
		"deltaSeq",
		seq,
		"mvTotal",
		total.count,
		"mvTotalAt",
		total.at,
		"missing",
		total.count-h.Decks,
		"heapMiB",
		liveHeapMiB(),
		"took",
		time.Since(start).Round(time.Millisecond),
	)
	// Copy the accolade images before the publish, so each accolade of a
	// published index has its image in the public bucket.
	if src.images != nil {
		n, err := mirrorAccolades(ctx, log, src.images,
			&http.Client{Timeout: time.Minute}, x.Accolades())
		if err != nil {
			log.Error("accolade images", "err", err)
		}
		log.Info("accolade images copied", "images", n)
	}
	if err := publish(ctx, log, x, out); err != nil {
		return err
	}
	src.roll.after(ctx, log, h.Version, time.Now())
	if db != nil {
		queueMissing(ctx, log, db, x)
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

// linkedAll returns the card objects and the accolades of all stores. A
// later store adds the objects that an earlier one does not have.
func linkedAll(
	stores []*raw.Store,
) (map[string]deckindex.MVCard, map[string]deckindex.Accolade, error) {
	cards := map[string]deckindex.MVCard{}
	accolades := map[string]deckindex.Accolade{}
	for _, s := range stores {
		c, err := linkedCards(s)
		if err != nil {
			return nil, nil, err
		}
		for id, v := range c {
			if _, ok := cards[id]; !ok {
				cards[id] = v
			}
		}
		a, err := linkedAccolades(s)
		if err != nil {
			return nil, nil, err
		}
		for id, v := range a {
			if _, ok := accolades[id]; !ok {
				accolades[id] = v
			}
		}
	}
	return cards, accolades, nil
}

// eachDeckIn calls fn with every deck record of the stores, the dumps too.
func eachDeckIn(stores []*raw.Store, fn func(raw.Record) error) error {
	for _, s := range stores {
		if err := eachDeck(s, true, fn); err != nil {
			return err
		}
	}
	return nil
}

// liveHeapMiB returns the live heap after a collection, in MiB. The build
// logs it, to follow the build memory (ADR 0009).
func liveHeapMiB() uint64 {
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return ms.HeapAlloc >> 20
}

// maxRepair is the most decks of one build that queueMissing puts in the
// refresh queue.
const maxRepair = 100

// queueMissing puts the decks that a fetch can complete in the refresh
// queue, up to maxRepair:
//   - the decks with a card object without data (deckindex.OddMissingData):
//     the crawl did not store the linked card.
//   - the decks with an accolade without a name: a feed page with more than
//     one deck with accolades does not tell which accolade is whose.
//
// data.keyforge.cards fetches the deck alone and gets both. A deck that it
// fetched in the last day stays out (deckdb.ErrTooSoon). An error only goes
// to the log: the index is published already.
func queueMissing(ctx context.Context, log *slog.Logger, db *deckdb.DB, x *deckindex.Index) {
	missing := x.MissingDataDecks(maxRepair)
	accolades := x.UnknownAccoladeDecks(maxRepair - len(missing))
	queued := 0
	defer func() {
		log.Info("decks to complete", "without card data", len(missing),
			"with an unknown accolade", len(accolades), "queued", queued)
	}()
	for _, id := range append(missing, accolades...) {
		_, err := db.Enqueue(ctx, id, deckdb.PriorityRefresh)
		switch {
		case err == nil:
			queued++
		case errors.Is(err, deckdb.ErrTooSoon):
		case errors.Is(err, deckdb.ErrQueueFull):
			log.Warn("queue the decks to complete", "err", err)
			return
		default:
			log.Error("queue the decks to complete", "deck", id, "err", err)
			return
		}
	}
}

// mvTotal is the newest deck total of the whole Master Vault feed that a
// record saw. The tail writes it on each new deck.
type mvTotal struct {
	count int
	at    time.Time
}

func (t *mvTotal) see(rec raw.Record) { t.seeAt(rec.Feed, rec.Fetched) }

// seePlace counts the feed place of a fetch that the compaction removed.
func (t *mvTotal) seePlace(p raw.Place) {
	if p.Placed() {
		t.seeAt(&p.Feed, p.Fetched)
	}
}

func (t *mvTotal) seeAt(f *raw.FeedPos, fetched time.Time) {
	// Only an unfiltered feed query counts every deck.
	if f == nil || f.Expansion != 0 || len(f.Houses) > 0 || f.Search != "" {
		return
	}
	if fetched.After(t.at) {
		t.count, t.at = f.Count, fetched
	}
}

// applyDates sets the registration time of each deck of the builder to the
// estimate of the deck-dates file (ADR 0017). A deck that the file does not
// have keeps its first fetch. Without the file the build is as before: a
// file that is not there is logged, and any other error stops the build, so
// the index never has a mix of two models by accident.
func applyDates(ctx context.Context, log *slog.Logger, b *deckindex.Builder, src string) error {
	if src == "" {
		return nil
	}
	data, err := readObject(ctx, src)
	if errors.Is(err, os.ErrNotExist) {
		log.Warn("no deck-dates file: decks use their first fetch", "src", src)
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the deck-dates file: %w", err)
	}
	set, rows := 0, 0
	for r, err := range dates.Read(bytes.NewReader(data)) {
		if err != nil {
			return fmt.Errorf("read the deck-dates file: %w", err)
		}
		rows++
		if b.SetRegistered(r.ID, time.Unix(r.Estimate, 0)) {
			set++
		}
	}
	log.Info("registration dates applied", "src", src, "rows", rows, "decks", set,
		"without", b.Len()-set)
	return nil
}

// eachPlaceIn calls fn with every row of the places logs of the stores.
func eachPlaceIn(stores []*raw.Store, fn func(raw.Place)) error {
	for _, s := range stores {
		ids, err := s.Crawls()
		if err != nil {
			return err
		}
		for _, id := range ids {
			for p, err := range raw.ReadPlaces(filepath.Join(s.Root, "crawls", id)) {
				if err != nil {
					return err
				}
				fn(p)
			}
		}
	}
	return nil
}

// applyPlaces tells the builder about the fetches that the compaction
// removed. The places come after the records: the compaction writes a place
// before it removes the record.
func applyPlaces(stores []*raw.Store, b *deckindex.Builder, total *mvTotal) error {
	return eachPlaceIn(stores, func(p raw.Place) {
		if p.Removed {
			b.SeeFetch(p.Deck, p.Fetched)
			total.seePlace(p)
		}
	})
}
