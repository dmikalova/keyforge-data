// Package deckstore keeps the deck index snapshots in the private bucket
// (ADR 0009). The layout under the prefix is:
//
//	manifest.json        the current snapshot
//	<version>.kfdi.zst   one snapshot
//
// Publish uploads a snapshot, then changes the manifest, then deletes the
// old snapshots and keeps the newest Keep. A reader reads the manifest and
// then the snapshot that it names, so it never sees half a snapshot.
package deckstore

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"cloud.google.com/go/storage"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"

	"github.com/dmikalova/keyforge-data/deckindex"
)

// CredentialsEnv is the environment variable with the JSON key of a service
// account. If it is empty, the client uses the Application Default
// Credentials, as on Cloud Run.
const CredentialsEnv = "KFDATA_GCP_CREDENTIALS"

// Keep is the number of snapshots that Publish keeps. The previous snapshot
// stays for a reader that read the manifest before the new one. Each
// snapshot is about 650 MB, so an older one only costs storage.
const Keep = 2

const (
	manifestName = "manifest.json"
	suffix       = ".kfdi.zst"
)

// Manifest names the current snapshot.
type Manifest struct {
	Version  string    `json:"version"`
	Object   string    `json:"object"`
	Built    time.Time `json:"built"`
	Decks    int       `json:"decks"`
	DeltaSeq int64     `json:"deltaSeq"`
	Bytes    int64     `json:"bytes"`
}

// Store is a bucket prefix.
type Store struct {
	bucket *storage.BucketHandle
	prefix string
}

// Open returns the store of a gs://bucket/prefix URL. A URL that ends in
// /manifest.json names the same prefix.
func Open(ctx context.Context, url string) (*Store, error) {
	rest, ok := strings.CutPrefix(url, "gs://")
	if !ok {
		return nil, fmt.Errorf("deckstore: %q is not a gs:// URL", url)
	}
	rest = strings.TrimSuffix(strings.TrimSuffix(rest, manifestName), "/")
	bucket, prefix, _ := strings.Cut(rest, "/")
	var opts []option.ClientOption
	if key := os.Getenv(CredentialsEnv); key != "" {
		opts = append(opts, option.WithAuthCredentialsJSON(option.ServiceAccount, []byte(key)))
	}
	client, err := storage.NewClient(ctx, opts...)
	if err != nil {
		return nil, err
	}
	return &Store{bucket: client.Bucket(bucket), prefix: prefix}, nil
}

func (s *Store) object(name string) *storage.ObjectHandle {
	return s.bucket.Object(path.Join(s.prefix, name))
}

// Manifest reads the manifest. It returns os.ErrNotExist when the store
// has no snapshot.
func (s *Store) Manifest(ctx context.Context) (Manifest, error) {
	r, err := s.object(manifestName).NewReader(ctx)
	if errors.Is(err, storage.ErrObjectNotExist) {
		return Manifest{}, os.ErrNotExist
	}
	if err != nil {
		return Manifest{}, err
	}
	defer func() { _ = r.Close() }()
	b, err := io.ReadAll(r)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return Manifest{}, fmt.Errorf("deckstore: decode manifest: %w", err)
	}
	return m, nil
}

// Load reads the current snapshot. It downloads the parts of the snapshot
// in parallel (parts.go), and the load decodes them as they come.
func (s *Store) Load(ctx context.Context) (*deckindex.Index, Manifest, error) {
	x, m, _, err := s.LoadTimed(ctx)
	return x, m, err
}

// LoadStats splits the time of a load: Wait is the time that the decode
// waited for the download, and the rest of Total is the decode.
type LoadStats struct {
	Total, Wait time.Duration
}

