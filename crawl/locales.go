package crawl

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
)

// ModeLocales is the manifest mode of the language backfill crawl.
const ModeLocales = "locales"

// BackfillLangs are the languages of the language backfill, in the order
// to fetch them. English is in the feed crawl.
var BackfillLangs = []string{
	"de", "fr", "es", "it", "pl", "zhhans", "zhhant", "ru", "pt", "th", "vi", "ko",
}

// LocalesEvery is the time between two plans of the language backfill: a
// new release can add translated cards. A plan checks about 20,000 images of
// each language.
const LocalesEvery = 7 * 24 * time.Hour

// notServedAfter is the count of decks in a row without a translated
// planned card of a set that stops the set in the language until the next
// plan. Master Vault translates only some sets in some languages.
const notServedAfter = 10

// probeWorkers is the number of image checks that run at one time. The
// images are on S3, not on the Master Vault API, so the pacer does not
// count them.
const probeWorkers = 32

// Locales is the language backfill. It gets each card object in each
// language that Master Vault has a translation of:
//
//  1. Plan: for each language, check the translated image of each English
//     card object of a cover deck that the store does not have translated
//     yet. The translated image URL is the English one with the language
//     in place of "en". The image exists exactly when Master Vault has the
//     card in the language. The check runs in the background and does not
//     use the Master Vault client.
//  2. Step: fetch the cover deck with the most planned cards in the
//     language, until no cover deck has a planned card. One language is
//     complete before the next one starts. A set stops in a language when
//     Master Vault sends no translated planned card of the set for
//     notServedAfter decks in a row. The other sets of the language go on.
//
// The store is the state: a restart plans again and continues. A plan runs
// again LocalesEvery after the last one ends.
type Locales struct {
	Crawl *raw.Crawl
	Store *raw.Store
	// Decks are the card object IDs of each cover deck, each ID once.
	Decks map[string][]string
	// Langs are the languages, in the order to fetch them.
	Langs []string
	// Exists reports whether an image URL exists. Nil sends a HEAD request.
	Exists func(ctx context.Context, url string) (bool, error)
	// Now returns the time. Nil uses time.Now.
	Now func() time.Time

	mu       sync.Mutex
	plans    map[string]map[string]bool
	planning bool
	planned  time.Time
	fetched  map[string]int
	// sets is the set (expansion) of each English card object, by ID.
	sets map[string]int
	// misses is, for each language and set, the count of decks in a row
	// that sent no translated planned card of the set. A plan clears it.
	misses map[string]map[int]int
}

// Plan checks the translated images of each language and keeps the cards
// to fetch. Step runs it in the background. The tests run it directly.
func (l *Locales) Plan(ctx context.Context, log *slog.Logger) error {
	start := l.now()
	l.mu.Lock()
	if l.plans == nil {
		l.plans = map[string]map[string]bool{}
	}
	l.misses = nil
	l.mu.Unlock()
	en, sets, err := cardImages(l.Store, "en")
	if err != nil {
		return err
	}
	l.mu.Lock()
	l.sets = sets
	l.mu.Unlock()
	// Only a card of a cover deck can be fetched.
	cover := map[string]bool{}
	for _, cards := range l.Decks {
		for _, c := range cards {
			cover[c] = true
		}
	}
	maps.DeleteFunc(en, func(id, _ string) bool { return !cover[id] })
	for _, lang := range l.Langs {
		img, ok := imageLang(lang)
		if !ok {
			return fmt.Errorf("unknown locale %q", lang)
		}
		have, err := translated(l.Store, lang, img)
		if err != nil {
			return err
		}
		want, err := l.probe(ctx, en, have, img)
		if err != nil {
			return err
		}
		l.mu.Lock()
		l.plans[lang] = want
		l.mu.Unlock()
		log.Info("locale plan", "locale", lang, "translated", len(have), "missing", len(want))
	}
	l.mu.Lock()
	l.planned = start
	l.planning = false
	l.mu.Unlock()
	return nil
}

// probe returns the card IDs of en without a translation in have whose
// translated image exists.
func (l *Locales) probe(
	ctx context.Context,
	en map[string]string,
	have map[string]bool,
	img string,
) (map[string]bool, error) {
	exists := l.Exists
	if exists == nil {
		exists = headExists
	}
	type job struct{ id, url string }
	jobs := make(chan job)
	var mu sync.Mutex
	want := map[string]bool{}
	var wg sync.WaitGroup
	for range probeWorkers {
		wg.Go(func() {
			for j := range jobs {
				ok, err := exists(ctx, j.url)
				if err == nil && ok {
					mu.Lock()
					want[j.id] = true
					mu.Unlock()
				}
			}
		})
	}
	for id, u := range en {
		if have[id] {
			continue
		}
		t, ok := translateImage(u, img)
		if !ok {
			continue
		}
		select {
		case jobs <- job{id, t}:
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return nil, ctx.Err()
		}
	}
	close(jobs)
	wg.Wait()
	return want, nil
}

