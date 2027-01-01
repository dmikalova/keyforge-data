package crawl

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
	"github.com/dmikalova/keyforge-data/sets"
)

// ModeDecks is the manifest mode of a Decks crawl.
const ModeDecks = "decks"

// MaxFeedPages is the last page that one feed query returns. Since at least
// 2026-11-30, every query stops after page 1000, also the feed with no
// filter, so one query reads at most 10,000 decks, and the two orders of a
// slice 20,000 (ADR 0003). Earlier, page 5000 returned 403.
const MaxFeedPages = 1000

// DecksConfig sets the limits of a Decks crawl. The tests make them small.
type DecksConfig struct {
	// MaxPages is the last page that one feed query returns.
	MaxPages int
	// Houses are the deck houses of each set, by expansion. A slice of a set
	// that is too large for two queries is split into one slice for each
	// combination of three houses.
	Houses map[int][]string
	// Seed gives the start of each set slice from an earlier crawl that read
	// the set oldest first: the last page read, and the deck count. A set
	// that the earlier crawl read to the end needs no more pages.
	Seed map[string]SliceState
	// Rand orders the slices. Nil uses a random order.
	Rand *rand.Rand
	// Between runs before each feed page. The deck crawl serves the refresh
	// queue in it, so a deck that a person asks for goes before the crawl
	// (ADR 0009). Nil does nothing.
	Between func(ctx context.Context) error
	// Write stores a feed page. Nil stores every deck of the page (store).
	// The order slices store only the decks that the crawls do not have.
	Write func(c *raw.Crawl, q mv.FeedQuery, p *mv.Page) error
	// TakeUnplaced reports whether a known deck has no feed place, one time
	// for each deck. The tail writes the place to FeedOrderFile: a deck that
	// a person asks for before the tail reads its page has only a
	// single-deck record. Nil writes no places.
	TakeUnplaced func(id string) bool
	// Fresh gets the new decks of each tail page after the checkpoint.
	// data.keyforge.cards queues the decks that need a fetch alone, such as
	// the Prophetic Visions decks for the order of their prophecies. Nil
	// does nothing.
	Fresh func(ctx context.Context, decks []mv.Deck) error
}

// DecksState is the resume state of a Decks crawl.
type DecksState struct {
	// Newest is the last page of the newest-first feed that the crawl read.
	Newest int `json:"newest"`
	// NewestDone is true when the crawl has read the newest 50,000 decks.
	NewestDone bool `json:"newestDone"`
	// Order is the order of the slice keys. The crawl reads the slices in
	// this order. A split puts the new slices at random places after the
	// current one.
	Order []string `json:"order"`
	// Slices are the slices by key: the set slug, or the set slug and three
	// houses ("callofthearchons/Brobnar,Dis,Logos").
	Slices map[string]*SliceState `json:"slices"`
}

// SliceState is the progress of one slice of the feed.
type SliceState struct {
	Expansion int      `json:"expansion"`
	Houses    []string `json:"houses,omitempty"`
	// Search is the name filter of an order slice (OrderSlices).
	Search string `json:"search,omitempty"`
	// Count is the feed's deck count for the slice at the last page read.
	Count int `json:"count"`
	// Asc is the last page read oldest first.
	Asc int `json:"asc"`
	// AscDone is true when the oldest-first pages reached the end of the
	// slice or the page limit.
	AscDone bool `json:"ascDone,omitempty"`
	// Desc is the last page read newest first. The newest-first pages read
	// the decks that the oldest-first pages cannot reach past the limit, and
	// the decks that Master Vault added during the crawl.
	Desc int `json:"desc,omitempty"`
	// Stored is the number of decks stored from the slice.
	Stored int `json:"stored"`
	// Split is true for a set slice that the crawl split into house slices.
	Split bool `json:"split,omitempty"`
	// Short is true when the slice is too large for two queries and has no
	// further split, so the crawl cannot read all of it.
	Short bool `json:"short,omitempty"`
	Done  bool `json:"done,omitempty"`
	// Error is the error that made the scored crawl give up the slice.
	Error string `json:"error,omitempty"`
}

