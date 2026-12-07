package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/storage"
	"github.com/gen2brain/webp"
	xdraw "golang.org/x/image/draw"
	"google.golang.org/api/option"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/deckstore"
	"github.com/dmikalova/keyforge-data/distill"
	"github.com/dmikalova/keyforge-data/images"
	"github.com/dmikalova/keyforge-data/overrides"
	"github.com/dmikalova/keyforge-data/raw"
)

// The cache headers of the public bucket. A language file and an image
// never change at their path. The list of the languages changes in place.
const (
	cacheImmutable = "public, max-age=31536000, immutable"
	cacheList      = "public, max-age=60"
)

// localeImageQuality is the WebP quality of a card image in a language, as
// cwebp -q 80 made the images of the first languages.
const localeImageQuality = 80

// localeSink is the public bucket of the language step.
type localeSink interface {
	// get returns an object, or os.ErrNotExist.
	get(ctx context.Context, name string) ([]byte, error)
	// put writes an object and returns its generation. A gzip object is
	// compressed, and the bucket serves it uncompressed to a client that
	// does not accept gzip.
	put(ctx context.Context, name string, b []byte, typ, cache string, zip bool) (int64, error)
}

// publishLocales runs "kfdata publish-locales": it writes and publishes the
// file of each language that the raw store has, fills the card images of
// each language, and publishes the list of the languages. It uses the
// published English dataset, so the card IDs match the dataset of the
// sites. It publishes only the files that changed. With -fill-images=false
// it does not fill images: den fills them every hour. With -every it runs
// again after that time, until the process stops.
func publishLocales(ctx context.Context, log *slog.Logger, store *raw.Store, args []string) error {
	fs := flag.NewFlagSet("publish-locales", flag.ContinueOnError)
	dataset := fs.String(
		"dataset",
		defaultDataset,
		"English card dataset: a latest.json URL, or a local file",
	)
	bucket := fs.String("bucket", distill.PublicBucket, "the public bucket")
	workers := fs.Int("workers", 8, "the images to download and encode at one time")
	every := fs.Duration("every", 0, "publish again after this time, until the process stops")
	fillImages := fs.Bool(
		"fill-images",
		true,
		"fill the card images of each language from Master Vault (den does it every hour)",
	)
	if err := fs.Parse(args); err != nil {
		return err
	}
	sink, err := openGCSSink(ctx, *bucket)
	if err != nil {
		return err
	}
	broken, err := overrides.BrokenImageURLs()
	if err != nil {
		return err
	}
	p := localePublisher{
		log: log, store: store, sink: sink, dataset: *dataset, workers: max(1, *workers),
		noFill: !*fillImages, broken: broken,
		client: &http.Client{Timeout: time.Minute},
	}
	if *every <= 0 {
		return p.once(ctx)
	}
	for {
		// A failed run is logged. The next run tries again, and the bucket
		// keeps the files that it has.
		if err := p.once(ctx); err != nil {
			log.Error("publish-locales", "err", err)
		}
		t := time.NewTimer(*every)
		select {
		case <-ctx.Done():
			t.Stop()
			return nil
		case <-t.C:
		}
	}
}

// localePublisher publishes the languages of a raw store.
type localePublisher struct {
	log     *slog.Logger
	store   *raw.Store
	sink    localeSink
	client  *http.Client
	dataset string
	workers int
	// noFill skips the image fills: the file of a language keeps the
	// images that the bucket has.
	noFill bool
	// broken is the image URLs that do not work (overrides.BrokenImageURLs).
	// The fill skips them.
	broken map[string]bool
}

