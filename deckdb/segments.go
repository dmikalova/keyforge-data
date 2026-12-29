package deckdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/storage"
	"github.com/klauspost/compress/zstd"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"

	"github.com/dmikalova/keyforge-data/deckindex"
)

// SegmentsEnv is the environment variable with the gs://bucket/prefix URL
// of the deck_delta segments. Empty is DefaultSegmentsURL for a reader. A
// writer with the value SegmentsInline keeps the decks in the rows, as
// before the segments: a crawl without bucket credentials uses it.
const SegmentsEnv = "KFDATA_DELTA_URL"

// writesSegments reports whether a writer with the SegmentsEnv value writes
// segments. A writer without the variable keeps the decks in the rows
// until every reader reads segments.
func writesSegments(env string) bool {
	return env != "" && env != SegmentsInline
}

// DefaultSegmentsURL is where the writers and the readers keep the segments.
const DefaultSegmentsURL = "gs://mklv-keyforge-data/decks/delta"

// SegmentsInline is the SegmentsEnv value of a writer without segments.
const SegmentsInline = "inline"

// CredentialsEnv is the environment variable with the JSON key of a service
// account. If it is empty, the client uses the Application Default
// Credentials, as on Cloud Run.
const CredentialsEnv = "KFDATA_GCP_CREDENTIALS"

// segmentSuffix ends the name of each segment object.
const segmentSuffix = ".json.zst"

// orphanAge is the age after which PruneDelta deletes a segment that no row
// names. A writer uploads a segment before it writes the rows, so a young
// segment without rows can be a write in progress.
const orphanAge = 24 * time.Hour

// maxCachedSegments is the most decoded segments that a reader keeps. A
// reader takes the rows in order, so it needs a segment for a few reads.
const maxCachedSegments = 256

// segmentReads is the most segment downloads at one time.
const segmentReads = 8

// ErrNoSegment is the error of a segment that the store does not have.
var ErrNoSegment = errors.New("deckdb: the segment does not exist")

// Segments is the store of the deck_delta segments. A segment has the
// decks, the accolades and the new card objects of one PutDelta call. The
// rows keep only the sequence numbers, so a reader takes the deck data from
// the bucket and not from the database, which bills its egress.
type Segments interface {
	Put(ctx context.Context, name string, b []byte) error
	// Get returns ErrNoSegment for a name that the store does not have.
	Get(ctx context.Context, name string) ([]byte, error)
	// Delete of a name that the store does not have is no error.
	Delete(ctx context.Context, name string) error
	List(ctx context.Context) ([]SegmentInfo, error)
}

// SegmentInfo is one segment of a store.
type SegmentInfo struct {
	Name    string
	Created time.Time
}

type gcsSegments struct {
	bucket *storage.BucketHandle
	prefix string
}

// OpenSegments returns the segment store of a gs://bucket/prefix URL.
func OpenSegments(ctx context.Context, url string) (Segments, error) {
	rest, ok := strings.CutPrefix(url, "gs://")
	if !ok {
		return nil, fmt.Errorf("deckdb: %q is not a gs:// URL", url)
	}
	bucket, prefix, _ := strings.Cut(strings.TrimSuffix(rest, "/"), "/")
	var opts []option.ClientOption
	if key := os.Getenv(CredentialsEnv); key != "" {
		opts = append(opts, option.WithAuthCredentialsJSON(option.ServiceAccount, []byte(key)))
	}
	client, err := storage.NewClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("deckdb: open segments: %w", err)
	}
	return &gcsSegments{bucket: client.Bucket(bucket), prefix: prefix}, nil
}

func (s *gcsSegments) object(name string) *storage.ObjectHandle {
	return s.bucket.Object(path.Join(s.prefix, name))
}

func (s *gcsSegments) Put(ctx context.Context, name string, b []byte) error {
	w := s.object(name).NewWriter(ctx)
	w.ContentType = "application/zstd"
	if _, err := w.Write(b); err != nil {
		_ = w.Close()
		return err
	}
	return w.Close()
}

func (s *gcsSegments) Get(ctx context.Context, name string) ([]byte, error) {
	r, err := s.object(name).NewReader(ctx)
	if errors.Is(err, storage.ErrObjectNotExist) {
		return nil, ErrNoSegment
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(r)
}

func (s *gcsSegments) Delete(ctx context.Context, name string) error {
	err := s.object(name).Delete(ctx)
	if errors.Is(err, storage.ErrObjectNotExist) {
		return nil
	}
	return err
}

func (s *gcsSegments) List(ctx context.Context) ([]SegmentInfo, error) {
	prefix := s.prefix
	if prefix != "" {
		prefix += "/"
	}
	var out []SegmentInfo
	it := s.bucket.Objects(ctx, &storage.Query{Prefix: prefix})
	for {
		a, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		name := strings.TrimPrefix(a.Name, prefix)
		if strings.HasSuffix(name, segmentSuffix) && !strings.Contains(name, "/") {
			out = append(out, SegmentInfo{Name: name, Created: a.Created})
		}
	}
}

// segmentRow is one deck of a segment.
type segmentRow struct {
	Deck      deckindex.Deck       `json:"deck"`
	Accolades []deckindex.Accolade `json:"accolades,omitempty"`
	Cards     []jsontext.Value     `json:"cards,omitempty"`
}

// segmentName returns a new segment name. The time puts the names in the
// order of the writes, and the random part keeps two writers apart.
func segmentName(now time.Time) string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return now.UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(b[:]) + segmentSuffix
}

