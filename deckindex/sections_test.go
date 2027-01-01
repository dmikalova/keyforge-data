package deckindex

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/RoaringBitmap/roaring/v2"
)

// smallSections makes the sections small for one test, so each column has
// many sections.
func smallSections(t *testing.T) {
	t.Helper()
	old := sectionBytes
	sectionBytes = 64
	t.Cleanup(func() { sectionBytes = old })
}

// sameBuilt checks that two indexes have the same built parts.
func sameBuilt(t *testing.T, name string, got, want *Index) {
	t.Helper()
	n := len(want.s.DeckIDs)
	if len(got.s.DeckIDs) != n || got.words == nil && got.keys.Len() != n ||
		got.words != nil && got.words.n != n {
		t.Fatalf("%s: %d decks, want %d with a name", name, len(got.s.DeckIDs), n)
	}
	for d := range uint32(n) {
		if !bytes.Equal(got.foldedName(d), want.foldedName(d)) ||
			!got.keyIs(d, nameKey(nil, want.foldedName(d))) ||
			got.name(d) != want.name(d) {
			t.Fatalf("%s: deck %d name %q, want %q", name, d, got.name(d), want.name(d))
		}
	}
	sameCopies(t, name, got, want)
	if !got.twins.all.Equals(want.twins.all) || !slices.Equal(got.twinPairs(), want.twinPairs()) {
		t.Errorf("%s: the twins differ", name)
	}
	if !slices.Equal(got.byID.sorted, newDeckLookup(want.s.DeckIDs).sorted) {
		t.Errorf("%s: the deck lookup differs", name)
	}
	if !slices.EqualFunc(got.houseBM, want.houseBM, sameBitmap) {
		t.Errorf("%s: the house bitmaps differ", name)
	}
	if len(got.setBM) != len(want.setBM) {
		t.Errorf("%s: %d set bitmaps, want %d", name, len(got.setBM), len(want.setBM))
	}
	for k, bm := range want.setBM {
		if !bm.Equals(got.setBM[k]) {
			t.Errorf("%s: set %d bitmap differs", name, k)
		}
	}
	if !got.copySlots().Equals(want.copySlots()) || !got.all.Equals(want.all) {
		t.Errorf("%s: all slots or all decks differ", name)
	}
	if !slices.Equal(got.slotPrints(), want.slotPrints()) ||
		!slices.EqualFunc(got.printBitmaps(), want.printBitmaps(), sameBitmap) ||
		!got.s.Legacy.Equals(want.s.Legacy) {
		t.Errorf("%s: the slots differ", name)
	}
	for k, col := range want.s.stats {
		if !slices.Equal(got.s.stats[k].values(), col.values()) {
			t.Errorf("%s: stat %s differs", name, k)
		}
	}
}

// sameCopies checks that two indexes have the same copy sets.
func sameCopies(t *testing.T, name string, got, want *Index) {
	t.Helper()
	// Apply can leave an empty bitmap after the last Æmber level.
	g, w := got.copies, want.copies
	for a := range max(len(g.amber), len(w.amber)) {
		gb, wb := roaring.New(), roaring.New()
		if a < len(g.amber) {
			gb = g.amber[a]
		}
		if a < len(w.amber) {
			wb = w.amber[a]
		}
		if !gb.Equals(wb) {
			t.Errorf("%s: the copies with %d printed Æmber differ", name, a+1)
		}
	}
	if !g.outside.Equals(w.outside) || !g.wrong.Equals(w.wrong) {
		t.Errorf("%s: the copies outside their house differ", name)
	}
}

// reload writes an index in a format and loads it.
func reload(t *testing.T, x *Index, version int) *Index {
	t.Helper()
	var buf bytes.Buffer
	if err := x.writeSections(&buf, version); err != nil {
		t.Fatal(err)
	}
	y, err := Load(&buf)
	if err != nil {
		t.Fatalf("format %d: %v", version, err)
	}
	if (y.words != nil) != (version >= wordsFormat) {
		t.Fatalf("format %d: name words %v", version, y.words != nil)
	}
	return y
}

// nameFormats are a format with the name columns, and the format with the
// name words.
var nameFormats = []int{slotsFormat, wordsFormat}

// TestSectionsRoundTrip checks that format 4 keeps the built index in many
// small sections, and that the searches give the same decks.
func TestSectionsRoundTrip(t *testing.T) {
	smallSections(t)
	x := bonusOrderFixture(t)
	for _, version := range nameFormats {
		y := reload(t, x, version)
		sameBuilt(t, fmt.Sprintf("format %d", version), y, x)
		if y.Header() != x.Header() {
			t.Errorf("header %+v, want %+v", y.Header(), x.Header())
		}
		if len(y.s.BonusOrder) != len(x.s.BonusOrder) ||
			!slices.Equal(y.s.BonusOrders, x.s.BonusOrders) {
			t.Errorf("bonus orders %v, want %v", y.s.BonusOrder, x.s.BonusOrder)
		}
		for _, q := range []string{
			``, `card(n:troll)`, `card(bonus:capture)`, `set:cota`, `h:brobnar`, `sort:name`,
			`-card(n:troll)`, `is:mverror`,
		} {
			if got, want := ids(t, y, q), ids(t, x, q); !slices.Equal(got, want) {
				t.Errorf("format %d: Search(%q) = %v, want %v", version, q, got, want)
			}
		}
	}
}

