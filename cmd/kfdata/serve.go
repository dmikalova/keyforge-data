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
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/api/idtoken"

	"github.com/dmikalova/keyforge-data/crawl"
	"github.com/dmikalova/keyforge-data/deckdb"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/deckstore"
	"github.com/dmikalova/keyforge-data/distill"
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
	// readyWait is how long a call during the load waits for the load. Cloud
	// Run gives the CPU only while a request is open, so the wait also moves
	// the load on.
	readyWait = 5 * time.Second
	// retryAfter is the Retry-After of a call during the load, in seconds.
	retryAfter = 5
	// resumeMargin is the time before the snapshot build from which the
	// load pulls the crawls of the service. The build on den pulls the
	// prefix before it builds, so an older crawl is in the snapshot.
	resumeMargin = 24 * time.Hour
	// linkedDir is the store directory of the linked objects. Their files
	// never change, so the push does not list them (rawpush.CreateOnly).
	linkedDir = "linked/"
)

// serveData runs data.keyforge.cards: the Master Vault reads that do not
// wait for the backfill on den (ADR 0006). POST /run serves the refresh
// queue until it is empty; with ?tail=1 it then reads the newest feed pages.
// The records go to a crawl in a local store, which each run pushes to its
// own bucket prefix. The index build on den pulls that prefix.
//
// The service listens at once and loads in the background, so the Cloud
// Run startup probe does not wait for the load. Until the load ends, /run
// and /ready answer 503 with Retry-After.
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
	public := fs.String(
		"public",
		distill.PublicBucket,
		"public bucket to copy new accolade images to; empty turns it off",
	)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := loadSecrets(secretsFile); err != nil {
		return err
	}
	app := newDataApp(log, splitList(os.Getenv(CallersEnv)))
	go app.load(ctx, func(ctx context.Context) (*dataService, error) {
		return newDataService(ctx, log, *live, *index, *accolades, *dir, *public)
	})
	defer app.close()
	port := cmpOr(os.Getenv("PORT"), "8080")
	srv := &http.Server{
		Addr: ":" + port, Handler: app.routes(), ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	log.Info("serve", "port", port)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// dataApp is the HTTP side of the service. It holds the calls until the
// background load ends.
type dataApp struct {
	log     *slog.Logger
	callers []string
	// authorize checks a caller of /run. Tests replace it.
	authorize func(*http.Request) error
	// wait is how long a call during the load waits (readyWait).
	wait   time.Duration
	svc    atomic.Pointer[dataService]
	loaded chan struct{}
	start  time.Time
}

func newDataApp(log *slog.Logger, callers []string) *dataApp {
	a := &dataApp{
		log: log, callers: callers, wait: readyWait, loaded: make(chan struct{}), start: time.Now(),
	}
	a.authorize = func(r *http.Request) error { return authorize(r, a.callers) }
	return a
}

// routes returns the handler of the service.
func (a *dataApp) routes() http.Handler {
	mux := http.NewServeMux()
	// /health is the liveness: the process serves HTTP, also during the load.
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintln(w, "ok")
	})
	// /ready reports whether the load ended.
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, _ *http.Request) {
		if a.svc.Load() == nil {
			a.loading(w)
			return
		}
		_, _ = fmt.Fprintln(w, "ready")
	})
	mux.HandleFunc("POST /run", a.handleRun)
	return mux
}

// load opens the service. A failed load is logged and tried again with a
// backoff, and the calls get 503 until it works.
func (a *dataApp) load(ctx context.Context, open func(context.Context) (*dataService, error)) {
	wait := time.Second
	for attempt := 1; ; attempt++ {
		s, err := open(ctx)
		if err == nil {
			a.svc.Store(s)
			close(a.loaded)
			a.log.Info("ready", "load", time.Since(a.start).Round(time.Millisecond),
				"crawl", s.crawl.Manifest.ID, "known", s.known.len())
			return
		}
		if ctx.Err() != nil {
			return
		}
		a.log.Error("load", "attempt", attempt, "err", err, "retry", wait)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, time.Minute)
	}
}

// service returns the loaded service. During the load, it waits up to wait
// for it, and returns nil if the load did not end.
func (a *dataApp) service(ctx context.Context, wait time.Duration) *dataService {
	if s := a.svc.Load(); s != nil {
		return s
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-a.loaded:
		return a.svc.Load()
	case <-t.C:
	case <-ctx.Done():
	}
	return nil
}

// loading answers a call during the load: 503, Retry-After, and a JSON
// error.
func (a *dataApp) loading(w http.ResponseWriter) {
	w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusServiceUnavailable)
	b, _ := json.Marshal(loadingError{Error: "loading", RetryAfter: retryAfter})
	_, _ = w.Write(append(b, '\n'))
}

