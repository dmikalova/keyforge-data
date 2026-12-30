package crawl

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
)

// PropheciesEvery is the time between two plans of the prophecy backfill
// when the last plan has no deck left. A plan reads every stored deck.
const PropheciesEvery = 24 * time.Hour

// Prophecies is the prophecy backfill. It fetches each Prophetic Visions
// deck alone, so the record keeps the Master Vault order of its prophecies
// (mv.Deck.Prophecies). A feed page cannot show the order.
//
//  1. Plan: the decks without a record with the whole order (Plan).
//  2. Step: fetch the next deck into the deck crawl. The checkpoint writes
//     its deck_delta row (raw.Crawl.Sink).
//
// The store is the state: a restart plans again and continues. A plan runs
// again PropheciesEvery after a plan with no deck. So a deck that a feed
// read later, such as a new deck of the tail of data.keyforge.cards, gets
// its fetch within a day.
type Prophecies struct {
	// Crawl is the deck crawl. The fetched decks go there.
	Crawl *raw.Crawl
	// Plan returns the IDs of the decks to fetch.
	Plan func(ctx context.Context) ([]string, error)
	// Now returns the time. Nil uses time.Now.
	Now func() time.Time

	left    []string
	planned time.Time
	// noOrder are the decks that Master Vault sent without the order. They
	// stay out of the next plans until a restart.
	noOrder map[string]bool
	fetched int
	started time.Time
}

// Step fetches the next deck. It reports false when no deck is left. A
// plan that fails is logged, and the next plan is after PropheciesEvery.
func (p *Prophecies) Step(ctx context.Context, log *slog.Logger, client *mv.Client) (bool, error) {
	if len(p.left) == 0 && !p.plan(ctx, log) {
		return false, nil
	}
	id := p.left[0]
	p.left = p.left[1:]
	page, err := client.Deck(ctx, id, "en")
	switch {
	case errors.Is(err, mv.ErrNotFound):
		log.Warn("prophecy deck not found", "deck", id, "left", len(p.left))
		return true, nil
	case err != nil:
		return false, err
	}
	if err := p.Crawl.WriteDecks("en", "deck", page.Decks); err != nil {
		return false, err
	}
	if _, err := p.Crawl.PutLinked("en", page.Linked); err != nil {
		return false, err
	}
	if err := p.Crawl.Checkpoint(nil); err != nil {
		return false, err
	}
	p.fetched++
	if len(page.Decks) != 1 || len(page.Decks[0].Prophecies) == 0 {
		if p.noOrder == nil {
			p.noOrder = map[string]bool{}
		}
		p.noOrder[id] = true
		log.Warn("prophecy deck without an order", "deck", id, "left", len(p.left))
		return true, nil
	}
	if order := page.Decks[0].Prophecies; mv.WholeOrder(order) == nil {
		// Master Vault can send the rest later, so the next plan keeps the deck.
		log.Warn("prophecy deck with a part of the order",
			"deck", id, "prophecies", len(order), "left", len(p.left))
		return true, nil
	}
	log.Info("prophecy deck", "deck", id, "left", len(p.left), "eta", p.eta())
	return true, nil
}

// plan makes the next plan when it is due. It reports false when no deck
// is left.
func (p *Prophecies) plan(ctx context.Context, log *slog.Logger) bool {
	now := p.now()
	if !p.planned.IsZero() && now.Sub(p.planned) < PropheciesEvery {
		return false
	}
	p.planned = now
	ids, err := p.Plan(ctx)
	if err != nil {
		log.Error("prophecy plan", "err", err)
		return false
	}
	p.left = p.left[:0]
	for _, id := range ids {
		if !p.noOrder[id] {
			p.left = append(p.left, id)
		}
	}
	p.fetched, p.started = 0, now
	log.Info("prophecy plan", "decks", len(p.left), "took", p.now().Sub(now).Round(time.Second))
	return len(p.left) > 0
}

// eta returns the time to fetch the decks left at the rate of this plan.
func (p *Prophecies) eta() time.Duration {
	if p.fetched == 0 {
		return 0
	}
	per := p.now().Sub(p.started) / time.Duration(p.fetched)
	return (per * time.Duration(len(p.left))).Round(time.Minute)
}

func (p *Prophecies) now() time.Time {
	if p.Now == nil {
		return time.Now()
	}
	return p.Now()
}
