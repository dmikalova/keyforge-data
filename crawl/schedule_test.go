package crawl

import (
	"context"
	"io"
	"log/slog"
	"maps"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
)

// TestSchedulerOrder checks the order of the jobs: the queue before each
// step, the tail first, then the languages one at a time, and nothing more
// until the next tail.
func TestSchedulerOrder(t *testing.T) {
	f := &fakeMV{decks: [][]string{{"c1", "c2"}, {"c3"}, {"c1", "c4"}}}
	srv := httptest.NewServer(f)
	defer srv.Close()

	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	decks, err := store.OpenCrawl("decks", ModeDecks)
	if err != nil {
		t.Fatal(err)
	}
	locs, err := store.OpenCrawl("locales", ModeLocales)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	queued := 0
	s := &Scheduler{
		Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		Client:    testClient(srv.URL),
		Crawl:     decks,
		Known:     map[string]bool{},
		TailEvery: 10 * time.Minute,
		Queue:     func(context.Context) error { queued++; return nil },
		Locales: &Locales{
			Crawl: locs, Store: store, Langs: []string{"de", "fr"},
			Decks:  map[string][]string{"deck-0": {"c1", "c2"}, "deck-2": {"c1", "c4"}},
			Exists: func(context.Context, string) (bool, error) { return true, nil },
			Now:    func() time.Time { return now },
		},
		Now: func() time.Time { return now },
	}
	ctx := context.Background()
	putCards(t, store, "en", "en", "c1", "c2", "c4")
	if err := s.Locales.Plan(ctx, s.Log); err != nil {
		t.Fatal(err)
	}

	if err := s.Between(ctx); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"/api/decks/?links=cards&ordering=-date&page=1&page_size=10 en-us",
		"/api/decks/deck-0/?links=cards de-de",
		"/api/decks/deck-2/?links=cards de-de",
		"/api/decks/deck-0/?links=cards fr-fr",
		"/api/decks/deck-2/?links=cards fr-fr",
	}
	if !slices.Equal(f.requests, want) {
		t.Errorf("requests =\n%s\nwant\n%s",
			strings.Join(f.requests, "\n"), strings.Join(want, "\n"))
	}
	if len(s.Known) != 3 {
		t.Errorf("known = %d, want the 3 tailed decks", len(s.Known))
	}
	if queued < len(want) {
		t.Errorf("queue ran %d times, want at least one time for each step", queued)
	}

	// No tail is due and the languages are done: no request.
	f.requests = nil
	if err := s.Between(ctx); err != nil {
		t.Fatal(err)
	}
	if len(f.requests) != 0 {
		t.Errorf("requests = %q, want none", f.requests)
	}

	// The next tail reads one page and finds no new deck.
	now = now.Add(10 * time.Minute)
	if err := s.Between(ctx); err != nil {
		t.Fatal(err)
	}
	if len(f.requests) != 1 || !strings.Contains(f.requests[0], "ordering=-date&page=1") {
		t.Errorf("requests = %q, want one tail page", f.requests)
	}
}

// TestTailStopsAtTheCap checks that a tail round with no known deck reads
// at most tailMaxPages pages.
func TestTailStopsAtTheCap(t *testing.T) {
	f := &fakeMV{}
	for range (tailMaxPages + 5) * 10 {
		f.decks = append(f.decks, []string{"c1"})
	}
	srv := httptest.NewServer(f)
	defer srv.Close()

	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("decks", ModeDecks)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tailRound(
		context.Background(), testClient(srv.URL), c, KnownMap{}, DecksConfig{},
	); err != nil {
		t.Fatal(err)
	}
	if len(f.requests) != tailMaxPages {
		t.Errorf("pages = %d, want %d", len(f.requests), tailMaxPages)
	}
}

// putCards stores card objects of a language with their image in imgLang.
func putCards(t *testing.T, store *raw.Store, lang, imgLang string, ids ...string) {
	t.Helper()
	var objs []mv.Object
	for _, id := range ids {
		n, _ := strconv.Atoi(strings.TrimPrefix(id, "c"))
		objs = append(objs, mv.Object{ID: id, Raw: []byte(card(id, n, imgLang))})
	}
	if _, err := store.PutLinked(lang, map[string][]mv.Object{"cards": objs}); err != nil {
		t.Fatal(err)
	}
}

