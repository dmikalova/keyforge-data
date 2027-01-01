// Command kfdata crawls Master Vault into the raw store and computes the
// cover decks.
//
// Usage:
//
//	kfdata [-root dir] crawl-sets [-crawl id] <set...|all>
//	kfdata [-root dir] crawl-decks [-crawl id] [-seed id] [-tail 10m]
//	kfdata [-root dir] build-index -out gs://bucket/prefix [-dataset url] [-every 1h]
//	kfdata [-root dir] publish-locales [-dataset url] [-every 1h]
//	kfdata diff-index a.kfdi.zst b.kfdi.zst
//	kfdata variant-stats -in a.kfdi.zst [-sample 10000] [-top 25] [-json file]
//	kfdata [-root dir] cover -crawl id <set...|all>
//	kfdata [-root dir] status [-crawl id]
//	kfdata [-root dir] report [-out file] [crawl...]
//	kfdata [-root dir] import-dump -db file -crawl id [-ids file]
//	kfdata serve [-live gs://bucket/prefix] [-index gs://bucket/prefix]
//
// crawl-sets scans the deck feed of each set and keeps the decks that add a
// card. cover writes sources/mv/cover/<set>.json from a crawl-sets crawl.
// crawl-decks -locales all fetches the cover decks in each language
// (crawl.Locales). A
// stopped crawl continues when you run the same command with the same crawl
// ID.
package main

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	_ "golang.org/x/image/webp"

	"github.com/dmikalova/keyforge-data/artists"
	"github.com/dmikalova/keyforge-data/crawl"
	"github.com/dmikalova/keyforge-data/distill"
	"github.com/dmikalova/keyforge-data/images"
	"github.com/dmikalova/keyforge-data/inspect"
	"github.com/dmikalova/keyforge-data/overrides"
	"github.com/dmikalova/keyforge-data/raw"
	"github.com/dmikalova/keyforge-data/sets"
)

// coverDir is where the cover files go, relative to the repository root.
const coverDir = "sources/mv/cover"

