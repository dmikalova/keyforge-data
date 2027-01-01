package raw

import (
	"bufio"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// The places log of a crawl (amendment of 2026-12-31 in ADR 0002) has one
// row for each fetch of a deck that the crawl knows only by its place: a
// feed place, a fetch time, or both. It replaces feed-order.jsonl and the
// order rows. The crawler still appends to the older files, and the
// compaction folds them into the log.
const (
	// PlacesFile is the places log in a crawl directory.
	PlacesFile = "places.jsonl"
	// LegacyPlacesFile is the file of the feed places of the decks that a
	// tail found again (ADR 0003). The compaction folds it into PlacesFile.
	LegacyPlacesFile = "feed-order.jsonl"
	// LegacyOrderDir is the directory of the order rows of an order crawl,
	// one file for each day. The compaction folds it into PlacesFile.
	LegacyOrderDir = "order"
)

// Place is one row of a places log: a fetch of a deck. Feed is the place of
// the deck in the feed query of the fetch. A fetch that the compaction
// removed without a feed place has a zero Feed: the row keeps its time (Removed).
type Place struct {
	Deck    string    `json:"deck"`
	Fetched time.Time `json:"fetched"`
	Feed    FeedPos   `json:"feed,omitzero"`
	// Removed is true for the row of a record that the compaction removed:
	// its fetch time counts as a fetch of the deck. The other rows are a
	// feed place without a record.
	Removed bool `json:"removed,omitempty"`
}

// Placed reports whether the row has a feed place. The set crawls have an
// empty Ordering, so the page tells: a page is never 0.
func (p Place) Placed() bool { return p.Feed.Page > 0 }

// ReadPlaces returns the rows of the places log of a crawl directory, and
// the rows of the older files that it replaces: feed-order.jsonl and the
// order rows. A crawl without rows gives none.
func ReadPlaces(dir string) iter.Seq2[Place, error] {
	return func(yield func(Place, error) bool) {
		files := []string{
			filepath.Join(dir, PlacesFile),
			filepath.Join(dir, LegacyPlacesFile),
		}
		order, err := filepath.Glob(filepath.Join(dir, LegacyOrderDir, "*.jsonl"))
		if err != nil {
			yield(Place{}, err)
			return
		}
		slices.Sort(order)
		for _, path := range append(files, order...) {
			if !eachPlace(path, yield) {
				return
			}
		}
	}
}

// eachPlace yields the rows of one JSON Lines file. It reports false when
// yield stopped. A missing file has no rows.
func eachPlace(path string, yield func(Place, error) bool) bool {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	if err != nil {
		return yield(Place{}, err)
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var p Place
		if err := json.Unmarshal(sc.Bytes(), &p); err != nil {
			return yield(Place{}, fmt.Errorf("%s: %w", path, err))
		}
		if !yield(p, nil) {
			return false
		}
	}
	if err := sc.Err(); err != nil {
		return yield(Place{}, err)
	}
	return true
}

// writePlaces replaces the places log of a crawl directory with the rows.
func writePlaces(dir string, rows []Place) error {
	path := filepath.Join(dir, PlacesFile)
	if len(rows) == 0 {
		return nil
	}
	var buf []byte
	for _, r := range rows {
		b, err := json.Marshal(r)
		if err != nil {
			return err
		}
		buf = append(append(buf, b...), '\n')
	}
	return writeAtomic(path, buf)
}
