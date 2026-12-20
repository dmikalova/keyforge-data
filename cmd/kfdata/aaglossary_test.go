package main

import (
	"io"
	"net/http"
	"net/http/httptest"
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
				content := "text of " + title
				switch title {
				case "Fight":
					content = `{{#lst:Rules|fight}}\n[[Category:Glossary]]`
				case "Rules":
					content = `==Fight==\n<section begin=\"fight\" />\nDeal damage.\n<section end=\"fight\" />`
				}
				pages = append(
					pages,
					`{"title":"`+title+`","revisions":[{"slots":{"main":{"content":"`+content+`"}}}]}`,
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
		{Title: "Alpha", Text: "text of Alpha"},
		{Title: "Fight", Text: "{{#lst:Rules|fight}}\n[[Category:Glossary]]"},
	}
	for _, x := range aaGlossaryExtra {
		want = append(want, aaPage{Title: x, Text: "text of " + x})
	}
	if len(got) != len(want) {
		t.Fatalf("glossary = %v, want %v", got, want)
	}
	for i := range want {
		if got[i].Title != want[i].Title || got[i].Text != want[i].Text {
			t.Errorf("page %d = %v, want %v", i, got[i], want[i])
		}
	}
	if s := got[1].Section; s == nil ||
		*s != (aaSection{Page: "Rules", Name: "fight", Text: "Deal damage."}) {
		t.Errorf("the section of Fight = %+v", s)
	}
	if got[0].Section != nil {
		t.Errorf("Alpha has a section: %+v", got[0].Section)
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