// TestLocalesPlan checks the plan: a card with a translated image that the
// store does not have translated is planned, and the fewest cover decks
// that have the planned cards are fetched.
func TestLocalesPlan(t *testing.T) {
	f := &fakeMV{decks: [][]string{{"c1", "c2"}, {"c3"}, {"c1", "c4"}}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("locales", ModeLocales)
	if err != nil {
		t.Fatal(err)
	}
	putCards(t, store, "en", "en", "c1", "c2", "c3", "c4")
	// German has c1 translated, and c2 only as the English object.
	putCards(t, store, "de", "de", "c1")
	putCards(t, store, "de", "en", "c2")
	var probed []string
	var mu sync.Mutex
	l := &Locales{
		Crawl: c, Store: store, Langs: []string{"de"},
		Decks: map[string][]string{
			"deck-0": {"c1", "c2"}, "deck-1": {"c3"}, "deck-2": {"c1", "c4"},
		},
		// c3 has no German image.
		Exists: func(_ context.Context, u string) (bool, error) {
			mu.Lock()
			probed = append(probed, u)
			mu.Unlock()
			return !strings.Contains(u, "_c3_"), nil
		},
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()
	if err := l.Plan(ctx, log); err != nil {
		t.Fatal(err)
	}
	slices.Sort(probed)
	want := []string{
		"https://img.test/card_front/de/341_002_c2_de.png",
		"https://img.test/card_front/de/341_003_c3_de.png",
		"https://img.test/card_front/de/341_004_c4_de.png",
	}
	if !slices.Equal(probed, want) {
		t.Errorf("probed = %q, want %q", probed, want)
	}
	client := testClient(srv.URL)
	for {
		more, err := l.Step(ctx, log, client)
		if err != nil {
			t.Fatal(err)
		}
		if !more {
			break
		}
	}
	if want := []string{
		"/api/decks/deck-0/?links=cards de-de",
		"/api/decks/deck-2/?links=cards de-de",
	}; !slices.Equal(f.requests, want) {
		t.Errorf("requests = %q, want %q", f.requests, want)
	}
	have, err := translated(store, "de", "de")
	if err != nil {
		t.Fatal(err)
	}
	if len(have) != 3 || !have["c2"] || !have["c4"] {
		t.Errorf("translated = %v, want c1, c2 and c4", have)
	}
}

// putSetCards stores English card objects of a set (expansion).
func putSetCards(t *testing.T, store *raw.Store, set int, ids ...string) {
	t.Helper()
	var objs []mv.Object
	for _, id := range ids {
		n, _ := strconv.Atoi(strings.TrimPrefix(id, "c"))
		obj := strings.Replace(card(id, n, "en"), `"expansion":341`,
			`"expansion":`+strconv.Itoa(set), 1)
		objs = append(objs, mv.Object{ID: id, Raw: []byte(obj)})
	}
	if _, err := store.PutLinked("en", map[string][]mv.Object{"cards": objs}); err != nil {
		t.Fatal(err)
	}
}

// stepAll runs Step until it has no deck to fetch.
func stepAll(t *testing.T, l *Locales, client *mv.Client) {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()
	if err := l.Plan(ctx, log); err != nil {
		t.Fatal(err)
	}
	for {
		more, err := l.Step(ctx, log, client)
		if err != nil {
			t.Fatal(err)
		}
		if !more {
			return
		}
	}
}

// TestLocalesSetNotServed checks that a set stops in a language when
// Master Vault sends no translated planned card of the set for
// notServedAfter decks in a row, and that the other sets of the language
// go on.
func TestLocalesSetNotServed(t *testing.T) {
	// Decks 0 to 11 have a card of set 341 and a card of set 479. Decks 12
	// to 14 have only a card of set 479. Set 479 has no translation.
	f := &fakeMV{englishCards: map[string]bool{}}
	decks := map[string][]string{}
	var served, notServed []string
	for i := range 15 {
		b := "c" + strconv.Itoa(101+i)
		cards := []string{b}
		if i < 12 {
			a := "c" + strconv.Itoa(1+i)
			cards = []string{a, b}
			served = append(served, a)
		}
		notServed = append(notServed, b)
		f.englishCards[b] = true
		f.decks = append(f.decks, cards)
		decks["deck-"+strconv.Itoa(i)] = cards
	}
	srv := httptest.NewServer(f)
	defer srv.Close()
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("locales", ModeLocales)
	if err != nil {
		t.Fatal(err)
	}
	putCards(t, store, "en", "en", served...)
	putSetCards(t, store, 479, notServed...)
	l := &Locales{
		Crawl: c, Store: store, Langs: []string{"ko"},
		Decks:  decks,
		Exists: func(context.Context, string) (bool, error) { return true, nil },
	}
	stepAll(t, l, testClient(srv.URL))

	// Set 479 stops after notServedAfter decks. Set 341 goes on, so each
	// deck with a card of set 341 is fetched, and no deck with only set 479.
	var want []string
	for i := range 12 {
		want = append(want, "/api/decks/deck-"+strconv.Itoa(i)+"/?links=cards ko-ko")
	}
	got := slices.Sorted(slices.Values(f.requests))
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("requests = %q, want %q", got, want)
	}
	have, err := translated(store, "ko", "ko")
	if err != nil {
		t.Fatal(err)
	}
	if len(have) != len(served) {
		t.Errorf("translated = %v, want the %d cards of set 341", have, len(served))
	}
}

// TestLocalesSetMissReset checks that a translated planned card of a set
// sets the count of misses of the set to 0.
func TestLocalesSetMissReset(t *testing.T) {
	f := &fakeMV{englishCards: map[string]bool{}}
	decks := map[string][]string{}
	for i := range 20 {
		id := "c" + strconv.Itoa(i+1)
		f.decks = append(f.decks, []string{id})
		decks["deck-"+strconv.Itoa(i)] = []string{id}
		f.englishCards[id] = true
	}
	// Step fetches the decks in the order of their IDs. The fifth deck has
	// a translated card, after 4 misses.
	order := slices.Sorted(maps.Keys(decks))
	delete(f.englishCards, decks[order[4]][0])
	srv := httptest.NewServer(f)
	defer srv.Close()
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("locales", ModeLocales)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, cards := range f.decks {
		all = append(all, cards...)
	}
	putCards(t, store, "en", "en", all...)
	l := &Locales{
		Crawl: c, Store: store, Langs: []string{"ko"},
		Decks:  decks,
		Exists: func(context.Context, string) (bool, error) { return true, nil },
	}
	stepAll(t, l, testClient(srv.URL))

	// 4 misses, 1 hit, then notServedAfter misses stop the set.
	var want []string
	for _, id := range order[:5+notServedAfter] {
		want = append(want, "/api/decks/"+id+"/?links=cards ko-ko")
	}
	if !slices.Equal(f.requests, want) {
		t.Errorf("requests = %q, want %q", f.requests, want)
	}
}

// TestLocalesNotServed checks that a language with one set stops when
// Master Vault sends no planned card in it for notServedAfter decks in a
// row, and that another language goes on.
func TestLocalesNotServed(t *testing.T) {
	const n = notServedAfter + 2
	f := &fakeMV{english: map[string]bool{"ko-ko": true}}
	var ids []string
	decks := map[string][]string{}
	for i := range n {
		id := "c" + strconv.Itoa(i+1)
		ids = append(ids, id)
		f.decks = append(f.decks, []string{id})
		decks["deck-"+strconv.Itoa(i)] = []string{id}
	}
	srv := httptest.NewServer(f)
	defer srv.Close()
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("locales", ModeLocales)
	if err != nil {
		t.Fatal(err)
	}
	putCards(t, store, "en", "en", ids...)
	l := &Locales{
		Crawl: c, Store: store, Langs: []string{"ko", "de"},
		Decks:  decks,
		Exists: func(context.Context, string) (bool, error) { return true, nil },
	}
	stepAll(t, l, testClient(srv.URL))

	// Step fetches the decks in the order of their IDs.
	order := slices.Sorted(maps.Keys(decks))
	var want []string
	for _, id := range order[:notServedAfter] {
		want = append(want, "/api/decks/"+id+"/?links=cards ko-ko")
	}
	for _, id := range order {
		want = append(want, "/api/decks/"+id+"/?links=cards de-de")
	}
	if !slices.Equal(f.requests, want) {
		t.Errorf("requests = %q, want %q", f.requests, want)
	}
}

// TestTranslateImage checks the image URL of a card in another language.
func TestTranslateImage(t *testing.T) {
	en := "https://mastervault-storage-prod.s3.amazonaws.com/media/card_front/en/341_001_7C854VPW72RH_en.png"
	got, ok := translateImage(en, "zh-hans")
	want := "https://mastervault-storage-prod.s3.amazonaws.com/media/card_front/zh-hans/341_001_7C854VPW72RH_zh-hans.png"
	if !ok || got != want {
		t.Errorf("got %q %v, want %q", got, ok, want)
	}
	if _, ok := translateImage("https://x.test/card.png", "de"); ok {
		t.Error("an image without a language: want not ok")
	}
	for code, want := range map[string]string{"de": "de", "zhhans": "zh-hans", "ko": "ko"} {
		if got, ok := imageLang(code); !ok || got != want {
			t.Errorf("imageLang(%q) = %q %v, want %q", code, got, ok, want)
		}
	}
}

// TestTailFromResumes checks that TailFrom returns the page to go on from
// when it stops at the page limit, and 0 when it reaches a page without a
// new deck.
func TestTailFromResumes(t *testing.T) {
	f := &fakeMV{}
	for range 35 {
		f.decks = append(f.decks, []string{"c1"})
	}
	srv := httptest.NewServer(f)
	defer srv.Close()
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("live", "live")
	if err != nil {
		t.Fatal(err)
	}
	known := KnownMap{}
	client := testClient(srv.URL)
	fresh := 0
	count := func(_ context.Context, decks []mv.Deck) error {
		fresh += len(decks)
		return nil
	}
	added, next, err := TailFrom(
		context.Background(),
		client,
		c,
		known,
		DecksConfig{Fresh: count},
		1,
		2,
	)
	if err != nil || added != 20 || next != 3 || fresh != 20 {
		t.Fatalf("first: added %d next %d fresh %d err %v, want 20, 3, 20", added, next, fresh, err)
	}
	added, next, err = TailFrom(context.Background(), client, c, known, DecksConfig{}, next, 10)
	if err != nil || added != 15 || next != 0 {
		t.Errorf(
			"second: added %d next %d err %v, want 15, 0 at the end of the feed",
			added,
			next,
			err,
		)
	}
}

// TestTailFromPlacesKnownDeck checks that a known deck without a feed place
// gets one place row and no second record, and that the tail reads on past
// a page that gives only places.
func TestTailFromPlacesKnownDeck(t *testing.T) {
	f := &fakeMV{}
	for range 15 {
		f.decks = append(f.decks, []string{"c1"})
	}
	srv := httptest.NewServer(f)
	defer srv.Close()
	client := testClient(srv.URL)
	first, err := client.Feed(context.Background(), mv.FeedQuery{Page: 1, Ordering: "-date"})
	if err != nil {
		t.Fatal(err)
	}
	known := KnownMap{}
	for _, d := range first.Decks {
		known.Add(d.ID)
	}
	want := first.Decks[3].ID
	unplaced := map[string]bool{want: true}
	cfg := DecksConfig{TakeUnplaced: func(id string) bool {
		ok := unplaced[id]
		delete(unplaced, id)
		return ok
	}}
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("live", "live")
	if err != nil {
		t.Fatal(err)
	}
	for run, wantAdded := range []int{5, 0} {
		added, _, err := TailFrom(context.Background(), client, c, known, cfg, 1, 5)
		if err != nil || added != wantAdded {
			t.Fatalf("run %d: added %d err %v, want %d", run, added, err, wantAdded)
		}
	}
	var rows []FeedOrder
	for r, err := range ReadFeedOrder(filepath.Join(c.Dir(), FeedOrderFile)) {
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, r)
	}
	if len(rows) != 1 || rows[0].Deck != want || rows[0].Feed.Page != 1 ||
		rows[0].Feed.Index != 3 || rows[0].Feed.Ordering != "-date" {
		t.Errorf("place rows = %+v, want one row of %s at page 1 index 3", rows, want)
	}
	if c.Manifest.Decks != 5 {
		t.Errorf("records = %d, want only the 5 new decks", c.Manifest.Decks)
	}
}