// Step fetches the next cover deck. It reports false when it has no deck
// to fetch now: the plan runs, or each language is done.
func (l *Locales) Step(ctx context.Context, log *slog.Logger, client *mv.Client) (bool, error) {
	if l.startPlan(ctx, log) {
		return false, nil
	}
	l.mu.Lock()
	lang, deck, n := l.next()
	l.mu.Unlock()
	if deck == "" {
		return false, nil
	}
	p, err := fetchDeck(ctx, log, client, l.Crawl, deck, lang)
	if err != nil {
		return false, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	img, _ := imageLang(lang)
	// sets holds the set of each planned card of the deck. A set is true
	// when Master Vault sent a translated planned card of the set.
	sets := map[int]bool{}
	for _, id := range l.Decks[deck] {
		if l.plans[lang][id] {
			sets[l.sets[id]] = false
		}
	}
	got := 0
	if p != nil {
		for _, o := range p.Linked["cards"] {
			if l.plans[lang][o.ID] && isTranslated(o.Raw, img) {
				got++
				sets[l.sets[o.ID]] = true
			}
		}
	}
	for _, id := range l.Decks[deck] {
		delete(l.plans[lang], id)
	}
	if p != nil {
		l.count(log, lang, deck, sets)
	}
	if l.fetched == nil {
		// The count of fetched decks of each language, for the log. An
		// older state of another shape starts at 0.
		l.fetched = map[string]int{}
		_ = l.Crawl.State(&l.fetched)
	}
	l.fetched[lang]++
	if err := l.Crawl.Checkpoint(l.fetched); err != nil {
		return false, err
	}
	log.Info("locale deck", "locale", lang, "deck", deck, "planned", n, "got", got,
		"left", len(l.plans[lang]))
	return true, nil
}

// count adds a miss to each set of the deck that Master Vault sent no
// translated planned card of. A card can have a translated image and no
// translated text, so one deck does not stop a set. A set with a
// translated card starts again at 0. A set with notServedAfter misses in a
// row stops in the language until the next plan. The other sets go on.
// The language ends when it has no planned card.
func (l *Locales) count(log *slog.Logger, lang, deck string, sets map[int]bool) {
	if l.misses == nil {
		l.misses = map[string]map[int]int{}
	}
	misses := l.misses[lang]
	if misses == nil {
		misses = map[int]int{}
		l.misses[lang] = misses
	}
	for set, hit := range sets {
		if hit {
			misses[set] = 0
			continue
		}
		misses[set]++
		if misses[set] < notServedAfter {
			continue
		}
		delete(misses, set)
		maps.DeleteFunc(l.plans[lang], func(id string, _ bool) bool {
			return l.sets[id] == set
		})
		log.Warn("locale set not served", "locale", lang, "expansion", set, "deck", deck,
			"left", len(l.plans[lang]))
	}
}

// startPlan starts a plan in the background if none ran or the last one is
// LocalesEvery old. It reports true while a plan runs.
func (l *Locales) startPlan(ctx context.Context, log *slog.Logger) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.planning {
		return !l.ready()
	}
	if l.plans != nil && l.now().Sub(l.planned) < LocalesEvery {
		return false
	}
	l.plans = map[string]map[string]bool{}
	l.planning = true
	go func() {
		if err := l.Plan(ctx, log); err != nil {
			log.Error("locale plan", "err", err)
			l.mu.Lock()
			l.planning = false
			// Plan again in an hour.
			l.planned = l.now().Add(time.Hour - LocalesEvery)
			l.mu.Unlock()
		}
	}()
	return true
}

// ready reports whether the plan of the first language with work is done,
// so Step can fetch while the plan of the next language runs.
func (l *Locales) ready() bool {
	for _, lang := range l.Langs {
		want, ok := l.plans[lang]
		if !ok {
			return false
		}
		if len(want) > 0 {
			return true
		}
	}
	return true
}