// loadingError is the body of a 503 during the load.
type loadingError struct {
	Error      string `json:"error"`
	RetryAfter int    `json:"retryAfter"`
}

// handleRun checks the caller, waits for the load, and runs.
func (a *dataApp) handleRun(w http.ResponseWriter, r *http.Request) {
	if err := a.authorize(r); err != nil {
		a.log.Warn("run: denied", "err", err)
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	s := a.service(r.Context(), a.wait)
	if s == nil {
		a.loading(w)
		return
	}
	s.handleRun(w, r)
}

func (a *dataApp) close() {
	if s := a.svc.Load(); s != nil {
		s.close()
	}
}

// dataService is the state of one instance.
type dataService struct {
	log   *slog.Logger
	store *raw.Store
	crawl *raw.Crawl
	feed  *deckFeed
	push  *rawpush.Pusher
	index *deckstore.Store
	known *catalogKnown
	// unplaced are the decks of the service's own records without a feed
	// place (takeUnplaced).
	unplaced map[string]bool
	backlog  int
	mu       sync.Mutex
}

func newDataService(
	ctx context.Context,
	log *slog.Logger,
	live, index, accolades, dir, public string,
) (*dataService, error) {
	start := time.Now()
	store, err := raw.Open(dir)
	if err != nil {
		return nil, err
	}
	push, err := rawpush.New(ctx, live, dir, log)
	if err != nil {
		return nil, err
	}
	push.CreateOnly = linkedDir
	ix, err := deckstore.Open(ctx, index)
	if err != nil {
		return nil, err
	}
	// Only the state to go on from: the learned pace, the backlog page, and
	// the recent crawls of the last instances, for the known decks. The
	// linked objects stay in the bucket: the push does not need them.
	objs, err := push.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", live, err)
	}
	keep := resumeObjects(objs, resumeCutoff(ctx, log, ix))
	n, err := push.PullObjects(ctx, keep)
	if err != nil {
		return nil, fmt.Errorf("pull %s: %w", live, err)
	}
	log.Info("load: live pulled", "files", n, "kept", len(keep), "objects", len(objs),
		"elapsed", time.Since(start).Round(time.Millisecond))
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
	log.Info("load: accolades pulled", "elapsed", time.Since(start).Round(time.Millisecond))
	client := pacedClient(log, dir)
	feed := openDeckFeed(ctx, log, accStore, client, nil)
	if feed == nil {
		return nil, errors.New("serve: the service needs the database (KFDATA_DATABASE_URL)")
	}
	if public != "" {
		sink, err := openGCSSink(ctx, public)
		if err != nil {
			feed.db.Close()
			return nil, err
		}
		feed.images = sink
	}
	s := &dataService{
		log: log, store: store, feed: feed, push: push, index: ix, known: &catalogKnown{},
	}
	if err := s.loadBacklog(); err != nil {
		feed.db.Close()
		return nil, err
	}
	if err := s.refreshKnown(ctx); err != nil {
		feed.db.Close()
		return nil, err
	}
	log.Info("load: known decks", "known", s.known.len(),
		"elapsed", time.Since(start).Round(time.Millisecond))
	// The crawl opens last, so a failed load leaves no crawl behind.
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
		feed.db.Close()
		return nil, err
	}
	c.Sink = feed.sink
	feed.crawl = c
	s.crawl = c
	return s, nil
}

// resumeCutoff returns the time from which the load pulls the crawls: the
// build time of the snapshot, less resumeMargin. Without a snapshot, it
// returns the zero time, and the load pulls every crawl.
func resumeCutoff(ctx context.Context, log *slog.Logger, ix *deckstore.Store) time.Time {
	m, err := ix.Manifest(ctx)
	if err != nil || m.Built.IsZero() {
		log.Warn("load: no snapshot time, pull every crawl", "err", err)
		return time.Time{}
	}
	return m.Built.Add(-resumeMargin)
}

// resumeObjects returns the objects of the live prefix that an instance
// needs to go on: the pacer state, the backlog page, and each crawl with a
// file that changed at or after cutoff, with all of its files. A crawl is
// whole or absent in the local store, so the push never deletes the open
// shard of a crawl that it did not pull (rawpush.Pusher.Push). The
// snapshot has the decks of the older crawls.
func resumeObjects(objs []rawpush.Object, cutoff time.Time) []rawpush.Object {
	recent := map[string]bool{}
	for _, o := range objs {
		if id, ok := crawlOf(o.Rel); ok && !o.Updated.Before(cutoff) {
			recent[id] = true
		}
	}
	var out []rawpush.Object
	for _, o := range objs {
		id, isCrawl := crawlOf(o.Rel)
		if o.Rel == pacerFile || o.Rel == requestsFile || o.Rel == tailFile ||
			isCrawl && recent[id] {
			out = append(out, o)
		}
	}
	return out
}