// TestSectionsAfterDelta checks a snapshot of an index with new decks and
// new names: the lookup, the names, and the bitmaps are as after a build.
func TestSectionsAfterDelta(t *testing.T) {
	smallSections(t)
	decks := nameDecks(500)
	x := buildDecks(t, decks)
	later := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	rows := []DeltaRow{
		{Seq: 2, Deck: Deck{ID: decks[3].ID, Name: "Renamed", Expansion: 341, Fetched: later}},
	}
	for i := range 20 {
		rows = append(rows, DeltaRow{Seq: int64(3 + i), Deck: Deck{
			ID:        fmt.Sprintf("eeeeeeee-0000-0000-0000-%012d", i),
			Name:      fmt.Sprintf("Late %d", i),
			Expansion: 341,
			Houses:    []string{"Brobnar", "Dis", "Logos"},
			Cards:     []string{mvPit},
			Fetched:   later,
		}})
	}
	x.Apply(rows)
	ref := buildDecks(t, decks)
	ref.Apply(rows)
	ref.byName = nameOrder{}
	for _, version := range nameFormats {
		name := fmt.Sprintf("format %d after a delta", version)
		y := reload(t, x, version)
		sameBuilt(t, name, y, x)
		if !y.byName.unranked.IsEmpty() {
			t.Errorf("%s: unranked decks = %v", name, y.byName.unranked.ToArray())
		}
		sameNamePages(t, name, y, ref)
		late := mustID(t, "eeeeeeee-0000-0000-0000-000000000007")
		if _, ok := y.byID.find(y.s.DeckIDs, late); !ok {
			t.Errorf("%s: a new deck is not in the lookup", name)
		}
	}
}

// TestSectionsFormat3 checks that a snapshot of format 3 with the name
// ranks loads with the ranks, and makes the other built parts.
func TestSectionsFormat3(t *testing.T) {
	x := buildDecks(t, nameDecks(300))
	s := *flatSnapshot(x)
	s.NameRank = x.writeRanks(x.folded)
	var buf bytes.Buffer
	if err := writeStream(&buf, &s); err != nil {
		t.Fatal(err)
	}
	y, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if !y.byName.ok() {
		t.Error("format 3 lost the name ranks")
	}
	sameBuilt(t, "format 3", y, x)
}

// TestSectionsBad checks that a cut or changed snapshot of format 4 gives
// an error and no index.
func TestSectionsBad(t *testing.T) {
	smallSections(t)
	x := fixture(t)
	for _, version := range nameFormats {
		var buf bytes.Buffer
		if err := x.writeSections(&buf, version); err != nil {
			t.Fatal(err)
		}
		b := buf.Bytes()
		for _, n := range []int{len(sectionMagic) + 3, len(b) / 2, len(b) - 1} {
			if _, err := Load(bytes.NewReader(b[:n])); err == nil {
				t.Errorf("format %d: a snapshot cut at %d of %d loads", version, n, len(b))
			}
		}
		bad := slices.Clone(b)
		bad[len(bad)-3] ^= 0xff
		if _, err := Load(bytes.NewReader(bad)); err == nil {
			t.Errorf("format %d: a changed snapshot loads", version)
		}
		if _, _, err := LoadIDs(bytes.NewReader(b[:len(sectionMagic)+3])); err == nil {
			t.Errorf("format %d: LoadIDs read a cut snapshot", version)
		}
	}
}

// TestSectionsParallel checks a load with several workers and many
// sections in a search after it.
func TestSectionsParallel(t *testing.T) {
	smallSections(t)
	x := bigFixture(t)
	for _, version := range nameFormats {
		y := reload(t, x, version)
		r, err := y.Search(context.Background(), `"deck 66000"`, 0, 10)
		if err != nil || r.Total != 1 {
			t.Fatalf("format %d: search after load: %v %v", version, r, err)
		}
	}
}

func sameBitmap(a, b *roaring.Bitmap) bool { return a.Equals(b) }

// TestPrintSlotsRebuild checks that format 8 leaves out the print slots
// and makes the same bitmaps at the load, and that format 7 still loads.
func TestPrintSlotsRebuild(t *testing.T) {
	smallSections(t)
	x := bonusOrderFixture(t)
	sizes := map[int]int{}
	for _, version := range []int{uniqueFormat, slotsFormat, wordsFormat} {
		var buf bytes.Buffer
		if err := x.writeSections(&buf, version); err != nil {
			t.Fatal(err)
		}
		sizes[version] = buf.Len()
		y, err := Load(bytes.NewReader(buf.Bytes()))
		if err != nil {
			t.Fatalf("format %d: %v", version, err)
		}
		sameBuilt(t, fmt.Sprintf("format %d", version), y, x)
		if d := Diff(y, x); d != "" {
			t.Errorf("format %d: %s differs", version, d)
		}
	}
	if sizes[slotsFormat] >= sizes[uniqueFormat] {
		t.Errorf("format %d is %d bytes, format %d is %d bytes",
			slotsFormat, sizes[slotsFormat], uniqueFormat, sizes[uniqueFormat])
	}
}

// TestPrintSlotsOutside checks that a slot print past the print slots
// fails the load.
func TestPrintSlotsOutside(t *testing.T) {
	x := bonusOrderFixture(t)
	// The snapshot then has one print less than its slots name.
	n := x.printCount()
	x.chunks.set(0, []uint16{uint16(n + 1)})
	x.chunks.prints = n
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(&buf); err == nil {
		t.Error("Load of a slot print outside the print slots: no error")
	}
}
