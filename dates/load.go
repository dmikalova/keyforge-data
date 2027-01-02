package dates

import (
	"encoding/csv"
	"encoding/json/v2"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/dok"
	"github.com/dmikalova/keyforge-data/raw"
	"github.com/dmikalova/keyforge-data/sets"
)

// pageSize is the number of decks on a feed page, for raw.FeedPos.Rank.
const pageSize = 10

// Loader collects the model input from the raw stores, the DoK file and the
// anchors. Add each source, then call Input.
type Loader struct {
	idx     map[string]int32
	decks   []Deck
	queries map[string]int32
	places  []place
	feed    map[[2]int64]Anchor
	houses  map[string]string
}

// NewLoader returns an empty loader.
func NewLoader() *Loader {
	return &Loader{
		idx:     map[string]int32{},
		queries: map[string]int32{},
		feed:    map[[2]int64]Anchor{},
		houses:  map[string]string{},
	}
}

// AddStore reads the deck records and the feed places of every crawl of a
// store.
func (l *Loader) AddStore(s *raw.Store) error {
	ids, err := s.Crawls()
	if err != nil {
		return err
	}
	// The records come first: a place of a deck can be in a crawl before the
	// crawl of its record (the compaction moves the place of a removed record
	// to its crawl).
	for _, id := range ids {
		for rec, err := range s.Records(id) {
			if err != nil {
				return err
			}
			if err := l.addRecord(rec); err != nil {
				return err
			}
		}
	}
	for _, id := range ids {
		// The places log also reads the feed places and the order rows that
		// the crawlers still append (the order and the scored slice crawls
		// give a place to decks that they already had).
		for row, err := range raw.ReadPlaces(filepath.Join(s.Root, "crawls", id)) {
			if err != nil {
				return err
			}
			i, ok := l.idx[strings.ToLower(row.Deck)]
			if !ok {
				continue
			}
			if row.Removed && row.Fetched.Before(l.decks[i].Fetch) {
				l.decks[i].Fetch = row.Fetched
			}
			if row.Placed() {
				l.addPlace(i, &row.Feed, row.Fetched)
				l.decks[i].Placed = true
			}
		}
	}
	return nil
}

func (l *Loader) addRecord(rec raw.Record) error {
	var d struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Expansion int    `json:"expansion"`
		Links     struct {
			Houses []string `json:"houses"`
		} `json:"_links"`
	}
	if err := json.Unmarshal(rec.Deck, &d); err != nil {
		return fmt.Errorf("dates: deck record: %w", err)
	}
	id := strings.ToLower(d.ID)
	i, ok := l.idx[id]
	if !ok {
		i = int32(len(l.decks))
		l.idx[id] = i
		l.decks = append(l.decks, Deck{ID: id, Set: d.Expansion, Fetch: rec.Fetched})
	}
	deck := &l.decks[i]
	if deck.Name == "" {
		deck.Name = d.Name
	}
	if deck.Houses == "" && len(d.Links.Houses) == 3 {
		deck.Houses = l.house(d.Links.Houses)
	}
	if rec.Fetched.Before(deck.Fetch) {
		deck.Fetch = rec.Fetched
	}
	if rec.Source != raw.SourceDump {
		deck.Record = true
	}
	if rec.Feed != nil {
		deck.Placed = true
		l.addPlace(i, rec.Feed, rec.Fetched)
	}
	return nil
}

func (l *Loader) addPlace(deck int32, f *raw.FeedPos, at time.Time) {
	key := fmt.Sprintf("%d|%s|%s", f.Expansion, strings.Join(f.Houses, ","), f.Search)
	q, ok := l.queries[key]
	if !ok {
		q = int32(len(l.queries))
		l.queries[key] = q
	}
	l.places = append(l.places, place{Query: q, Rank: int32(f.Rank(pageSize)), Deck: deck})
	// A query of one whole set, without a filter, gives the deck count of
	// the set at the time of the fetch: an anchor. Keep the most for each hour.
	if f.Expansion != 0 && len(f.Houses) == 0 && f.Search == "" {
		k := [2]int64{int64(f.Expansion), at.Unix() / 3600}
		if a, ok := l.feed[k]; !ok || f.Count > a.Count {
			l.feed[k] = Anchor{
				At:     at.UTC(),
				Set:    f.Expansion,
				Count:  f.Count,
				Source: FeedCountSource,
			}
		}
	}
}

