package crawl

import (
	"bufio"
	"fmt"
	"io"
	"iter"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
	"github.com/dmikalova/keyforge-data/sets"
)

// FeedOrderFile is the file in a crawl directory that holds the feed places
// that RecoverFeedOrder found for the records from before raw.Record.Feed.
const FeedOrderFile = "feed-order.jsonl"

// FeedOrder is the recovered place of one feed record. Deck and Fetched name
// the record: a deck can be in a crawl more than one time.
type FeedOrder struct {
	Deck    string      `json:"deck"`
	Fetched time.Time   `json:"fetched"`
	Feed    raw.FeedPos `json:"feed"`
}

// FeedOrderReport counts the pages that the recovery matched and did not.
type FeedOrderReport struct {
	Pages, Decks int
	// Unmatched are the pages of records with no log line, by fetch time.
	Unmatched []time.Time
	// Skipped are the log lines with no records.
	Skipped int
}

// page is one feed page in a crawl: the records with one fetch time.
type page struct {
	fetched time.Time
	decks   []string
	exp     int
}

// feedPages returns the feed records of a crawl as pages, in the order that
// the crawl wrote them. The records of one page share their fetch time.
func feedPages(recs iter.Seq2[raw.Record, error]) ([]page, error) {
	var out []page
	for rec, err := range recs {
		if err != nil {
			return nil, err
		}
		if rec.Source != "feed" || rec.Feed != nil {
			continue
		}
		d, err := mv.ParseDeckObject(rec.Deck)
		if err != nil {
			return nil, err
		}
		if n := len(out); n > 0 && out[n-1].fetched.Equal(rec.Fetched) {
			out[n-1].decks = append(out[n-1].decks, d.ID)
			continue
		}
		out = append(out, page{fetched: rec.Fetched, decks: []string{d.ID}, exp: d.Expansion})
	}
	return out, nil
}

// logPage is one "page" or "newest" line of the deck crawl log.
type logPage struct {
	at  time.Time
	pos raw.FeedPos
}

// maxLogDelay is the longest time from the fetch of a page to its log line.
const maxLogDelay = time.Minute

// RecoverDeckOrder finds the feed place of each record of a Decks crawl from
// the crawl's log (journalctl -o cat). Each "page" and "newest" line names
// the slice, the order, the page, and the count of one page, and it comes
// right after the records of that page.
func RecoverDeckOrder(
	recs iter.Seq2[raw.Record, error],
	log io.Reader,
) ([]FeedOrder, FeedOrderReport, error) {
	pages, err := feedPages(recs)
	if err != nil {
		return nil, FeedOrderReport{}, err
	}
	lines, err := deckLogPages(log)
	if err != nil {
		return nil, FeedOrderReport{}, err
	}
	var (
		out []FeedOrder
		rep FeedOrderReport
		i   int // the first page that no line has taken
	)
	// A line comes right after the records of its page, so it takes the
	// last page fetched before it. The pages before that one have no line:
	// the crawl stopped after it wrote them.
	for _, l := range lines {
		// The log time has milliseconds, so a page fetched in the same
		// millisecond can look later than its line.
		at := l.at.Add(time.Millisecond)
		k := i - 1
		for k+1 < len(pages) && !pages[k+1].fetched.After(at) {
			k++
		}
		if k < i || l.at.Sub(pages[k].fetched) > maxLogDelay {
			rep.Skipped++
			continue
		}
		for _, p := range pages[i:k] {
			rep.Unmatched = append(rep.Unmatched, p.fetched)
		}
		out = append(out, place(pages[k], l.pos)...)
		rep.Pages++
		rep.Decks += len(pages[k].decks)
		i = k + 1
	}
	for _, p := range pages[i:] {
		rep.Unmatched = append(rep.Unmatched, p.fetched)
	}
	return out, rep, nil
}

// place gives each deck of a page its index in the page.
func place(p page, pos raw.FeedPos) []FeedOrder {
	out := make([]FeedOrder, 0, len(p.decks))
	for i, id := range p.decks {
		fp := pos
		fp.Index = i
		out = append(out, FeedOrder{Deck: id, Fetched: p.fetched, Feed: fp})
	}
	return out
}

