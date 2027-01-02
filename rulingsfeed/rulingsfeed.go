// Package rulingsfeed reads the published rulings that learn writes to the
// public bucket: the FAQ of the master rulebook, the official FFG rulings
// and the community commentary. The format is in keyforge-learn
// docs/rulings-feed.md.
package rulingsfeed

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"sync/atomic"
	"time"
)

// Path is the object name of the file in the public bucket.
const Path = "rulings/latest.json"

// URL is the address of the file.
const URL = "https://storage.googleapis.com/mklv-keyforge-cards-public/" + Path

// Version is the format version that this package reads.
const Version = 1

// The kinds of a ruling.
const (
	// KindFAQ is the FAQ of the master rulebook.
	KindFAQ = "faq"
	// KindRuling is an official ruling of FFG outside the FAQ.
	KindRuling = "ruling"
	// KindCommentary is community commentary.
	KindCommentary = "commentary"
)

// File is the file of the published rulings.
type File struct {
	Version   int       `json:"version"`
	Generated time.Time `json:"generated"`
	Rulings   []Ruling  `json:"rulings"`
}

// Ruling is one published ruling.
type Ruling struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Authority string `json:"authority"`
	// Question is empty for commentary. Question and Answer are plain text.
	Question     string `json:"question,omitempty"`
	Answer       string `json:"answer"`
	QuestionWiki string `json:"questionWiki,omitempty"`
	AnswerWiki   string `json:"answerWiki"`
	// Cards are the card IDs of the dataset.
	Cards  []string `json:"cards"`
	Date   string   `json:"date,omitempty"`
	Source string   `json:"source,omitempty"`
	// Sources are each source with its link, if it has one. A file without
	// them is still valid: Source has the text.
	Sources []Source `json:"sources,omitempty"`
	// Mentions are the cards that the question or the answer names, by the
	// title as the plain text has it. A file without them is still valid.
	Mentions []Mention `json:"mentions,omitempty"`
	// Codex is the ID of the record of the ruling in the Codex: the anchor of
	// https://codex.keyforge.cards/#<codex>. A file without it is still valid.
	Codex string `json:"codex,omitempty"`
}

// Source is one source of a ruling: a title, and a URL for a link.
type Source struct {
	Title string `json:"title"`
	URL   string `json:"url,omitempty"`
}

// Mention is a card that the text of a ruling names: its card ID and its
// title as the plain text has it.
type Mention struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// ErrVersion is a file of a format version that this package cannot read.
var ErrVersion = errors.New("unknown rulings feed version")

// Parse reads a file.
func Parse(b []byte) (*File, error) {
	var f File
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("read the rulings feed: %w", err)
	}

	if f.Version != Version {
		return nil, fmt.Errorf("%w: %d", ErrVersion, f.Version)
	}

	return &f, nil
}

// Index finds the rulings of a card.
type Index struct {
	Generated time.Time
	all       []Ruling
	byCard    map[string][]int
}

// kindOrder puts the FAQ first, then the FFG rulings, then commentary.
func kindOrder(k string) int {
	switch k {
	case KindFAQ:
		return 0
	case KindRuling:
		return 1
	}

	return 2
}

// NewIndex indexes the rulings of a file by card.
func NewIndex(f *File) *Index {
	ix := &Index{Generated: f.Generated, all: f.Rulings, byCard: map[string][]int{}}

	for i, r := range f.Rulings {
		for _, id := range r.Cards {
			ix.byCard[id] = append(ix.byCard[id], i)
		}
	}

	for _, list := range ix.byCard {
		slices.SortStableFunc(list, func(a, b int) int {
			return cmp.Compare(kindOrder(f.Rulings[a].Kind), kindOrder(f.Rulings[b].Kind))
		})
	}

	return ix
}

// Card returns the rulings of a card: the FAQ first, then the FFG rulings,
// then commentary. A nil index has none.
func (ix *Index) Card(id string) []Ruling {
	if ix == nil {
		return nil
	}

	out := make([]Ruling, 0, len(ix.byCard[id]))
	for _, i := range ix.byCard[id] {
		out = append(out, ix.all[i])
	}

	return out
}

// Cards returns the rulings of any of the cards, each once, in the order of
// Card for the first card that has it.
func (ix *Index) Cards(ids []string) []Ruling {
	if ix == nil {
		return nil
	}

	seen := map[int]bool{}

	var idx []int

	for _, id := range ids {
		for _, i := range ix.byCard[id] {
			if !seen[i] {
				seen[i] = true
				idx = append(idx, i)
			}
		}
	}

	slices.SortStableFunc(idx, func(a, b int) int {
		return cmp.Compare(kindOrder(ix.all[a].Kind), kindOrder(ix.all[b].Kind))
	})

	out := make([]Ruling, 0, len(idx))
	for _, i := range idx {
		out = append(out, ix.all[i])
	}

	return out
}

// All returns every ruling in the order of the file.
func (ix *Index) All() []Ruling {
	if ix == nil {
		return nil
	}

	return ix.all
}

// maxSize is the largest file that Loader reads.
const maxSize = 16 << 20

// Loader reads the file from a URL and keeps the last good index.
type Loader struct {
	URL      string
	Interval time.Duration
	Client   *http.Client
	Log      *slog.Logger
	cur      atomic.Pointer[Index]
}

// NewLoader returns a loader of the URL that reads it again every five
// minutes. An empty url is URL.
func NewLoader(url string, log *slog.Logger) *Loader {
	return &Loader{
		URL:      cmp.Or(url, URL),
		Interval: 5 * time.Minute,
		Client:   &http.Client{Timeout: 30 * time.Second},
		Log:      log,
	}
}

// Current returns the last good index, or nil before the first good read.
func (l *Loader) Current() *Index { return l.cur.Load() }

// Refresh reads the file. A failed read keeps the last good index.
func (l *Loader) Refresh(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.URL, http.NoBody)
	if err != nil {
		return fmt.Errorf("make the rulings request: %w", err)
	}

	resp, err := l.Client.Do(req)
	if err != nil {
		return fmt.Errorf("read the rulings feed: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("read the rulings feed: %s", resp.Status)
	}

	b, err := io.ReadAll(io.LimitReader(resp.Body, maxSize))
	if err != nil {
		return fmt.Errorf("read the rulings feed: %w", err)
	}

	f, err := Parse(b)
	if err != nil {
		return err
	}

	l.cur.Store(NewIndex(f))

	return nil
}

// Run reads the file again every Interval until ctx ends.
func (l *Loader) Run(ctx context.Context) {
	t := time.NewTicker(l.Interval)
	defer t.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}

		if err := l.Refresh(ctx); err != nil && ctx.Err() == nil {
			l.Log.Warn("refresh the rulings feed", "error", err)
		}
	}
}
