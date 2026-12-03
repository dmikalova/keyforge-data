package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"google.golang.org/api/idtoken"

	"github.com/dmikalova/keyforge-data/crawl"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/deckstore"
	"github.com/dmikalova/keyforge-data/raw"
	"github.com/dmikalova/keyforge-data/rawpush"
)

// The environment of the service.
const (
	// CallersEnv lists the service accounts that may call /run, comma
	// separated: the Cloud Scheduler job and the decks site.
	CallersEnv = "KFDATA_RUN_CALLERS"
	// secretsFile is the config secret of the Cloud Run module. Its values
	// become environment variables.
	secretsFile = "/secrets/config.json"
	// liveMode is the crawl mode of the records of data.keyforge.cards.
	liveMode = "live"
	// runTimeout limits the work of one run. Cloud Run ends a request after
	// 300 s and gives the CPU only while a request is open, so the push
	// after the work gets the rest.
	runTimeout = 200 * time.Second
	// dataAudience is the ID token audience of the custom domain.
	dataAudience = "https://data.keyforge.cards"
	// tailFile keeps the backlog page of the tail between instances.
	tailFile = "tail.json"
	// newestPages is the most newest pages of one run; backlogPages is the
	// most pages of the backlog. The run deadline ends a run first.
	newestPages  = 30
	backlogPages = 1000
)

