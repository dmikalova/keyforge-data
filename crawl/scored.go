package crawl

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
)

// ProbeFile is the file in the crawl directory with the answer of Master
// Vault to a feed query of two houses (ProbeHouses). The dates job reads it
// to decide if it plans slices of two houses.
const ProbeFile = "houses-probe.json"

// listEvery is the time between two reads of the slice list.
const (
	listEvery = time.Hour
	listRetry = 5 * time.Minute
	// maxFails is the number of slices in a row that may fail.
	maxFails = 3
)

// HousesProbe is the answer to the query of two houses.
type HousesProbe struct {
	Expansion int      `json:"expansion"`
	Houses    []string `json:"houses"`
	// Count is the deck count that Master Vault gave for the query. Error is
	// set if it refused the query.
	Count int    `json:"count"`
	Error string `json:"error,omitempty"`
	At    string `json:"at"`
}

// ReadProbe reads the probe file of a crawl directory. It returns nil if
// the crawler did not probe yet.
func ReadProbe(dir string) (*HousesProbe, error) {
	b, err := os.ReadFile(filepath.Join(dir, ProbeFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p := &HousesProbe{}
	return p, json.Unmarshal(b, p)
}

// ProbeHouses sends one feed query of two houses, one time for a crawl
// directory, and writes the answer to ProbeFile. A refusal is an answer; a
// stop of the context is not.
func ProbeHouses(
	ctx context.Context,
	log *slog.Logger,
	client *mv.Client,
	c *raw.Crawl,
	expansion int,
	houses []string,
) error {
	// An unreadable file is a probe that did not finish: ask again.
	if p, err := ReadProbe(c.Dir()); err == nil && p != nil {
		return nil
	}
	p := HousesProbe{Expansion: expansion, Houses: houses}
	page, err := client.Feed(ctx, mv.FeedQuery{
		Expansion: expansion, Houses: houses, Page: 1, Ordering: "date",
	})
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		p.Error = err.Error()
	default:
		p.Count = page.Count
	}
	p.At = time.Now().UTC().Format(time.RFC3339)
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	log.Info("houses probe", "expansion", expansion, "houses", houses,
		"count", p.Count, "error", p.Error)
	path := filepath.Join(c.Dir(), ProbeFile)
	if err := os.WriteFile(path+".tmp", b, 0o640); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// ScoredConfig sets ScoredSlices.
type ScoredConfig struct {
	OrderConfig
	// List returns the scored slice list, best first.
	List func(ctx context.Context) ([]ListedSlice, error)
	// Poll is the time between two idle rounds. Zero uses 15 seconds.
	Poll time.Duration
}

// ScoredSlices reads the slices of the scored list (ADR 0017, "den"; ADR
// 0003, amendment of 2026-12-31). It takes the first slice of the list that
// it has not read, and reads it in both orders with its linked cards: a deck
// gets its record and its place in one read. It finishes a slice before it
// takes the next, also when a newer list puts another slice first. The state
// is in the crawl c, so a restart goes on with the same slice. When the list
// has no slice to read, it serves Between and reads the list again after an
// hour. It runs until the context ends.
func ScoredSlices(
	ctx context.Context,
	log *slog.Logger,
	client *mv.Client,
	c *raw.Crawl,
	cfg ScoredConfig,
) error {
	if cfg.MaxPages == 0 {
		cfg.MaxPages = MaxFeedPages
	}
	if cfg.Poll == 0 {
		cfg.Poll = 15 * time.Second
	}
	st := &OrderState{}
	if err := c.State(st); err != nil {
		return err
	}
	dcfg := DecksConfig{
		MaxPages: cfg.MaxPages,
		Between:  cfg.Between,
		Write:    orderWriter(cfg.OrderConfig),
	}
	var ls listState
	fails := 0
	for {
		key := unfinished(st)
		if key == "" {
			next, rank := ls.next(ctx, log, cfg, st)
			if next == nil {
				if err := idle(ctx, cfg); err != nil {
					return err
				}
				continue
			}
			key = next.key()
			st.Order = append(st.Order, key)
			st.Slices[key] = next.state()
			log.Info("scored slice", "slice", key, "houses", next.Houses, "rank", rank,
				"count", next.Count, "open", next.Open, "priority", next.Priority,
				"hours", next.Hours, "pages", next.Pages)
			if err := c.Checkpoint(st); err != nil {
				return err
			}
		}
		err := readScored(ctx, log, client, c, st, key, dcfg)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			// The client retries what can pass. An error here is a refusal of
			// the query or a failed write: give up the slice, so a restart does
			// not send the same request again. Three in a row stop the crawl.
			fails++
			if fails >= maxFails {
				return fmt.Errorf("scored slice %s: %w", key, err)
			}
			log.Error("scored slice failed", "slice", key, "err", err)
			st.Slices[key].Done, st.Slices[key].Error = true, err.Error()
			if err := c.Checkpoint(st); err != nil {
				return err
			}
			continue
		}
		fails = 0
	}
}

// unfinished returns the key of the first slice of the state that is not
// done, or "".
func unfinished(st *OrderState) string {
	if st.Slices == nil {
		st.Slices = map[string]*SliceState{}
	}
	for _, k := range st.Order {
		if !st.Slices[k].Done {
			return k
		}
	}
	return ""
}

// nextListed returns the first slice of the list that the state does not
// have, and its rank in the list from 1.
func nextListed(st *OrderState, list []ListedSlice) (*ListedSlice, int) {
	for i := range list {
		if st.Slices[list[i].key()] == nil {
			return &list[i], i + 1
		}
	}
	return nil, 0
}

// idle serves the jobs that go before the backfill, and waits.
func idle(ctx context.Context, cfg ScoredConfig) error {
	if cfg.Between != nil {
		if err := cfg.Between(ctx); err != nil {
			return err
		}
	}
	t := time.NewTimer(cfg.Poll)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// readScored reads one slice of the state in both orders.
func readScored(
	ctx context.Context,
	log *slog.Logger,
	client *mv.Client,
	c *raw.Crawl,
	st *OrderState,
	key string,
	cfg DecksConfig,
) error {
	sl := st.Slices[key]
	for !sl.Done {
		if err := readPage(ctx, log, client, c, key, sl, cfg); err != nil {
			return err
		}
		if sl.AscDone && !sl.Done {
			sl.Done = sl.Desc >= descPages(sl, cfg.MaxPages)
		}
		if err := c.Checkpoint(st); err != nil {
			return err
		}
	}
	if sl.Short {
		log.Warn("scored slice larger than two queries", "slice", key, "count", sl.Count)
	}
	log.Info("scored slice done", "slice", key, "count", sl.Count, "stored", sl.Stored)
	return nil
}

// listState is the last list that the crawl read, and when.
type listState struct {
	list   []ListedSlice
	listed time.Time
}

// next reads the list again if it is an hour old, and returns the first
// slice of it that the state does not have, and its rank.
func (l *listState) next(
	ctx context.Context,
	log *slog.Logger,
	cfg ScoredConfig,
	st *OrderState,
) (*ListedSlice, int) {
	if l.listed.IsZero() || time.Since(l.listed) >= listEvery {
		list, err := cfg.List(ctx)
		if err != nil {
			// The last list stays in use, and the read tries again in 5
			// minutes. The job writes a new list each day.
			log.Warn("slice list", "err", err)
			l.listed = time.Now().Add(listRetry - listEvery)
		} else {
			l.list, l.listed = list, time.Now()
			log.Info("slice list", "slices", len(list))
		}
	}
	return nextListed(st, l.list)
}
