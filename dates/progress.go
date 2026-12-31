package dates

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"strconv"
	"time"
)

// progressHeader is the first row of progress.csv.
var progressHeader = []string{
	"date",
	"decks",
	"feed_places",
	"records",
	"short_bound",
	"bound_hours",
	"requests",
	"throttles",
}

// Progress is one row of progress.csv: the state of the work on one UTC day
// (ADR 0017).
type Progress struct {
	// Date is the day, as YYYY-MM-DD.
	Date string
	// Decks is the number of decks. FeedPlaces is the number with a feed
	// place, Records the number with a Master Vault record, and ShortBound
	// the number with a bound of one hour or less.
	Decks, FeedPlaces, Records, ShortBound int
	// BoundHours is the sum of the bounds of all decks, in hours.
	BoundHours int64
	// Requests and Throttles are the answers of Master Vault to den on the
	// day.
	Requests, Throttles int
}

// Summarize returns the row of a run.
func Summarize(in *Input, res *Result, day string) Progress {
	p := Progress{Date: day, Decks: len(in.Decks)}
	var seconds int64
	for i, d := range in.Decks {
		if d.Placed {
			p.FeedPlaces++
		}
		if d.Record {
			p.Records++
		}
		date := res.Dates[i]
		if date.Bound() <= ShortBound {
			p.ShortBound++
		}
		seconds += date.Latest - date.Earliest
	}
	p.BoundHours = seconds / 3600
	return p
}

// ReadProgress reads progress.csv.
func ReadProgress(r io.Reader) ([]Progress, error) {
	rows, err := csv.NewReader(r).ReadAll()
	if err != nil {
		return nil, err
	}
	var out []Progress
	for n, row := range rows {
		if n == 0 {
			continue
		}
		if len(row) != len(progressHeader) {
			return nil, fmt.Errorf("dates: progress line %d has %d fields", n+1, len(row))
		}
		p := Progress{Date: row[0]}
		nums := []*int{&p.Decks, &p.FeedPlaces, &p.Records, &p.ShortBound}
		for i, dst := range nums {
			if *dst, err = strconv.Atoi(row[i+1]); err != nil {
				return nil, fmt.Errorf("dates: progress line %d: %w", n+1, err)
			}
		}
		if p.BoundHours, err = strconv.ParseInt(row[5], 10, 64); err != nil {
			return nil, fmt.Errorf("dates: progress line %d: %w", n+1, err)
		}
		if p.Requests, err = strconv.Atoi(row[6]); err != nil {
			return nil, fmt.Errorf("dates: progress line %d: %w", n+1, err)
		}
		if p.Throttles, err = strconv.Atoi(row[7]); err != nil {
			return nil, fmt.Errorf("dates: progress line %d: %w", n+1, err)
		}
		out = append(out, p)
	}
	return out, nil
}

// WriteProgress writes progress.csv.
func WriteProgress(w io.Writer, rows []Progress) error {
	cw := csv.NewWriter(w)
	_ = cw.Write(progressHeader)
	for _, p := range rows {
		_ = cw.Write([]string{
			p.Date,
			strconv.Itoa(p.Decks), strconv.Itoa(p.FeedPlaces), strconv.Itoa(p.Records),
			strconv.Itoa(p.ShortBound), strconv.FormatInt(p.BoundHours, 10),
			strconv.Itoa(p.Requests), strconv.Itoa(p.Throttles),
		})
	}
	cw.Flush()
	return cw.Error()
}

// AddProgress returns the rows with the new row: it replaces the row of the
// same day, so a second run of a day does not make a second row.
func AddProgress(rows []Progress, p Progress) []Progress {
	if n := len(rows); n > 0 && rows[n-1].Date == p.Date {
		out := append([]Progress(nil), rows...)
		out[n-1] = p
		return out
	}
	return append(append([]Progress(nil), rows...), p)
}

// EndDate estimates the day when every deck has a feed place and a Master
// Vault record, from the growth in the last rows. It reports false if the
// rows are too few or nothing grows.
func EndDate(rows []Progress, window int) (time.Time, bool) {
	if len(rows) < 2 {
		return time.Time{}, false
	}
	last := rows[len(rows)-1]
	first := rows[max(0, len(rows)-1-window)]
	t0, err0 := time.Parse(time.DateOnly, first.Date)
	t1, err1 := time.Parse(time.DateOnly, last.Date)
	days := t1.Sub(t0).Hours() / 24
	if err0 != nil || err1 != nil || days <= 0 {
		return time.Time{}, false
	}
	need := 0.0
	for _, g := range []struct{ now, before int }{
		{last.FeedPlaces, first.FeedPlaces},
		{last.Records, first.Records},
	} {
		left := last.Decks - g.now
		if left <= 0 {
			continue
		}
		rate := float64(g.now-g.before) / days
		if rate <= 0 {
			return time.Time{}, false
		}
		need = math.Max(need, float64(left)/rate)
	}
	return t1.Add(time.Duration(math.Ceil(need)) * 24 * time.Hour), true
}
