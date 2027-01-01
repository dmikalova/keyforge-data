package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/dmikalova/keyforge-data/crawl"
	"github.com/dmikalova/keyforge-data/dates"
	"github.com/dmikalova/keyforge-data/raw"
	"github.com/dmikalova/keyforge-data/rawpush"
	"github.com/dmikalova/keyforge-data/sources"
)

const (
	// defaultDates is the file of the registration dates (ADR 0017). Its
	// format is in the ADR, "The dates artifact".
	defaultDates = "gs://mklv-keyforge-data/dates/deck-dates.tsv.zst"
	// defaultProgress is progress.csv, one row for each day.
	defaultProgress = "gs://mklv-keyforge-data/dates/progress.csv"
	// defaultSlices is the scored slice list for the deck crawler of den.
	defaultSlices = "gs://mklv-keyforge-data/dates/slices.tsv.zst"
	// datesAt is the time of day (UTC) when the daily job runs, so that the
	// row of the day before is complete.
	datesAt = 30 * time.Minute
)

// datesFlags are the flags that the deck-dates and dates-check commands share.
type datesFlags struct {
	dok, counts, live, liveDir string
}

func (f *datesFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&f.dok, "dok", defaultDoK, "file or gs:// URL of the imported DoK decks")
	fs.StringVar(&f.counts, "counts", "", "registration counts file (default: the embedded file)")
	fs.StringVar(
		&f.live,
		"live",
		"",
		"bucket prefix of the records of data.keyforge.cards, to pull",
	)
	fs.StringVar(&f.liveDir, "live-dir", "/data/live", "local copy of -live")
}

// datesInput reads the model input: the raw stores, the DoK file and the
// anchors.
func (f *datesFlags) input(
	ctx context.Context,
	log *slog.Logger,
	store *raw.Store,
) (*dates.Input, error) {
	stores := []*raw.Store{store}
	if f.live != "" && f.liveDir == "" {
		return nil, errors.New("-live needs -live-dir")
	}
	if f.liveDir != "" {
		ls, err := raw.Open(f.liveDir)
		if err != nil {
			return nil, err
		}
		if f.live != "" {
			p, err := rawpush.New(ctx, f.live, f.liveDir, log)
			if err != nil {
				return nil, err
			}
			n, err := p.Pull(ctx)
			if err != nil {
				log.Error("pull the records of data.keyforge.cards", "err", err)
			}
			log.Info("live pulled", "files", n)
		}
		stores = append(stores, ls)
	}
	l := dates.NewLoader()
	for _, s := range stores {
		if err := l.AddStore(s); err != nil {
			return nil, err
		}
	}
	b, err := readObject(ctx, f.dok)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", f.dok, err)
	}
	matched, total, err := l.AddDoK(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	log.Info("dok read", "decks", total, "ours", matched)
	counts := sources.RegistrationCounts()
	if f.counts != "" {
		if counts, err = os.ReadFile(f.counts); err != nil {
			return nil, err
		}
	}
	anchors, err := dates.ReadCounts(bytes.NewReader(counts))
	if err != nil {
		return nil, err
	}
	starts, err := dates.ReadAnchors(bytes.NewReader(sources.RegistrationAnchors()))
	if err != nil {
		return nil, err
	}
	return l.Input(append(anchors, starts...)), nil
}

// deckDates runs the daily dates job (ADR 0017): the dates of all decks, and
// a row in progress.csv.
func deckDates(ctx context.Context, log *slog.Logger, store *raw.Store, args []string) error {
	fs := flag.NewFlagSet("deck-dates", flag.ContinueOnError)
	var f datesFlags
	f.register(fs)
	out := fs.String("out", defaultDates, "file or gs:// URL of the dates")
	progress := fs.String("progress", defaultProgress, "file or gs:// URL of progress.csv")
	slices := fs.String(
		"slices",
		defaultSlices,
		"file or gs:// URL of the scored slice list; empty turns it off",
	)
	probe := fs.String(
		"probe-crawl",
		"scored",
		"crawl of the deck crawler whose houses probe the list reads",
	)
	daily := fs.Bool(
		"daily",
		false,
		"run each day at 00:30 UTC, and now if the row of yesterday is missing",
	)
	if err := fs.Parse(args); err != nil {
		return err
	}
	once := func(day string) error {
		return datesOnce(ctx, log, store, &f, datesOut{*out, *progress, *slices, *probe}, day)
	}
	if !*daily {
		return once(time.Now().UTC().Format(time.DateOnly))
	}
	// At start, a missing slice list is a reason to run now: the crawler of den
	// waits for it.
	missing := *slices != ""
	if missing {
		_, err := readObject(ctx, *slices)
		missing = errors.Is(err, os.ErrNotExist)
	}
	for {
		yesterday := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
		rows, err := readProgress(ctx, *progress)
		if err == nil && (missing || len(rows) == 0 || rows[len(rows)-1].Date < yesterday) {
			missing = false
			// A failed run is logged. The next wake-up tries again.
			if err = once(yesterday); err != nil {
				log.Error("deck-dates", "err", err)
			}
		} else if err != nil {
			log.Error("deck-dates: read progress", "err", err)
		}
		now := time.Now().UTC()
		next := now.Truncate(24 * time.Hour).Add(24*time.Hour + datesAt)
		if err != nil {
			next = now.Add(15 * time.Minute)
		}
		t := time.NewTimer(next.Sub(now))
		select {
		case <-ctx.Done():
			t.Stop()
			return nil
		case <-t.C:
		}
	}
}

