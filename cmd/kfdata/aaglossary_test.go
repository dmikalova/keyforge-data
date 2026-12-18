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
