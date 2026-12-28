package crawl

import (
	"time"

	"github.com/dmikalova/keyforge-data/raw"
)

// FeedOrderFile is the file in a crawl directory that holds the feed places
// of records without raw.Record.Feed. A one-time recovery from the crawl
// logs wrote it for the records from before Feed (ADR 0003). The tail writes
// it for the decks that have only a single-deck record (TailFrom).
const FeedOrderFile = "feed-order.jsonl"

// FeedOrder is the feed place of one record. Deck and Fetched name the
// record: a deck can be in a crawl more than one time.
type FeedOrder struct {
	Deck    string      `json:"deck"`
	Fetched time.Time   `json:"fetched"`
	Feed    raw.FeedPos `json:"feed"`
}
