// Package deckdb is the Postgres part of the deck catalog (ADR 0009): the
// deck_delta table of the decks that a writer fetched after the snapshot,
// and the deck_refresh queue of the decks that people ask for.
//
// A deck_delta row has only the sequence number of a deck. The deck itself
// is in a segment object in the bucket (segments.go), because the database
// bills the bytes that a reader takes from it.
//
// The tables are in the keyforge_data schema. The queries name the schema:
// the transaction pooler does not keep the search path of the URL.
// data.keyforge.cards does not exist yet, so Migrate makes the tables, and
// the crawler calls it at start.
package deckdb

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dmikalova/keyforge-data/deckindex"
)

// URLEnv is the environment variable with the Postgres URL of the
// keyforge_data role.
const URLEnv = "KFDATA_DATABASE_URL"

// The priorities of the refresh queue. A lower number goes first.
const (
	PriorityMissing = 0
	PriorityRefresh = 1
)

// The states of a refresh request.
const (
	StatusQueued  = "queued"
	StatusDone    = "done"
	StatusMissing = "missing"
	StatusFailed  = "failed"
)

// MaxQueued is the most open requests that the queue holds.
const MaxQueued = 1000

// RefreshEvery is the shortest time between two refreshes of one deck.
const RefreshEvery = 24 * time.Hour

// MissingEvery is the wait after the first miss of a deck: Master Vault
// answered that it has no deck with the ID. Each next miss doubles the
// wait, up to MissingMax. So a bad deck ID leaves the queue, and a visit
// to its page does not put it back before the wait ends.
const (
	MissingEvery = 7 * 24 * time.Hour
	MissingMax   = 180 * 24 * time.Hour
)

// ErrQueueFull is the error of a request when the queue is full.
var ErrQueueFull = errors.New("deckdb: the refresh queue is full")

// ErrTooSoon is the error of a refresh within RefreshEvery of the last one.
var ErrTooSoon = errors.New("deckdb: the deck was refreshed in the last 24 hours")

// DB is a connection pool to the keyforge_data schema.
type DB struct {
	pool *pgxpool.Pool
	seg  segmentState
}

// Open connects to the database. It uses the simple query protocol, so the
// URL can be a transaction pooler that has no prepared statements.
func Open(ctx context.Context, url string) (*DB, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("deckdb: parse url: %w", err)
	}
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.MaxConns = 4
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("deckdb: connect: %w", err)
	}
	return &DB{pool: pool}, nil
}

// Close closes the pool.
func (db *DB) Close() { db.pool.Close() }

const schema = `
CREATE TABLE IF NOT EXISTS keyforge_data.deck_delta (
	seq       bigserial PRIMARY KEY,
	deck_id   uuid NOT NULL,
	fetched   timestamptz NOT NULL,
	deck      jsonb NOT NULL,
	accolades jsonb,
	created   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS deck_delta_deck_id ON keyforge_data.deck_delta (deck_id);
ALTER TABLE keyforge_data.deck_delta ALTER COLUMN deck DROP NOT NULL;
ALTER TABLE keyforge_data.deck_delta ADD COLUMN IF NOT EXISTS segment text;
ALTER TABLE keyforge_data.deck_delta ADD COLUMN IF NOT EXISTS idx integer;
CREATE TABLE IF NOT EXISTS keyforge_data.deck_delta_card (
	mvid text PRIMARY KEY,
	seq  bigint NOT NULL,
	card jsonb NOT NULL
);
CREATE INDEX IF NOT EXISTS deck_delta_card_seq ON keyforge_data.deck_delta_card (seq);
CREATE TABLE IF NOT EXISTS keyforge_data.deck_delta_unpushed (
	writer text PRIMARY KEY,
	since  bigint NOT NULL
);
CREATE TABLE IF NOT EXISTS keyforge_data.deck_refresh (
	deck_id   uuid PRIMARY KEY,
	priority  smallint NOT NULL,
	status    text NOT NULL DEFAULT 'queued',
	requested timestamptz NOT NULL DEFAULT now(),
	done      timestamptz
);
ALTER TABLE keyforge_data.deck_refresh ADD COLUMN IF NOT EXISTS misses smallint NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS deck_refresh_queue
	ON keyforge_data.deck_refresh (priority, requested) WHERE status = 'queued';
`

