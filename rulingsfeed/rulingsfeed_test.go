package rulingsfeed

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

const file = `{"version":1,"generated":"2026-12-14T18:00:00Z","rulings":[
{"id":"c1","kind":"commentary","authority":"community","answer":"A comment on Bumpsy.","answerWiki":"A comment on [[Bumpsy]].","cards":["anger"],"mentions":[{"id":"bumpsy","title":"Bumpsy"}],"source":"Issue #34 (https://x.example/34)","sources":[{"title":"Issue #34","url":"https://x.example/34"}]},
{"id":"f1","kind":"faq","authority":"mbr","question":"Q?","answer":"Yes.","answerWiki":"Yes.","cards":["anger","bumpsy"]},
{"id":"r1","kind":"ruling","authority":"ffg","answer":"No.","answerWiki":"No.","cards":["bumpsy"],"later":true}
]}`

func ids(rs []Ruling) []string {
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.ID)
	}

	return out
}

func TestIndex(t *testing.T) {
	f, err := Parse([]byte(file))
	if err != nil {
		t.Fatal(err)
	}

	ix := NewIndex(f)

	cases := []struct {
		name string
		got  []Ruling
		want []string
	}{
		{"anger", ix.Card("anger"), []string{"f1", "c1"}},
		{"bumpsy", ix.Card("bumpsy"), []string{"f1", "r1"}},
		{"none", ix.Card("nope"), []string{}},
		{"both", ix.Cards([]string{"bumpsy", "anger"}), []string{"f1", "r1", "c1"}},
	}

	for _, tc := range cases {
		if got := ids(tc.got); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}

	var empty *Index
	if empty.Card("anger") != nil || empty.All() != nil {
		t.Error("a nil index has rulings")
	}
}

func TestParseVersion(t *testing.T) {
	if _, err := Parse([]byte(`{"version":2}`)); !errors.Is(err, ErrVersion) {
		t.Errorf("version 2: %v", err)
	}
}

func TestLoaderKeepsTheLastGoodIndex(t *testing.T) {
	body := file

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()

	l := NewLoader(srv.URL, slog.New(slog.DiscardHandler))
	ctx := context.Background()

	if l.Current() != nil {
		t.Fatal("an index before the first read")
	}

	if err := l.Refresh(ctx); err != nil {
		t.Fatal(err)
	}

	body = "not json"
	if err := l.Refresh(ctx); err == nil {
		t.Fatal("a bad file read")
	}

	if got := len(l.Current().All()); got != 3 {
		t.Errorf("rulings = %d, want the last good 3", got)
	}
}

func TestMentions(t *testing.T) {
	f, err := Parse([]byte(file))
	if err != nil {
		t.Fatal(err)
	}

	c := NewIndex(f).Card("anger")[1]
	if c.ID != "c1" || !slices.Equal(c.Mentions, []Mention{{ID: "bumpsy", Title: "Bumpsy"}}) {
		t.Errorf("mentions of %s = %+v", c.ID, c.Mentions)
	}

	if !slices.Equal(c.Sources, []Source{{Title: "Issue #34", URL: "https://x.example/34"}}) {
		t.Errorf("sources of %s = %+v", c.ID, c.Sources)
	}

	if m := NewIndex(f).Card("anger")[0].Mentions; m != nil {
		t.Errorf("a ruling without mentions has %+v", m)
	}
}