const usage = `usage: kfdata [-root dir] <command> [flags] [args]

commands:
  crawl-sets [-crawl id] <set...|all>   scan the deck feed of each set
  push gs://bucket/prefix               copy the raw store to a bucket
  compact [-settle D] [-dry-run]        remove repeats and dump records (ADR 0002)
  fold-live [-delete] [-live-dir DIR]   copy the crawls of data.keyforge.cards into the store
  tidy [-every D] [-delete] [-compact]  the fold and the compaction, each day
  crawl-decks [-crawl id] [-seed id] [-tail d]
  build-index -out gs://bucket/prefix|file [-dataset url|file]
                                        read every deck of the feed, then the new decks
  import-dump -db file -crawl id [-ids file]
                                        write the decks of a deck dump as records
  deck-dates [-daily] [-out file|gs://...] [-progress file|gs://...] [-live gs://...]
                                        make the registration dates of every deck (ADR 0017)
  dates-check [-dok file|gs://...] [-live gs://...]
                                        check the dates model against the sheets and the feed
  dok import -zip file [-out file|gs://...]
                                        keep the order and the dates of the DoK export
  dok check -slice 341/arch [-crawl id] [-dok file|gs://...]
                                        compare the order of a slice with the DoK order
  cover -crawl id <set...|all>          write the cover decks of each set
  deck-ids [-index url] -out file       write the deck IDs of the index as gzip JSON
  deck-prophecies [-index url] -out file
                                        write the prophecies of each deck as gzip JSON
  variant-stats -in file [-sample n] [-top n] [-json file]
                                        print the card variant counts of the decks
  status [-crawl id]                    print the state of the crawls
  plan-order                            print the next order plan of each set
  report [-out file] [crawl...]         write the raw data report
  gigantic -out file <base URL> <art URL>
                                        write a gigantic composite image
  fix-art -out file <blank URL> <art URL>
                                        put another printing's art under a blank image
  check-art [-workers n] [-english] [-write]  print the card images with a blank art box or a grey frame
  mv-report [-index src] [-out file]   write the Master Vault data errors for Ghost Galaxy
  same-cards [-index src] [-out file]  write the decks with the same cards (twin finder)
  serve [-live gs://...] [-index gs://...]
                                        run data.keyforge.cards: the refresh queue and the new decks
  scan-cards [-upload gs://bucket/prefix] [-preview dir] <scan.png...>
                                        find, identify, align and clean the cards of bed scans
  scan-sprites [-manifest f] [-upload gs://bucket/prefix]
                                        cut the enhancement sprites and the layout from the scans
  cardart-overlay -run tag [-houses a,b] stage...
                                        make the enhancement layers: prepare generate resume cut compose review publish serve
  icon-draft [-out dir] [-compare g/n,...] [name brief]
                                        draw 4 ideas for a new icon in our style, and the review page
  threads <todo|add|rules> ...           list and edit the curated threads of related cards
  overrides lint [-dataset f] [-art d]
                                        check the override files against the dataset and the art
  feed [-dataset f] [-old f] [-old-feed f]
                                        write data/latest.json and data/feed.xml for a new dataset
  distill [-out file] [-problems file] [-overrides dir] [-artists dir]
                                        write the dataset and its problems
  localize -locale l [-dataset f] [-out f] [-fills f]
                                        write the file of one language and the images to fill
  locales [-out f] <file...>             write the list of the published languages
  publish-locales [-dataset url|file] [-every d]
                                        publish the files and the images of each language
  artists-scan [-dataset file] [-ocr bin] [-dir dir] [-cache dir]
                                        OCR the artist of each printing without one
  groups <check|import|qr> ...           validate or import the local groups file (sources/groups)
  packets [-index f] [-decks f] [-ask dok.csv]
                                        infer the packets of the Menagerie decks
  packets-doc [-seeds dir] [-overrides dir] [-out f]
                                        write the packet rules as Markdown (docs/packets.md)
  aa-originals [-bucket gs://b] [-force] [-pause d] [set...]
                                        copy the Archon Arcana original card images as lossless WebP
  aa-glossary [-out f]                  write the Archon Arcana glossary pages and the timing chart
                                        to sources/rulings/archon-arcana-glossary.json
  artists-review [-show auto|kitty|inline|open|none] [-dir dir] [-cache dir]
                                        ask for the artists that the scan was not sure of
`

func report(store *raw.Store, args []string) error {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	out := fs.String("out", "tmp/data-report.md", "report file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ids := fs.Args()
	if len(ids) == 0 {
		var err error
		if ids, err = store.Crawls(); err != nil {
			return err
		}
	}
	f, err := os.Create(*out)
	if err != nil {
		return err
	}
	if err := inspect.Write(f, store, ids); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func main() {
	if err := runWithSignals(os.Args[1:]); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "kfdata:", err)
		os.Exit(1)
	}
}