// Decks reads every deck of the feed into the raw store (ADR 0003). It
// reads the newest 50,000 decks first. Then it reads the feed in slices, in
// a random order: one slice for each set, and for a set with more decks than
// two queries can read, one slice for each combination of three houses. It
// reads each slice oldest first, so a page keeps its decks while Master Vault
// adds new decks at the end, and it saves the page after each request. The
// slice is done when the stored pages reach the feed's count for the slice.
// It continues a stopped crawl from the crawl's state.
func Decks(
	ctx context.Context,
	log *slog.Logger,
	client *mv.Client,
	c *raw.Crawl,
	cfg DecksConfig,
) error {
	if cfg.MaxPages == 0 {
		cfg.MaxPages = MaxFeedPages
	}
	if cfg.Rand == nil {
		cfg.Rand = rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	}
	st := &DecksState{}
	if err := c.State(st); err != nil {
		return err
	}
	if st.Slices == nil {
		plan(st, cfg)
	}
	for _, key := range resplit(st, cfg) {
		log.Info("split", "slice", key, "count", st.Slices[key].Count)
	}
	if err := c.Checkpoint(st); err != nil {
		return err
	}
	if err := newest(ctx, log, client, c, st, cfg); err != nil {
		return err
	}
	for i := 0; i < len(st.Order); i++ {
		key := st.Order[i]
		sl := st.Slices[key]
		if sl.Done {
			continue
		}
		if err := readSlice(ctx, log, client, c, st, key, i, cfg); err != nil {
			return fmt.Errorf("slice %s: %w", key, err)
		}
	}
	log.Info("decks crawl done", "slices", len(st.Order), "decks", c.Manifest.Decks)
	return c.Checkpoint(st)
}

// plan makes one slice for each set, in a random order.
func plan(st *DecksState, cfg DecksConfig) {
	st.Slices = map[string]*SliceState{}
	for _, s := range sets.All {
		sl := &SliceState{Expansion: s.Expansion}
		if seed, ok := cfg.Seed[s.Slug]; ok {
			sl.Asc, sl.Count, sl.Stored = seed.Asc, seed.Count, seed.Stored
			sl.AscDone = seed.AscDone
		}
		st.Slices[s.Slug] = sl
		st.Order = append(st.Order, s.Slug)
	}
	cfg.Rand.Shuffle(len(st.Order), func(i, j int) {
		st.Order[i], st.Order[j] = st.Order[j], st.Order[i]
	})
}

// resplit splits each set slice that is too large for two queries at the
// page limit, also a slice that is done. A crawl that started with a higher
// limit kept such a slice whole and stopped at the limit, so it missed
// decks. It returns the keys of the slices that it split.
func resplit(st *DecksState, cfg DecksConfig) []string {
	var out []string
	for i := 0; i < len(st.Order); i++ {
		key := st.Order[i]
		sl := st.Slices[key]
		if len(sl.Houses) > 0 || sl.Split || sl.Count <= 2*cfg.MaxPages*mv.PageSize {
			continue
		}
		if split(st, key, i, cfg) {
			sl.Short = false
			out = append(out, key)
		}
	}
	return out
}

// newest reads the newest decks of the whole feed, up to the page limit.
func newest(
	ctx context.Context,
	log *slog.Logger,
	client *mv.Client,
	c *raw.Crawl,
	st *DecksState,
	cfg DecksConfig,
) error {
	for !st.NewestDone {
		if err := cfg.between(ctx); err != nil {
			return err
		}
		page := st.Newest + 1
		q := mv.FeedQuery{Page: page, Ordering: "-date"}
		p, err := client.Feed(ctx, q)
		if errors.Is(err, mv.ErrPastLimit) || errors.Is(err, mv.ErrNotFound) {
			st.NewestDone = true
			break
		}
		if err != nil {
			return err
		}
		if err := store(c, q, p); err != nil {
			return err
		}
		st.Newest = page
		if len(p.Decks) < mv.PageSize || page >= cfg.MaxPages {
			st.NewestDone = true
		}
		log.Info("newest", "page", page, "feed", p.Count, "decks", c.Manifest.Decks)
		if err := c.Checkpoint(st); err != nil {
			return err
		}
	}
	return c.Checkpoint(st)
}

