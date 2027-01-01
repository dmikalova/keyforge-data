// Package rawpush copies the raw store to the private bucket, so that the
// bucket has every deck that a crawl stores (ADR 0002, ADR 0006).
//
// A push uploads each file that the bucket does not have with the same
// size and CRC32C. Closed shards and linked objects never change, so a push
// after the first one uploads only the new files, the open shard, and the
// manifests. When a crawl closes a shard, it deletes the open shard file. The
// push deletes that file in the bucket too, so the bucket does not have the
// same decks twice.
//
// A pusher with a State file remembers what it uploaded, and compares the
// files with the state instead of a listing. It lists the bucket again when
// the state is older than stateMaxAge, so a change by another writer gets
// fixed within a day.
package rawpush

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"cloud.google.com/go/storage"
	"golang.org/x/sync/errgroup"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"

	"github.com/dmikalova/keyforge-data/raw"
)

// CredentialsEnv is the environment variable with the JSON key of a service
// account. If it is empty, the client uses the Application Default
// Credentials, as on Cloud Run.
const CredentialsEnv = "KFDATA_GCP_CREDENTIALS"

// pullWorkers is the number of downloads of a pull at one time. A pull of
// many small files waits on the round trips, not on the bytes.
const pullWorkers = 16

// stateMaxAge is the age of a push state after which a push lists the
// bucket again.
const stateMaxAge = 24 * time.Hour

// StateFile is the name of the push state in the store root. The walk skips
// it, as it skips every name that starts with a dot.
const StateFile = ".push-state.json"

// Pusher copies a local raw store to a bucket prefix.
type Pusher struct {
	Bucket *storage.BucketHandle
	// Prefix is the object path of the store root, without a trailing slash,
	// for example "raw/mv".
	Prefix string
	// Root is the local store root.
	Root string
	Log  *slog.Logger
	// CreateOnly is a directory of the store, for example "linked/", whose
	// files never change after the first write. A push does not list it: it
	// uploads each new file with a "does not exist" precondition, and it
	// remembers the files that the bucket has. So the push does not need a
	// local copy of the files that other writers put there.
	CreateOnly string
	// State is the path of the push state file, or empty for a listing at
	// each push.
	State string

	// created is the CreateOnly objects that the bucket has.
	created map[string]bool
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

// pushState is the State file: the objects that the bucket has, as the last
// listing and the uploads after it saw them.
type pushState struct {
	// Dest is the gs:// prefix of the objects. A state of another
	// destination does not count.
	Dest     string            `json:"dest"`
	ListedAt time.Time         `json:"listedAt"`
	Objects  map[string]stored `json:"objects"`
}

type stored struct {
	Size   int64  `json:"size"`
	CRC32C uint32 `json:"crc32c"`
}

// isStoreFile reports whether a store path is a file that the push copies:
// a record, a manifest, or a shard. It leaves out temporary files, backups,
// dot files and the files in a dot directory (the staging of a fold of
// the records of data.keyforge.cards), and the Go files of a store root in the repository.
func isStoreFile(rel string) bool {
	for part := range strings.SplitSeq(rel, "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	base := path.Base(rel)
	for _, ext := range []string{".json", ".jsonl", ".jsonl.zst"} {
		if strings.HasSuffix(base, ext) {
			return true
		}
	}
	return false
}

// Object is one object of the prefix.
type Object struct {
	// Rel is the path under the prefix, for example "pacer.json".
	Rel     string
	Size    int64
	CRC32C  uint32
	Updated time.Time
}

// Push uploads the changed files and deletes the stale open shards. It
// returns the number of uploaded files. Push is not safe for concurrent use.
func (p *Pusher) Push(ctx context.Context) (int, error) {
	objects, listedAt, err := p.objects(ctx)
	if err != nil {
		return 0, err
	}
	local := map[string]bool{}
	uploaded := 0
	err = filepath.WalkDir(p.Root, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(p.Root, file)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !isStoreFile(rel) {
			return nil
		}
		name := p.object(rel)
		local[name] = true
		var up bool
		if p.isCreateOnly(rel) {
			up, err = p.createFile(ctx, file, name)
		} else {
			up, err = p.pushFile(ctx, file, name, objects)
		}
		if up {
			uploaded++
		}
		return err
	})
	if err != nil {
		return uploaded, err
	}
	if err := p.deleteStale(ctx, objects, local); err != nil {
		return uploaded, err
	}
	return uploaded, p.saveState(objects, listedAt)
}

// objects returns the objects that a push compares, and the time of their
// listing: the State file if it is new enough, or else a listing.
func (p *Pusher) objects(ctx context.Context) (map[string]remote, time.Time, error) {
	if st, ok := p.loadState(); ok && time.Since(st.ListedAt) < stateMaxAge {
		out := make(map[string]remote, len(st.Objects))
		for name, o := range st.Objects {
			out[name] = remote{o.Size, o.CRC32C}
		}
		return out, st.ListedAt, nil
	}
	now := time.Now()
	objects, err := p.listPush(ctx)
	return objects, now, err
}

// dest is the gs:// prefix of the pusher.
func (p *Pusher) dest() string {
	if p.Bucket == nil {
		return p.Prefix
	}
	return "gs://" + p.Bucket.BucketName() + "/" + p.Prefix
}

// loadState reads the State file. It reports false if there is no usable
// state.
func (p *Pusher) loadState() (pushState, bool) {
	if p.State == "" {
		return pushState{}, false
	}
	b, err := os.ReadFile(p.State)
	if err != nil {
		return pushState{}, false
	}
	var st pushState
	if json.Unmarshal(b, &st) != nil || st.Dest != p.dest() || st.Objects == nil {
		return pushState{}, false
	}
	return st, true
}

// saveState writes the State file atomically.
func (p *Pusher) saveState(objects map[string]remote, listedAt time.Time) error {
	if p.State == "" {
		return nil
	}
	st := pushState{
		Dest:     p.dest(),
		ListedAt: listedAt,
		Objects:  make(map[string]stored, len(objects)),
	}
	for name, o := range objects {
		st.Objects[name] = stored{o.size, o.crc32c}
	}
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tmp := p.State + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p.State)
}