// encodeSegment writes the rows as compressed JSON, in their order.
func encodeSegment(rows []deckindex.DeltaRow) ([]byte, error) {
	list := make([]segmentRow, 0, len(rows))
	for _, r := range rows {
		list = append(list, segmentRow{Deck: r.Deck, Accolades: r.Accolades, Cards: r.Cards})
	}
	b, err := json.Marshal(list)
	if err != nil {
		return nil, err
	}
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = enc.Close() }()
	return enc.EncodeAll(b, nil), nil
}

func decodeSegment(b []byte) ([]segmentRow, error) {
	dec, err := zstd.NewReader(nil)
	if err != nil {
		return nil, err
	}
	defer dec.Close()
	raw, err := dec.DecodeAll(b, nil)
	if err != nil {
		return nil, err
	}
	var list []segmentRow
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	return list, nil
}

// segmentState is the segment store of a DB and the segments that it read.
type segmentState struct {
	mu    sync.Mutex
	store Segments
	rows  map[string][]segmentRow
	order []string
}

// SetSegments sets the segment store. Without it, the first use opens the
// store of SegmentsEnv.
func (db *DB) SetSegments(s Segments) {
	db.seg.mu.Lock()
	db.seg.store = s
	db.seg.mu.Unlock()
}

// segments returns the segment store, and opens it at the first use. A
// failed open is tried again at the next use.
func (db *DB) segments(ctx context.Context) (Segments, error) {
	db.seg.mu.Lock()
	defer db.seg.mu.Unlock()
	if db.seg.store != nil {
		return db.seg.store, nil
	}
	url := os.Getenv(SegmentsEnv)
	if url == "" || url == SegmentsInline {
		url = DefaultSegmentsURL
	}
	// The client outlives the call that opens it.
	s, err := OpenSegments(context.WithoutCancel(ctx), url)
	if err != nil {
		return nil, err
	}
	db.seg.store = s
	return s, nil
}

// segment returns the decks of a segment. It returns nil for a segment that
// the store does not have.
func (db *DB) segment(ctx context.Context, name string) ([]segmentRow, error) {
	db.seg.mu.Lock()
	rows, ok := db.seg.rows[name]
	db.seg.mu.Unlock()
	if ok {
		return rows, nil
	}
	store, err := db.segments(ctx)
	if err != nil {
		return nil, err
	}
	b, err := store.Get(ctx, name)
	if errors.Is(err, ErrNoSegment) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("deckdb: read segment %s: %w", name, err)
	}
	if rows, err = decodeSegment(b); err != nil {
		return nil, fmt.Errorf("deckdb: decode segment %s: %w", name, err)
	}
	db.seg.mu.Lock()
	defer db.seg.mu.Unlock()
	if _, ok := db.seg.rows[name]; !ok {
		if db.seg.rows == nil {
			db.seg.rows = map[string][]segmentRow{}
		}
		db.seg.rows[name] = rows
		db.seg.order = append(db.seg.order, name)
		for len(db.seg.order) > maxCachedSegments {
			delete(db.seg.rows, db.seg.order[0])
			db.seg.order = db.seg.order[1:]
		}
	}
	return rows, nil
}

// loadSegments reads the segments of names, segmentReads at one time.
func (db *DB) loadSegments(ctx context.Context, names []string) (map[string][]segmentRow, error) {
	out := make(map[string][]segmentRow, len(names))
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		first error
	)
	todo := make(chan string)
	for range min(segmentReads, len(names)) {
		wg.Go(func() {
			for name := range todo {
				rows, err := db.segment(ctx, name)
				mu.Lock()
				if err != nil && first == nil {
					first = err
				}
				out[name] = rows
				mu.Unlock()
			}
		})
	}
	for _, name := range names {
		todo <- name
	}
	close(todo)
	wg.Wait()
	return out, first
}

// unnamed returns the names of old that are not in named and are older than
// orphanAge.
func unnamed(old []SegmentInfo, named map[string]bool, now time.Time) []string {
	var out []string
	for _, s := range old {
		if !named[s.Name] && now.Sub(s.Created) >= orphanAge {
			out = append(out, s.Name)
		}
	}
	return out
}