// serveData runs data.keyforge.cards: the Master Vault reads that do not
// wait for the backfill on den (ADR 0006). POST /run serves the refresh
// queue until it is empty; with ?tail=1 it then reads the newest feed pages.
// The records go to a crawl in a local store, which each run pushes to its
// own bucket prefix. The index build on den pulls that prefix.
func serveData(ctx context.Context, log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	live := fs.String(
		"live",
		"gs://mklv-keyforge-cards/raw/mv-live",
		"bucket prefix of the records of the service",
	)
	index := fs.String(
		"index",
		"gs://mklv-keyforge-data/decks/index",
		"deck index, for the known decks",
	)
	accolades := fs.String("accolades", "gs://mklv-keyforge-cards/raw/mv/linked/accolades/en",
		"bucket prefix of the stored accolades, for their names")
	dir := fs.String("dir", "/tmp/raw", "local raw store")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := loadSecrets(secretsFile); err != nil {
		return err
	}
	s, err := newDataService(ctx, log, *live, *index, *accolades, *dir)
	if err != nil {
		return err
	}
	defer s.close()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("POST /run", s.handleRun)
	port := cmpOr(os.Getenv("PORT"), "8080")
	srv := &http.Server{Addr: ":" + port, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	log.Info("serve", "port", port, "crawl", s.crawl.Manifest.ID, "known", s.known.len())
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// dataService is the state of one instance.
type dataService struct {
	log     *slog.Logger
	store   *raw.Store
	crawl   *raw.Crawl
	feed    *deckFeed
	push    *rawpush.Pusher
	index   *deckstore.Store
	known   *catalogKnown
	callers []string
	backlog int
	mu      sync.Mutex
}

func newDataService(
	ctx context.Context,
	log *slog.Logger,
	live, index, accolades, dir string,
) (*dataService, error) {
	store, err := raw.Open(dir)
	if err != nil {
		return nil, err
	}
	push, err := rawpush.New(ctx, live, dir, log)
	if err != nil {
		return nil, err
	}
	// The records, the learned pace, and the backlog page of the last
	// instances. The prefix holds only the service's own reads, so it stays
	// small, and the push skips the files that it pulled.
	if _, err := push.Pull(ctx); err != nil {
		return nil, fmt.Errorf("pull %s: %w", live, err)
	}
	// The stored accolades go to a store of their own, so the push does not
	// copy them back to the bucket.
	accDir := dir + "-accolades"
	accStore, err := raw.Open(accDir)
	if err != nil {
		return nil, err
	}
	acc, err := rawpush.New(ctx, accolades, accDir+"/linked/accolades/en", log)
	if err != nil {
		return nil, err
	}
	if _, err := acc.Pull(ctx); err != nil {
		return nil, fmt.Errorf("pull the accolades: %w", err)
	}
	client := pacedClient(log, dir)
	host, _ := os.Hostname()
	id := "live-" + time.Now().
		UTC().
		Format("20060102T150405") +
		"-" + cmpOr(
		os.Getenv("K_REVISION"),
		host,
	)
	c, err := store.OpenCrawl(id, liveMode)
	if err != nil {
		return nil, err
	}
	feed := openDeckFeed(ctx, log, accStore, client, c)
	if feed == nil {
		return nil, errors.New("serve: the service needs the database (KFDATA_DATABASE_URL)")
	}
	c.Sink = feed.sink
	ix, err := deckstore.Open(ctx, index)
	if err != nil {
		return nil, err
	}
	s := &dataService{
		log: log, store: store, crawl: c, feed: feed, push: push, index: ix,
		known: &catalogKnown{}, callers: splitList(os.Getenv(CallersEnv)),
	}
	if err := s.loadBacklog(); err != nil {
		return nil, err
	}
	if err := s.refreshKnown(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *dataService) close() {
	_ = s.crawl.Close(nil, false)
	s.feed.db.Close()
}

// handleRun runs the queue, and the tail with ?tail=1. A second call during
// a run returns 202 at once: the running call serves its requests too.
func (s *dataService) handleRun(w http.ResponseWriter, r *http.Request) {
	if err := s.authorize(r); err != nil {
		s.log.Warn("run: denied", "err", err)
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if !s.mu.TryLock() {
		w.WriteHeader(http.StatusAccepted)
		_, _ = fmt.Fprintln(w, "running")
		return
	}
	defer s.mu.Unlock()
	// The run does not end with the call: the decks site wakes the service
	// with a short call and does not wait.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), runTimeout)
	defer cancel()
	served, added, err := s.run(ctx, r.URL.Query().Get("tail") == "1")
	if perr := s.flush(context.WithoutCancel(r.Context())); perr != nil {
		err = errors.Join(err, perr)
	}
	s.log.Info("run", "served", served, "new", added, "err", err)
	if err != nil && !errors.Is(err, context.DeadlineExceeded) {
		http.Error(w, "run failed", http.StatusInternalServerError)
		return
	}
	_, _ = fmt.Fprintf(w, "served %d, new %d\n", served, added)
}

// run serves the queue until it is empty, then reads the newest decks. The
// tail serves the queue before each page.
func (s *dataService) run(ctx context.Context, tail bool) (int, int, error) {
	served, err := s.feed.drain(ctx)
	if err != nil || !tail {
		return served, 0, err
	}
	if err := s.refreshKnown(ctx); err != nil {
		s.log.Warn("known decks", "err", err)
	}
	// The bucket has the backlog page: the last run wrote it, or a person set
	// it to read a backlog again. The service has one instance at most.
	if err := s.push.PullFile(ctx, tailFile); err == nil {
		if err := s.loadBacklog(); err != nil {
			s.log.Warn("backlog", "err", err)
		}
	}
	added, next, err := crawl.TailFrom(
		ctx,
		s.feed.client,
		s.crawl,
		s.known,
		s.feed.serve,
		1,
		newestPages,
	)
	if err != nil {
		return served, added, err
	}
	if next > 0 && s.backlog == 0 {
		// The newest pages are all new: the decks behind them are a backlog.
		s.backlog = next
	}
	if s.backlog > 0 {
		var more int
		more, s.backlog, err = crawl.TailFrom(ctx, s.feed.client, s.crawl, s.known, s.feed.serve,
			s.backlog, backlogPages)
		added += more
		s.log.Info("backlog", "new", more, "next", s.backlog)
	}
	if serr := s.saveBacklog(); serr != nil {
		err = errors.Join(err, serr)
	}
	return served, added, err
}

// saveBacklog writes the backlog page to tailFile, which the push copies.
func (s *dataService) saveBacklog() error {
	b, err := json.Marshal(tailState{Backlog: s.backlog})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.store.Root, tailFile), b, 0o600)
}

// loadBacklog reads the backlog page that the last instance saved.
func (s *dataService) loadBacklog() error {
	b, err := os.ReadFile(filepath.Join(s.store.Root, tailFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var st tailState
	if err := json.Unmarshal(b, &st); err != nil {
		return err
	}
	s.backlog = st.Backlog
	return nil
}

// tailState is the tail of the service between instances.
type tailState struct {
	// Backlog is the feed page, newest first, that the read of the decks
	// behind the newest pages goes on from. 0 is no backlog.
	Backlog int `json:"backlog"`
}

// flush saves the crawl and pushes the new files to the bucket.
func (s *dataService) flush(ctx context.Context) error {
	if err := s.crawl.Checkpoint(nil); err != nil {
		return err
	}
	_, err := s.push.Push(ctx)
	return err
}

// authorize checks the Google ID token of a caller: a service account of
// CallersEnv, for the service's own URL or its custom domain.
func (s *dataService) authorize(r *http.Request) error {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return errors.New("no bearer token")
	}
	p, err := idtoken.ParsePayload(token)
	if err != nil {
		return err
	}
	if p.Audience != dataAudience && !strings.HasSuffix(p.Audience, ".run.app") {
		return fmt.Errorf("audience %q", p.Audience)
	}
	if p, err = idtoken.Validate(r.Context(), token, p.Audience); err != nil {
		return err
	}
	email, _ := p.Claims["email"].(string)
	if verified, _ := p.Claims["email_verified"].(bool); !verified ||
		!slices.Contains(s.callers, email) {
		return fmt.Errorf("caller %q", email)
	}
	return nil
}

// refreshKnown loads the deck IDs of the current snapshot when it changed,
// and adds the decks of the service's own records.
func (s *dataService) refreshKnown(ctx context.Context) error {
	m, err := s.index.Manifest(ctx)
	if err != nil {
		return err
	}
	if m.Version == s.known.version {
		return nil
	}
	h, ids, err := s.index.LoadIDs(ctx)
	if err != nil {
		return err
	}
	s.known.reset(m.Version, h.DeltaSeq, ids)
	// The records of the service itself: the bucket prefix that the boot
	// pulled, and the runs since. deck_delta is not enough: a run that
	// ended before its push wrote deck_delta rows without records, and those
	// decks must be read again.
	return eachDeck(s.store, true, func(rec raw.Record) error {
		var d struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(rec.Deck, &d); err != nil {
			return err
		}
		s.known.Add(d.ID)
		return nil
	})
}

// catalogKnown is the known decks of the tail: the deck IDs of a snapshot,
// sorted, and the decks after it.
type catalogKnown struct {
	version string
	seq     int64
	ids     [][16]byte
	extra   map[[16]byte]bool
}

func (k *catalogKnown) reset(version string, seq int64, ids [][16]byte) {
	slices.SortFunc(ids, func(a, b [16]byte) int { return slices.Compare(a[:], b[:]) })
	k.version, k.seq, k.ids, k.extra = version, seq, ids, map[[16]byte]bool{}
}

// Has reports whether the catalog has a deck.
func (k *catalogKnown) Has(id string) bool {
	key, ok := deckindex.ParseID(id)
	if !ok {
		return false
	}
	if k.extra[key] {
		return true
	}
	_, found := slices.BinarySearchFunc(k.ids, key, func(a, b [16]byte) int {
		return slices.Compare(a[:], b[:])
	})
	return found
}

// Add adds a deck.
func (k *catalogKnown) Add(id string) {
	if key, ok := deckindex.ParseID(id); ok {
		if k.extra == nil {
			k.extra = map[[16]byte]bool{}
		}
		k.extra[key] = true
	}
}

func (k *catalogKnown) len() int { return len(k.ids) + len(k.extra) }

// loadSecrets sets the values of the config secret as environment
// variables, unless the environment has them. It does nothing without the
// file.
func loadSecrets(path string) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var m map[string]string
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	for k, v := range m {
		if _, ok := os.LookupEnv(k); !ok {
			if err := os.Setenv(k, v); err != nil {
				return err
			}
		}
	}
	return nil
}

func splitList(s string) []string {
	var out []string
	for v := range strings.SplitSeq(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}
