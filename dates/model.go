// Package dates is the registration date model of ADR 0017. It gives each
// deck an estimate, the earliest and the latest possible time, and the rule
// that gave the date.
//
// The model has three steps:
//
//  1. One sequence of the decks of each set: the DoK order is the base, and
//     the order of each feed query is a hard rule (sequence.go).
//  2. The latest and the earliest time of each deck, from the DoK dates, the
//     first fetch, and the anchors: the counts of the registration sheets
//     and of the feed (limits.go).
//  3. The estimate: the latest time for a deck with a short bound, and a
//     place between the limits by rank with the rate profile for the others
//     (estimate.go).
package dates

import "time"

// ModelVersion is the version of the model. Change it when the output of the
// same input changes.
const ModelVersion = 2

// ShortBound is the bound that a deck can have to take its latest time.
const ShortBound = time.Hour

// Rule is the rule that gave the estimate of a deck.
type Rule uint8

// The rules.
const (
	// RuleDoK: the DoK date of the deck is its latest time, and the bound is
	// short.
	RuleDoK Rule = iota + 1
	// RuleFetch: our first fetch of the deck is its latest time.
	RuleFetch
	// RuleOrder: the latest time comes from a deck after it in the sequence.
	RuleOrder
	// RuleAnchor: the latest time is an anchor.
	RuleAnchor
	// RuleRank: the bound is long, and the estimate is a place between the
	// limits by rank, with the rate profile.
	RuleRank
)

var ruleNames = [...]string{"", "dok", "fetch", "order", "anchor", "rank"}

func (r Rule) String() string {
	if int(r) < len(ruleNames) {
		return ruleNames[r]
	}
	return "?"
}

// ParseRule returns the rule of a name, or 0.
func ParseRule(s string) Rule {
	for i, n := range ruleNames {
		if n == s && i > 0 {
			return Rule(i)
		}
	}
	return 0
}

// Deck is one deck of the input.
type Deck struct {
	ID  string
	Set int
	// Seq is the DoK number, or 0 if DoK does not have the deck.
	Seq int64
	// DoK is the DoK import time, or zero.
	DoK time.Time
	// Fetch is our first fetch.
	Fetch time.Time
	// Placed is true if the deck has a feed place. Record is true if it has a
	// Master Vault record: not only a dump record.
	Placed, Record bool
	// Name is the deck name. Houses are its three houses, sorted and joined
	// with a comma, or empty if unknown. The slice plan reads them.
	Name, Houses string
}

// place is the place of a deck in a feed query: the rank is the number of
// decks of the query before it.
type place struct {
	Query, Rank, Deck int32
}

// Anchor is a count at a time: Count decks of the set were registered
// before At, and the other decks after it.
type Anchor struct {
	At     time.Time
	Set    int
	Count  int
	Source string
	// Start marks a row of anchors.csv: a count of 0 is the start of the set.
	// The check of the sheets never holds these rows out.
	Start bool
}

// Input is what the model reads.
type Input struct {
	Decks []Deck
	// Queries are the decks of each feed query in the order of the query,
	// oldest first, as indexes of Decks.
	Queries [][]int32
	Anchors []Anchor
}

// Date is the date of one deck.
type Date struct {
	// Estimate, Earliest and Latest are Unix seconds.
	Estimate, Earliest, Latest int64
	Rule                       Rule
}

// Bound is the time between the earliest and the latest.
func (d Date) Bound() time.Duration {
	return time.Duration(d.Latest-d.Earliest) * time.Second
}

// Result is the output of the model.
type Result struct {
	// Dates has the date of each deck of the input, in the same order.
	Dates []Date
	// Sets are the sequences, as indexes of the decks, oldest first.
	Sets map[int][]int32
	// Violations is the number of feed neighbours that are not in the order
	// of the query in the sequence.
	Violations int
	// Conflicts is the number of decks whose earliest time was after the
	// latest time, so the model cut it.
	Conflicts int
}

// FeedCountSource is the source of an anchor that comes from the deck count
// of a feed query of one set.
const FeedCountSource = "feed-count"
