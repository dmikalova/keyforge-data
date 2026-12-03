package main

import (
	"bufio"
	"encoding/json/v2"
	"errors"
	"flag"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/dmikalova/keyforge-data/crawl"
	"github.com/dmikalova/keyforge-data/raw"
)

// feedOrder writes the recovered feed places of a crawl's records from
// before raw.Record.Feed (crawl.FeedOrderFile in the crawl directory). A
// Decks crawl needs its log (-log, journalctl -o cat). A FeedSets crawl
// needs only its state.
func feedOrder(log *slog.Logger, store *raw.Store, args []string) error {
	fs := flag.NewFlagSet("feed-order", flag.ContinueOnError)
	id := fs.String("crawl", "decks", "crawl ID")
	logFile := fs.String("log", "", "the crawl log, for a decks crawl")
	if err := fs.Parse(args); err != nil {
		return err
	}
	mode, err := store.CrawlMode(*id)
	if err != nil {
		return err
	}
	var (
		out []crawl.FeedOrder
		rep crawl.FeedOrderReport
	)
	switch mode {
	case crawl.ModeDecks:
		if *logFile == "" {
			return errors.New("a decks crawl needs -log")
		}
		f, err := os.Open(*logFile)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		out, rep, err = crawl.RecoverDeckOrder(store.Records(*id), f)
		if err != nil {
			return err
		}
	case crawl.ModeFeedSets:
		// Read the manifest, not OpenCrawl: opening a crawl writes to it.
		b, err := os.ReadFile(filepath.Join(store.Root, "crawls", *id, "manifest.json"))
		if err != nil {
			return err
		}
		var m struct {
			State crawl.FeedSetsState `json:"state"`
		}
		if err := json.Unmarshal(b, &m); err != nil {
			return err
		}
		out, rep, err = crawl.RecoverSetsOrder(store.Records(*id), m.State)
		if err != nil {
			return err
		}
	default:
		return errors.New("feed-order reads a decks or a feed-sets crawl, not " + mode)
	}
	path := filepath.Join(store.Root, "crawls", *id, crawl.FeedOrderFile)
	if err := writeFeedOrder(path, out); err != nil {
		return err
	}
	log.Info("feed order", "crawl", *id, "pages", rep.Pages, "decks", rep.Decks,
		"unmatched", len(rep.Unmatched), "skipped_lines", rep.Skipped, "out", path)
	for _, t := range rep.Unmatched {
		log.Warn("page with no log line", "fetched", t)
	}
	return nil
}

func writeFeedOrder(path string, out []crawl.FeedOrder) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	for _, o := range out {
		b, err := json.Marshal(o)
		if err != nil {
			return errors.Join(err, f.Close())
		}
		_, _ = w.Write(b)
		_ = w.WriteByte('\n')
	}
	return errors.Join(w.Flush(), f.Close())
}