// Migrate makes the tables if they do not exist.
func (db *DB) Migrate(ctx context.Context) error {
	_, err := db.pool.Exec(ctx, schema)
	if err != nil {
		return fmt.Errorf("deckdb: migrate: %w", err)
	}
	return nil
}

// PutDelta adds deck rows. The writer is the crawler, and it is the only
// writer, so a lower seq never commits after a higher seq.
//
// It writes the decks as one segment to the bucket, and then one row for
// each deck with the name of the segment and the place of the deck in it.
// A writer with SegmentsInline keeps the decks in the rows.
func (db *DB) PutDelta(ctx context.Context, rows []deckindex.DeltaRow) error {
	if len(rows) == 0 {
		return nil
	}
	if !writesSegments(os.Getenv(SegmentsEnv)) {
		return db.putInline(ctx, rows)
	}
	store, err := db.segments(ctx)
	if err != nil {
		return err
	}
	b, err := encodeSegment(rows)
	if err != nil {
		return fmt.Errorf("deckdb: encode segment: %w", err)
	}
	name := segmentName(time.Now())
	if err := store.Put(ctx, name, b); err != nil {
		return fmt.Errorf("deckdb: write segment: %w", err)
	}
	batch := &pgx.Batch{}
	for i, r := range rows {
		batch.Queue(
			`INSERT INTO keyforge_data.deck_delta (deck_id, fetched, segment, idx)
			 VALUES ($1, $2, $3, $4)`,
			r.Deck.ID, r.Deck.Fetched, name, i)
	}
	if err := db.pool.SendBatch(ctx, batch).Close(); err != nil {
		// No row names the segment. The context of the failed write can be
		// over, so the delete has its own.
		dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		_ = store.Delete(dctx, name)
		return fmt.Errorf("deckdb: put delta: %w", err)
	}
	return nil
}

// putInline adds deck rows that hold the decks.
func (db *DB) putInline(ctx context.Context, rows []deckindex.DeltaRow) error {
	batch := &pgx.Batch{}
	for _, r := range rows {
		deck, err := json.Marshal(r.Deck)
		if err != nil {
			return err
		}
		var acc []byte
		if len(r.Accolades) > 0 {
			if acc, err = json.Marshal(r.Accolades); err != nil {
				return err
			}
		}
		cards := []byte("[]")
		if len(r.Cards) > 0 {
			if cards, err = json.Marshal(r.Cards); err != nil {
				return err
			}
		}
		// A card object goes with the first row that has it. A reader that
		// applies the rows in order then knows each card of each deck.
		batch.Queue(
			`WITH d AS (
				INSERT INTO keyforge_data.deck_delta (deck_id, fetched, deck, accolades)
				VALUES ($1, $2, $3, $4) RETURNING seq
			)
			INSERT INTO keyforge_data.deck_delta_card (mvid, seq, card)
			SELECT c->>'id', d.seq, c FROM d, jsonb_array_elements($5::jsonb) c
			WHERE c->>'id' IS NOT NULL
			ON CONFLICT (mvid) DO NOTHING`,
			r.Deck.ID,
			r.Deck.Fetched,
			string(deck),
			nullable(acc),
			string(cards),
		)
	}
	if err := db.pool.SendBatch(ctx, batch).Close(); err != nil {
		return fmt.Errorf("deckdb: put delta: %w", err)
	}
	return nil
}

func nullable(b []byte) any {
	if b == nil {
		return nil
	}
	return string(b)
}

// LiveWriter is the writer of MarkUnpushed: data.keyforge.cards, one instance.
const LiveWriter = "live"

// MarkUnpushed records that a writer starts to write deck_delta rows whose
// records are not in the bucket yet. A mark that is there already stays:
// its rows are not pushed either.
func (db *DB) MarkUnpushed(ctx context.Context, writer string) error {
	_, err := db.pool.Exec(ctx,
		`INSERT INTO keyforge_data.deck_delta_unpushed (writer, since)
		 SELECT $1, coalesce(max(seq), 0) FROM keyforge_data.deck_delta
		 ON CONFLICT (writer) DO NOTHING`, writer)
	if err != nil {
		return fmt.Errorf("deckdb: mark unpushed: %w", err)
	}
	return nil
}

