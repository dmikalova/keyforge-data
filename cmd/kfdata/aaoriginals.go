package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	_ "image/png" // Archon Arcana card images.
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gen2brain/webp"

	"github.com/dmikalova/keyforge-data/sets"
)

// aaAPI is the MediaWiki API of Archon Arcana. The plain /api.php path does
// not answer.
const aaAPI = "https://www.archonarcana.com/w139/api.php"

// aaUserAgent names the client without personal details.
const aaUserAgent = "keyforge-data/1.0 (+https://keyforge.cards)"

// aaPrefix is the bucket folder of the Archon Arcana originals.
const aaPrefix = "images/archonarcana"

// aaOriginalSets are the sets whose Archon Arcana images are publisher
// files at 600x840. Archon Arcana made the images of the older sets with an
// AI upscale of the 300x420 Master Vault image, or copied that image.
var aaOriginalSets = []string{
	"discovery", "propheticvisions", "crucibleclash",
	"vaultmasters2025", "vaultmasters2026", "draconianmeasures",
}

// aaFileRE matches a card image file: <expansion>-<card number>.png. A
// card number can have a letter, as in A01 and P01.
var aaFileRE = regexp.MustCompile(`^(\d+)-([A-Z]?\d{2,3})\.png$`)

// aaFile is one card image file on Archon Arcana.
type aaFile struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	SHA1   string `json:"sha1"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// Uploaded is the time of the upload on Archon Arcana.
	Uploaded string `json:"timestamp"`
}

// aaEntry is one copied image in the bucket index.
type aaEntry struct {
	Set    string `json:"set"`
	Number string `json:"number"`
	// Path is the object name under the index folder.
	Path     string `json:"path"`
	Source   string `json:"source"`
	SHA1     string `json:"sha1"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Uploaded string `json:"uploaded"`
}

// aaIndex is images/archonarcana/index.json. The SHA-1 of each source file
// tells a later run which images Archon Arcana replaced.
type aaIndex struct {
	Source string    `json:"source"`
	Images []aaEntry `json:"images"`
}

// aaSink is the bucket of the copies.
type aaSink interface {
	get(ctx context.Context, name string) ([]byte, error)
	put(ctx context.Context, name string, b []byte, typ, cache string, zip bool) (int64, error)
}

// aaCopier copies the card images of Archon Arcana to the bucket.
type aaCopier struct {
	log    *slog.Logger
	client *http.Client
	api    string
	sink   aaSink
	// pause is the wait between two downloads, to keep the load on the
	// wiki low.
	pause time.Duration
	force bool
}

func aaOriginals(ctx context.Context, log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("aa-originals", flag.ContinueOnError)
	bucket := fs.String("bucket", "gs://mklv-keyforge-cards-public", "destination bucket")
	force := fs.Bool("force", false, "copy every image again")
	pause := fs.Duration("pause", time.Second, "wait between two downloads")
	if err := fs.Parse(args); err != nil {
		return err
	}
	slugs := fs.Args()
	if len(slugs) == 0 {
		slugs = aaOriginalSets
	}
	targets, err := sets.Select(slugs)
	if err != nil {
		return err
	}
	sink, err := openGCSSink(ctx, *bucket)
	if err != nil {
		return err
	}
	c := &aaCopier{
		log:    log,
		client: &http.Client{Timeout: time.Minute},
		api:    aaAPI,
		sink:   sink,
		pause:  *pause,
		force:  *force,
	}
	return c.run(ctx, targets)
}

// run copies the new and the changed images of each set, and writes the
// index after each set, so that a stopped run keeps its work.
func (c *aaCopier) run(ctx context.Context, targets []sets.Set) error {
	idx, err := c.readIndex(ctx)
	if err != nil {
		return err
	}
	have := map[string]aaEntry{}
	for _, e := range idx.Images {
		have[e.Path] = e
	}
	for _, s := range targets {
		files, err := c.list(ctx, s.Expansion)
		if err != nil {
			return fmt.Errorf("aa-originals: list %s: %w", s.Slug, err)
		}
		n := 0
		for _, f := range files {
			e, ok, err := c.copyOne(ctx, s, f, have)
			if err != nil {
				return err
			}
			have[e.Path] = e
			if ok {
				n++
			}
		}
		c.log.Info("set", "set", s.Slug, "files", len(files), "copied", n)
		if err := c.writeIndex(ctx, have); err != nil {
			return err
		}
	}
	return nil
}