// runWithSignals runs the command and cancels it on an interrupt, so a crawl
// saves its state before it stops.
func runWithSignals(args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return run(ctx, args, os.Stdout, os.Stderr)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("kfdata", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", "raw", "raw store directory")
	fs.Usage = func() { _, _ = io.WriteString(stderr, usage) }
	if err := fs.Parse(args); err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(stderr, nil))
	// Cloud Run runs the image without arguments, and K_SERVICE names the
	// service: the image is data.keyforge.cards there. The service keeps its
	// own store, so it opens no -root.
	if fs.NArg() == 0 && os.Getenv("K_SERVICE") != "" {
		return serveData(ctx, log, nil)
	}
	if fs.NArg() > 0 && fs.Arg(0) == "serve" {
		return serveData(ctx, log, fs.Args()[1:])
	}
	// The groups commands work on the groups file and need no raw store.
	if fs.NArg() > 0 && fs.Arg(0) == "groups" {
		return groupsCmd(fs.Args()[1:], stdout)
	}
	if fs.NArg() > 0 && fs.Arg(0) == "aa-originals" {
		return aaOriginals(ctx, log, fs.Args()[1:])
	}
	if fs.NArg() > 0 && fs.Arg(0) == "aa-glossary" {
		return aaGlossary(ctx, fs.Args()[1:], stdout)
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return errors.New("no command")
	}
	store, err := raw.Open(*root)
	if err != nil {
		return err
	}
	cmd, rest := fs.Arg(0), fs.Args()[1:]
	switch cmd {
	case "crawl-sets":
		return crawlSets(ctx, log, store, rest)
	case "push":
		return pushCmd(ctx, log, store, rest)
	case "compact":
		return compactCmd(ctx, log, store, rest)
	case "fold-live":
		return foldLiveCmd(ctx, log, store, rest)
	case "tidy":
		return tidyCmd(ctx, log, store, rest)
	case "crawl-decks":
		return crawlDecks(ctx, log, store, rest)
	case "mv-report":
		return mvReport(ctx, log, rest)
	case "same-cards":
		return sameCards(ctx, log, rest)
	case "deck-dates":
		return deckDates(ctx, log, store, rest)
	case "dates-check":
		return datesCheck(ctx, log, store, rest, stdout)
	case "dok":
		return dokCmd(ctx, log, store, rest, stdout)
	case "import-dump":
		return importDump(ctx, log, store, rest)
	case "build-index":
		return buildIndex(ctx, log, store, rest)
	case "query-index":
		return queryIndex(ctx, log, rest)
	case "variant-stats":
		return variantStats(ctx, log, rest, stdout)
	case "diff-index":
		return diffIndex(rest)
	case "deck-ids":
		return deckIDsCmd(ctx, log, rest)
	case "deck-prophecies":
		return deckPropheciesCmd(ctx, log, rest)
	case "cover":
		return cover(log, store, rest)
	case "status":
		return status(ctx, store, rest, stdout)
	case "report":
		return report(store, rest)
	case "gigantic":
		return giganticCmd(ctx, rest)
	case "fix-art":
		return fixArt(ctx, rest)
	case "check-art":
		return checkArt(ctx, rest, stdout)
	case "scan-cards":
		return scanCards(ctx, log, rest, stdout)
	case "scan-sprites":
		return scanSprites(ctx, log, rest, stdout)
	case "cardart-overlay":
		return cardartOverlayCmd(ctx, log, rest)
	case "icon-draft":
		return iconDraftCmd(ctx, log, rest)
	case "threads":
		return threadsCmd(rest, stdout)
	case "overrides":
		return overridesCmd(rest, stdout)
	case "feed":
		return feedCmd(rest, stdout)
	case "plan-order":
		return planOrder(store, rest, stdout)
	case "localize":
		return localizeCmd(ctx, store, rest, stdout)
	case "locales":
		return localesCmd(rest, stdout)
	case "publish-locales":
		return publishLocales(ctx, log, store, rest)
	case "packets":
		return packetsCmd(ctx, log, rest, stdout)
	case "packets-doc":
		return packetsDocCmd(rest)
	case "distill":
		return distillCmd(ctx, store, rest, stdout)
	case "artists-scan":
		return artistsScan(ctx, rest, stdout)
	case "artists-hints":
		return artistsHints(rest, stdout)
	case "artists-review":
		return artistsReview(rest, os.Stdin, stdout)
	default:
		fs.Usage()
		return fmt.Errorf("unknown command %q", cmd)
	}
}