// deckLogPages reads the page lines of a deck crawl log.
func deckLogPages(r io.Reader) ([]logPage, error) {
	var out []logPage
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		kv := logfmt(sc.Text())
		msg := kv["msg"]
		if msg != "page" && msg != "newest" {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, kv["time"])
		if err != nil {
			return nil, fmt.Errorf("log time %q: %w", kv["time"], err)
		}
		pos := raw.FeedPos{Page: atoi(kv["page"])}
		if msg == "newest" {
			pos.Ordering, pos.Count = "-date", atoi(kv["feed"])
		} else {
			pos.Ordering, pos.Count = kv["order"], atoi(kv["count"])
			slug, houses, _ := strings.Cut(kv["slice"], "/")
			s, ok := sets.BySlug(slug)
			if !ok {
				return nil, fmt.Errorf("log slice %q: unknown set", kv["slice"])
			}
			pos.Expansion = s.Expansion
			if houses != "" {
				pos.Houses = strings.Split(houses, ",")
			}
		}
		out = append(out, logPage{at: at, pos: pos})
	}
	return out, sc.Err()
}

// RecoverSetsOrder finds the feed place of each record of a FeedSets crawl.
// The scan read each set from its first page in the default order, one page
// after the other, and the state has the last page of each set. When a set
// has that many pages of records, the nth page of records is page n. A set
// with fewer pages of records is unmatched. A page that repeats the decks
// of the page before it is the same page read again after a restart. The
// count of each place is the count at the last page, so it is close, not
// exact. The ordering is empty: the scan sent none, and the feed's default
// gives the oldest decks first.
func RecoverSetsOrder(
	recs iter.Seq2[raw.Record, error],
	state FeedSetsState,
) ([]FeedOrder, FeedOrderReport, error) {
	pages, err := feedPages(recs)
	if err != nil {
		return nil, FeedOrderReport{}, err
	}
	bySet := map[int][]page{}
	for _, p := range pages {
		if prev := bySet[p.exp]; len(prev) > 0 && prev[len(prev)-1].decks[0] == p.decks[0] {
			// A page read again: keep the newer fetch.
			prev[len(prev)-1] = p
			continue
		}
		bySet[p.exp] = append(bySet[p.exp], p)
	}
	var (
		out []FeedOrder
		rep FeedOrderReport
	)
	exps := slices.Sorted(func(yield func(int) bool) {
		for e := range bySet {
			if !yield(e) {
				return
			}
		}
	})
	for _, exp := range exps {
		ps := bySet[exp]
		s, ok := sets.ByExpansion(exp)
		st := state[s.Slug]
		// An early version of the scan stored only the decks with a new
		// printing, so a page with none left no records. Then the pages
		// with records are fewer than the pages read, and their numbers are
		// not known.
		if !ok || st == nil || st.Page != len(ps) {
			for _, p := range ps {
				rep.Unmatched = append(rep.Unmatched, p.fetched)
			}
			continue
		}
		for i, p := range ps {
			pos := raw.FeedPos{Expansion: exp, Page: i + 1, Count: st.Count}
			out = append(out, place(p, pos)...)
			rep.Pages++
			rep.Decks += len(p.decks)
		}
	}
	return out, rep, nil
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// logfmt splits a log/slog text line into its keys and values. A quoted
// value can have spaces and escaped quotes.
func logfmt(line string) map[string]string {
	out := map[string]string{}
	for line != "" {
		line = strings.TrimLeft(line, " ")
		key, rest, ok := strings.Cut(line, "=")
		if !ok {
			break
		}
		var val string
		if strings.HasPrefix(rest, `"`) {
			end := 1
			for end < len(rest) && (rest[end] != '"' || rest[end-1] == '\\') {
				end++
			}
			if v, err := strconv.Unquote(rest[:min(end+1, len(rest))]); err == nil {
				val = v
			}
			rest = rest[min(end+1, len(rest)):]
		} else {
			val, rest, _ = strings.Cut(rest, " ")
		}
		out[key] = val
		line = rest
	}
	return out
}
