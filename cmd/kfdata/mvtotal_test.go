package main

import (
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/raw"
)

func TestMVTotal(t *testing.T) {
	t0 := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	var total mvTotal
	for _, rec := range []raw.Record{
		{Fetched: t0, Feed: &raw.FeedPos{Count: 100}},
		{Fetched: t0.Add(2 * time.Hour), Feed: &raw.FeedPos{Count: 120}},
		{Fetched: t0.Add(time.Hour), Feed: &raw.FeedPos{Count: 110}},
		{Fetched: t0.Add(3 * time.Hour), Feed: &raw.FeedPos{Expansion: 939, Count: 5}},
		{Fetched: t0.Add(3 * time.Hour), Feed: &raw.FeedPos{Search: "drake", Count: 5}},
		{Fetched: t0.Add(4 * time.Hour)},
	} {
		total.see(rec)
	}
	if total.count != 120 || !total.at.Equal(t0.Add(2*time.Hour)) {
		t.Errorf("total = %d at %v, want 120 at %v", total.count, total.at, t0.Add(2*time.Hour))
	}
}