// TestLocalesImageOnly checks that a card with a translated image and no
// translated text gets an image-only object: the cards of fetched decks,
// and the cards of the set after the set stops.
func TestLocalesImageOnly(t *testing.T) {
	const n = notServedAfter + 3
	f := &fakeMV{english: map[string]bool{"ru-ru": true}}
	var ids []string
	decks := map[string][]string{}
	for i := range n {
		id := "c" + strconv.Itoa(i+1)
		ids = append(ids, id)
		f.decks = append(f.decks, []string{id})
		decks["deck-"+strconv.Itoa(i)] = []string{id}
	}
	srv := httptest.NewServer(f)
	defer srv.Close()
	store, err := raw.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.OpenCrawl("locales", ModeLocales)
	if err != nil {
		t.Fatal(err)
	}
	putCards(t, store, "en", "en", ids...)
	l := &Locales{
		Crawl: c, Store: store, Langs: []string{"ru"},
		Decks:  decks,
		Exists: func(context.Context, string) (bool, error) { return true, nil },
	}
	stepAll(t, l, testClient(srv.URL))

	if len(f.requests) != notServedAfter {
		t.Errorf("requests = %d, want %d", len(f.requests), notServedAfter)
	}
	got := map[string]bool{}
	err = store.EachLinked("cards", "ru", func(v raw.LinkedVersion) error {
		if isImageOnly(v.Raw) && isTranslated(v.Raw, "ru") {
			got[v.ID] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != n {
		t.Errorf("image-only cards = %d, want %d", len(got), n)
	}
	have, err := translated(store, "ru", "ru")
	if err != nil {
		t.Fatal(err)
	}
	if len(have) != 0 {
		t.Errorf("translated = %v, want none: an image-only card is planned again", have)
	}
}
