// Package rawpush copies the raw store to the private bucket, so that the
// bucket has every deck that a crawl stores (ADR 0002, ADR 0006).
//
// A push uploads each file that the bucket does not have with the same
// size and CRC32C. Closed shards and linked objects never change, so a push
// after the first one uploads only the new files, the open shard, and the
// manifests. When a crawl closes a shard, it deletes the open shard file. The
// push deletes that file in the bucket too, so the bucket does not have the
// same decks twice.
package rawpush

import (
	"context"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"

	"cloud.google.com/go/storage"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
)

// CredentialsEnv is the environment variable with the JSON key of a service
// account. If it is empty, the client uses the Application Default
// Credentials, as on Cloud Run.
const CredentialsEnv = "KFDATA_GCP_CREDENTIALS"

// Pusher copies a local raw store to a bucket prefix.
type Pusher struct {
	Bucket *storage.BucketHandle
	// Prefix is the object path of the store root, without a trailing slash,
	// for example "raw/mv".
	Prefix string
	// Root is the local store root.
	Root string
	Log  *slog.Logger
}

// New returns a pusher for a gs://bucket/prefix URL.
func New(ctx context.Context, url, root string, log *slog.Logger) (*Pusher, error) {
	rest, ok := strings.CutPrefix(url, "gs://")
	if !ok {
		return nil, fmt.Errorf("rawpush: %q is not a gs:// URL", url)
	}
	bucket, prefix, _ := strings.Cut(rest, "/")
	var opts []option.ClientOption
	if key := os.Getenv(CredentialsEnv); key != "" {
		opts = append(opts, option.WithAuthCredentialsJSON(option.ServiceAccount, []byte(key)))
	}
	client, err := storage.NewClient(ctx, opts...)
	if err != nil {
		return nil, err
	}
	return &Pusher{
		Bucket: client.Bucket(bucket),
		Prefix: strings.Trim(prefix, "/"),
		Root:   root,
		Log:    log,
	}, nil
}

type remote struct {
	size   int64
	crc32c uint32
}

// Push uploads the changed files and deletes the stale open shards. It
// returns the number of uploaded files.
func (p *Pusher) Push(ctx context.Context) (int, error) {
	objects, err := p.list(ctx)
	if err != nil {
		return 0, err
	}
	local := map[string]bool{}
	uploaded := 0
	err = filepath.WalkDir(p.Root, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(file, ".tmp") {
			return err
		}
		rel, err := filepath.Rel(p.Root, file)
		if err != nil {
			return err
		}
		name := p.object(filepath.ToSlash(rel))
		local[name] = true
		up, err := p.pushFile(ctx, file, name, objects)
		if up {
			uploaded++
		}
		return err
	})
	if err != nil {
		return uploaded, err
	}
	return uploaded, p.deleteStale(ctx, objects, local)
}

func (p *Pusher) object(rel string) string {
	if p.Prefix == "" {
		return rel
	}
	return p.Prefix + "/" + rel
}

func (p *Pusher) list(ctx context.Context) (map[string]remote, error) {
	out := map[string]remote{}
	q := &storage.Query{Prefix: p.object("")}
	if err := q.SetAttrSelection([]string{"Name", "Size", "CRC32C"}); err != nil {
		return nil, err
	}
	it := p.Bucket.Objects(ctx, q)
	for {
		a, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		out[a.Name] = remote{a.Size, a.CRC32C}
	}
}

// pushFile uploads one file if the bucket does not have the same content.
func (p *Pusher) pushFile(
	ctx context.Context,
	file, name string,
	objects map[string]remote,
) (bool, error) {
	f, err := os.Open(file)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			// The crawl renamed or deleted the file during the walk.
			return false, nil
		}
		return false, err
	}
	defer func() { _ = f.Close() }()
	h := crc32.New(crc32.MakeTable(crc32.Castagnoli))
	size, err := f.WriteTo(h)
	if err != nil {
		return false, err
	}
	if r, ok := objects[name]; ok && r.size == size && r.crc32c == h.Sum32() {
		return false, nil
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return false, err
	}
	w := p.Bucket.Object(name).NewWriter(ctx)
	// Only the bytes that the CRC covers. The open shard grows during the
	// upload.
	if _, err := io.CopyN(w, f, size); err != nil {
		_ = w.Close()
		return false, fmt.Errorf("rawpush: upload %s: %w", name, err)
	}
	if err := w.Close(); err != nil {
		return false, fmt.Errorf("rawpush: upload %s: %w", name, err)
	}
	return true, nil
}

// deleteStale deletes the open shards in the bucket that the crawl closed. It
// deletes only the shards of the crawls that the local store has: another
// writer of the prefix, such as another Cloud Run instance, keeps its own.
func (p *Pusher) deleteStale(
	ctx context.Context,
	objects map[string]remote,
	local map[string]bool,
) error {
	for name := range objects {
		if local[name] || !isOpenShard(name) || !p.hasCrawl(name) {
			continue
		}
		if err := p.Bucket.Object(name).Delete(ctx); err != nil &&
			!errors.Is(err, storage.ErrObjectNotExist) {
			return err
		}
		p.Log.Info("deleted closed open shard", "object", name)
	}
	return nil
}

// isOpenShard reports whether an object is the open shard of a crawl:
// crawls/<id>/decks/<seq>.jsonl.
func isOpenShard(name string) bool {
	dir, file := path.Split(name)
	return strings.HasSuffix(file, ".jsonl") && path.Base(dir) == "decks"
}

// hasCrawl reports whether the local store has the crawl of an object
// crawls/<id>/....
func (p *Pusher) hasCrawl(name string) bool {
	rel := strings.TrimPrefix(strings.TrimPrefix(name, p.Prefix), "/")
	parts := strings.SplitN(rel, "/", 3)
	if len(parts) < 3 || parts[0] != "crawls" {
		return false
	}
	_, err := os.Stat(filepath.Join(p.Root, "crawls", parts[1]))
	return err == nil
}

// Pull downloads each object of the prefix that the local store does not
// have with the same size and CRC32C. It returns the number of downloaded
// files. A reader of another writer's store uses it, for example the index
// build on den for the records of data.keyforge.cards.
func (p *Pusher) Pull(ctx context.Context) (int, error) {
	objects, err := p.list(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for name, r := range objects {
		rel := strings.TrimPrefix(strings.TrimPrefix(name, p.Prefix), "/")
		if rel == "" || strings.HasSuffix(rel, "/") {
			continue
		}
		if same, err := sameFile(filepath.Join(p.Root, rel), r); err != nil || same {
			if err != nil {
				return n, err
			}
			continue
		}
		if err := p.PullFile(ctx, rel); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// PullFile downloads one object of the prefix to the same path under the
// local store. It does nothing if the object does not exist.
func (p *Pusher) PullFile(ctx context.Context, rel string) error {
	r, err := p.Bucket.Object(p.object(rel)).NewReader(ctx)
	if errors.Is(err, storage.ErrObjectNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	path := filepath.Join(p.Root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := r.WriteTo(f); err != nil {
		_ = f.Close()
		return fmt.Errorf("rawpush: download %s: %w", rel, err)
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// sameFile reports whether a local file has the size and CRC32C of an
// object.
func sameFile(path string, r remote) (bool, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	h := crc32.New(crc32.MakeTable(crc32.Castagnoli))
	size, err := f.WriteTo(h)
	if err != nil {
		return false, err
	}
	return size == r.size && h.Sum32() == r.crc32c, nil
}