// MarkPushed records that the records of every row of a writer are in the
// bucket.
func (db *DB) MarkPushed(ctx context.Context, writer string) error {
	_, err := db.pool.Exec(ctx,
		`DELETE FROM keyforge_data.deck_delta_unpushed WHERE writer = $1`, writer)
	if err != nil {
		return fmt.Errorf("deckdb: mark pushed: %w", err)
	}
	return nil
}

// BuildCursor returns the highest deck_delta sequence number that a build
// can claim: every row up to it has its records in a store or the bucket.
// It stops before the rows of a writer that has not pushed their records,
// so the readers apply those rows after the snapshot. A snapshot that
// claimed them would have neither their decks nor their new cards.
func (db *DB) BuildCursor(ctx context.Context) (int64, error) {
	var maxSeq int64
	var since *int64
	err := db.pool.QueryRow(ctx,
		`SELECT coalesce((SELECT max(seq) FROM keyforge_data.deck_delta), 0),
			(SELECT min(since) FROM keyforge_data.deck_delta_unpushed)`).
		Scan(&maxSeq, &since)
	if err != nil {
		return 0, fmt.Errorf("deckdb: build cursor: %w", err)
	}
	return buildCursor(maxSeq, since), nil
}

// buildCursor is the rule of BuildCursor.
func buildCursor(maxSeq int64, unpushedSince *int64) int64 {
	if unpushedSince == nil {
		return maxSeq
	}
	return min(maxSeq, *unpushedSince)
}

// deltaRef is one deck_delta row as the database has it: the deck is in the
// row, or in a segment.
type deltaRef struct {
	seq     int64
	segment string
	idx     int
	deck    string
	acc     string
	cards   string
}

// DeltaAfter returns at most limit rows after a sequence number, in order.
// It reads the decks of the rows from their segments.
func (db *DB) DeltaAfter(ctx context.Context, seq int64, limit int) ([]deckindex.DeltaRow, error) {
	rows, err := db.pool.Query(ctx,
		`SELECT d.seq, coalesce(d.segment, ''), coalesce(d.idx, 0),
			CASE WHEN d.segment IS NULL THEN coalesce(d.deck::text, '') ELSE '' END,
			CASE WHEN d.segment IS NULL THEN coalesce(d.accolades::text, '') ELSE '' END,
			CASE WHEN d.segment IS NULL THEN coalesce((SELECT jsonb_agg(c.card)::text
				FROM keyforge_data.deck_delta_card c WHERE c.seq = d.seq), '') ELSE '' END
		 FROM keyforge_data.deck_delta d
		 WHERE d.seq > $1 ORDER BY d.seq LIMIT $2`, seq, limit)
	if err != nil {
		return nil, fmt.Errorf("deckdb: delta: %w", err)
	}
	refs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (deltaRef, error) {
		var r deltaRef
		err := row.Scan(&r.seq, &r.segment, &r.idx, &r.deck, &r.acc, &r.cards)
		return r, err
	})
	if err != nil {
		return nil, fmt.Errorf("deckdb: delta: %w", err)
	}
	var names []string
	seen := map[string]bool{}
	for _, r := range refs {
		if r.segment != "" && !seen[r.segment] {
			seen[r.segment] = true
			names = append(names, r.segment)
		}
	}
	segments, err := db.loadSegments(ctx, names)
	if err != nil {
		return nil, err
	}
	out := make([]deckindex.DeltaRow, 0, len(refs))
	for _, r := range refs {
		row, err := deltaRow(r, segments[r.segment])
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

// deltaRow makes the row of a reference. A row whose segment or deck is
// gone has only its sequence number: the reader moves its cursor past the
// row, and the next snapshot has the deck.
func deltaRow(r deltaRef, segment []segmentRow) (deckindex.DeltaRow, error) {
	out := deckindex.DeltaRow{Seq: r.seq}
	if r.segment != "" {
		if r.idx >= 0 && r.idx < len(segment) {
			s := segment[r.idx]
			out.Deck, out.Accolades, out.Cards = s.Deck, s.Accolades, s.Cards
		}
		return out, nil
	}
	if r.deck == "" {
		return out, nil
	}
	if r.cards != "" {
		if err := json.Unmarshal([]byte(r.cards), &out.Cards); err != nil {
			return out, fmt.Errorf("deckdb: decode cards %d: %w", r.seq, err)
		}
	}
	if err := json.Unmarshal([]byte(r.deck), &out.Deck); err != nil {
		return out, fmt.Errorf("deckdb: decode delta %d: %w", r.seq, err)
	}
	if r.acc != "" {
		if err := json.Unmarshal([]byte(r.acc), &out.Accolades); err != nil {
			return out, fmt.Errorf("deckdb: decode accolades %d: %w", r.seq, err)
		}
	}
	return out, nil
}

// PruneDelta deletes the rows that a snapshot has (seq <= upTo) and that
// are older than keep, and then the segments that no row names. It returns
// the number of rows that it deleted.
func (db *DB) PruneDelta(ctx context.Context, upTo int64, keep time.Duration) (int64, error) {
	rows, err := db.pool.Query(ctx,
		`DELETE FROM keyforge_data.deck_delta WHERE seq <= $1 AND created < now() - $2::interval
		 RETURNING coalesce(segment, '')`,
		upTo, fmt.Sprintf("%d seconds", int(keep.Seconds())))
	if err != nil {
		return 0, fmt.Errorf("deckdb: prune: %w", err)
	}
	deleted, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, fmt.Errorf("deckdb: prune: %w", err)
	}
	// The snapshot has the card objects of the rows that it has, so a card
	// row whose deck row is gone is not needed.
	if _, err := db.pool.Exec(ctx,
		`DELETE FROM keyforge_data.deck_delta_card c
		 WHERE NOT EXISTS (SELECT 1 FROM keyforge_data.deck_delta d WHERE d.seq = c.seq)`); err != nil {
		return 0, fmt.Errorf("deckdb: prune cards: %w", err)
	}
	if err := db.pruneSegments(ctx, deleted); err != nil {
		return 0, err
	}
	return int64(len(deleted)), nil
}

