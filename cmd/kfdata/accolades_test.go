package main

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/deckindex"
)

type fakeAccoladeSink struct {
	have map[string]bool
	puts map[string]string
}

func (f *fakeAccoladeSink) names(_ context.Context, prefix string) (map[string]bool, error) {
	out := map[string]bool{}
	for n := range f.have {
		if strings.HasPrefix(n, prefix) {
			out[n] = true
		}
	}
	return out, nil
}

func (f *fakeAccoladeSink) put(
	_ context.Context, name string, b []byte, typ, _ string, _ bool,
) (int64, error) {
	if !bytes.HasPrefix(b, []byte("RIFF")) {
		typ = "not webp"
	}
	f.puts[name] = typ
	return 1, nil
}

// TestMirrorAccolades checks that the build copies each new accolade image
// one time as WebP, and skips an image that the bucket has, a broken image
// and an image that is not from Master Vault.
func TestMirrorAccolades(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 4, 5))); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "Broken") {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		_, _ = w.Write(buf.Bytes())
	}))
	defer srv.Close()
	// The client sends each Master Vault URL to the test server.
	client := &http.Client{Timeout: time.Minute, Transport: rewrite{srv.URL}}
	sink := &fakeAccoladeSink{
		have: map[string]bool{deckindex.AccoladeFolder + "Old.webp": true},
		puts: map[string]string{},
	}
	accs := []deckindex.Accolade{
		{Image: deckindex.AccoladeSource + "New.png"},
		{Image: deckindex.AccoladeSource + "New.png"},
		{Image: deckindex.AccoladeSource + "Old.png"},
		{Image: deckindex.AccoladeSource + "Broken.png"},
		{Image: "https://example.test/x.png"},
		{Name: deckindex.UnknownAccolade},
	}
	n, err := mirrorAccolades(
		context.Background(),
		slog.New(slog.DiscardHandler),
		sink,
		client,
		accs,
	)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || len(sink.puts) != 1 ||
		sink.puts[deckindex.AccoladeFolder+"New.webp"] != "image/webp" {
		t.Errorf("copied %d: %v, want New.webp only", n, sink.puts)
	}
}

// rewrite sends every request to one test server.
type rewrite struct{ base string }

func (r rewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	u := r.base + req.URL.Path
	out, err := http.NewRequestWithContext(req.Context(), req.Method, u, nil)
	if err != nil {
		return nil, err
	}
	return http.DefaultTransport.RoundTrip(out)
}

// TestFeedMirrorsNewAccolades checks that the deck feed copies the image of
// a new accolade one time, before the hourly build, and skips it after.
func TestFeedMirrorsNewAccolades(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 4, 5))); err != nil {
		t.Fatal(err)
	}
	fetches := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fetches++
		_, _ = w.Write(buf.Bytes())
	}))
	defer srv.Close()
	sink := &fakeAccoladeSink{have: map[string]bool{}, puts: map[string]string{}}
	f := &deckFeed{
		log:         slog.New(slog.DiscardHandler),
		images:      sink,
		imageClient: &http.Client{Timeout: time.Minute, Transport: rewrite{srv.URL}},
	}
	accs := []deckindex.Accolade{{ID: "a", Image: deckindex.AccoladeSource + "OT26-Champ.png"}}
	f.mirrorNew(accs)
	f.mirrorNew(accs)
	if fetches != 1 || sink.puts[deckindex.AccoladeFolder+"OT26-Champ.webp"] != "image/webp" {
		t.Errorf("fetches = %d, copies = %v, want one OT26-Champ.webp", fetches, sink.puts)
	}
}

// TestFeedWithoutBucket checks that a feed without a public bucket copies
// nothing.
func TestFeedWithoutBucket(t *testing.T) {
	f := &deckFeed{log: slog.New(slog.DiscardHandler)}
	f.mirrorNew([]deckindex.Accolade{{Image: deckindex.AccoladeSource + "X.png"}})
	if f.tried != nil {
		t.Errorf("tried = %v, want nothing", f.tried)
	}
}
