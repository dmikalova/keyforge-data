// Package raw is the raw store: the Master Vault responses as received
// (ADR 0002).
//
// The layout under the root directory is:
//
//	crawls/<crawl-id>/manifest.json         the crawl state
//	crawls/<crawl-id>/decks/<seq>.jsonl.zst  closed deck shards
//	crawls/<crawl-id>/decks/<seq>.jsonl      the open deck shard
//	linked/<kind>/<locale>/<id>/<hash>.json  linked objects, one file each
//
// A deck shard has one Record per line. A linked object is stored one time
// for each distinct content, so a changed card keeps its history. The
// sort_override of a prophecy card object does not count (linkedHash). The
// root mirrors gs://mklv-keyforge-cards/raw/mv/.
package raw

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/dmikalova/keyforge-data/mv"
)

// ShardSize is the number of decks in one closed shard.
const ShardSize = 10_000

// Record is one deck line in a shard.
type Record struct {
	// Fetched is the time of the request.
	Fetched time.Time `json:"fetched"`
	// Locale is the language of the request.
	Locale string `json:"locale"`
	// Source is "feed" or "deck" for a Master Vault response, or SourceDump
	// for a record that the import made from a dump.
	Source string `json:"source"`
	// Deck is the deck object as received, without the linked objects.
	Deck jsontext.Value `json:"deck"`
	// Accolades are the IDs of the linked accolade objects of the deck, when
	// the response shows which they are (mv.Deck.Accolades).
	Accolades []string `json:"accolades,omitempty"`
	// Prophecies are the IDs of the prophecy card objects of the deck in the
	// Master Vault order, when the response shows it (mv.Deck.Prophecies):
	// a single-deck response. Records from before 2026-12-10 have none.
	Prophecies []string `json:"prophecies,omitempty"`
	// ProphecySorts are the sort_override values of Prophecies, in the same
	// order (mv.Deck.ProphecySorts). The linked objects do not keep them
	// (linkedHash). Records from before 2026-12-31 have none.
	ProphecySorts []int `json:"prophecySorts,omitempty"`
	// Feed is the place of the deck in the feed query that returned it, for
	// a "feed" record. The deck object has no date, so the place in a query
	// in date order is the only record of the order that decks were added.
	// Records from before 2026-12-03 have no Feed.
	Feed *FeedPos `json:"feed,omitempty"`
}

// FeedPos is the place of a deck in a feed query: the query, the page, the
// index of the deck in the page, and the deck count of the query at that
// page. In "date" order, the deck is number (Page-1)*10+Index+1 of Count
// from the oldest. In "-date" order, it is that number from the newest.
type FeedPos struct {
	Expansion int      `json:"expansion,omitempty"`
	Houses    []string `json:"houses,omitempty"`
	// Search is the name filter of the query (mv.FeedQuery.Search).
	Search   string `json:"search,omitempty"`
	Ordering string `json:"ordering"`
	Page     int    `json:"page"`
	Index    int    `json:"index"`
	Count    int    `json:"count"`
}

// Rank returns the number of decks of the query that are older than the
// deck, for a query with pageSize decks on each page. A new deck goes to the
// newest end, so the rank stays the same while the feed grows.
func (p FeedPos) Rank(pageSize int) int {
	at := (p.Page-1)*pageSize + p.Index
	if p.Ordering == "-date" {
		return p.Count - 1 - at
	}
	return at
}

// SourceDump is the source of a record that the import made from a deck
// dump of another crawler (package dump). Its deck object is rebuilt from
// the dump: it has the fields that the dump kept, and not set_era_cards or
// the accolades. Distillation prefers a Master Vault response of the same
// deck.
const SourceDump = "dump"

// ModeDump is the crawl mode of an import of a deck dump. The crawler does
// not read the records of a dump crawl: it plans and tails from its own
// fetches.
const ModeDump = "dump"

// Store is a raw store in a local directory.
type Store struct {
	Root string
}

// Open returns the store at root and makes the directory.
func Open(root string) (*Store, error) {
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, err
	}
	return &Store{Root: root}, nil
}