// pruneSegments deletes the segments of the deleted rows, and the old
// segments of the store, that no row names.
func (db *DB) pruneSegments(ctx context.Context, deleted []string) error {
	store, err := db.segments(ctx)
	if err != nil {
		return err
	}
	list, err := store.List(ctx)
	if err != nil {
		return fmt.Errorf("deckdb: list segments: %w", err)
	}
	now := time.Now()
	var old []SegmentInfo
	gone := map[string]bool{}
	for _, name := range deleted {
		gone[name] = true
	}
	for _, s := range list {
		switch {
		case gone[s.Name]:
			// A segment of the deleted rows goes at any age.
			old = append(old, SegmentInfo{Name: s.Name})
		case now.Sub(s.Created) >= orphanAge:
			old = append(old, s)
		}
	}
	if len(old) == 0 {
		return nil
	}
	names := make([]string, 0, len(old))
	for _, s := range old {
		names = append(names, s.Name)
	}
	// The delete can take a part of the rows of a segment, and an old
	// segment can have rows that no snapshot has yet.
	rows, err := db.pool.Query(ctx,
		`SELECT DISTINCT segment FROM keyforge_data.deck_delta WHERE segment = ANY($1)`, names)
	if err != nil {
		return fmt.Errorf("deckdb: named segments: %w", err)
	}
	still, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("deckdb: named segments: %w", err)
	}
	named := map[string]bool{}
	for _, name := range still {
		named[name] = true
	}
	for _, name := range unnamed(old, named, now) {
		if err := store.Delete(ctx, name); err != nil {
			return fmt.Errorf("deckdb: delete segment %s: %w", name, err)
		}
	}
	return nil
}

// Request is the state of one refresh request.
type Request struct {
	DeckID    string
	Priority  int
	Status    string
	Requested time.Time
	Done      time.Time
	// Misses counts the fetches in a row that Master Vault answered with
	// "not found". A fetch of the deck sets it back to zero.
	Misses int
}

// Wait is the time after Done before the queue takes the deck again:
// RefreshEvery, or the backoff of a missing deck.
func (r Request) Wait() time.Duration {
	if r.Status != StatusMissing || r.Misses < 1 {
		return RefreshEvery
	}
	w := MissingEvery
	for i := 1; i < r.Misses && w < MissingMax; i++ {
		w *= 2
	}
	return min(w, MissingMax)
}

