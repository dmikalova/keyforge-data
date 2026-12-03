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
			added, err := tailRound(
				ctx,
				s.Client,
				s.Crawl,
				KnownMap(s.Known),
				DecksConfig{Between: s.Queue},
			)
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

// ModeLocales is the manifest mode of the language backfill crawl. Its
// state is a LocalesState, not a RefreshState.
const ModeLocales = "locales"

// BackfillLangs are the languages of the language backfill, in the order
// to fetch them. English is in the feed crawl.
var BackfillLangs = []string{
	"de", "fr", "es", "it", "pl", "zhhans", "zhhant", "ru", "pt", "th", "vi",
}

// Locales is the language backfill: it fetches each cover deck in each
// language, one deck for each Step, into its own crawl. It does one
// language at a time, in the order of Langs, so each language is complete
// before the next one starts.
//
// The crawl keeps the number of decks done for each language and set
// (LocalesState), so a restart continues it. A set that a new release adds
// to Covers starts at 0, and a set whose cover grows continues where it
// stopped. The crawl stays open: it is never done.
type Locales struct {
	Crawl *raw.Crawl
	// Covers are the cover decks of each set.
	Covers []SetDecks
	// Langs are the languages, in the order to fetch them.
	Langs []string

	state  LocalesState
	loaded bool
	idle   bool
}

// SetDecks are the cover deck IDs of one set.
type SetDecks struct {
	Set   string
	Decks []string
}

// LocalesState is the resume state of the language backfill: the number of
// cover decks done, by language and set slug.
type LocalesState map[string]map[string]int

// Step fetches the next deck. It reports false when every language is done.
func (l *Locales) Step(ctx context.Context, log *slog.Logger, client *mv.Client) (bool, error) {
	if l.idle {
		return false, nil
	}
	if err := l.load(); err != nil {
		return false, err
	}
	for _, lang := range l.Langs {
		for _, sd := range l.Covers {
			i := l.state[lang][sd.Set]
			if i >= len(sd.Decks) {
				continue
			}
			if err := refreshDeck(ctx, log, client, l.Crawl, sd.Decks[i], lang); err != nil {
				return false, err
			}
			l.state[lang][sd.Set] = i + 1
			if err := l.Crawl.Checkpoint(l.state); err != nil {
				return false, err
			}
			log.Info("locale deck", "locale", lang, "set", sd.Set, "n", i+1, "of", len(sd.Decks))
			return true, nil
		}
	}
	l.idle = true
	log.Info("locales done", "langs", len(l.Langs), "sets", len(l.Covers))
	return false, nil
}

func (l *Locales) load() error {
	if l.loaded {
		return nil
	}
	l.state = LocalesState{}
	if err := l.Crawl.State(&l.state); err != nil {
		return err
	}
	for _, lang := range l.Langs {
		if _, ok := mv.Locales[lang]; !ok {
			return fmt.Errorf("unknown locale %q", lang)
		}
		if l.state[lang] == nil {
			l.state[lang] = map[string]int{}
		}
	}
	l.loaded = true
	return nil
}
