package main

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/dmikalova/keyforge-data/deckdb"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
	"github.com/dmikalova/keyforge-data/sets"
)

// queueBatch is the most refresh requests that one turn serves, so the
// crawl still moves while the queue is long.
const queueBatch = 10

// dbTimeout limits one database call of the crawler. The crawl does not
// wait on the database: a failed write is logged, and the next hourly
// snapshot has the decks.
const dbTimeout = 30 * time.Second

// deckFeed connects the deck crawl to the deck catalog (ADR 0009). It
// writes the decks of each checkpoint to deck_delta, and it serves the
// deck_refresh queue between the feed pages.
type deckFeed struct {
	db        *deckdb.DB
	log       *slog.Logger
	store     *raw.Store
	client    *mv.Client
	crawl     *raw.Crawl
	accolades map[string]deckindex.Accolade
	unknown   map[string]bool
	// sent are the card objects that the feed wrote to the database.
	sent map[string]bool
	// images is the public bucket of the accolade image copies, or nil.
	images accoladeSink
	// imageClient fetches the Master Vault accolade images.
	imageClient *http.Client
	// tried are the accolade image copies that the feed made or tried.
	tried map[string]bool
}

// sink writes the decks of a checkpoint to deck_delta.
func (f *deckFeed) sink(decks []raw.Written) {
	rows := make([]deckindex.DeltaRow, 0, len(decks))
	var sent []string
	for _, w := range decks {
		d, err := deckindex.ParseDeck(w.Deck.Raw, w.Fetched)
		if err != nil {
			f.log.Warn("delta: parse deck", "deck", w.Deck.ID, "err", err)
			continue
		}
		d.AccoladeNames = w.Deck.Accolades
		d.Prophecies = mv.WholeOrder(w.Deck.Prophecies)
		names := d.AccoladeNames
		if len(names) == 0 {
			names = d.Accolades
		}
		cards, ids := f.cardsOf(d.Cards)
		sent = append(sent, ids...)
		accs := f.accoladesOf(names)
		f.mirrorNew(accs)
		rows = append(rows, deckindex.DeltaRow{Deck: d, Accolades: accs, Cards: cards})
	}
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()
	if err := f.db.PutDelta(ctx, rows); err != nil {
		f.log.Error("delta: write", "decks", len(rows), "err", err)
		// The cards did not reach the database: send them with a later deck.
		for _, id := range sent {
			delete(f.sent, id)
		}
	}
}