func datesOnce(
	ctx context.Context,
	log *slog.Logger,
	store *raw.Store,
	f *datesFlags,
	o datesOut,
	day string,
) error {
	start := time.Now()
	in, err := f.input(ctx, log, store)
	if err != nil {
		return err
	}
	res := dates.Run(in)
	var buf bytes.Buffer
	if err := dates.Write(&buf, in, res); err != nil {
		return err
	}
	if err := writeObject(ctx, o.dates, buf.Bytes()); err != nil {
		return err
	}
	if o.slices != "" {
		// A failed list does not stop the dates and the progress row.
		if err := writeSlices(ctx, log, store, in, res, o); err != nil {
			log.Error("slice list", "err", err)
		}
	}
	row := dates.Summarize(in, res, day)
	// The crawler of den and data.keyforge.cards each count their own requests.
	for _, dir := range []string{store.Root, f.liveDir} {
		if dir == "" {
			continue
		}
		if days, err := readRequestStats(filepath.Join(dir, requestsFile)); err == nil {
			if d := days[day]; d != nil {
				row.Requests += d.Requests
				row.Throttles += d.Throttles
			}
		}
	}
	rows, err := readProgress(ctx, o.progress)
	if err != nil {
		return err
	}
	var pb bytes.Buffer
	if err := dates.WriteProgress(&pb, dates.AddProgress(rows, row)); err != nil {
		return err
	}
	if err := writeObjectType(ctx, o.progress, pb.Bytes(), "text/csv"); err != nil {
		return err
	}
	log.Info("deck-dates", "decks", row.Decks, "feed places", row.FeedPlaces,
		"records", row.Records, "short bound", row.ShortBound, "bound hours", row.BoundHours,
		"violations", res.Violations, "overruled anchors", res.Conflicts,
		"bytes", buf.Len(), "took", time.Since(start).Round(time.Second))
	return nil
}

// readProgress reads progress.csv. A file that is not there has no rows.
func readProgress(ctx context.Context, src string) ([]dates.Progress, error) {
	b, err := readObject(ctx, src)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return dates.ReadProgress(bytes.NewReader(b))
}

// printProgress prints the last rows of progress.csv and the estimate of the
// end date.
func printProgress(ctx context.Context, src string, stdout io.Writer) {
	rows, err := readProgress(ctx, src)
	if err != nil {
		_, _ = fmt.Fprintf(stdout, "progress: not read: %v\n", err)
		return
	}
	if len(rows) == 0 {
		_, _ = fmt.Fprintln(stdout, "progress: no rows")
		return
	}
	_, _ = fmt.Fprintf(stdout, "progress (%s):\n", src)
	_, _ = fmt.Fprintf(stdout, "  %-10s %9s %9s %9s %9s %11s %8s %9s\n",
		"date", "decks", "places", "records", "short", "bound h", "requests", "throttles")
	for _, p := range rows[max(0, len(rows)-7):] {
		_, _ = fmt.Fprintf(stdout, "  %-10s %9d %9d %9d %9d %11d %8d %9d\n",
			p.Date, p.Decks, p.FeedPlaces, p.Records, p.ShortBound, p.BoundHours,
			p.Requests, p.Throttles)
	}
	if end, ok := dates.EndDate(rows, 7); ok {
		_, _ = fmt.Fprintf(
			stdout,
			"  end: every deck has a place and a record by %s (the last 7 days)\n",
			end.Format(time.DateOnly),
		)
	} else {
		_, _ = fmt.Fprintln(stdout, "  end: not known yet")
	}
}

