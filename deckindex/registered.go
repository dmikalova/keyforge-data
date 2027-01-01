package deckindex

import (
	"sort"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/query"
)

// hourSeconds is the number of seconds of one hour.
const hourSeconds = 3600

// hourOf returns the start of the hour of a time in Unix seconds. The
// index keeps the hour of a registration time: the sites show the year,
// the month, the day and the hour (ADR 0017).
func hourOf(sec uint32) uint32 { return sec - sec%hourSeconds }

// hourTable is the registration hour of the decks of a loaded snapshot.
// The decks of a snapshot are in the order of their registration time, so
// the decks of one hour are one range of deck indexes. The table has the
// first deck of each hour: 4 bytes for each hour since the first deck, and
// not 4 bytes for each deck. 8 years are 70,000 hours, and 3.6M decks.
type hourTable struct {
	// base is the hour of first[0], in hours since 1970.
	base uint32
	// first[i] is the first deck of the hour base+i or of a later hour.
	// The last value is the number of decks.
	first []uint32
}

// packHours returns the table of the registration times of a snapshot, or
// nil when the decks are not in the order of their hour, or when the table
// is not smaller than the column.
func packHours(secs []uint32) *hourTable {
	if len(secs) == 0 {
		return nil
	}
	base, last := secs[0]/hourSeconds, secs[len(secs)-1]/hourSeconds
	if last < base || uint64(last-base)+2 > uint64(len(secs)) {
		return nil
	}
	t := &hourTable{base: base, first: make([]uint32, 0, last-base+2)}
	hour := base
	t.first = append(t.first, 0)
	for d, sec := range secs {
		h := sec / hourSeconds
		if h < hour || h > last {
			return nil
		}
		for ; hour < h; hour++ {
			t.first = append(t.first, uint32(d))
		}
	}
	t.first = append(t.first, uint32(len(secs)))
	return t
}

// decks returns the number of decks of the table.
func (t *hourTable) decks() int { return int(t.first[len(t.first)-1]) }

// at returns the start of the hour of deck d, in Unix seconds.
func (t *hourTable) at(d uint32) uint32 {
	// The hour of d is the last hour that starts at d or before it.
	i := sort.Search(len(t.first)-1, func(i int) bool { return t.first[i] > d }) - 1
	return (t.base + uint32(i)) * hourSeconds
}

// packSeen moves the registration times of a loaded snapshot to the hour
// table. Seen then has only the decks that Apply adds.
func (s *snapshot) packSeen() {
	if s.hours != nil {
		return
	}
	if t := packHours(s.Seen); t != nil {
		s.hours, s.Seen = t, nil
	}
}

// registered returns the registration time of deck d, in Unix seconds.
func (s *snapshot) registered(d uint32) uint32 {
	if s.hours == nil {
		return s.Seen[d]
	}
	if n := uint32(s.hours.decks()); d >= n {
		return s.Seen[d-n]
	}
	return s.hours.at(d)
}

// seenValues returns the registration time of each deck, for a writer of
// a snapshot.
func (s *snapshot) seenValues() []uint32 {
	if s.hours == nil {
		return s.Seen
	}
	t := s.hours
	out := make([]uint32, 0, t.decks()+len(s.Seen))
	for i, d := range t.first[:len(t.first)-1] {
		for ; d < t.first[i+1]; d++ {
			out = append(out, (t.base+uint32(i))*hourSeconds)
		}
	}
	return append(out, s.Seen...)
}

// registeredDecks returns the decks whose registration time meets a date
// term. The column is in Unix seconds.
func (x *Index) registeredDecks(t *query.Term) *roaring.Bitmap {
	out := roaring.New()
	base := uint32(0)
	if h := x.s.hours; h != nil {
		// The decks of one hour are a range, so the test runs once for
		// each hour.
		for i, d := range h.first[:len(h.first)-1] {
			end := h.first[i+1]
			if d < end && query.DateMatch(int64(h.base+uint32(i))*hourSeconds, t) {
				out.AddRange(uint64(d), uint64(end))
			}
		}
		base = uint32(h.decks())
	}
	for d, n := range x.s.Seen {
		if query.DateMatch(int64(n), t) {
			out.Add(base + uint32(d))
		}
	}
	return out
}
