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
	if len(got.s.DeckIDs) != n || got.keys.Len() != n {
		t.Fatalf(
			"%s: %d decks, %d name keys, want %d",
			name,
			len(got.s.DeckIDs),
			got.keys.Len(),
			n,
		)
	}
	for i := range n {
		d := uint32(i)
		if !bytes.Equal(got.foldedName(d), want.foldedName(d)) ||
			!bytes.Equal(got.keys.Bytes(i), want.keys.Bytes(i)) ||
			got.s.NameCol.Get(i) != want.s.NameCol.Get(i) {
			t.Fatalf(
				"%s: deck %d name %q, want %q",
				name,
				i,
				got.s.NameCol.Get(i),
				want.s.NameCol.Get(i),
			)
		}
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
	if !got.allSlots.Equals(want.allSlots) || !got.all.Equals(want.all) {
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

// TestSectionsRoundTrip checks that format 4 keeps the built index in many
// small sections, and that the searches give the same decks.
func TestSectionsRoundTrip(t *testing.T) {
	smallSections(t)
	x := bonusOrderFixture(t)
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	y, err := Load(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	sameBuilt(t, "load", y, x)
	if y.Header() != x.Header() {
		t.Errorf("header %+v, want %+v", y.Header(), x.Header())
	}
	if len(y.s.BonusOrder) != len(x.s.BonusOrder) ||
		!slices.Equal(y.s.BonusOrders, x.s.BonusOrders) {
		t.Errorf("bonus orders %v, want %v", y.s.BonusOrder, x.s.BonusOrder)
	}
	for _, q := range []string{``, `card(n:troll)`, `card(bonus:capture)`, `set:cota`, `h:brobnar`, `sort:name`} {
		if got, want := ids(t, y, q), ids(t, x, q); !slices.Equal(got, want) {
			t.Errorf("Search(%q) = %v, want %v", q, got, want)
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
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	y, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	sameBuilt(t, "after delta", y, x)
	if !y.byName.unranked.IsEmpty() {
		t.Errorf("unranked decks after a load = %v", y.byName.unranked.ToArray())
	}
	ref := buildDecks(t, decks)
	ref.Apply(rows)
	ref.byName = nameOrder{}
	sameNamePages(t, "sections", y, ref)
	if _, ok := y.byID.find(y.s.DeckIDs, mustID(t, "eeeeeeee-0000-0000-0000-000000000007")); !ok {
		t.Error("a new deck is not in the lookup")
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
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	for _, n := range []int{len(sectionMagic) + 3, len(b) / 2, len(b) - 1} {
		if _, err := Load(bytes.NewReader(b[:n])); err == nil {
			t.Errorf("a snapshot cut at %d of %d loads", n, len(b))
		}
	}
	bad := slices.Clone(b)
	bad[len(bad)-3] ^= 0xff
	if _, err := Load(bytes.NewReader(bad)); err == nil {
		t.Error("a changed snapshot loads")
	}
	if _, _, err := LoadIDs(bytes.NewReader(b[:len(sectionMagic)+3])); err == nil {
		t.Error("LoadIDs read a cut snapshot")
	}
}

// TestSectionsParallel checks a load with several workers and many
// sections in a search after it.
func TestSectionsParallel(t *testing.T) {
	smallSections(t)
	x := bigFixture(t)
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	y, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	r, err := y.Search(context.Background(), `"deck 66000"`, 0, 10)
	if err != nil || r.Total != 1 {
		t.Fatalf("search after load: %v %v", r, err)
	}
}

func sameBitmap(a, b *roaring.Bitmap) bool { return a.Equals(b) }

// TestPrintSlotsRebuild checks that format 8 leaves out the print slots
// and makes the same bitmaps at the load, and that format 7 still loads.
func TestPrintSlotsRebuild(t *testing.T) {
	smallSections(t)
	x := bonusOrderFixture(t)
	sizes := map[int]int{}
	for _, version := range []int{uniqueFormat, slotsFormat} {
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