// AddDoK reads the small DoK file.
func (l *Loader) AddDoK(r io.Reader) (matched, total int, err error) {
	for d, err := range dok.Read(r) {
		if err != nil {
			return matched, total, err
		}
		total++
		i, ok := l.idx[d.ID]
		if !ok {
			continue
		}
		l.decks[i].Seq, l.decks[i].DoK = d.Seq, d.Imported
		matched++
	}
	return matched, total, nil
}

// ReadCounts reads sources/registrations/counts.csv: observed_at, set,
// total, source.
func ReadCounts(r io.Reader) ([]Anchor, error) {
	cr := csv.NewReader(r)
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	var out []Anchor
	for n, row := range rows {
		if n == 0 {
			continue
		}
		if len(row) < 4 {
			return nil, fmt.Errorf("dates: counts line %d has %d fields", n+1, len(row))
		}
		at, err := time.Parse(time.RFC3339, row[0])
		if err != nil {
			return nil, fmt.Errorf("dates: counts line %d: %w", n+1, err)
		}
		set, ok := sets.BySlug(row[1])
		if !ok {
			continue
		}
		total, err := strconv.Atoi(row[2])
		if err != nil {
			return nil, fmt.Errorf("dates: counts line %d: %w", n+1, err)
		}
		out = append(out, Anchor{At: at.UTC(), Set: set.Expansion, Count: total, Source: row[3]})
	}
	return out, nil
}

// ReadAnchors reads sources/registrations/anchors.csv: set, at, count,
// source, note. A count of 0 is a floor: no deck of the set is from before
// the time. A row of an unknown set is an error.
func ReadAnchors(r io.Reader) ([]Anchor, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	var out []Anchor
	for n, row := range rows {
		if n == 0 {
			continue
		}
		if len(row) < 4 {
			return nil, fmt.Errorf("dates: anchors line %d has %d fields", n+1, len(row))
		}
		set, ok := sets.BySlug(row[0])
		if !ok {
			return nil, fmt.Errorf("dates: anchors line %d: unknown set %q", n+1, row[0])
		}
		at, err := time.Parse(time.RFC3339, row[1])
		if err != nil {
			return nil, fmt.Errorf("dates: anchors line %d: %w", n+1, err)
		}
		count, err := strconv.Atoi(row[2])
		if err != nil || count < 0 {
			return nil, fmt.Errorf("dates: anchors line %d: bad count %q", n+1, row[2])
		}
		out = append(
			out,
			Anchor{At: at.UTC(), Set: set.Expansion, Count: count, Source: row[3], Start: true},
		)
	}
	return out, nil
}

// Input returns the model input. The loader cannot be used after that.
func (l *Loader) Input(counts []Anchor) *Input {
	in := &Input{Decks: l.decks, Anchors: slices.Clone(counts)}
	for _, a := range l.feed {
		in.Anchors = append(in.Anchors, a)
	}
	in.Queries = l.groupPlaces()
	l.places, l.idx = nil, nil
	return in
}

// groupPlaces sorts the places by query and rank and returns the decks of
// each query in the rank order. A deck that has two places in one query
// keeps the first.
func (l *Loader) groupPlaces() [][]int32 {
	slices.SortFunc(l.places, func(a, b place) int {
		if a.Query != b.Query {
			return int(a.Query - b.Query)
		}
		if a.Rank != b.Rank {
			return int(a.Rank - b.Rank)
		}
		return int(a.Deck - b.Deck)
	})
	out := make([][]int32, len(l.queries))
	seen := map[int32]bool{}
	last := int32(-1)
	for _, p := range l.places {
		if p.Query != last {
			clear(seen)
			last = p.Query
		}
		if seen[p.Deck] {
			continue
		}
		seen[p.Deck] = true
		out[p.Query] = append(out[p.Query], p.Deck)
	}
	return out
}

// house returns the sorted and joined houses of a deck. Equal houses share
// one string.
func (l *Loader) house(houses []string) string {
	h := slices.Clone(houses)
	slices.Sort(h)
	k := strings.Join(h, ",")
	if s, ok := l.houses[k]; ok {
		return s
	}
	l.houses[k] = k
	return k
}