// readSlice reads one slice to its end. It splits a set slice that is too
// large for two queries.
func readSlice(
	ctx context.Context,
	log *slog.Logger,
	client *mv.Client,
	c *raw.Crawl,
	st *DecksState,
	key string,
	at int,
	cfg DecksConfig,
) error {
	sl := st.Slices[key]
	log.Info("slice", "slice", key, "asc", sl.Asc, "desc", sl.Desc, "count", sl.Count)
	for !sl.Done {
		if err := readPage(ctx, log, client, c, key, sl, cfg); err != nil {
			return err
		}
		if sl.Count > 2*cfg.MaxPages*mv.PageSize && len(sl.Houses) == 0 && !sl.Split {
			if split(st, key, at, cfg) {
				log.Info("split", "slice", key, "count", sl.Count,
					"houses", len(cfg.Houses[sl.Expansion]))
				return c.Checkpoint(st)
			}
			sl.Short = true
			log.Warn("slice too large and no houses to split it", "slice", key, "count", sl.Count)
		}
		if sl.AscDone && !sl.Done {
			sl.Done = sl.Desc >= descPages(sl, cfg.MaxPages)
		}
		if err := c.Checkpoint(st); err != nil {
			return err
		}
	}
	log.Info("slice done", "slice", key, "count", sl.Count, "stored", sl.Stored, "short", sl.Short)
	return nil
}

// readPage reads the next page of a slice: oldest first until the end or
// the page limit, then newest first.
func readPage(
	ctx context.Context,
	log *slog.Logger,
	client *mv.Client,
	c *raw.Crawl,
	key string,
	sl *SliceState,
	cfg DecksConfig,
) error {
	q := mv.FeedQuery{
		Expansion: sl.Expansion,
		Houses:    sl.Houses,
		Search:    sl.Search,
		Page:      sl.Asc + 1,
		Ordering:  "date",
	}
	if sl.AscDone {
		q.Page, q.Ordering = sl.Desc+1, "-date"
	}
	if err := cfg.between(ctx); err != nil {
		return err
	}
	p, err := client.Feed(ctx, q)
	if errors.Is(err, mv.ErrPastLimit) || errors.Is(err, mv.ErrNotFound) {
		sl.Done = sl.AscDone
		sl.AscDone = true
		return nil
	}
	if err != nil {
		return err
	}
	if err := cfg.write(c, q, p); err != nil {
		return err
	}
	sl.Count = p.Count
	sl.Stored += len(p.Decks)
	if sl.AscDone {
		sl.Desc = q.Page
	} else {
		sl.Asc = q.Page
		sl.AscDone = len(p.Decks) < mv.PageSize || sl.Asc*mv.PageSize >= sl.Count ||
			sl.Asc >= cfg.MaxPages
	}
	log.Info("page",
		"slice", key, "order", q.Ordering, "page", q.Page, "count", sl.Count,
		"stored", sl.Stored, "decks", c.Manifest.Decks,
	)
	return nil
}

// descPages returns the number of newest-first pages that a slice needs.
// The oldest-first pages reached Asc*PageSize decks. The newest-first pages
// read the rest with one page of overlap, so a deck that moves between pages
// is not lost. A slice that needs more than the page limit is short.
func descPages(sl *SliceState, maxPages int) int {
	rest := sl.Count - sl.Asc*mv.PageSize
	if rest <= 0 {
		return 0
	}
	need := (rest+mv.PageSize-1)/mv.PageSize + 1
	if need > maxPages {
		sl.Short = true
		return maxPages
	}
	return need
}

// split replaces a set slice with one slice for each combination of three of
// the set's houses. The new slices go to random places after the current
// one. It reports false when the set has fewer than three houses.
func split(st *DecksState, key string, at int, cfg DecksConfig) bool {
	sl := st.Slices[key]
	houses := slices.Clone(cfg.Houses[sl.Expansion])
	slices.Sort(houses)
	if len(houses) < 3 {
		return false
	}
	sl.Split, sl.Done = true, true
	for i := range houses {
		for j := i + 1; j < len(houses); j++ {
			for k := j + 1; k < len(houses); k++ {
				h := []string{houses[i], houses[j], houses[k]}
				hk := key + "/" + strings.Join(h, ",")
				st.Slices[hk] = &SliceState{Expansion: sl.Expansion, Houses: h}
				pos := at + 1 + cfg.Rand.IntN(len(st.Order)-at)
				st.Order = slices.Insert(st.Order, pos, hk)
			}
		}
	}
	return true
}

// store writes the decks of a feed page with their place in the query, and
// the linked objects of the page.
func store(c *raw.Crawl, q mv.FeedQuery, p *mv.Page) error {
	if err := c.WriteFeed("en", feedPos(q, p), p.Decks, nil); err != nil {
		return err
	}
	_, err := c.PutLinked("en", p.Linked)
	return err
}

// feedPos returns the place of a feed page in raw form.
func feedPos(q mv.FeedQuery, p *mv.Page) raw.FeedPos {
	return raw.FeedPos{
		Expansion: q.Expansion, Houses: q.Houses, Search: q.Search,
		Ordering: q.Ordering, Page: q.Page, Count: p.Count,
	}
}