func crawlSets(ctx context.Context, log *slog.Logger, store *raw.Store, args []string) error {
	fs := flag.NewFlagSet("crawl-sets", flag.ContinueOnError)
	id := fs.String("crawl", "sets-"+time.Now().UTC().Format("20060102"), "crawl ID")
	dir := fs.String("overrides", "overrides", "overrides directory with the unused card numbers")
	if err := fs.Parse(args); err != nil {
		return err
	}
	targets, err := sets.Select(fs.Args())
	if err != nil {
		return err
	}
	stop, err := stopRule(*dir)
	if err != nil {
		return err
	}
	c, err := store.OpenCrawl(*id, crawl.ModeFeedSets)
	if err != nil {
		return err
	}
	log.Info("crawl", "id", *id, "dir", c.Dir())
	runErr := crawl.FeedSets(ctx, log, pacedClient(log, store.Root), c, targets, stop)
	state := crawl.FeedSetsState{}
	if err := c.State(&state); err != nil {
		return errors.Join(runErr, err)
	}
	done := runErr == nil
	for _, s := range targets {
		if st := state[s.Slug]; st == nil || !st.Done {
			done = false
		}
	}
	return errors.Join(runErr, c.Close(state, done))
}

func cover(log *slog.Logger, store *raw.Store, args []string) error {
	fs := flag.NewFlagSet("cover", flag.ContinueOnError)
	id := fs.String("crawl", "", "crawl-sets crawl ID")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *id == "" {
		return errors.New("cover needs -crawl")
	}
	targets, err := sets.Select(fs.Args())
	if err != nil {
		return err
	}
	if err := os.MkdirAll(coverDir, 0o750); err != nil {
		return err
	}
	for _, s := range targets {
		cv, err := crawl.ComputeCover(store, *id, s)
		if err != nil {
			return fmt.Errorf("cover %s: %w", s.Slug, err)
		}
		path := filepath.Join(coverDir, s.Slug+".json")
		b, err := json.Marshal(cv, jsontext.WithIndent("  "))
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, append(b, '\n'), 0o600); err != nil {
			return err
		}
		log.Info("cover", "set", s.Slug, "cards", cv.Cards, "decks", len(cv.Decks), "file", path)
	}
	return nil
}

func status(ctx context.Context, store *raw.Store, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	id := fs.String("crawl", "", "crawl ID; empty lists every crawl")
	progress := fs.String(
		"progress",
		defaultProgress,
		"progress.csv of the dates job, or empty for none",
	)
	if err := fs.Parse(args); err != nil {
		return err
	}
	ids := []string{*id}
	if *id == "" {
		var err error
		if ids, err = store.Crawls(); err != nil {
			return err
		}
	}
	for _, cid := range ids {
		b, err := os.ReadFile(filepath.Join(store.Root, "crawls", cid, "manifest.json"))
		if err != nil {
			return err
		}
		var m raw.Manifest
		if err := json.Unmarshal(b, &m); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "%s  mode=%s decks=%d shards=%d done=%t updated=%s\n",
			m.ID, m.Mode, m.Decks, len(m.Shards), m.Done, m.Updated.Format(time.RFC3339))
		if m.Mode != crawl.ModeFeedSets {
			continue
		}
		var st crawl.FeedSetsState
		if err := json.Unmarshal(m.State, &st); err != nil {
			return err
		}
		for _, s := range sets.All {
			if x := st[s.Slug]; x != nil {
				_, _ = fmt.Fprintf(stdout, "  %-20s page=%-5d kept=%-4d cards=%-4d done=%t %s\n",
					s.Slug, x.Page, x.Kept, len(x.Seen), x.Done, x.Reason)
			}
		}
	}
	if *progress != "" {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		printProgress(ctx, *progress, stdout)
	}
	return nil
}

