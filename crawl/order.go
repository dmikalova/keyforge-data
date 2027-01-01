package crawl

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
)

// ModeOrder is the manifest mode of the order crawl (OrderSlices).
const ModeOrder = "order"

// OrderDir is the directory in the order crawl with the order rows: one
// FeedOrder row for each deck of an order slice that the crawls already
// had. The file of each day is order/<YYYY-MM-DD>.jsonl, so the copy to the
// bucket uploads again only the file of the current day.
const OrderDir = "order"

// LeftFile is the file in the order crawl with the IDs of the decks that no
// order slice can reach, one for each line. The last plan writes it.
const LeftFile = "left.txt"

// OrderSlice is one planned order slice: the decks of a set whose name has
// the text Search.
type OrderSlice struct {
	Expansion int `json:"expansion"`
	// Houses filters the slice by houses: three houses, or two if Master
	// Vault accepts that (ScoredSlices). Empty has no house filter.
	Houses []string `json:"houses,omitempty"`
	Search string   `json:"search"`
	// Count is the local count of the plan (Fragment.Count).
	Count int `json:"count"`
}

// OrderPlan is one round of order slices, and the decks that still have no
// place.
type OrderPlan struct {
	Slices []OrderSlice
	// Open is the number of decks without a place before the round.
	Open int
	// Left are the decks without a place that no slice reaches.
	Left []string
}

// OrderState is the resume state of the order crawl.
type OrderState struct {
	// Round is the number of the current plan.
	Round int `json:"round"`
	// Open is the number of decks without a place when the round started.
	Open int `json:"open"`
	// Order is the order of the slice keys of the round.
	Order []string `json:"order"`
	// Slices are the slices of the round by key ("<expansion>/<search>").
	Slices map[string]*SliceState `json:"slices"`
	// Done is true when a plan has no slices, or a round gave no new place.
	Done bool `json:"done,omitempty"`
}

// OrderConfig sets the order crawl.
type OrderConfig struct {
	// MaxPages is the last page that one feed query returns.
	MaxPages int
	// Between runs before each feed page (DecksConfig.Between).
	Between func(ctx context.Context) error
	// Known are the decks that the crawls have. A deck of an order slice
	// that is not known gets a full record; a known deck gets an order row.
	Known Known
	// Plan makes the next round from the stored decks and places.
	Plan func(ctx context.Context) (OrderPlan, error)
	// Now returns the time. Nil uses time.Now. The tests set it.
	Now func() time.Time
}

// OrderSlices gives a place in a feed query to the decks that have none
// (ADR 0003, amendment of 2026-12-06). The Decks backfill reads each house
// slice from both ends, so the middle of a slice with more than 20,000
// decks has no place. An order slice is a feed query of one set with a
// name filter that matches at most 20,000 decks, so both orders read all
// of it. A deck name is random in its set, so the place of a deck in any
// slice gives its place in the set.
//
// Each round reads the slices of one plan. Then it makes a new plan from
// the places that the store has now. It stops when a plan has no slices,
// or when a round gives no new place.
func OrderSlices(
	ctx context.Context,
	log *slog.Logger,
	client *mv.Client,
	c *raw.Crawl,
	cfg OrderConfig,
) error {
	if cfg.MaxPages == 0 {
		cfg.MaxPages = MaxFeedPages
	}
	st := &OrderState{}
	if err := c.State(st); err != nil {
		return err
	}
	dcfg := DecksConfig{
		MaxPages: cfg.MaxPages,
		Between:  cfg.Between,
		Write:    orderWriter(cfg),
	}
	for !st.Done {
		if err := orderRound(ctx, log, client, c, st, dcfg); err != nil {
			return err
		}
		if err := nextRound(ctx, log, c, st, cfg); err != nil {
			return err
		}
	}
	log.Info("order crawl done", "round", st.Round, "open", st.Open)
	return c.Checkpoint(st)
}

// orderRound reads each slice of the round that is not done.
func orderRound(
	ctx context.Context,
	log *slog.Logger,
	client *mv.Client,
	c *raw.Crawl,
	st *OrderState,
	cfg DecksConfig,
) error {
	for _, key := range st.Order {
		sl := st.Slices[key]
		for !sl.Done {
			if err := readPage(ctx, log, client, c, key, sl, cfg); err != nil {
				return fmt.Errorf("order slice %s: %w", key, err)
			}
			if sl.AscDone && !sl.Done {
				sl.Done = sl.Desc >= descPages(sl, cfg.MaxPages)
			}
			if err := c.Checkpoint(st); err != nil {
				return err
			}
		}
		if sl.Short {
			log.Warn("order slice larger than two queries", "slice", key, "count", sl.Count)
		}
	}
	return nil
}

// nextRound makes the next plan. A round that gave no new place ends the
// crawl, so a filter that Master Vault reads in another way than the plan
// cannot loop.
func nextRound(
	ctx context.Context,
	log *slog.Logger,
	c *raw.Crawl,
	st *OrderState,
	cfg OrderConfig,
) error {
	plan, err := cfg.Plan(ctx)
	if err != nil {
		return fmt.Errorf("order plan: %w", err)
	}
	if err := writeLeft(c, plan.Left); err != nil {
		return err
	}
	log.Info("order plan",
		"round", st.Round+1, "slices", len(plan.Slices), "open", plan.Open,
		"left", len(plan.Left),
	)
	if len(plan.Slices) == 0 || (st.Round > 0 && plan.Open >= st.Open) {
		st.Done = true
		st.Open = plan.Open
		return c.Checkpoint(st)
	}
	st.Round++
	st.Open = plan.Open
	st.Order = nil
	st.Slices = map[string]*SliceState{}
	for _, s := range plan.Slices {
		key := s.key()
		st.Order = append(st.Order, key)
		st.Slices[key] = s.state()
	}
	return c.Checkpoint(st)
}

