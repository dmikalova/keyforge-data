package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"

	"golang.org/x/image/webp"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/distill"
	"github.com/dmikalova/keyforge-data/raw"
)

// fakeSink is a localeSink in memory.
type fakeSink struct {
	mu      sync.Mutex
	objects map[string]fakeObject
}

type fakeObject struct {
	body       []byte
	typ, cache string
	zip        bool
	generation int64
}

func (s *fakeSink) get(_ context.Context, name string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.objects[name]
	if !ok {
		return nil, os.ErrNotExist
	}
	return o.body, nil
}

func (s *fakeSink) put(
	_ context.Context,
	name string,
	b []byte,
	typ, cache string,
	zip bool,
) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.objects == nil {
		s.objects = map[string]fakeObject{}
	}
	gen := int64(len(s.objects) + 1)
	s.objects[name] = fakeObject{body: b, typ: typ, cache: cache, zip: zip, generation: gen}
	return gen, nil
}

// TestEncodeTile checks that a card tile encodes as a lossy WebP file of
// the tile size.
func TestEncodeTile(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 600, 840))
	for y := range 840 {
		for x := range 600 {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	b, err := encodeTile(scaleTile(img))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b[8:], []byte("WEBPVP8 ")) {
		t.Errorf("not a lossy WebP file: %q", b[:16])
	}
	got, err := webp.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds() != image.Rect(0, 0, 300, 420) {
		t.Errorf("bounds %v", got.Bounds())
	}
}

// TestFillImages checks that the fill uploads each image at its bucket
// path with the immutable cache header, and returns the image names with
// their version query. A failed image is left out.
func TestFillImages(t *testing.T) {
	var half bytes.Buffer
	if err := png.Encode(&half, image.NewRGBA(image.Rect(0, 0, 60, 84))); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing.png" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(half.Bytes())
	}))
	defer srv.Close()
	sink := &fakeSink{}
	p := localePublisher{
		log: slog.New(slog.DiscardHandler), sink: sink, client: srv.Client(), workers: 2,
	}
	added := p.fill(t.Context(), "de", []distill.ImageFill{
		{Path: "de/cota/1.webp", URLs: []string{srv.URL + "/a.png"}},
		{Path: "de/wc/2.webp", URLs: []string{srv.URL + "/base.png", srv.URL + "/art.png"}},
		{Path: "de/cota/3.webp", URLs: []string{srv.URL + "/missing.png"}},
		{Path: "de/cota/4.png", URLs: []string{srv.URL + "/a.png"}},
	})
	if len(added) != 2 {
		t.Fatalf("added %v", added)
	}
	for _, name := range []string{"images/cards/de/cota/1.webp", "images/cards/de/wc/2.webp"} {
		o, ok := sink.objects[name]
		if !ok {
			t.Fatalf("%s not uploaded: %v", name, sink.objects)
		}
		if o.typ != "image/webp" || o.cache != cacheImmutable || o.zip {
			t.Errorf("%s: type %q cache %q zip %v", name, o.typ, o.cache, o.zip)
		}
		img, err := webp.Decode(bytes.NewReader(o.body))
		if err != nil || img.Bounds() != image.Rect(0, 0, 300, 420) {
			t.Errorf("%s: %v %v", name, err, img)
		}
		want := name[len("images/cards/"):] + "?v=" + strconv.FormatInt(o.generation, 10)
		if !slices.Contains(added, want) {
			t.Errorf("added %v has no %s", added, want)
		}
	}
}

// TestLocalesChanged checks that only a new language or a new language file
// changes the list.
func TestLocalesChanged(t *testing.T) {
	pub := map[string]card.LocaleEntry{"de": {Version: "a"}, "fr": {Version: "b"}}
	tests := []struct {
		name string
		list map[string]card.LocaleEntry
		want bool
	}{
		{"same", map[string]card.LocaleEntry{"de": {Version: "a"}, "fr": {Version: "b"}}, false},
		{"new file", map[string]card.LocaleEntry{"de": {Version: "c"}, "fr": {Version: "b"}}, true},
		{"new language", map[string]card.LocaleEntry{
			"de": {Version: "a"}, "fr": {Version: "b"}, "es": {Version: "d"},
		}, true},
		{
			"other language",
			map[string]card.LocaleEntry{"de": {Version: "a"}, "es": {Version: "b"}},
			true,
		},
	}
	for _, tt := range tests {
		if got := localesChanged(pub, tt.list); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestStoreLocales checks that the languages of the raw store leave out
// English, and that a store without card objects has none.
func TestStoreLocales(t *testing.T) {
	root := t.TempDir()
	store := &raw.Store{Root: root}
	got, err := storeLocales(store)
	if err != nil || len(got) != 0 {
		t.Fatalf("empty store: %v %v", got, err)
	}
	for _, loc := range []string{"fr", "en", "de"} {
		if err := os.MkdirAll(filepath.Join(root, "linked", "cards", loc), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	got, err = storeLocales(store)
	if err != nil || !slices.Equal(got, []string{"de", "fr"}) {
		t.Errorf("got %v %v", got, err)
	}
}

// TestKeepPublishedLanguages checks that a raw store without a language, or
// with fewer translated cards than the published file, does not take the
// published file off the list. On 2026-12-06 a publish from a laptop took
// Spanish off the sites.
func TestKeepPublishedLanguages(t *testing.T) {
	pub := map[string]card.LocaleEntry{
		"de": {Version: "a", Translated: 2439},
		"es": {Version: "b", Translated: 1882},
		"fr": {Version: "c", Translated: 2604},
	}
	if !behind(card.LocaleEntry{Translated: 1903}, pub["fr"]) {
		t.Error("an old French file is not behind")
	}
	if behind(card.LocaleEntry{Translated: 2439}, pub["de"]) {
		t.Error("the same German file is behind")
	}
	list := map[string]card.LocaleEntry{"de": {Version: "a"}, "fr": {Version: "c"}}
	kept := carryPublished(pub, list)
	if !slices.Equal(kept, []string{"es"}) || list["es"].Version != "b" {
		t.Errorf("kept %v, list %v, want es kept", kept, list)
	}
	if localesChanged(pub, list) {
		t.Error("the list changed after the carry")
	}
}

func TestSkipBroken(t *testing.T) {
	fills := []distill.ImageFill{
		{Path: "a.webp", URLs: []string{"https://x/a.png"}},
		{Path: "b.webp", URLs: []string{"https://x/b1.png", "https://x/b2.png"}},
		{Path: "c.webp", URLs: []string{"https://x/c.png"}},
	}
	got, skipped := skipBroken(fills, map[string]bool{"https://x/b2.png": true})
	if skipped != 1 || len(got) != 2 || got[0].Path != "a.webp" || got[1].Path != "c.webp" {
		t.Fatalf("skipBroken = %v, %d; want a and c, 1", got, skipped)
	}
}
