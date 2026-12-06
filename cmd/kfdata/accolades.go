package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"cloud.google.com/go/storage"
	"github.com/gen2brain/webp"
	"google.golang.org/api/iterator"

	"github.com/dmikalova/keyforge-data/deckindex"
)

// cacheAccolade is the cache header of an accolade image copy. Master Vault
// can change the art at one file name, so the copy is not immutable.
const cacheAccolade = "public, max-age=604800"

// accoladeSink is the public bucket of the accolade image copies.
type accoladeSink interface {
	// names returns the names of the objects under prefix.
	names(ctx context.Context, prefix string) (map[string]bool, error)
	put(ctx context.Context, name string, b []byte, typ, cache string, zip bool) (int64, error)
}

// mirrorAccolades copies the Master Vault image of each accolade that the
// bucket does not have to deckindex.AccoladeImagePath, as lossless WebP. A
// failed image is logged, and the next build tries again. It returns the
// number of copied images.
func mirrorAccolades(
	ctx context.Context,
	log *slog.Logger,
	sink accoladeSink,
	client *http.Client,
	accs []deckindex.Accolade,
) (int, error) {
	have, err := sink.names(ctx, deckindex.AccoladeFolder)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, a := range accs {
		path, ok := deckindex.AccoladeImagePath(a.Image)
		if !ok || have[path] {
			continue
		}
		have[path] = true
		img, err := fetchImage(ctx, client, a.Image)
		if err != nil {
			log.Warn("accolade image", "image", a.Image, "err", err)
			continue
		}
		var buf bytes.Buffer
		if err := webp.Encode(&buf, img, webp.Options{Lossless: true, Exact: true}); err != nil {
			log.Warn("accolade image: encode", "image", a.Image, "err", err)
			continue
		}
		if _, err := sink.put(
			ctx,
			path,
			buf.Bytes(),
			"image/webp",
			cacheAccolade,
			false,
		); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func (s *gcsSink) names(ctx context.Context, prefix string) (map[string]bool, error) {
	out := map[string]bool{}
	it := s.bucket.Objects(ctx, &storage.Query{Prefix: prefix})
	for {
		o, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		if !strings.HasSuffix(o.Name, "/") {
			out[o.Name] = true
		}
	}
}