// mirrorNew copies the images of the accolades that the feed did not try yet.
// A deck page shows a new accolade from its deck_delta row, so the copy must
// be there before the row. A failed copy waits for the hourly index build.
func (f *deckFeed) mirrorNew(accs []deckindex.Accolade) {
	if f.images == nil {
		return
	}
	var todo []deckindex.Accolade
	for _, a := range accs {
		path, ok := deckindex.AccoladeImagePath(a.Image)
		if !ok || f.tried[path] {
			continue
		}
		if f.tried == nil {
			f.tried = map[string]bool{}
		}
		f.tried[path] = true
		todo = append(todo, a)
	}
	if len(todo) == 0 {
		return
	}
	client := f.imageClient
	if client == nil {
		client = &http.Client{Timeout: time.Minute}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	n, err := mirrorAccolades(ctx, f.log, f.images, client, todo)
	if err != nil {
		f.log.Error("delta: accolade images", "err", err)
	}
	if n > 0 {
		f.log.Info("delta: accolade images copied", "images", n)
	}
}

// cardsOf returns the stored card objects of a deck that the feed has not
// sent yet, and their IDs. The database keeps one row for each card, so the
// feed sends a card one time and not with each deck.
func (f *deckFeed) cardsOf(ids []string) ([]jsontext.Value, []string) {
	var out []jsontext.Value
	var sent []string
	for _, id := range ids {
		if f.sent[id] {
			continue
		}
		b, err := f.store.LatestLinked("cards", "en", id)
		if err != nil {
			f.log.Warn("delta: read card", "card", id, "err", err)
			continue
		}
		if b == nil {
			continue
		}
		f.sent[id] = true
		out = append(out, jsontext.Value(b))
		sent = append(sent, id)
	}
	return out, sent
}

// accoladesOf returns the accolades with their names. It reads the stored
// accolades again for an ID that it does not know.
func (f *deckFeed) accoladesOf(ids []string) []deckindex.Accolade {
	var out []deckindex.Accolade
	for _, id := range ids {
		a, ok := f.accolades[id]
		if !ok && !f.unknown[id] {
			// A new accolade object: read the stored accolades again. A deck
			// links its accolades by IDs that are not the object IDs, so
			// remember the IDs that are not there.
			if all, err := linkedAccolades(f.store); err == nil {
				f.accolades = all
			}
			a, ok = f.accolades[id]
			if !ok {
				f.unknown[id] = true
			}
		}
		if !ok {
			a = deckindex.Accolade{ID: id, Name: deckindex.UnknownAccolade}
		}
		out = append(out, a)
	}
	return out
}

// queueProphecies puts the new Prophetic Visions decks of a tail page in the
// refresh queue. A feed page cannot show the order of the prophecies of a
// deck, and a fetch of the deck alone can (mv.Deck.Prophecies), so a new
// deck gets its order in the same run, not from the backfill on den. An
// error only goes to the log, as in queueMissing.
func (f *deckFeed) queueProphecies(ctx context.Context, decks []mv.Deck) error {
	for _, id := range withoutProphecyOrder(decks) {
		qctx, cancel := context.WithTimeout(ctx, dbTimeout)
		_, err := f.db.Enqueue(qctx, id, deckdb.PriorityRefresh)
		cancel()
		switch {
		case err == nil:
			f.log.Info("queue: prophecies", "deck", id)
		case errors.Is(err, deckdb.ErrTooSoon):
		default:
			f.log.Warn("queue: prophecies", "deck", id, "err", err)
			return nil
		}
	}
	return nil
}

// withoutProphecyOrder returns the IDs of the Prophetic Visions decks
// without the whole order of their prophecies.
func withoutProphecyOrder(decks []mv.Deck) []string {
	set, ok := sets.BySlug(prophecySet)
	if !ok {
		return nil
	}
	var out []string
	for _, d := range decks {
		if d.Expansion == set.Expansion && mv.WholeOrder(d.Prophecies) == nil {
			out = append(out, d.ID)
		}
	}
	return out
}

// serve fetches up to queueBatch queued decks: the missing decks first,
// then the refreshes. A database error is logged, and the crawl goes on.
func (f *deckFeed) serve(ctx context.Context) error {
	for range queueBatch {
		ok, err := f.serveOne(ctx)
		if err != nil || !ok {
			return err
		}
	}
	return nil
}

// drain fetches the queued decks until the queue is empty or the context
// ends. It returns the number of fetched decks.
func (f *deckFeed) drain(ctx context.Context) (int, error) {
	n := 0
	for ctx.Err() == nil {
		ok, err := f.serveOne(ctx)
		if err != nil || !ok {
			return n, err
		}
		n++
	}
	return n, nil
}

// serveOne fetches the next queued deck. It reports false when the queue is
// empty or the database fails: a database error is logged, not returned.
func (f *deckFeed) serveOne(ctx context.Context) (bool, error) {
	qctx, cancel := context.WithTimeout(ctx, dbTimeout)
	req, ok, err := f.db.Next(qctx)
	cancel()
	if err != nil {
		f.log.Error("queue: next", "err", err)
		return false, nil
	}
	if !ok {
		return false, nil
	}
	status, err := f.fetch(ctx, req.DeckID)
	if err != nil {
		return false, err
	}
	qctx, cancel = context.WithTimeout(ctx, dbTimeout)
	err = f.db.Finish(qctx, req.DeckID, status)
	cancel()
	if err != nil {
		f.log.Error("queue: finish", "deck", req.DeckID, "err", err)
		return false, nil
	}
	f.log.Info("queue", "deck", req.DeckID, "priority", req.Priority, "status", status)
	return true, nil
}

// fetch reads one deck into the crawl. The checkpoint sends it to
// deck_delta. It returns the request state, or an error that stops the
// crawl, such as the end of the context.
func (f *deckFeed) fetch(ctx context.Context, id string) (string, error) {
	p, err := f.client.Deck(ctx, id, "en")
	switch {
	case errors.Is(err, mv.ErrNotFound):
		return deckdb.StatusMissing, nil
	case ctx.Err() != nil:
		return "", ctx.Err()
	case err != nil:
		f.log.Warn("queue: fetch", "deck", id, "err", err)
		return deckdb.StatusFailed, nil
	}
	if err := f.crawl.WriteDecks("en", "deck", p.Decks); err != nil {
		return "", err
	}
	if _, err := f.crawl.PutLinked("en", p.Linked); err != nil {
		return "", err
	}
	f.learn(p.Linked["accolades"])
	if err := f.crawl.Checkpoint(nil); err != nil {
		return "", err
	}
	return deckdb.StatusDone, nil
}

// learn adds the accolade objects of a fetch to the known accolades, so the
// deck of the fetch gets their names. An ID that was not known before can
// be known now.
func (f *deckFeed) learn(objs []mv.Object) {
	for _, o := range objs {
		a, err := deckindex.ParseAccolade(o.Raw)
		if err != nil {
			f.log.Warn("queue: accolade", "id", o.ID, "err", err)
			continue
		}
		if a.ID == "" {
			a.ID = o.ID
		}
		if f.accolades == nil {
			f.accolades = map[string]deckindex.Accolade{}
		}
		f.accolades[a.ID] = a
		delete(f.unknown, a.ID)
	}
}

// openDeckFeed connects to the database of KFDATA_DATABASE_URL. Without
// the variable, or when the database is down, it returns nil, and the crawl
// runs without deck_delta and the queue: the hourly snapshot still has the
// decks.
func openDeckFeed(
	ctx context.Context,
	log *slog.Logger,
	store *raw.Store,
	client *mv.Client,
	c *raw.Crawl,
) *deckFeed {
	url := os.Getenv(deckdb.URLEnv)
	if url == "" {
		log.Info("no database: the crawl writes no deck_delta rows")
		return nil
	}
	db, err := deckdb.Open(ctx, url)
	if err == nil {
		mctx, cancel := context.WithTimeout(ctx, dbTimeout)
		err = db.Migrate(mctx)
		cancel()
		if err != nil {
			db.Close()
		}
	}
	if err != nil {
		log.Error("database: the crawl writes no deck_delta rows", "err", err)
		return nil
	}
	acc, err := linkedAccolades(store)
	if err != nil {
		log.Warn("accolades", "err", err)
	}
	return &deckFeed{
		db: db, log: log, store: store, client: client, crawl: c,
		accolades: acc, unknown: map[string]bool{}, sent: map[string]bool{},
	}
}
