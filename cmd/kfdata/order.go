package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"iter"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-data/crawl"
	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
	"github.com/dmikalova/keyforge-data/sets"
)

// orderSetsFirst are the sets that the order crawl reads first. Their old
// decks have the least Decks of KeyForge dates. The other sets follow in
// the order of sets.All.
var orderSetsFirst = []string{"callofthearchons", "ageofascension"}

// orderLimit is the most decks of one order slice: two queries at the page
// limit.
const orderLimit = 2 * crawl.MaxFeedPages * mv.PageSize

// runOrder runs the order crawl (crawl.OrderSlices) in the crawl id with
// the shared client.
func runOrder(
	ctx context.Context,
	log *slog.Logger,
	store *raw.Store,
	client *mv.Client,
	id string,
	known map[string]bool,
	between func(context.Context) error,
) error {
	c, err := store.OpenCrawl(id, crawl.ModeOrder)
	if err != nil {
		return err
	}
	cfg := crawl.OrderConfig{
		Between: between,
		Known:   crawl.KnownMap(known),
		Plan: func(context.Context) (crawl.OrderPlan, error) {
			return orderPlan(store)
		},
	}
	err = crawl.OrderSlices(ctx, log, client, c, cfg)
	return errors.Join(err, c.Close(nil, false))
}

// readSlices reads the given name slices (crawl.ReadSlices) in the crawl id
// with the shared client.
func readSlices(
	ctx context.Context,
	log *slog.Logger,
	store *raw.Store,
	client *mv.Client,
	id string,
	slices []crawl.OrderSlice,
	cfg crawl.OrderConfig,
) error {
	c, err := store.OpenCrawl(id, crawl.ModeOrder)
	if err != nil {
		return err
	}
	err = crawl.ReadSlices(ctx, log, client, c, slices, cfg)
	return errors.Join(err, c.Close(nil, false))
}

// planOrder prints the next order plan of each set, and reads nothing from
// Master Vault.
func planOrder(store *raw.Store, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("plan-order", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	bySet, err := orderDecks(store)
	if err != nil {
		return err
	}
	totalOpen, totalSlices, totalLeft := 0, 0, 0
	for _, s := range orderSets() {
		decks := bySet[s.Expansion]
		frags, left := crawl.PlanFragments(decks, orderLimit)
		open, pages := 0, 0
		for _, d := range decks {
			if !d.Placed {
				open++
			}
		}
		for _, f := range frags {
			pages += (f.Count+mv.PageSize-1)/mv.PageSize + 1
		}
		if open == 0 {
			continue
		}
		_, _ = fmt.Fprintf(stdout, "%-18s decks %8d open %8d slices %6d pages %8d left %6d\n",
			s.Slug, len(decks), open, len(frags), pages, len(left))
		totalOpen += open
		totalSlices += len(frags)
		totalLeft += len(left)
	}
	_, _ = fmt.Fprintf(stdout, "total open %d slices %d left %d\n",
		totalOpen, totalSlices, totalLeft)
	return nil
}

// orderPlan makes the next round of the order crawl: the fragments of each
// set, in the order of orderSets.
func orderPlan(store *raw.Store) (crawl.OrderPlan, error) {
	bySet, err := orderDecks(store)
	if err != nil {
		return crawl.OrderPlan{}, err
	}
	var plan crawl.OrderPlan
	for _, s := range orderSets() {
		decks := bySet[s.Expansion]
		for _, d := range decks {
			if !d.Placed {
				plan.Open++
			}
		}
		frags, left := crawl.PlanFragments(decks, orderLimit)
		for _, f := range frags {
			plan.Slices = append(plan.Slices, crawl.OrderSlice{
				Expansion: s.Expansion, Search: f.Search, Count: f.Count,
			})
		}
		plan.Left = append(plan.Left, left...)
	}
	return plan, nil
}

// orderSets returns the sets in the order of the order crawl.
func orderSets() []sets.Set {
	var out []sets.Set
	for _, slug := range orderSetsFirst {
		if s, ok := sets.BySlug(slug); ok {
			out = append(out, s)
		}
	}
	for _, s := range sets.All {
		if !slices.Contains(orderSetsFirst, s.Slug) {
			out = append(out, s)
		}
	}
	return out
}

// orderDecks returns every stored deck by expansion, with its name and
// whether it has a place in a feed query. The dump crawls give the names of
// the decks that the crawls did not fetch yet.
func orderDecks(store *raw.Store) (map[int][]crawl.OrderDeck, error) {
	type info struct {
		exp    int
		name   string
		placed bool
	}
	decks := map[string]*info{}
	err := eachDeck(store, true, func(rec raw.Record) error {
		var d struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			Expansion int    `json:"expansion"`
		}
		if err := json.Unmarshal(rec.Deck, &d); err != nil {
			return err
		}
		in := decks[d.ID]
		if in == nil {
			in = &info{exp: d.Expansion}
			decks[d.ID] = in
		}
		if in.name == "" {
			in.name = d.Name
		}
		in.placed = in.placed || rec.Feed != nil
		return nil
	})
	if err != nil {
		return nil, err
	}
	place := func(rows iter.Seq2[crawl.FeedOrder, error]) error {
		for r, err := range rows {
			if err != nil {
				return err
			}
			if in := decks[r.Deck]; in != nil {
				in.placed = true
			}
		}
		return nil
	}
	ids, err := store.Crawls()
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		dir := filepath.Join(store.Root, "crawls", id)
		if err := place(crawl.ReadFeedOrder(filepath.Join(dir, crawl.FeedOrderFile))); err != nil {
			return nil, err
		}
		if err := place(crawl.OrderRows(dir)); err != nil {
			return nil, err
		}
	}
	out := map[int][]crawl.OrderDeck{}
	for id, in := range decks {
		out[in.exp] = append(out[in.exp], crawl.OrderDeck{ID: id, Name: in.name, Placed: in.placed})
	}
	for _, ds := range out {
		slices.SortFunc(ds, func(a, b crawl.OrderDeck) int { return strings.Compare(a.ID, b.ID) })
	}
	return out, nil
}