// crawlOf returns the crawl ID of a store path crawls/<id>/....
func crawlOf(rel string) (string, bool) {
	rest, ok := strings.CutPrefix(rel, "crawls/")
	if !ok {
		return "", false
	}
	id, _, ok := strings.Cut(rest, "/")
	return id, ok && id != ""
}

func (s *dataService) close() {
	_ = s.crawl.Close(nil, false)
	s.feed.db.Close()
}

// handleRun runs the queue, and the tail with ?tail=1. A second call during
// a run returns 202 at once: the running call serves its requests too. The
// caller is checked (dataApp.handleRun).
func (s *dataService) handleRun(w http.ResponseWriter, r *http.Request) {
	if !s.mu.TryLock() {
		w.WriteHeader(http.StatusAccepted)
		_, _ = fmt.Fprintln(w, "running")
		return
	}
	defer s.mu.Unlock()
	// Mark the rows of this run as unpushed until flush pushes their
	// records, so an index build does not claim them before it can pull
	// them. A failed mark only goes to the log.
	mctx, mcancel := context.WithTimeout(context.WithoutCancel(r.Context()), dbTimeout)
	if err := s.feed.db.MarkUnpushed(mctx, deckdb.LiveWriter); err != nil {
		s.log.Error("run: mark unpushed", "err", err)
	}
	mcancel()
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
	cfg := crawl.DecksConfig{
		Between:      s.feed.serve,
		Fresh:        s.feed.queueProphecies,
		TakeUnplaced: s.takeUnplaced,
	}
	added, next, err := crawl.TailFrom(ctx, s.feed.client, s.crawl, s.known, cfg, 1, newestPages)
	if err != nil {
		return served, added, err
	}
	if next > 0 && s.backlog == 0 {
		// The newest pages are all new: the decks behind them are a backlog.
		s.backlog = next
	}
	if s.backlog > 0 {
		var more int
		more, s.backlog, err = crawl.TailFrom(ctx, s.feed.client, s.crawl, s.known, cfg,
			s.backlog, backlogPages)
		added += more
		s.log.Info("backlog", "new", more, "next", s.backlog)
	}
	if err == nil {
		// The tail queued its new Prophetic Visions decks: fetch them now.
		var n int
		n, err = s.feed.drain(ctx)
		served += n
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
	if _, err := s.push.Push(ctx); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	return s.feed.db.MarkPushed(ctx, deckdb.LiveWriter)
}

// authorize checks the Google ID token of a caller: a service account of
// callers (CallersEnv), for the service's own URL or its custom domain.
func authorize(r *http.Request, callers []string) error {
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
		!slices.Contains(callers, email) {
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
	// The records of the service itself: the recent crawls that the load
	// pulled, and the runs since. deck_delta is not enough: a run that
	// ended before its push wrote deck_delta rows without records, and those
	// decks must be read again.
	own, err := ownDecks(s.store)
	if err != nil {
		return err
	}
	s.unplaced = map[string]bool{}
	for id, placed := range own {
		s.known.Add(id)
		if !placed {
			s.unplaced[id] = true
		}
	}
	return nil
}

// takeUnplaced reports whether a deck of the service's own records has no
// feed place, and forgets the deck. After a failed write, the next
// refreshKnown finds the deck again.
func (s *dataService) takeUnplaced(id string) bool {
	ok := s.unplaced[id]
	delete(s.unplaced, id)
	return ok
}

// ownDecks returns the decks of the stored crawls. The value is true when
// the deck has a feed place: a record with raw.Record.Feed, or a row of
// crawl.FeedOrderFile.
func ownDecks(store *raw.Store) (map[string]bool, error) {
	out := map[string]bool{}
	err := eachDeck(store, true, func(rec raw.Record) error {
		var d struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(rec.Deck, &d); err != nil {
			return err
		}
		out[d.ID] = out[d.ID] || rec.Feed != nil
		return nil
	})
	if err != nil {
		return nil, err
	}
	ids, err := store.Crawls()
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		path := filepath.Join(store.Root, "crawls", id, crawl.FeedOrderFile)
		for row, err := range crawl.ReadFeedOrder(path) {
			if err != nil {
				return nil, err
			}
			if _, ok := out[row.Deck]; ok {
				out[row.Deck] = true
			}
		}
	}
	return out, nil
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