// LoadTimed is Load, and it also reports where the load spent its time.
func (s *Store) LoadTimed(ctx context.Context) (*deckindex.Index, Manifest, LoadStats, error) {
	start := time.Now()
	m, err := s.Manifest(ctx)
	if err != nil {
		return nil, m, LoadStats{}, err
	}
	obj := s.object(m.Object)
	size := m.Bytes
	if size <= 0 {
		attrs, err := obj.Attrs(ctx)
		if err != nil {
			return nil, m, LoadStats{}, fmt.Errorf("deckstore: open %s: %w", m.Object, err)
		}
		size = attrs.Size
	}
	r := newPartsReader(ctx, func(ctx context.Context, off, n int64) (io.ReadCloser, error) {
		return obj.NewRangeReader(ctx, off, n)
	}, size)
	defer func() { _ = r.Close() }()
	x, err := deckindex.Load(r)
	st := LoadStats{Total: time.Since(start), Wait: r.wait}
	if err != nil {
		return nil, m, st, fmt.Errorf("deckstore: load %s: %w", m.Object, err)
	}
	return x, m, st, nil
}

// LoadIDs reads the header and the deck IDs of the current snapshot
// (deckindex.LoadIDs).
func (s *Store) LoadIDs(ctx context.Context) (deckindex.Header, [][16]byte, error) {
	m, err := s.Manifest(ctx)
	if err != nil {
		return deckindex.Header{}, nil, err
	}
	r, err := s.object(m.Object).NewReader(ctx)
	if err != nil {
		return deckindex.Header{}, nil, fmt.Errorf("deckstore: open %s: %w", m.Object, err)
	}
	defer func() { _ = r.Close() }()
	return deckindex.LoadIDs(r)
}

// Publish uploads a snapshot and makes it current. It does nothing and
// reports false when the current snapshot has the same version.
func (s *Store) Publish(ctx context.Context, x *deckindex.Index) (Manifest, bool, error) {
	h := x.Header()
	cur, err := s.Manifest(ctx)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Manifest{}, false, err
	}
	if err == nil && cur.Version == h.Version {
		return cur, false, nil
	}
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		return Manifest{}, false, err
	}
	m := Manifest{
		Version:  h.Version,
		Object:   h.Version + suffix,
		Built:    h.Built,
		Decks:    h.Decks,
		DeltaSeq: h.DeltaSeq,
		Bytes:    int64(buf.Len()),
	}
	if err := s.put(ctx, m.Object, buf.Bytes(), "application/zstd"); err != nil {
		return Manifest{}, false, err
	}
	mb, err := json.Marshal(m)
	if err != nil {
		return Manifest{}, false, err
	}
	if err := s.put(ctx, manifestName, mb, "application/json"); err != nil {
		return Manifest{}, false, err
	}
	return m, true, s.prune(ctx, m.Object)
}

func (s *Store) put(ctx context.Context, name string, b []byte, contentType string) error {
	w := s.object(name).NewWriter(ctx)
	w.ContentType = contentType
	w.CacheControl = "no-store"
	if _, err := w.Write(b); err != nil {
		_ = w.Close()
		return fmt.Errorf("deckstore: write %s: %w", name, err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("deckstore: close %s: %w", name, err)
	}
	return nil
}

// prune deletes the snapshots other than the newest Keep. It never deletes
// the current snapshot.
func (s *Store) prune(ctx context.Context, current string) error {
	type obj struct {
		name    string
		created time.Time
	}
	var objs []obj
	prefix := s.prefix
	if prefix != "" {
		prefix += "/"
	}
	it := s.bucket.Objects(ctx, &storage.Query{Prefix: prefix})
	for {
		a, err := it.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(a.Name, prefix)
		if strings.HasSuffix(name, suffix) && !strings.Contains(name, "/") {
			objs = append(objs, obj{name: name, created: a.Created})
		}
	}
	slices.SortFunc(objs, func(a, b obj) int { return b.created.Compare(a.created) })
	for i, o := range objs {
		if i < Keep || o.name == current {
			continue
		}
		if err := s.object(o.name).Delete(ctx); err != nil &&
			!errors.Is(err, storage.ErrObjectNotExist) {
			return err
		}
	}
	return nil
}