// TooSoon reports whether the queue refuses the deck at now: the crawler
// finished the request less than Wait ago.
func (r Request) TooSoon(now time.Time) bool {
	return r.Status != StatusQueued && !r.Done.IsZero() && now.Sub(r.Done) < r.Wait()
}

// MissesAfter returns the miss count after a request ends with status: one
// more for a missing deck, zero for a fetched deck, the same for a failure.
func MissesAfter(cur int, status string) int {
	switch status {
	case StatusMissing:
		return cur + 1
	case StatusDone:
		return 0
	default:
		return cur
	}
}

// Enqueue asks for a deck. A deck that is queued stays queued, and takes
// the higher priority. A deck that the crawler finished within its Wait
// returns ErrTooSoon: a fetch in the last RefreshEvery, or a missing deck
// in its backoff. A full queue returns ErrQueueFull.
func (db *DB) Enqueue(ctx context.Context, deckID string, priority int) (Request, error) {
	cur, err := db.Request(ctx, deckID)
	switch {
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return Request{}, err
	case err == nil && cur.Status == StatusQueued:
		if priority < cur.Priority {
			_, err = db.pool.Exec(
				ctx,
				`UPDATE keyforge_data.deck_refresh SET priority = $2 WHERE deck_id = $1`,
				deckID,
				priority,
			)
		}
		return cur, err
	case err == nil && cur.TooSoon(time.Now()):
		return cur, ErrTooSoon
	}
	var open int
	if err := db.pool.QueryRow(
		ctx,
		`SELECT count(*) FROM keyforge_data.deck_refresh WHERE status = 'queued'`,
	).Scan(&open); err != nil {
		return Request{}, err
	}
	if open >= MaxQueued {
		return Request{}, ErrQueueFull
	}
	_, err = db.pool.Exec(ctx,
		`INSERT INTO keyforge_data.deck_refresh (deck_id, priority) VALUES ($1, $2)
		 ON CONFLICT (deck_id) DO UPDATE
		 SET priority = excluded.priority, status = 'queued', requested = now(), done = NULL`,
		deckID, priority)
	if err != nil {
		return Request{}, fmt.Errorf("deckdb: enqueue: %w", err)
	}
	return db.Request(ctx, deckID)
}

// Request returns the request of a deck, or pgx.ErrNoRows.
func (db *DB) Request(ctx context.Context, deckID string) (Request, error) {
	var r Request
	var done *time.Time
	err := db.pool.QueryRow(ctx,
		`SELECT deck_id::text, priority, status, requested, done, misses
		 FROM keyforge_data.deck_refresh WHERE deck_id = $1`, deckID).
		Scan(&r.DeckID, &r.Priority, &r.Status, &r.Requested, &done, &r.Misses)
	if done != nil {
		r.Done = *done
	}
	return r, err
}

// IsNoRequest reports whether an error of Request means that the deck has
// no request.
func IsNoRequest(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// Next returns the first queued request: the missing decks first, then the
// refreshes, oldest first. It reports false when the queue is empty.
func (db *DB) Next(ctx context.Context) (Request, bool, error) {
	var r Request
	err := db.pool.QueryRow(ctx,
		`SELECT deck_id::text, priority, status, requested, misses FROM keyforge_data.deck_refresh
		 WHERE status = 'queued' ORDER BY priority, requested LIMIT 1`).
		Scan(&r.DeckID, &r.Priority, &r.Status, &r.Requested, &r.Misses)
	if errors.Is(err, pgx.ErrNoRows) {
		return Request{}, false, nil
	}
	if err != nil {
		return Request{}, false, fmt.Errorf("deckdb: next: %w", err)
	}
	return r, true, nil
}

// Finish sets the state of a request. The miss count changes as
// MissesAfter says, so a deck that Master Vault keeps not finding waits
// longer each time.
func (db *DB) Finish(ctx context.Context, deckID, status string) error {
	_, err := db.pool.Exec(
		ctx,
		`UPDATE keyforge_data.deck_refresh
		 SET status = $2, done = now(),
		     misses = CASE $2 WHEN 'missing' THEN misses + 1 WHEN 'done' THEN 0 ELSE misses END
		 WHERE deck_id = $1`,
		deckID,
		status,
	)
	if err != nil {
		return fmt.Errorf("deckdb: finish: %w", err)
	}
	return nil
}