// PutLinked writes each linked object that the store does not have yet. It
// returns the number of new files.
func (s *Store) PutLinked(locale string, linked map[string][]mv.Object) (int, error) {
	n := 0
	for kind, objs := range linked {
		for _, o := range objs {
			if o.ID == "" {
				continue
			}
			dir := filepath.Join(s.Root, "linked", kind, locale, o.ID)
			path := filepath.Join(dir, linkedHash(o.Raw)+".json")
			if _, err := os.Stat(path); err == nil {
				continue
			}
			if err := os.MkdirAll(dir, 0o750); err != nil {
				return n, err
			}
			if err := writeAtomic(path, o.Raw); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}

// sortOverride matches the sort_override value of a card object.
var sortOverride = regexp.MustCompile(`"sort_override"\s*:\s*-?[0-9]+`)

// linkedHash returns the file name of a linked object: the start of the
// SHA-256 of its bytes. A prophecy card object has a sort_override that is
// different in each deck. The hash does not count it, so the store keeps one
// version of the card and not one for each deck. The deck record keeps the
// order and the values (Record.Prophecies, Record.ProphecySorts). The stored
// bytes stay as received.
func linkedHash(b []byte) string {
	sum := sha256.Sum256(sortOverride.ReplaceAll(b, []byte(`"sort_override":null`)))
	return hex.EncodeToString(sum[:8])
}

// LinkedVersion is one stored version of a linked object.
type LinkedVersion struct {
	ID      string
	Hash    string
	ModTime time.Time
	Raw     []byte
}

// Linked returns every stored version of every object of a kind in a
// language, by object ID.
func (s *Store) Linked(kind, locale string) (map[string][]LinkedVersion, error) {
	out := map[string][]LinkedVersion{}
	err := s.EachLinked(kind, locale, func(v LinkedVersion) error {
		out[v.ID] = append(out[v.ID], v)
		return nil
	})
	return out, err
}

// LatestLinked returns the newest stored version of one linked object, or
// nil if the store does not have it.
func (s *Store) LatestLinked(kind, locale, id string) ([]byte, error) {
	dir := filepath.Join(s.Root, "linked", kind, locale, id)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var newest string
	var at time.Time
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		if newest == "" || info.ModTime().After(at) {
			newest, at = e.Name(), info.ModTime()
		}
	}
	if newest == "" {
		return nil, nil
	}
	return os.ReadFile(filepath.Join(dir, newest))
}

// EachLinked calls fn with every stored version of every object of a kind
// in a language. It keeps no version, so it reads a large kind with little
// memory.
func (s *Store) EachLinked(kind, locale string, fn func(LinkedVersion) error) error {
	dir := filepath.Join(s.Root, "linked", kind, locale)
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return fs.SkipAll
			}
			return err
		}
		if d.IsDir() || filepath.Ext(path) != ".json" {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return fn(LinkedVersion{
			ID:      filepath.Base(filepath.Dir(path)),
			Hash:    trimExt(filepath.Base(path)),
			ModTime: info.ModTime(),
			Raw:     b,
		})
	})
}

// CrawlMode returns the mode of a stored crawl, from its manifest. It
// returns "" for a crawl without a manifest.
func (s *Store) CrawlMode(id string) (string, error) {
	b, err := os.ReadFile(filepath.Join(s.Root, "crawls", id, "manifest.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var m struct {
		Mode string `json:"mode"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return "", fmt.Errorf("raw: decode manifest of %s: %w", id, err)
	}
	return m.Mode, nil
}

// Crawls returns the IDs of the stored crawls.
func (s *Store) Crawls() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.Root, "crawls"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

func trimExt(name string) string {
	return name[:len(name)-len(filepath.Ext(name))]
}

// writeAtomic writes a file through a temporary file and a rename, so a stop
// never leaves half a file.
func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	if _, err := w.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	if err := w.Flush(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func writeJSONAtomic(path string, v any) error {
	b, err := json.Marshal(v, jsontext.WithIndent("  "))
	if err != nil {
		return fmt.Errorf("raw: encode %s: %w", path, err)
	}
	return writeAtomic(path, append(b, '\n'))
}