// next returns the first language with a planned card in a cover deck, the
// cover deck with the most planned cards, and its count. It returns no deck
// when a plan of a language before it is not done.
func (l *Locales) next() (string, string, int) {
	for _, lang := range l.Langs {
		want, ok := l.plans[lang]
		if !ok {
			return "", "", 0
		}
		best, n := "", 0
		for id, cards := range l.Decks {
			k := 0
			for _, c := range cards {
				if want[c] {
					k++
				}
			}
			if k > n || k == n && k > 0 && id < best {
				best, n = id, k
			}
		}
		if n > 0 {
			return lang, best, n
		}
		if len(want) > 0 {
			// No cover deck has the rest. The next plan checks them again.
			clear(want)
		}
	}
	return "", "", 0
}

func (l *Locales) now() time.Time {
	if l.Now == nil {
		return time.Now()
	}
	return l.Now()
}

// cardImages returns the image URL and the set (expansion) of each card
// object of a language in the store, by object ID.
func cardImages(store *raw.Store, lang string) (map[string]string, map[string]int, error) {
	images := map[string]string{}
	sets := map[string]int{}
	err := store.EachLinked("cards", lang, func(v raw.LinkedVersion) error {
		var c struct {
			Image     string `json:"front_image"`
			Expansion int    `json:"expansion"`
		}
		if json.Unmarshal(v.Raw, &c) == nil && c.Image != "" {
			images[v.ID] = c.Image
			sets[v.ID] = c.Expansion
		}
		return nil
	})
	return images, sets, err
}

// translated returns the IDs of the card objects of a language in the
// store with a translated image. Master Vault sends the English object
// for a card that it has no translation of.
func translated(store *raw.Store, lang, img string) (map[string]bool, error) {
	out := map[string]bool{}
	err := store.EachLinked("cards", lang, func(v raw.LinkedVersion) error {
		if isTranslated(v.Raw, img) {
			out[v.ID] = true
		}
		return nil
	})
	return out, err
}

// isTranslated reports whether a card object has its image in a language.
func isTranslated(obj []byte, img string) bool {
	var c struct {
		Image string `json:"front_image"`
	}
	return json.Unmarshal(obj, &c) == nil && strings.Contains(c.Image, "/"+img+"/")
}

// imageLang returns the language of a Master Vault language code in an image
// URL: "zhhans" is "zh-hans".
func imageLang(code string) (string, bool) {
	api, ok := mv.Locales[code]
	switch {
	case !ok:
		return "", false
	case strings.HasPrefix(code, "zh"):
		return api, true
	}
	return code, true
}

// translateImage returns the image URL of an English card image in another
// language: ".../card_front/en/341_001_X_en.png" becomes
// ".../card_front/de/341_001_X_de.png".
func translateImage(u, img string) (string, bool) {
	dir, file, ok := strings.Cut(u, "/en/")
	if !ok {
		return "", false
	}
	base, ext, ok := strings.Cut(file, "_en.")
	if !ok {
		return "", false
	}
	return dir + "/" + img + "/" + base + "_" + img + "." + ext, true
}

// probeClient sends the image checks.
var probeClient = &http.Client{Timeout: 30 * time.Second}

// headExists reports whether a URL answers a HEAD request with 200. S3
// answers 403 for a missing object. It tries a network error or another
// status 3 times.
func headExists(ctx context.Context, url string) (bool, error) {
	var last error
	for range 3 {
		req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
		if err != nil {
			return false, err
		}
		resp, err := probeClient.Do(req)
		if err != nil {
			last = err
			continue
		}
		_ = resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusOK:
			return true, nil
		case http.StatusForbidden, http.StatusNotFound:
			return false, nil
		}
		last = fmt.Errorf("HEAD %s: %s", url, resp.Status)
	}
	return false, last
}

// fetchDeck fetches one deck in one language, stores the deck and its
// linked objects, and returns the response. A deck that Master Vault no
// longer has is logged and skipped: the page is nil.
func fetchDeck(
	ctx context.Context,
	log *slog.Logger,
	client *mv.Client,
	c *raw.Crawl,
	id, locale string,
) (*mv.Page, error) {
	p, err := client.Deck(ctx, id, locale)
	switch {
	case errors.Is(err, mv.ErrNotFound):
		log.Warn("deck not found", "deck", id, "locale", locale)
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("deck %s (%s): %w", id, locale, err)
	}
	if err := c.WriteDecks(locale, "deck", p.Decks); err != nil {
		return nil, err
	}
	if _, err := c.PutLinked(locale, p.Linked); err != nil {
		return nil, err
	}
	return p, nil
}
