package crawl

import (
	"time"

	"github.com/dmikalova/keyforge-data/raw"
)

// FeedOrderFile is the file in a crawl directory that holds the feed places
// of the records from before raw.Record.Feed. A one-time recovery from the
// crawl logs wrote it (ADR 0003). ReadFeedOrder reads it.
const FeedOrderFile = "feed-order.jsonl"

// FeedOrder is the feed place of one record. Deck and Fetched name the
// record: a deck can be in a crawl more than one time.
type FeedOrder struct {
	Deck    string      `json:"deck"`
	Fetched time.Time   `json:"fetched"`
	Feed    raw.FeedPos `json:"feed"`
}
