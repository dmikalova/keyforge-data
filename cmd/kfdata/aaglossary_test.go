package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestAAGlossary(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		switch {
		case q.Get("list") == "categorymembers" && q.Get("cmcontinue") == "":
			_, _ = io.WriteString(w, `{"continue":{"cmcontinue":"next"},
				"query":{"categorymembers":[{"title":"Fight"}]}}`)
		case q.Get("list") == "categorymembers":
			_, _ = io.WriteString(w, `{"query":{"categorymembers":[{"title":"Alpha"}]}}`)
		case q.Get("prop") == "revisions":
			var pages []string
			for title := range strings.SplitSeq(q.Get("titles"), "|") {
				pages = append(
					pages,
					`{"title":"`+title+`","revisions":[{"slots":{"main":{"content":"text of `+title+`"}}}]}`,
				)
			}
			_, _ = io.WriteString(w, `{"query":{"pages":[`+strings.Join(pages, ",")+`]}}`)
		default:
			http.Error(w, "bad query", http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	got, err := aaWiki{client: srv.Client(), api: srv.URL}.glossary(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []aaPage{
		{"Alpha", "text of Alpha"},
		{"Fight", "text of Fight"},
	}
	for _, x := range aaGlossaryExtra {
		want = append(want, aaPage{x, "text of " + x})
	}
	if !slices.Equal(got, want) {
		t.Errorf("glossary = %v, want %v", got, want)
	}
}

func TestAAGlossaryWikiDown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		_, _ = io.WriteString(w, "<br />\n<b>Fatal error</b>")
	}))
	defer srv.Close()
	_, err := aaWiki{client: srv.Client(), api: srv.URL}.glossary(t.Context())
	if err == nil || !strings.Contains(err.Error(), "not JSON") {
		t.Errorf("glossary error = %v, want a not JSON error", err)
	}
}