// once publishes the languages one time.
func (p localePublisher) once(ctx context.Context) error {
	start := time.Now()
	locales, err := storeLocales(p.store)
	if err != nil {
		return err
	}
	if len(locales) == 0 {
		p.log.Info("no language other than English in the raw store")
		return nil
	}
	ds, err := loadDataset(ctx, p.dataset)
	if err != nil {
		return err
	}
	english, err := distill.LoadCards(p.store)
	if err != nil {
		return err
	}
	imgs, err := distill.ListImages(ctx, p.client)
	if err != nil {
		return err
	}
	published, err := p.published(ctx)
	if err != nil {
		return err
	}
	list := map[string]card.LocaleEntry{}
	for _, loc := range locales {
		l, err := p.localize(ctx, ds, loc, english, imgs)
		if err != nil {
			return fmt.Errorf("%s: %w", loc, err)
		}
		e := localeEntry(l)
		if pub, ok := published[loc]; ok && behind(e, pub) {
			p.log.Warn("kept the published language: the raw store has fewer translated cards",
				"locale", loc, "translated", e.Translated, "published", pub.Translated)
			list[loc] = pub
			continue
		}
		list[loc] = e
		if l.Version == published[loc].Version {
			continue
		}
		b, err := json.Marshal(l, json.Deterministic(true))
		if err != nil {
			return err
		}
		name := card.LocalizedPath(loc, l.Version)
		if _, err := p.sink.put(
			ctx,
			name,
			b,
			"application/json",
			cacheImmutable,
			true,
		); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		p.log.Info("language published", "locale", loc, "version", l.Version,
			"translated", l.Translated, "cards", l.Cards)
	}
	for _, loc := range carryPublished(published, list) {
		p.log.Warn("kept a published language that the raw store does not have", "locale", loc)
	}
	if !localesChanged(published, list) {
		p.log.Info("languages unchanged", "locales", len(list),
			"took", time.Since(start).Round(time.Second))
		return nil
	}
	b, err := json.Marshal(list, json.Deterministic(true))
	if err != nil {
		return err
	}
	if _, err := p.sink.put(
		ctx,
		card.LocalesPath,
		b,
		"application/json",
		cacheList,
		true,
	); err != nil {
		return fmt.Errorf("%s: %w", card.LocalesPath, err)
	}
	p.log.Info("language list published", "locales", len(list),
		"took", time.Since(start).Round(time.Second))
	return nil
}

// published returns the published list of the languages, or an empty list.
func (p localePublisher) published(ctx context.Context) (map[string]card.LocaleEntry, error) {
	out := map[string]card.LocaleEntry{}
	b, err := p.sink.get(ctx, card.LocalesPath)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("%s: %w", card.LocalesPath, err)
	}
	return out, nil
}

// localize makes the file of one language and fills its images. A filled
// image gets its version query in the file, so the file is made again
// after a fill.
func (p localePublisher) localize(
	ctx context.Context,
	ds *card.Dataset,
	loc string,
	english [][]byte,
	imgs []string,
) (card.Localized, error) {
	cards, err := distill.LoadLocaleCards(p.store, loc)
	if err != nil {
		return card.Localized{}, err
	}
	in := distill.LocalizeInput{
		Dataset: *ds, Locale: loc, Cards: cards, English: english, Images: imgs,
		Now: time.Now(),
	}
	l, fills := distill.Localize(in)
	if len(fills) == 0 || p.noFill {
		return l, nil
	}
	fills, skipped := skipBroken(fills, p.broken)
	added := p.fill(ctx, loc, fills)
	p.log.Info("images filled", "locale", loc, "filled", len(added), "missing", len(fills),
		"broken", skipped)
	if len(added) == 0 {
		return l, nil
	}
	in.Images = append(slices.Clip(in.Images), added...)
	l, _ = distill.Localize(in)
	return l, nil
}

// fill makes and uploads the images of a language that the bucket does not
// have. It returns the uploaded images as object names under images/cards/
// with their version query, as distill.ListImages gives them. A failed
// image is logged, and the next run tries it again.
func (p localePublisher) fill(ctx context.Context, loc string, fills []distill.ImageFill) []string {
	jobs := make(chan distill.ImageFill)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var added []string
	for range p.workers {
		wg.Go(func() {
			for f := range jobs {
				gen, err := p.fillOne(ctx, f)
				if err != nil {
					p.log.Warn("image failed", "locale", loc, "path", f.Path, "err", err)
					continue
				}
				mu.Lock()
				added = append(added, f.Path+"?v="+strconv.FormatInt(gen, 10))
				if len(added)%250 == 0 {
					p.log.Info("images", "locale", loc, "filled", len(added), "of", len(fills))
				}
				mu.Unlock()
			}
		})
	}
	for _, f := range fills {
		if ctx.Err() != nil {
			break
		}
		jobs <- f
	}
	close(jobs)
	wg.Wait()
	return added
}

// fillOne downloads one image (or the two halves of a gigantic creature),
// makes the card tile, and uploads it as WebP. It returns the generation
// of the object.
func (p localePublisher) fillOne(ctx context.Context, f distill.ImageFill) (int64, error) {
	if !strings.HasSuffix(f.Path, ".webp") {
		return 0, fmt.Errorf("%s: not a webp path", f.Path)
	}
	var tile *image.RGBA
	switch len(f.URLs) {
	case 1:
		img, err := fetchImage(ctx, p.client, f.URLs[0])
		if err != nil {
			return 0, fmt.Errorf("%s: %w", f.URLs[0], err)
		}
		tile = scaleTile(img)
	case 2:
		var halves [2]image.Image
		for i, u := range f.URLs {
			img, err := fetchImage(ctx, p.client, u)
			if err != nil {
				return 0, fmt.Errorf("%s: %w", u, err)
			}
			halves[i] = img
		}
		tile = images.Gigantic(halves[0], halves[1])
	default:
		return 0, fmt.Errorf("%d image URLs", len(f.URLs))
	}
	b, err := encodeTile(tile)
	if err != nil {
		return 0, err
	}
	return p.sink.put(ctx, "images/cards/"+f.Path, b, "image/webp", cacheImmutable, false)
}