// copyOne copies one file if the bucket does not have it at the same SHA-1.
// It reports whether it copied the file.
func (c *aaCopier) copyOne(
	ctx context.Context, s sets.Set, f aaFile, have map[string]aaEntry,
) (aaEntry, bool, error) {
	num := aaFileRE.FindStringSubmatch(f.Name)[2]
	e := aaEntry{
		Set: s.Slug, Number: num, Path: s.Slug + "/" + num + ".webp",
		Source: f.Name, SHA1: f.SHA1, Width: f.Width, Height: f.Height, Uploaded: f.Uploaded,
	}
	if old, ok := have[e.Path]; ok && old.SHA1 == f.SHA1 && !c.force {
		return old, false, nil
	}
	if c.pause > 0 {
		select {
		case <-ctx.Done():
			return e, false, ctx.Err()
		case <-time.After(c.pause):
		}
	}
	img, err := c.fetch(ctx, f.URL)
	if err != nil {
		return e, false, fmt.Errorf("aa-originals: %s: %w", f.Name, err)
	}
	var buf bytes.Buffer
	if err := webp.Encode(&buf, img, webp.Options{Lossless: true, Exact: true}); err != nil {
		return e, false, fmt.Errorf("aa-originals: encode %s: %w", f.Name, err)
	}
	// A replaced source file overwrites the copy at the same name. A reader
	// adds ?v=<sha1> from the index, so a browser does not keep the old
	// image for a year.
	if _, err := c.sink.put(ctx, aaPrefix+"/"+e.Path, buf.Bytes(),
		"image/webp", cacheImmutable, false); err != nil {
		return e, false, err
	}
	return e, true, nil
}

// list returns the card image files of one expansion, in name order.
func (c *aaCopier) list(ctx context.Context, expansion int) ([]aaFile, error) {
	prefix := fmt.Sprintf("%d-", expansion)
	var out []aaFile
	cont := ""
	for {
		q := url.Values{
			"action":   {"query"},
			"list":     {"allimages"},
			"aiprefix": {prefix},
			"aiprop":   {"url|size|sha1|timestamp"},
			"ailimit":  {"500"},
			"format":   {"json"},
		}
		if cont != "" {
			q.Set("aicontinue", cont)
		}
		var page struct {
			Query struct {
				AllImages []aaFile `json:"allimages"`
			} `json:"query"`
			Continue struct {
				AIContinue string `json:"aicontinue"`
			} `json:"continue"`
		}
		if err := c.getJSON(ctx, c.api+"?"+q.Encode(), &page); err != nil {
			return nil, err
		}
		for _, f := range page.Query.AllImages {
			if m := aaFileRE.FindStringSubmatch(f.Name); m != nil && m[1]+"-" == prefix {
				out = append(out, f)
			}
		}
		cont = page.Continue.AIContinue
		if cont == "" {
			return out, nil
		}
	}
}

func (c *aaCopier) get(ctx context.Context, u string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", aaUserAgent)
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, errors.New(resp.Status)
	}
	return resp.Body, nil
}

func (c *aaCopier) getJSON(ctx context.Context, u string, v any) error {
	body, err := c.get(ctx, u)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	return json.NewDecoder(body).Decode(v)
}

func (c *aaCopier) fetch(ctx context.Context, u string) (image.Image, error) {
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	img, _, err := image.Decode(body)
	return img, err
}

func (c *aaCopier) readIndex(ctx context.Context) (aaIndex, error) {
	b, err := c.sink.get(ctx, aaPrefix+"/index.json")
	if errors.Is(err, os.ErrNotExist) {
		return aaIndex{}, nil
	}
	if err != nil {
		return aaIndex{}, err
	}
	var idx aaIndex
	if err := json.Unmarshal(b, &idx); err != nil {
		return aaIndex{}, fmt.Errorf("aa-originals: index: %w", err)
	}
	return idx, nil
}

func (c *aaCopier) writeIndex(ctx context.Context, have map[string]aaEntry) error {
	idx := aaIndex{Source: "https://archonarcana.com"}
	for _, e := range have {
		idx.Images = append(idx.Images, e)
	}
	slices.SortFunc(idx.Images, func(a, b aaEntry) int { return strings.Compare(a.Path, b.Path) })
	b, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	_, err = c.sink.put(ctx, aaPrefix+"/index.json", b,
		"application/json", "public, max-age=300", true)
	return err
}