// datesCheck checks the model against the real data: the sheet rows and the
// feed places (ADR 0017).
func datesCheck(
	ctx context.Context,
	log *slog.Logger,
	store *raw.Store,
	args []string,
	stdout io.Writer,
) error {
	fs := flag.NewFlagSet("dates-check", flag.ContinueOnError)
	var f datesFlags
	f.register(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	in, err := f.input(ctx, log, store)
	if err != nil {
		return err
	}
	res := dates.Run(in)
	row := dates.Summarize(in, res, "-")
	_, _ = fmt.Fprintf(
		stdout,
		"decks %d, feed places %d, records %d, bound <= 1h %d (%.1f%%), bound sum %d h\n",
		row.Decks,
		row.FeedPlaces,
		row.Records,
		row.ShortBound,
		100*float64(row.ShortBound)/float64(row.Decks),
		row.BoundHours,
	)
	_, _ = fmt.Fprintf(
		stdout,
		"feed neighbours out of order after the model: %d; anchors overruled by a DoK date: %d\n",
		res.Violations,
		res.Conflicts,
	)
	_, _ = fmt.Fprintln(
		stdout,
		"sheet rows, every second row held out; error = distance of the estimate from the interval between the row before and the row:",
	)
	for _, s := range dates.CheckSheets(in) {
		_, _ = fmt.Fprintf(
			stdout,
			"  set %-4d rows %-4d error median %-8v p90 %-10v estimate inside %5.1f%%, bound meets %5.1f%%\n",
			s.Set,
			s.Rows,
			s.Median.Round(time.Minute),
			s.P90.Round(time.Minute),
			100*s.Inside,
			100*s.Overlap,
		)
	}
	_, _ = fmt.Fprintln(stdout, "start of each set: decks that share the earliest estimate:")
	for _, s := range dates.CheckStarts(in) {
		_, _ = fmt.Fprintf(
			stdout,
			"  set %-4d decks %-8d earliest %s shared by %d\n",
			s.Set,
			s.Decks,
			time.Unix(s.First, 0).UTC().Format("2006-01-02 15:04"),
			s.Shared,
		)
	}
	if n, first := dates.FirstDay(in, 341, time.Date(2018, 11, 15, 14, 0, 0, 0, time.UTC)); n > 0 {
		_, _ = fmt.Fprintf(
			stdout,
			"Call of the Archons: %d decks in the first 24 hours from 2018-11-15 14:00Z, earliest %s\n",
			n,
			time.Unix(first, 0).UTC().Format("2006-01-02 15:04"),
		)
	}
	fd := dates.CheckFeed(in)
	_, _ = fmt.Fprintf(
		stdout,
		"feed places, model without them: %d neighbour pairs, %d in order (%.2f%%); "+
			"%d decks with a place, %d move more than 1h and %d more than 1d with them\n",
		fd.Pairs,
		fd.InOrder,
		100*float64(fd.InOrder)/float64(max(fd.Pairs, 1)),
		fd.Decks,
		fd.Moved,
		fd.Moved24,
	)
	return nil
}

// datesOut are the files that the daily job writes.
type datesOut struct {
	dates, progress, slices string
	// probe is the crawl of the deck crawler that has the answer of Master
	// Vault to a query of two houses.
	probe string
}

// writeSlices plans the scored slice list for the deck crawler of den, and
// writes it (ADR 0017, "den"). It plans slices of two houses if the crawler
// probed Master Vault and Master Vault accepted the query.
func writeSlices(
	ctx context.Context,
	log *slog.Logger,
	store *raw.Store,
	in *dates.Input,
	res *dates.Result,
	o datesOut,
) error {
	cfg := dates.DefaultSliceConfig()
	probe, err := crawl.ReadProbe(filepath.Join(store.Root, "crawls", o.probe))
	if err != nil {
		log.Warn("houses probe unreadable, no slices of two houses", "err", err)
	}
	if probe != nil {
		ok, local := dates.PairsAccepted(in, probe)
		cfg.Pairs = ok
		log.Info("houses probe", "houses", probe.Houses, "count", probe.Count,
			"ours", local, "error", probe.Error, "pairs", ok)
	}
	list := dates.PlanSlices(in, res, cfg)
	var buf bytes.Buffer
	if err := crawl.WriteSliceList(&buf, list); err != nil {
		return err
	}
	if err := writeObject(ctx, o.slices, buf.Bytes()); err != nil {
		return err
	}
	log.Info("slice list", "slices", len(list), "bytes", buf.Len())
	for i, s := range list[:min(5, len(list))] {
		log.Info("slice list", "rank", i+1, "expansion", s.Expansion, "houses", s.Houses,
			"search", s.Search, "count", s.Count, "open", s.Open, "priority", s.Priority,
			"hours", s.Hours, "pages", s.Pages)
	}
	return nil
}