// orderWriter stores the decks of a page that the crawls do not have as
// feed records, and writes an order row for each other deck.
func orderWriter(cfg OrderConfig) func(*raw.Crawl, mv.FeedQuery, *mv.Page) error {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return func(c *raw.Crawl, q mv.FeedQuery, p *mv.Page) error {
		pos := feedPos(q, p)
		isNew := make([]bool, len(p.Decks))
		var rows []FeedOrder
		at := now().UTC()
		for i, d := range p.Decks {
			if cfg.Known.Has(d.ID) {
				fp := pos
				fp.Index = i
				rows = append(rows, FeedOrder{Deck: d.ID, Fetched: at, Feed: fp})
				continue
			}
			cfg.Known.Add(d.ID)
			isNew[i] = true
		}
		if err := c.WriteFeed(
			"en",
			pos,
			p.Decks,
			func(i int) bool { return isNew[i] },
		); err != nil {
			return err
		}
		if len(rows) < len(p.Decks) {
			if _, err := c.PutLinked("en", p.Linked); err != nil {
				return err
			}
		}
		return appendOrder(c.Dir(), at, rows)
	}
}

// appendOrder appends order rows to the file of the day.
func appendOrder(dir string, at time.Time, rows []FeedOrder) error {
	if len(rows) == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Join(dir, OrderDir), 0o750); err != nil {
		return err
	}
	return appendRows(filepath.Join(dir, OrderDir, at.Format(time.DateOnly)+".jsonl"), rows)
}

// appendRows appends rows to a JSON Lines file. No rows make no file.
func appendRows(path string, rows []FeedOrder) error {
	if len(rows) == 0 {
		return nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	for _, r := range rows {
		b, err := json.Marshal(r)
		if err != nil {
			return errors.Join(err, f.Close())
		}
		if _, err := w.Write(append(b, '\n')); err != nil {
			return errors.Join(err, f.Close())
		}
	}
	if err := w.Flush(); err != nil {
		return errors.Join(err, f.Close())
	}
	return errors.Join(f.Sync(), f.Close())
}

// writeLeft writes the decks that no slice reaches.
func writeLeft(c *raw.Crawl, left []string) error {
	path := filepath.Join(c.Dir(), LeftFile)
	if len(left) == 0 {
		err := os.Remove(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	return os.WriteFile(path, []byte(strings.Join(left, "\n")+"\n"), 0o640)
}

// OrderRows returns the order rows of an order crawl directory.
func OrderRows(dir string) iter.Seq2[FeedOrder, error] {
	return func(yield func(FeedOrder, error) bool) {
		files, err := filepath.Glob(filepath.Join(dir, OrderDir, "*.jsonl"))
		if err != nil {
			yield(FeedOrder{}, err)
			return
		}
		for _, path := range files {
			if !eachRow(path, yield) {
				return
			}
		}
	}
}

// SliceOrder returns the deck IDs of one slice of an order crawl, the oldest
// first, from its order rows and its feed records. A deck that both orders
// of the query gave is in the result one time.
func SliceOrder(store *raw.Store, id string, sl OrderSlice) ([]string, error) {
	ranks := map[string]int{}
	see := func(deck string, pos raw.FeedPos) {
		if pos.Expansion == sl.Expansion && pos.Search == sl.Search && len(pos.Houses) == 0 {
			if _, ok := ranks[deck]; !ok {
				ranks[deck] = pos.Rank(mv.PageSize)
			}
		}
	}
	for r, err := range raw.ReadPlaces(filepath.Join(store.Root, "crawls", id)) {
		if err != nil {
			return nil, err
		}
		if r.Placed() {
			see(r.Deck, r.Feed)
		}
	}
	for rec, err := range store.Records(id) {
		if err != nil {
			return nil, err
		}
		if rec.Feed == nil {
			continue
		}
		var d struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(rec.Deck, &d); err != nil {
			return nil, err
		}
		see(d.ID, *rec.Feed)
	}
	out := slices.Collect(maps.Keys(ranks))
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(cmp.Compare(ranks[a], ranks[b]), strings.Compare(a, b))
	})
	return out, nil
}

// ReadFeedOrder returns the rows of a FeedOrderFile. A missing file has no
// rows.
func ReadFeedOrder(path string) iter.Seq2[FeedOrder, error] {
	return func(yield func(FeedOrder, error) bool) {
		eachRow(path, yield)
	}
}

// eachRow yields the rows of one JSON Lines file. It reports false when
// yield stopped.
func eachRow(path string, yield func(FeedOrder, error) bool) bool {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	if err != nil {
		return yield(FeedOrder{}, err)
	}
	ok := scanRows(path, f, yield)
	if err := f.Close(); err != nil && ok {
		return yield(FeedOrder{}, err)
	}
	return ok
}

// scanRows yields the rows that f has.
func scanRows(path string, f *os.File, yield func(FeedOrder, error) bool) bool {
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var r FeedOrder
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			return yield(FeedOrder{}, fmt.Errorf("%s: %w", path, err))
		}
		if !yield(r, nil) {
			return false
		}
	}
	if err := sc.Err(); err != nil {
		return yield(FeedOrder{}, err)
	}
	return true
}
