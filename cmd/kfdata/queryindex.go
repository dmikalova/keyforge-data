package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"time"

	"github.com/dmikalova/keyforge-data/deckindex"
)

// queryIndex loads a snapshot file and runs deck queries on it. It prints
// the load time, the heap, and the time and the first decks of each query,
// for the benchmarks of ADR 0009.
func queryIndex(ctx context.Context, log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("query-index", flag.ContinueOnError)
	in := fs.String("in", "", "snapshot file")
	limit := fs.Int("limit", 5, "decks to print for each query")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" {
		return errors.New("query-index needs -in")
	}
	start := time.Now()
	f, err := os.Open(*in)
	if err != nil {
		return err
	}
	x, err := deckindex.Load(f)
	_ = f.Close()
	if err != nil {
		return err
	}
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	h := x.Header()
	log.Info("loaded", "decks", h.Decks, "took", time.Since(start).Round(time.Millisecond),
		"heapMiB", ms.HeapAlloc>>20)
	for _, q := range fs.Args() {
		t := time.Now()
		r, err := x.Search(ctx, q, 0, *limit)
		if err != nil {
			fmt.Printf("%s\n  error: %v\n", q, err)
			continue
		}
		first := time.Since(t)
		t = time.Now()
		if _, err := x.Search(ctx, q, 0, *limit); err != nil {
			return err
		}
		fmt.Printf("%s\n  canonical: %s\n  total: %d  first: %s  cached: %s\n",
			q, r.Query.String(), r.Total, first.Round(time.Microsecond),
			time.Since(t).Round(time.Microsecond))
		for _, d := range r.Decks {
			fmt.Printf("  - %s  %s  %s %v\n", d.ID, d.Name, d.Set.Code, d.Houses)
		}
	}
	return nil
}
