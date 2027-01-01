package main

import (
	"bytes"
	"context"
	"log/slog"
	"slices"

	"github.com/dmikalova/keyforge-data/crawl"
	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
)

// probeExpansion is the set that the query of two houses uses: the largest,
// so the count tells a filter of both houses from any other.
const probeExpansion = 341

// runScored runs the scored slice crawl (crawl.ScoredSlices) in the crawl id
// with the shared client. list is the file or gs:// URL of the list that the
// dates job writes. First it sends one query of two houses, if it did not
// before (crawl.ProbeHouses).
func runScored(
	ctx context.Context,
	log *slog.Logger,
	store *raw.Store,
	client *mv.Client,
	id, list string,
	known map[string]bool,
	houses map[int][]string,
	between func(context.Context) error,
) error {
	c, err := store.OpenCrawl(id, crawl.ModeOrder)
	if err != nil {
		return err
	}
	if hs := slices.Clone(houses[probeExpansion]); len(hs) >= 2 {
		slices.Sort(hs)
		if err = crawl.ProbeHouses(ctx, log, client, c, probeExpansion, hs[:2]); err != nil {
			return joinClose(err, c)
		}
	}
	cfg := crawl.ScoredConfig{
		Between: between, Known: crawl.KnownMap(known),
		List: func(ctx context.Context) ([]crawl.ListedSlice, error) {
			b, err := readObject(ctx, list)
			if err != nil {
				return nil, err
			}
			var out []crawl.ListedSlice
			for s, err := range crawl.ReadSliceList(bytes.NewReader(b)) {
				if err != nil {
					return nil, err
				}
				out = append(out, s)
			}
			return out, nil
		},
	}
	return joinClose(crawl.ScoredSlices(ctx, log, client, c, cfg), c)
}

func joinClose(err error, c *raw.Crawl) error {
	if cerr := c.Close(nil, false); err == nil {
		return cerr
	}
	return err
}
