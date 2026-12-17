package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/dmikalova/keyforge-data/sets"
)

type fakeAASink struct {
	objs map[string][]byte
	puts []string
}

func (f *fakeAASink) get(_ context.Context, name string) ([]byte, error) {
	b, ok := f.objs[name]
	if !ok {
		return nil, os.ErrNotExist
	}
	return b, nil
}

func (f *fakeAASink) put(
	_ context.Context, name string, b []byte, _, _ string, _ bool,
) (int64, error) {
	f.objs[name] = b
	f.puts = append(f.puts, name)
	return 1, nil
}

// fakeWiki serves an allimages list in two pages and the image files.
func fakeWiki(t *testing.T, sha map[string]string) *httptest.Server {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 6, 8))); err != nil {
		t.Fatal(err)
	}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/img" {
			_, _ = w.Write(buf.Bytes())
			return
		}
		if r.URL.Query().Get("aiprefix") != "928-" {
			t.Errorf("aiprefix = %q", r.URL.Query().Get("aiprefix"))
		}
		file := func(name string) aaFile {
			return aaFile{Name: name, URL: srv.URL + "/img", SHA1: sha[name], Width: 6, Height: 8}
		}
		page := map[string]any{}
		if r.URL.Query().Get("aicontinue") == "" {
			page["query"] = map[string]any{"allimages": []aaFile{
				file("928-001.png"), file("928-001-old.png"),
			}}
			page["continue"] = map[string]string{"aicontinue": "928-0"}
		} else {
			page["query"] = map[string]any{"allimages": []aaFile{
				file("928-A01.png"), file("9280-001.png"),
			}}
		}
		_ = json.NewEncoder(w).Encode(page)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestAAOriginalsCopiesNewAndChanged(t *testing.T) {
	sha := map[string]string{"928-001.png": "a", "928-A01.png": "b"}
	srv := fakeWiki(t, sha)
	sink := &fakeAASink{objs: map[string][]byte{}}
	c := &aaCopier{
		log:    slog.New(slog.DiscardHandler),
		client: srv.Client(),
		api:    srv.URL + "/api.php",
		sink:   sink,
	}
	dm, _ := sets.BySlug("draconianmeasures")
	ctx := context.Background()

	if err := c.run(ctx, []sets.Set{dm}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"images/archonarcana/draconianmeasures/001.webp",
		"images/archonarcana/draconianmeasures/A01.webp",
		"images/archonarcana/index.json",
	}
	if fmt.Sprint(sink.puts) != fmt.Sprint(want) {
		t.Fatalf("first run puts = %v, want %v", sink.puts, want)
	}
	if b := sink.objs[want[0]]; !bytes.HasPrefix(b, []byte("RIFF")) {
		t.Errorf("image is not WebP: % x", b[:min(len(b), 4)])
	}
	var idx aaIndex
	if err := json.Unmarshal(sink.objs[want[2]], &idx); err != nil {
		t.Fatal(err)
	}
	if len(idx.Images) != 2 || idx.Images[1].Source != "928-A01.png" || idx.Images[1].SHA1 != "b" {
		t.Errorf("index = %+v", idx.Images)
	}

	sink.puts = nil
	if err := c.run(ctx, []sets.Set{dm}); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(sink.puts) != fmt.Sprint(want[2:]) {
		t.Errorf("unchanged run puts = %v, want only the index", sink.puts)
	}

	sha["928-A01.png"] = "c"
	sink.puts = nil
	if err := c.run(ctx, []sets.Set{dm}); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(sink.puts) != fmt.Sprint(want[1:]) {
		t.Errorf("changed run puts = %v, want A01 and the index", sink.puts)
	}
}
