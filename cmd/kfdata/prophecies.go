package main

import (
	"context"
	"encoding/json/v2"
	"maps"
	"slices"

	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
	"github.com/dmikalova/keyforge-data/sets"
)

// prophecySet is the set whose decks have prophecies.
const prophecySet = "propheticvisions"

// prophecyPlan returns the plan of the prophecy backfill
// (crawl.Prophecies): the decks of prophecySet in the stores, the dumps
// too, without a record with the whole prophecy order. The IDs are sorted.
func prophecyPlan(stores []*raw.Store) func(context.Context) ([]string, error) {
	return func(context.Context) ([]string, error) {
		set, _ := sets.BySlug(prophecySet)
		want := map[string]bool{}
		for _, s := range stores {
			err := eachDeck(s, true, func(rec raw.Record) error {
				var d struct {
					ID        string `json:"id"`
					Expansion int    `json:"expansion"`
				}
				if err := json.Unmarshal(rec.Deck, &d); err != nil {
					return err
				}
				if d.Expansion != set.Expansion {
					return nil
				}
				if mv.WholeOrder(rec.Prophecies) != nil {
					want[d.ID] = false
				} else if _, seen := want[d.ID]; !seen {
					want[d.ID] = true
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
		maps.DeleteFunc(want, func(_ string, w bool) bool { return !w })
		return slices.Sorted(maps.Keys(want)), nil
	}
}

// planStores returns the store and, when liveDir is set, the copy of the
// records of data.keyforge.cards in liveDir.
func planStores(store *raw.Store, liveDir string) ([]*raw.Store, error) {
	if liveDir == "" {
		return []*raw.Store{store}, nil
	}
	live, err := raw.Open(liveDir)
	if err != nil {
		return nil, err
	}
	return []*raw.Store{store, live}, nil
}
