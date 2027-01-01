package crawl

import (
	"github.com/dmikalova/keyforge-data/raw"
)

// FeedOrderFile is the file in a crawl directory that holds the feed places
// of records without raw.Record.Feed. A one-time recovery from the crawl
// logs wrote it for the records from before Feed (ADR 0003). The tail writes
// it for the decks that have only a single-deck record (TailFrom). The
// compaction folds it into the places log (raw.PlacesFile); read a crawl
// with raw.ReadPlaces.
const FeedOrderFile = raw.LegacyPlacesFile

// FeedOrder is the feed place of one record. Deck and Fetched name the
// record: a deck can be in a crawl more than one time.
type FeedOrder = raw.Place