// queuePoll is the time between two reads of the refresh queue while the
// scheduler has no work (Scheduler.Run).
const queuePoll = 15 * time.Second

// tailMaxPages is the most pages that one tail round reads. The known decks
// leave out the dump crawl, so a tail that starts behind could page deep
// through decks that only the dump has. The feed backfill reads the decks
// past the cap.
const tailMaxPages = 30

// Known is a set of deck IDs that the tail knows.
type Known interface {
	Has(id string) bool
	Add(id string)
}

// KnownMap is a Known in a map.
type KnownMap map[string]bool

// Has reports whether the set has a deck.
func (k KnownMap) Has(id string) bool { return k[id] }

// Add adds a deck.
func (k KnownMap) Add(id string) { k[id] = true }

// tailRound reads the newest pages until a page has no new deck, or for
// tailMaxPages pages. It returns the number of new decks.
func tailRound(
	ctx context.Context,
	client *mv.Client,
	c *raw.Crawl,
	known Known,
	cfg DecksConfig,
) (int, error) {
	added, _, err := TailFrom(ctx, client, c, known, cfg, 1, tailMaxPages)
	return added, err
}

// TailFrom reads the feed pages newest first from page from into the crawl,
// for at most maxPages pages. It stops at a page that gives no new deck and
// no new place (DecksConfig.TakeUnplaced), or at the end of the feed. It
// returns the new decks, and the page to go on from: 0 when it stopped
// before the page limit. data.keyforge.cards runs it with the known decks of
// the deck catalog, and goes on from the returned page in its next run.
func TailFrom(
	ctx context.Context,
	client *mv.Client,
	c *raw.Crawl,
	known Known,
	cfg DecksConfig,
	from, maxPages int,
) (int, int, error) {
	added := 0
	for page := from; page < from+maxPages; page++ {
		if err := cfg.between(ctx); err != nil {
			return added, page, err
		}
		q := mv.FeedQuery{Page: page, Ordering: "-date"}
		p, err := client.Feed(ctx, q)
		if errors.Is(err, mv.ErrPastLimit) || errors.Is(err, mv.ErrNotFound) {
			return added, 0, nil
		}
		if err != nil {
			return added, page, err
		}
		fresh, places, err := writeTailPage(c, q, p, known, cfg)
		if err != nil {
			return added, page, err
		}
		if _, err := c.PutLinked("en", p.Linked); err != nil {
			return added, page, err
		}
		if err := c.Checkpoint(nil); err != nil {
			return added, page, err
		}
		if cfg.Fresh != nil && len(fresh) > 0 {
			if err := cfg.Fresh(ctx, fresh); err != nil {
				return added, page, err
			}
		}
		added += len(fresh)
		if len(fresh)+len(places) == 0 || len(p.Decks) < mv.PageSize {
			return added, 0, nil
		}
	}
	return added, from + maxPages, nil
}

// writeTailPage writes the new decks of a tail page as feed records, and a
// place row for each known deck without a feed place. It returns both.
func writeTailPage(
	c *raw.Crawl,
	q mv.FeedQuery,
	p *mv.Page,
	known Known,
	cfg DecksConfig,
) ([]mv.Deck, []FeedOrder, error) {
	isNew := make([]bool, len(p.Decks))
	var fresh []mv.Deck
	var places []FeedOrder
	pos, at := feedPos(q, p), time.Now().UTC()
	for i, d := range p.Decks {
		switch {
		case !known.Has(d.ID):
			known.Add(d.ID)
			isNew[i] = true
			fresh = append(fresh, d)
		case cfg.TakeUnplaced != nil && cfg.TakeUnplaced(d.ID):
			fp := pos
			fp.Index = i
			places = append(places, FeedOrder{Deck: d.ID, Fetched: at, Feed: fp})
		}
	}
	keep := func(i int) bool { return isNew[i] }
	if err := c.WriteFeed("en", pos, p.Decks, keep); err != nil {
		return nil, nil, err
	}
	err := appendRows(filepath.Join(c.Dir(), FeedOrderFile), places)
	return fresh, places, err
}

func (cfg DecksConfig) write(c *raw.Crawl, q mv.FeedQuery, p *mv.Page) error {
	if cfg.Write == nil {
		return store(c, q, p)
	}
	return cfg.Write(c, q, p)
}

func (cfg DecksConfig) between(ctx context.Context) error {
	if cfg.Between == nil {
		return nil
	}
	return cfg.Between(ctx)
}
