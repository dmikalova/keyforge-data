package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"hash/crc32"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/raw"
	"github.com/dmikalova/keyforge-data/rawpush"
)

// defaultLive is the prefix of the records of data.keyforge.cards.
const defaultLive = "gs://mklv-keyforge-cards/raw/mv-live"

// foldStage is the directory of the raw store where a fold downloads a
// crawl. The push skips a dot directory.
const foldStage = ".fold"

// defaultSettle is the time without a change after which a crawl is settled:
// the compaction can rewrite it, and a fold can take it from the bucket. The
// service pulls the crawls that changed in the day before its snapshot
// (resumeMargin), and the snapshot is built each day.
const defaultSettle = 72 * time.Hour

// compactCmd compacts the raw store once (amendment of 2026-12-31 in ADR
// 0002).
func compactCmd(ctx context.Context, log *slog.Logger, store *raw.Store, args []string) error {
	fs := flag.NewFlagSet("compact", flag.ContinueOnError)
	settle := fs.Duration(
		"settle",
		defaultSettle,
		"rewrite only a crawl without a change for this long",
	)
	dry := fs.Bool("dry-run", false, "count what would go, and write nothing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	_ = ctx
	return compactOnce(log, store, *settle, *dry)
}

func compactOnce(log *slog.Logger, store *raw.Store, settle time.Duration, dry bool) error {
	start := time.Now()
	st, err := store.Compact(raw.CompactOptions{Settle: settle, DryRun: dry, Log: log})
	log.Info("compact",
		"dryRun", dry,
		"crawls", st.Crawls, "settled", st.Settled, "rewritten", st.Rewritten,
		"recordsBefore", st.Records, "recordsAfter", st.Kept,
		"repeats", st.Repeats, "dumpRecords", st.Dumps, "patched", st.Patched,
		"placesRows", st.PlacesRows,
		"bytesBefore", st.BytesBefore, "bytesAfter", st.BytesAfter,
		"took", time.Since(start).Round(time.Second))
	return err
}

// foldLiveCmd copies the crawls of data.keyforge.cards from the bucket into
// the raw store, and deletes them from the bucket.
func foldLiveCmd(ctx context.Context, log *slog.Logger, store *raw.Store, args []string) error {
	fs := flag.NewFlagSet("fold-live", flag.ContinueOnError)
	live := fs.String("live", defaultLive, "gs:// prefix of the records of data.keyforge.cards")
	liveDir := fs.String("live-dir", "", "local copy of -live to clean up after a fold")
	settle := fs.Duration(
		"settle",
		defaultSettle,
		"fold only a crawl without a change for this long",
	)
	del := fs.Bool("delete", false, "delete the folded crawls from the bucket")
	dry := fs.Bool("dry-run", false, "count the crawls to fold, and write nothing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	p, err := rawpush.New(ctx, *live, filepath.Join(store.Root, foldStage), log)
	if err != nil {
		return err
	}
	_, err = foldLive(
		ctx,
		log,
		store,
		p,
		foldOptions{liveDir: *liveDir, settle: *settle, del: *del, dry: *dry},
	)
	return err
}

// liveCrawl is the objects of one crawl of the live prefix.
type liveCrawl struct {
	id      string
	objects []rawpush.Object
	updated time.Time
}

// liveCrawls groups the objects of the prefix by crawl, in the order of the
// crawl IDs. It leaves out the files that are not in a crawl.
func liveCrawls(objs []rawpush.Object) []liveCrawl {
	byID := map[string]*liveCrawl{}
	for _, o := range objs {
		id, ok := crawlOf(o.Rel)
		if !ok {
			continue
		}
		c := byID[id]
		if c == nil {
			c = &liveCrawl{id: id}
			byID[id] = c
		}
		c.objects = append(c.objects, o)
		if o.Updated.After(c.updated) {
			c.updated = o.Updated
		}
	}
	out := make([]liveCrawl, 0, len(byID))
	for _, c := range byID {
		out = append(out, *c)
	}
	slices.SortFunc(out, func(a, b liveCrawl) int { return strings.Compare(a.id, b.id) })
	return out
}

// FoldStats are the numbers of one fold.
type FoldStats struct {
	Crawls  int // crawls in the bucket
	Folded  int // crawls copied into the store
	Deleted int // objects deleted from the bucket
	Bytes   int64
	Skipped int // crawls that changed in the last settle time
	Kept    int // crawls that the store has with other content: left in the bucket
}

// foldOptions are the settings of foldLive.
type foldOptions struct {
	liveDir string
	settle  time.Duration
	del     bool
	// dry counts the crawls that a fold would take, and changes nothing.
	dry bool
}

// foldLive copies each settled crawl of the live prefix into the raw store.
// With del set, it deletes a crawl from the bucket, and from the local copy
// liveDir, after the store has every file with the same size and CRC32C.
func foldLive(
	ctx context.Context,
	log *slog.Logger,
	store *raw.Store,
	p *rawpush.Pusher,
	opt foldOptions,
) (FoldStats, error) {
	var st FoldStats
	objs, err := p.List(ctx)
	if err != nil {
		return st, fmt.Errorf("list the live crawls: %w", err)
	}
	now := time.Now()
	for _, c := range liveCrawls(objs) {
		st.Crawls++
		if now.Sub(c.updated) < opt.settle {
			st.Skipped++
			continue
		}
		if err := foldCrawl(ctx, log, store, p, opt, c, &st); err != nil {
			return st, err
		}
	}
	log.Info("fold live", "crawls", st.Crawls, "folded", st.Folded, "deleted", st.Deleted,
		"bytes", st.Bytes, "notSettled", st.Skipped, "kept", st.Kept,
		"delete", opt.del, "dryRun", opt.dry)
	return st, nil
}

// foldCrawl folds one settled crawl.
func foldCrawl(
	ctx context.Context,
	log *slog.Logger,
	store *raw.Store,
	p *rawpush.Pusher,
	opt foldOptions,
	c liveCrawl,
	st *FoldStats,
) error {
	_, err := os.Stat(filepath.Join(store.Root, "crawls", c.id))
	missing := errors.Is(err, fs.ErrNotExist)
	if opt.dry {
		if missing {
			st.Folded++
		}
		st.Bytes += c.size()
		return nil
	}
	if missing {
		if _, err := p.PullObjects(ctx, c.objects); err != nil {
			return fmt.Errorf("pull %s: %w", c.id, err)
		}
		if err := placeCrawl(store, p.Root, c); err != nil {
			return err
		}
		st.Folded++
		log.Info("fold live crawl", "crawl", c.id, "files", len(c.objects))
	}
	ok, err := sameAsBucket(store, c)
	if err != nil {
		return err
	}
	if !ok {
		// The store changed the crawl (a compaction) before the delete
		// finished, or the bucket has new files. Keep the bucket copy.
		st.Kept++
		log.Warn("live crawl differs from the bucket: kept", "crawl", c.id)
		return nil
	}
	st.Bytes += c.size()
	if !opt.del {
		return nil
	}
	rels := make([]string, len(c.objects))
	for i, o := range c.objects {
		rels[i] = o.Rel
	}
	n, err := p.Delete(ctx, rels)
	st.Deleted += n
	if err != nil || opt.liveDir == "" {
		return err
	}
	return os.RemoveAll(filepath.Join(opt.liveDir, "crawls", c.id))
}

// size returns the bytes of the objects of a crawl.
func (c liveCrawl) size() int64 {
	var n int64
	for _, o := range c.objects {
		n += o.Size
	}
	return n
}

// placeCrawl moves a downloaded crawl from the stage into the store. The
// rename is the last step, so the store has a whole crawl or none.
func placeCrawl(store *raw.Store, stage string, c liveCrawl) error {
	src := filepath.Join(stage, "crawls", c.id)
	dst := filepath.Join(store.Root, "crawls", c.id)
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	return os.Rename(src, dst)
}

// sameAsBucket reports whether the store has every object of a crawl with
// the size and the CRC32C that the bucket has.
func sameAsBucket(store *raw.Store, c liveCrawl) (bool, error) {
	table := crc32.MakeTable(crc32.Castagnoli)
	for _, o := range c.objects {
		f, err := os.Open(filepath.Join(store.Root, filepath.FromSlash(o.Rel)))
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		h := crc32.New(table)
		n, err := f.WriteTo(h)
		_ = f.Close()
		if err != nil {
			return false, err
		}
		if n != o.Size || h.Sum32() != o.CRC32C {
			return false, nil
		}
	}
	return true, nil
}

// tidyCmd runs the fold and the compaction each -every, or once.
func tidyCmd(ctx context.Context, log *slog.Logger, store *raw.Store, args []string) error {
	fs := flag.NewFlagSet("tidy", flag.ContinueOnError)
	live := fs.String("live", defaultLive, "gs:// prefix of the records of data.keyforge.cards")
	liveDir := fs.String("live-dir", "", "local copy of -live to clean up after a fold")
	settle := fs.Duration(
		"settle",
		defaultSettle,
		"touch only a crawl without a change for this long",
	)
	every := fs.Duration("every", 0, "run each this long; 0 runs once")
	del := fs.Bool("delete", false, "delete the folded crawls from the bucket")
	doCompact := fs.Bool("compact", false, "compact the raw store after the fold")
	dry := fs.Bool(
		"dry-run",
		false,
		"count what the fold and the compaction would do, and write nothing",
	)
	at := fs.String(
		"at",
		"",
		"with -every, start each run at this UTC time of the day, such as 04:00",
	)
	if err := fs.Parse(args); err != nil {
		return err
	}
	p, err := rawpush.New(ctx, *live, filepath.Join(store.Root, foldStage), log)
	if err != nil {
		return err
	}
	once := func() error {
		var errs []error
		if _, err := foldLive(ctx, log, store, p, foldOptions{
			liveDir: *liveDir, settle: *settle, del: *del, dry: *dry,
		}); err != nil {
			errs = append(errs, fmt.Errorf("fold: %w", err))
		} else if *doCompact || *dry {
			if err := compactOnce(log, store, *settle, *dry); err != nil {
				errs = append(errs, fmt.Errorf("compact: %w", err))
			}
		}
		return errors.Join(errs...)
	}
	if *every <= 0 {
		return once()
	}
	for {
		if err := once(); err != nil {
			log.Error("tidy", "err", err)
		}
		wait, err := untilNext(time.Now(), *every, *at)
		if err != nil {
			return err
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return nil
		case <-t.C:
		}
	}
}

// untilNext returns the time to the next run: every after the last one, or
// with at (HH:MM, UTC) the time to the next at.
func untilNext(now time.Time, every time.Duration, at string) (time.Duration, error) {
	if at == "" {
		return every, nil
	}
	clock, err := time.Parse("15:04", at)
	if err != nil {
		return 0, fmt.Errorf("tidy: -at %q: %w", at, err)
	}
	now = now.UTC()
	next := time.Date(
		now.Year(),
		now.Month(),
		now.Day(),
		clock.Hour(),
		clock.Minute(),
		0,
		0,
		time.UTC,
	)
	for !next.After(now) {
		next = next.Add(every)
	}
	return next.Sub(now), nil
}