func (p *Pusher) object(rel string) string {
	if p.Prefix == "" {
		return rel
	}
	return p.Prefix + "/" + rel
}

// rel returns the path of an object under the prefix.
func (p *Pusher) rel(name string) string {
	return strings.TrimPrefix(strings.TrimPrefix(name, p.Prefix), "/")
}

// isCreateOnly reports whether a store path is in the CreateOnly directory.
func (p *Pusher) isCreateOnly(rel string) bool {
	return p.CreateOnly != "" && strings.HasPrefix(rel, p.CreateOnly)
}

// List returns the objects of the prefix.
func (p *Pusher) List(ctx context.Context) ([]Object, error) {
	var out []Object
	err := p.each(ctx, p.object(""), "", func(a *storage.ObjectAttrs) {
		out = append(out, Object{
			Rel: p.rel(a.Name), Size: a.Size, CRC32C: a.CRC32C, Updated: a.Updated,
		})
	})
	return out, err
}

// listPush returns the objects that a push compares: the whole prefix, or
// the prefix without the CreateOnly directory.
func (p *Pusher) listPush(ctx context.Context) (map[string]remote, error) {
	out := map[string]remote{}
	add := func(a *storage.ObjectAttrs) { out[a.Name] = remote{a.Size, a.CRC32C} }
	if p.CreateOnly == "" {
		return out, p.each(ctx, p.object(""), "", add)
	}
	// The files at the root, and the directories, one level at a time.
	var dirs []string
	err := p.each(ctx, p.object(""), "/", func(a *storage.ObjectAttrs) {
		if a.Prefix != "" {
			dirs = append(dirs, a.Prefix)
			return
		}
		add(a)
	})
	if err != nil {
		return nil, err
	}
	for _, dir := range dirs {
		if p.isCreateOnly(p.rel(dir)) {
			continue
		}
		if err := p.each(ctx, dir, "", add); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// each calls fn with each object under a prefix. With a delimiter, it also
// calls fn with each directory, as an ObjectAttrs with only Prefix set.
func (p *Pusher) each(
	ctx context.Context,
	prefix, delim string,
	fn func(*storage.ObjectAttrs),
) error {
	q := &storage.Query{Prefix: prefix, Delimiter: delim}
	if err := q.SetAttrSelection([]string{"Name", "Size", "CRC32C", "Updated"}); err != nil {
		return err
	}
	it := p.Bucket.Objects(ctx, q)
	for {
		a, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return nil
		}
		if err != nil {
			return err
		}
		fn(a)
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
	// Only the bytes that the CRC covers. The open shard grows during the
	// upload.
	if err := p.upload(ctx, p.Bucket.Object(name), f, size); err != nil {
		return false, err
	}
	objects[name] = remote{size, h.Sum32()}
	return true, nil
}

// createFile uploads one file of the CreateOnly directory, unless the bucket
// has it. It reports false when the bucket had it.
func (p *Pusher) createFile(ctx context.Context, file, name string) (bool, error) {
	if p.created[name] {
		return false, nil
	}
	f, err := os.Open(file)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	obj := p.Bucket.Object(name).If(storage.Conditions{DoesNotExist: true})
	err = p.upload(ctx, obj, f, info.Size())
	if err != nil && !isPreconditionFailed(err) {
		return false, err
	}
	if p.created == nil {
		p.created = map[string]bool{}
	}
	p.created[name] = true
	return err == nil, nil
}

// upload writes size bytes of r to an object.
func (p *Pusher) upload(ctx context.Context, obj *storage.ObjectHandle, r io.Reader,
	size int64,
) error {
	w := obj.NewWriter(ctx)
	if _, err := io.CopyN(w, r, size); err != nil {
		_ = w.Close()
		return fmt.Errorf("rawpush: upload %s: %w", obj.ObjectName(), err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("rawpush: upload %s: %w", obj.ObjectName(), err)
	}
	return nil
}

// isPreconditionFailed reports whether an upload failed because the object
// exists.
func isPreconditionFailed(err error) bool {
	var e *googleapi.Error
	return errors.As(err, &e) && e.Code == http.StatusPreconditionFailed
}

// deleteStale deletes the open shards in the bucket that the crawl closed, and
// the feed-order.jsonl and order files that the compaction folded into the
// places log. It
// deletes only the shards of the crawls that the local store has: another
// writer of the prefix, such as another Cloud Run instance, keeps its own.
func (p *Pusher) deleteStale(
	ctx context.Context,
	objects map[string]remote,
	local map[string]bool,
) error {
	for name := range objects {
		if local[name] || !isStale(p.rel(name)) || !p.hasCrawl(name) {
			continue
		}
		if err := p.Bucket.Object(name).Delete(ctx); err != nil &&
			!errors.Is(err, storage.ErrObjectNotExist) {
			return err
		}
		delete(objects, name)
		p.Log.Info("deleted closed open shard", "object", name)
	}
	return nil
}

// isStale reports whether an object of a crawl is one that a local store
// can leave out for good: an open shard, or a file that the places log
// replaced (raw.PlacesFile).
func isStale(rel string) bool {
	if isOpenShard(rel) {
		return true
	}
	parts := strings.Split(rel, "/")
	if len(parts) == 3 && parts[0] == "crawls" && parts[2] == raw.LegacyPlacesFile {
		return true
	}
	return len(parts) == 4 && parts[0] == "crawls" && parts[2] == raw.LegacyOrderDir &&
		strings.HasSuffix(parts[3], ".jsonl")
}

// Delete deletes objects of the prefix, by their path under it. An object
// that is not there is not an error. It returns the number deleted.
func (p *Pusher) Delete(ctx context.Context, rels []string) (int, error) {
	n := 0
	for _, rel := range rels {
		err := p.Bucket.Object(p.object(rel)).Delete(ctx)
		if err != nil && !errors.Is(err, storage.ErrObjectNotExist) {
			return n, fmt.Errorf("rawpush: delete %s: %w", rel, err)
		}
		n++
	}
	return n, nil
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
	parts := strings.SplitN(p.rel(name), "/", 3)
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
	objects, err := p.List(ctx)
	if err != nil {
		return 0, err
	}
	return p.PullObjects(ctx, objects)
}

// PullObjects downloads the objects that the local store does not have with
// the same size and CRC32C, pullWorkers at a time. It returns the number of
// downloaded files.
func (p *Pusher) PullObjects(ctx context.Context, objects []Object) (int, error) {
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(pullWorkers)
	done := make(chan struct{}, len(objects))
	for _, o := range objects {
		if o.Rel == "" || strings.HasSuffix(o.Rel, "/") {
			continue
		}
		g.Go(func() error {
			same, err := sameFile(filepath.Join(p.Root, filepath.FromSlash(o.Rel)),
				remote{o.Size, o.CRC32C})
			if err != nil || same {
				return err
			}
			if err := p.PullFile(gctx, o.Rel); err != nil {
				return err
			}
			done <- struct{}{}
			return nil
		})
	}
	err := g.Wait()
	return len(done), err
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
