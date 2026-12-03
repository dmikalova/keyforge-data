package crawl

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
)

// Scheduler shares one Master Vault client between the jobs of the deck
// crawler, in this order:
//
//  1. The refresh queue: the decks that people ask for on the site.
//  2. The tail: the new decks of the feed, every TailEvery.
//  3. The language backfill: the cover decks in each language.
//  4. The full feed backfill (Decks), which calls Between before each page.
//
// A job runs only when the jobs before it have no work. Between returns
// when only the backfill is left. After the backfill, Run calls Between in
// a loop.
type Scheduler struct {
	Log    *slog.Logger
	Client *mv.Client
	// Crawl is the deck crawl. The tail writes its new decks there.
	Crawl *raw.Crawl
	// Known are the stored deck IDs. The tail adds the new decks.
	Known map[string]bool
	// TailEvery is the time between two tail rounds. Zero turns the tail off.
	TailEvery time.Duration
	// Queue serves the refresh queue. Nil does nothing.
	Queue func(ctx context.Context) error
	// Locales is the language backfill. Nil turns it off.
	Locales *Locales
	// Now returns the time. Nil uses time.Now. The tests set it.
	Now func() time.Time

	lastTail time.Time
}

// Between runs the jobs that go before the full backfill until they have
// no work.
func (s *Scheduler) Between(ctx context.Context) error {
	for {
		if err := s.queue(ctx); err != nil {
			return err
		}
		if s.tailDue() {
			added, err := tailRound(ctx, s.Client, s.Crawl, s.Known, DecksConfig{Between: s.Queue})
			if err != nil {
				return fmt.Errorf("tail: %w", err)
			}
			s.lastTail = s.now()
			s.Log.Info("tail", "new", added, "decks", s.Crawl.Manifest.Decks)
			continue
		}
		if s.Locales != nil {
			more, err := s.Locales.Step(ctx, s.Log, s.Client)
			if err != nil {
				return fmt.Errorf("locales: %w", err)
			}
			if more {
				continue
			}
		}
		return nil
	}
}

// Run calls Between every queuePoll until the context ends. The crawler
// runs it after the full backfill.
func (s *Scheduler) Run(ctx context.Context) error {
	for {
		if err := s.Between(ctx); err != nil {
			return err
		}
		t := time.NewTimer(queuePoll)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
	}
}

func (s *Scheduler) queue(ctx context.Context) error {
	if s.Queue == nil {
		return nil
	}
	return s.Queue(ctx)
}

func (s *Scheduler) tailDue() bool {
	return s.TailEvery > 0 && (s.lastTail.IsZero() || s.now().Sub(s.lastTail) >= s.TailEvery)
}

func (s *Scheduler) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

// BackfillLangs are the languages of the language backfill, in the order
// to fetch them. English is in the feed crawl.
var BackfillLangs = []string{
	"de", "fr", "es", "it", "pl", "zhhans", "zhhant", "ru", "pt", "th", "vi",
}

// Locales is the language backfill: it fetches each cover deck in each
// language, one deck for each Step, into its own crawl. The crawl keeps
// the number of decks done in each language (RefreshState), so a restart
// continues it. It does one language at a time, in the order of Langs, so
// each language is complete before the next one starts.
type Locales struct {
	Crawl *raw.Crawl
	// Decks are the cover deck IDs.
	Decks []string
	// Langs are the languages, in the order to fetch them.
	Langs []string

	state  RefreshState
	loaded bool
	done   bool
}

// Step fetches the next deck. It reports false when every language is done.
func (l *Locales) Step(ctx context.Context, log *slog.Logger, client *mv.Client) (bool, error) {
	if l.done {
		return false, nil
	}
	if !l.loaded {
		l.state = RefreshState{}
		if err := l.Crawl.State(&l.state); err != nil {
			return false, err
		}
		for _, lang := range l.Langs {
			if _, ok := mv.Locales[lang]; !ok {
				return false, fmt.Errorf("unknown locale %q", lang)
			}
		}
		l.loaded = true
	}
	for _, lang := range l.Langs {
		i := l.state[lang]
		if i >= len(l.Decks) {
			continue
		}
		if err := refreshDeck(ctx, log, client, l.Crawl, l.Decks[i], lang); err != nil {
			return false, err
		}
		l.state[lang] = i + 1
		if err := l.Crawl.Checkpoint(l.state); err != nil {
			return false, err
		}
		log.Info("locale deck", "locale", lang, "n", i+1, "of", len(l.Decks))
		return true, nil
	}
	l.done = true
	log.Info("locales done", "langs", len(l.Langs), "decks", len(l.Decks))
	return false, l.Crawl.Close(l.state, true)
}