// scaleTile scales an image to the card tile, as cwebp -resize did.
func scaleTile(src image.Image) *image.RGBA {
	dst := image.NewRGBA(images.Tile)
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return dst
}

// encodeTile encodes a card tile as lossy WebP. Exact keeps the colors
// under the transparent edges of a gigantic tile, as cwebp -exact did.
func encodeTile(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := webp.Encode(&buf, img, webp.Options{
		Quality: localeImageQuality, Method: 4, Exact: true,
	}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// localeEntry returns the entry of a language file in the list of the
// languages.
func localeEntry(l card.Localized) card.LocaleEntry {
	return card.LocaleEntry{
		Version: l.Version, URL: publicBase + card.LocalizedPath(l.Locale, l.Version),
		Generated: l.Generated, Cards: l.Cards, Translated: l.Translated,
	}
}

// behind reports whether a language file of the raw store has fewer
// translated cards than the published one. A host with an old copy of the
// raw store must not publish over a newer file: on 2026-12-06 a publish from
// a laptop took Spanish off the sites and put back an old French file.
func behind(local, published card.LocaleEntry) bool {
	return local.Translated < published.Translated
}

// carryPublished adds to list each published language that list does not
// have, and returns those languages.
func carryPublished(published, list map[string]card.LocaleEntry) []string {
	var kept []string
	for loc, pub := range published {
		if _, ok := list[loc]; !ok {
			list[loc] = pub
			kept = append(kept, loc)
		}
	}
	slices.Sort(kept)
	return kept
}

// localesChanged reports whether the list of the languages has a new
// language or a new file of a language. The generated time alone is not a
// change.
func localesChanged(published, list map[string]card.LocaleEntry) bool {
	if len(published) != len(list) {
		return true
	}
	for loc, e := range list {
		if published[loc].Version != e.Version {
			return true
		}
	}
	return false
}

// storeLocales returns the languages other than English that the raw store
// has card objects of.
func storeLocales(store *raw.Store) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(store.Root, "linked", "cards"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != "en" {
			out = append(out, e.Name())
		}
	}
	slices.Sort(out)
	return out, nil
}

// gcsSink is a localeSink in a Cloud Storage bucket. It uses the key in
// KFDATA_GCP_CREDENTIALS, or the default credentials.
type gcsSink struct {
	bucket *storage.BucketHandle
}

func openGCSSink(ctx context.Context, bucket string) (*gcsSink, error) {
	bucket = strings.TrimSuffix(strings.TrimPrefix(bucket, "gs://"), "/")
	if bucket == "" || strings.Contains(bucket, "/") {
		return nil, fmt.Errorf("publish-locales: %q is not a bucket", bucket)
	}
	var opts []option.ClientOption
	if key := os.Getenv(deckstore.CredentialsEnv); key != "" {
		opts = append(opts, option.WithAuthCredentialsJSON(option.ServiceAccount, []byte(key)))
	}
	client, err := storage.NewClient(ctx, opts...)
	if err != nil {
		return nil, err
	}
	return &gcsSink{bucket: client.Bucket(bucket)}, nil
}

func (s *gcsSink) get(ctx context.Context, name string) ([]byte, error) {
	r, err := s.bucket.Object(name).NewReader(ctx)
	if errors.Is(err, storage.ErrObjectNotExist) {
		return nil, os.ErrNotExist
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(r)
}

func (s *gcsSink) put(
	ctx context.Context,
	name string,
	b []byte,
	typ, cache string,
	zip bool,
) (int64, error) {
	w := s.bucket.Object(name).NewWriter(ctx)
	w.ContentType = typ
	w.CacheControl = cache
	if zip {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		if _, err := zw.Write(b); err != nil {
			return 0, err
		}
		if err := zw.Close(); err != nil {
			return 0, err
		}
		b = buf.Bytes()
		w.ContentEncoding = "gzip"
	}
	if _, err := w.Write(b); err != nil {
		_ = w.Close()
		return 0, err
	}
	if err := w.Close(); err != nil {
		return 0, err
	}
	return w.Attrs().Generation, nil
}

// skipBroken leaves out the fills with an image URL that does not work. It
// returns the other fills and the number that it left out.
func skipBroken(fills []distill.ImageFill, broken map[string]bool) ([]distill.ImageFill, int) {
	out := fills[:0:0]
	for _, f := range fills {
		if !slices.ContainsFunc(f.URLs, func(u string) bool { return broken[u] }) {
			out = append(out, f)
		}
	}
	return out, len(fills) - len(out)
}