func distillCmd(ctx context.Context, store *raw.Store, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("distill", flag.ContinueOnError)
	out := fs.String("out", "tmp/cards.json", "dataset file")
	problemsOut := fs.String("problems", "docs/dataset-problems.md", "problems file")
	problemsJSON := fs.String("problems-json", "tmp/problems.json", "problems file as JSON")
	overridesDir := fs.String("overrides", "overrides", "overrides directory")
	artistsDir := fs.String("artists", "overrides", "overrides directory with the artists")
	if err := fs.Parse(args); err != nil {
		return err
	}
	printingArtists, err := artists.Load(*artistsDir)
	if err != nil {
		return err
	}
	aliases, err := artists.LoadAliases(*artistsDir)
	if err != nil {
		return err
	}
	aliases.CanonicalAll(printingArtists)
	cards, err := distill.LoadCards(store)
	if err != nil {
		return err
	}
	decks, deckSets, err := distill.LoadDecks(store)
	if err != nil {
		return err
	}
	overrides, err := distill.LoadOverrides(*overridesDir)
	if err != nil {
		return err
	}
	images, err := distill.ListImages(ctx, &http.Client{Timeout: time.Minute})
	if err != nil {
		return err
	}
	d, problems := distill.Run(distill.Input{
		Cards:         cards,
		Images:        images,
		Overrides:     overrides,
		Artists:       printingArtists,
		ArtistAliases: aliases,
		Decks:         decks,
		DeckSets:      deckSets,
		Now:           time.Now(),
	})
	b, err := json.Marshal(d, json.Deterministic(true))
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, b, 0o600); err != nil {
		return err
	}
	pj, err := json.Marshal(problems)
	if err != nil {
		return err
	}
	if err := os.WriteFile(*problemsJSON, pj, 0o600); err != nil {
		return err
	}
	f, err := os.Create(*problemsOut)
	if err != nil {
		return err
	}
	if err := distill.WriteProblems(f, d.Version, problems); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "version %s: %d cards, %d sets, %d problems\n",
		d.Version, len(d.Cards), len(d.Sets), len(problems))
	return err
}

// giganticCmd downloads the two halves of a gigantic creature and writes
// the composite card tile as a PNG.
func giganticCmd(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("gigantic", flag.ContinueOnError)
	out := fs.String("out", "", "PNG file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 || *out == "" {
		return errors.New("usage: gigantic -out file.png <base URL> <art URL>")
	}
	client := &http.Client{Timeout: time.Minute}
	var halves [2]image.Image
	for i, u := range fs.Args() {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		img, err := png.Decode(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", u, err)
		}
		halves[i] = img
	}
	f, err := os.Create(*out)
	if err != nil {
		return err
	}
	if err := png.Encode(f, images.Gigantic(halves[0], halves[1])); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// fetchImage downloads and decodes a PNG or webp image.
func fetchImage(ctx context.Context, client *http.Client, u string) (image.Image, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(resp.Status)
	}
	img, _, err := image.Decode(resp.Body)
	return img, err
}

// fixArt puts the art of another printing under an image with a blank art
// box, and writes a PNG.
func fixArt(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("fix-art", flag.ContinueOnError)
	out := fs.String("out", "", "PNG file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 || *out == "" {
		return errors.New("usage: fix-art -out file.png <blank image URL> <art image URL>")
	}
	client := &http.Client{Timeout: time.Minute}
	top, err := fetchImage(ctx, client, fs.Arg(0))
	if err != nil {
		return err
	}
	art, err := fetchImage(ctx, client, fs.Arg(1))
	if err != nil {
		return err
	}
	if !images.BlankArt(top) {
		return errors.New("the first image has art")
	}
	f, err := os.Create(*out)
	if err != nil {
		return err
	}
	if err := png.Encode(f, images.Underlay(top, art)); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// stopRule returns the default stop rule with the unused card numbers of the
// set override files.
func stopRule(dir string) (crawl.StopRule, error) {
	stop := crawl.DefaultStop
	files, err := overrides.LoadAll(dir)
	if err != nil {
		return stop, err
	}
	stop.Unused = map[string]map[string]bool{}
	for name, f := range files {
		if !overrides.IsSet(name) || len(f.Unused) == 0 {
			continue
		}
		stop.Unused[name] = map[string]bool{}
		for n := range f.Unused {
			stop.Unused[name][n] = true
		}
	}
	return stop, nil
}
