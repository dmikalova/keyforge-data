package deckdb

import (
	"context"
	"encoding/json/jsontext"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/deckindex"
)

// memSegments is a segment store in memory.
type memSegments struct {
	mu      sync.Mutex
	objects map[string][]byte
	created map[string]time.Time
	gets    int
}

func newMemSegments() *memSegments {
	return &memSegments{objects: map[string][]byte{}, created: map[string]time.Time{}}
}

func (m *memSegments) Put(_ context.Context, name string, b []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects[name], m.created[name] = b, time.Now()
	return nil
}

func (m *memSegments) Get(_ context.Context, name string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.gets++
	b, ok := m.objects[name]
	if !ok {
		return nil, ErrNoSegment
	}
	return b, nil
}

func (m *memSegments) Delete(_ context.Context, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objects, name)
	delete(m.created, name)
	return nil
}

func (m *memSegments) List(context.Context) ([]SegmentInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []SegmentInfo
	for name := range m.objects {
		out = append(out, SegmentInfo{Name: name, Created: m.created[name]})
	}
	return out, nil
}

func (m *memSegments) names() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	for name := range m.objects {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

const (
	deckA = "00000000-0000-4000-8000-00000000000a"
	deckB = "00000000-0000-4000-8000-00000000000b"
	deckC = "00000000-0000-4000-8000-00000000000c"
)

func testRows() []deckindex.DeltaRow {
	fetched := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	return []deckindex.DeltaRow{
		{
			Deck: deckindex.Deck{
				ID:      deckA,
				Name:    "Deck A",
				Houses:  []string{"Brobnar"},
				Fetched: fetched,
			},
			Accolades: []deckindex.Accolade{
				{ID: "acc", Name: "Winner", Image: "https://example.com/a.png"},
			},
			Cards: []jsontext.Value{jsontext.Value(`{"id":"card-1","card_title":"Anger"}`)},
		},
		{Deck: deckindex.Deck{ID: deckB, Name: "Deck B", Fetched: fetched}},
	}
}

// TestSegmentRoundTrip checks that a segment gives back the decks, the
// accolades and the card objects of its rows, in their order.
func TestSegmentRoundTrip(t *testing.T) {
	rows := testRows()
	b, err := encodeSegment(rows)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeSegment(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Deck.ID != deckA || got[1].Deck.Name != "Deck B" {
		t.Fatalf("decks = %+v", got)
	}
	if !got[0].Deck.Fetched.Equal(rows[0].Deck.Fetched) {
		t.Errorf("fetched = %s", got[0].Deck.Fetched)
	}
	if len(got[0].Accolades) != 1 || got[0].Accolades[0] != rows[0].Accolades[0] {
		t.Errorf("accolades = %+v", got[0].Accolades)
	}
	if len(got[0].Cards) != 1 || string(got[0].Cards[0]) != string(rows[0].Cards[0]) {
		t.Errorf("cards = %s", got[0].Cards)
	}
	if _, err := decodeSegment([]byte("not zstd")); err == nil {
		t.Error("a bad segment decoded")
	}
}

// TestDeltaRow checks the row of a segment reference, of a row that holds
// its deck, and of a row whose segment is gone.
func TestDeltaRow(t *testing.T) {
	segment, err := decodeSegment(must(encodeSegment(testRows())))
	if err != nil {
		t.Fatal(err)
	}
	row, err := deltaRow(deltaRef{seq: 7, segment: "s", idx: 1}, segment)
	if err != nil || row.Seq != 7 || row.Deck.ID != deckB {
		t.Errorf("segment row = %+v, %v", row, err)
	}
	for _, ref := range []deltaRef{
		{seq: 8, segment: "gone", idx: 0},
		{seq: 8, segment: "s", idx: 2},
		{seq: 8, segment: "s", idx: -1},
		{seq: 8},
	} {
		var rows []segmentRow
		if ref.segment == "s" {
			rows = segment
		}
		row, err := deltaRow(ref, rows)
		if err != nil || row.Seq != 8 || row.Deck.ID != "" {
			t.Errorf("%+v: row = %+v, %v, want only the sequence number", ref, row, err)
		}
	}
	row, err = deltaRow(deltaRef{
		seq: 9, deck: `{"id":"` + deckC + `","name":"Deck C"}`,
		acc: `[{"ID":"acc","Name":"Winner","Image":""}]`, cards: `[{"id":"card-2"}]`,
	}, nil)
	if err != nil || row.Deck.Name != "Deck C" || len(row.Accolades) != 1 || len(row.Cards) != 1 {
		t.Errorf("inline row = %+v, %v", row, err)
	}
	if _, err := deltaRow(deltaRef{seq: 10, deck: "{"}, nil); err == nil {
		t.Error("a bad inline deck made a row")
	}
}

// TestSegmentsAreKept checks that a reader downloads a segment one time, and
// that a segment that the store does not have is empty and no error.
func TestSegmentsAreKept(t *testing.T) {
	store := newMemSegments()
	if err := store.Put(
		t.Context(),
		"a"+segmentSuffix,
		must(encodeSegment(testRows())),
	); err != nil {
		t.Fatal(err)
	}
	db := &DB{}
	db.SetSegments(store)
	for range 3 {
		got, err := db.loadSegments(
			t.Context(),
			[]string{"a" + segmentSuffix, "gone" + segmentSuffix},
		)
		if err != nil {
			t.Fatal(err)
		}
		if len(got["a"+segmentSuffix]) != 2 || got["gone"+segmentSuffix] != nil {
			t.Fatalf("segments = %+v", got)
		}
	}
	// One read of the segment, and one of the missing segment in each turn.
	if store.gets != 4 {
		t.Errorf("store reads = %d, want 4", store.gets)
	}
}

func TestUnnamed(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	list := []SegmentInfo{
		{Name: "deleted"},
		{Name: "deleted-but-named"},
		{Name: "old", Created: now.Add(-orphanAge)},
		{Name: "old-but-named", Created: now.Add(-2 * orphanAge)},
		{Name: "young", Created: now.Add(-time.Hour)},
	}
	named := map[string]bool{"deleted-but-named": true, "old-but-named": true}
	if got := unnamed(list, named, now); !slices.Equal(got, []string{"deleted", "old"}) {
		t.Errorf("unnamed = %v", got)
	}
}

func TestWritesSegments(t *testing.T) {
	for env, want := range map[string]bool{
		"": false, SegmentsInline: false, DefaultSegmentsURL: true,
	} {
		if got := writesSegments(env); got != want {
			t.Errorf("writesSegments(%q) = %v, want %v", env, got, want)
		}
	}
}

func TestSegmentName(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 30, 5, 0, time.UTC)
	a, b := segmentName(now), segmentName(now)
	if a == b || a[:17] != "20261228T123005Z-" || a[len(a)-len(segmentSuffix):] != segmentSuffix {
		t.Errorf("names %q and %q", a, b)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// TestDeltaInDatabase checks the rows and the segments on a real database:
// a write, a read after a cursor, a row from before the segments, and the
// prune. It needs KFDATA_TEST_DATABASE_URL, a database that it can empty.
func TestDeltaInDatabase(t *testing.T) {
	url := os.Getenv("KFDATA_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("KFDATA_TEST_DATABASE_URL is not set")
	}
	ctx := t.Context()
	db, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.pool.Exec(ctx, `CREATE SCHEMA IF NOT EXISTS keyforge_data`); err != nil {
		t.Fatal(err)
	}
	// Two times: a start on tables that exist changes nothing.
	for range 2 {
		if err := db.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.pool.Exec(
		ctx,
		`TRUNCATE keyforge_data.deck_delta, keyforge_data.deck_delta_card RESTART IDENTITY`,
	); err != nil {
		t.Fatal(err)
	}
	store := newMemSegments()
	db.SetSegments(store)

	// A row from before the segments holds its deck.
	t.Setenv(SegmentsEnv, SegmentsInline)
	old := testRows()[:1]
	old[0].Deck.ID = deckC
	if err := db.PutDelta(ctx, old); err != nil {
		t.Fatal(err)
	}
	if len(store.names()) != 0 {
		t.Fatalf("an inline write made the segments %v", store.names())
	}
	t.Setenv(SegmentsEnv, DefaultSegmentsURL)
	if err := db.PutDelta(ctx, testRows()); err != nil {
		t.Fatal(err)
	}
	if len(store.names()) != 1 {
		t.Fatalf("segments = %v, want 1", store.names())
	}

	rows, err := db.DeltaAfter(ctx, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].Deck.ID != deckC || rows[1].Deck.ID != deckA ||
		rows[2].Deck.ID != deckB || rows[2].Seq != 3 {
		t.Fatalf("rows = %+v", rows)
	}
	if len(rows[0].Cards) != 1 || len(rows[1].Cards) != 1 || len(rows[1].Accolades) != 1 {
		t.Errorf("cards and accolades = %+v", rows)
	}
	if rows, err = db.DeltaAfter(
		ctx,
		2,
		10,
	); err != nil || len(rows) != 1 ||
		rows[0].Deck.ID != deckB {
		t.Fatalf("after 2: %+v, %v", rows, err)
	}
	if rows, err = db.DeltaAfter(ctx, 0, 2); err != nil || len(rows) != 2 {
		t.Fatalf("limit 2: %+v, %v", rows, err)
	}
	if seq, err := db.BuildCursor(ctx); err != nil || seq != 3 {
		t.Fatalf("build cursor = %d, %v", seq, err)
	}

	// A prune up to the first deck of the segment keeps the segment.
	if n, err := db.PruneDelta(ctx, 2, 0); err != nil || n != 2 {
		t.Fatalf("prune to 2: %d, %v", n, err)
	}
	if len(store.names()) != 1 {
		t.Fatalf("a segment with a row is gone: %v", store.names())
	}
	if rows, err = db.DeltaAfter(
		ctx,
		0,
		10,
	); err != nil || len(rows) != 1 ||
		rows[0].Deck.ID != deckB {
		t.Fatalf("after the prune: %+v, %v", rows, err)
	}
	// A young segment without rows stays: a write can be in progress.
	if err := store.Put(ctx, "young"+segmentSuffix, nil); err != nil {
		t.Fatal(err)
	}
	if n, err := db.PruneDelta(ctx, 3, 0); err != nil || n != 1 {
		t.Fatalf("prune to 3: %d, %v", n, err)
	}
	if got := store.names(); !slices.Equal(got, []string{"young" + segmentSuffix}) {
		t.Fatalf("segments after the prune = %v", got)
	}

	// A row whose segment is gone moves the cursor and has no deck.
	if err := db.PutDelta(ctx, testRows()); err != nil {
		t.Fatal(err)
	}
	for _, name := range store.names() {
		if err := store.Delete(ctx, name); err != nil {
			t.Fatal(err)
		}
	}
	fresh := &DB{pool: db.pool}
	fresh.SetSegments(store)
	if rows, err = fresh.DeltaAfter(ctx, 0, 10); err != nil || len(rows) != 2 ||
		rows[1].Seq != 5 || rows[1].Deck.ID != "" {
		t.Fatalf("rows of a lost segment: %+v, %v", rows, err)
	}
}
