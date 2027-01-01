package deckindex

import (
	"bytes"
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/RoaringBitmap/roaring/v2"
)

// slotFixture returns slot prints over several containers: print 1 is
// sparse, print 2 has more slots in one container than a join writes as an
// array container, print 3 has no slot, and the other prints are random.
func slotFixture() ([]uint16, int) {
	const prints = 64
	r := rand.New(rand.NewPCG(1, 2))
	slots := make([]uint16, 5<<chunkBits)
	for i := range slots {
		switch {
		case i>>chunkBits == 2 && i&0xffff < arrayMost+10:
			slots[i] = 2
		case r.IntN(4) == 0:
			slots[i] = 0
		case r.IntN(5000) == 0:
			slots[i] = 1
		default:
			slots[i] = uint16(4 + r.IntN(prints-3))
		}
	}
	return slots, prints
}

// flatSnapshot returns the snapshot of an index with the slot columns, as
// a writer of an old format reads them.
func flatSnapshot(x *Index) *snapshot {
	s := x.s
	s.SlotPrint = x.slotPrints()
	s.PrintSlots = x.printBitmaps()
	return &s
}

// slotModel is the plain form of the chunk slots in a test: the print of
// each slot, plus 1.
type slotModel []uint16

// check compares the chunk slots with the model: the print of each slot,
// the column, and the bitmap of each print.
func (m slotModel) check(t *testing.T, name string, c *chunkSlots) {
	t.Helper()
	if c.slots != len(m) || !slices.Equal(c.flat(0), []uint16(m)) {
		t.Fatalf("%s: the column of %d slots differs from the %d slots", name, c.slots, len(m))
	}
	want := make([]*roaring.Bitmap, c.prints+1)
	for i := range want {
		want[i] = roaring.New()
	}
	for slot, p := range m {
		if got := c.print(uint32(slot)); got != p {
			t.Fatalf("%s: slot %d has print %d, want %d", name, slot, got, p)
		}
		if p > 0 {
			want[p-1].Add(uint32(slot))
		}
	}
	for i, w := range want {
		if got := c.bitmap(i); !got.Equals(w) {
			t.Errorf("%s: print %d has %d slots, want %d", name, i, got.GetCardinality(),
				w.GetCardinality())
		}
	}
	if got := c.print(uint32(len(m)) + 5); got != 0 {
		t.Errorf("%s: a slot past the slots has print %d", name, got)
	}
}

// TestChunkSlots checks that the chunk slots give the print of each slot
// and the bitmap of each print, also for a print with a full container
// and for a print without slots.
func TestChunkSlots(t *testing.T) {
	slots, prints := slotFixture()
	c, err := newChunkSlots(slots, prints)
	if err != nil {
		t.Fatal(err)
	}
	slotModel(slots).check(t, "new", c)
	if n := c.rows(1); n != 1 {
		t.Errorf("the print of one chunk is in %d chunks", n)
	}
	if got := c.bitmap(2); !got.IsEmpty() {
		t.Errorf("the print without slots has %d slots", got.GetCardinality())
	}
	if _, err := newChunkSlots(slots, 3); err == nil {
		t.Error("newChunkSlots of a slot print outside the prints: no error")
	}
	empty, err := newChunkSlots(nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	slotModel(nil).check(t, "empty", empty)
}

// TestChunkSlotsSet checks that a change of the prints of slots shows in
// the print of each slot and in the bitmap of each print: in one chunk,
// over the end of a chunk, past the last slot, and with a new print.
func TestChunkSlotsSet(t *testing.T) {
	slots, prints := slotFixture()
	c, err := newChunkSlots(slots, prints)
	if err != nil {
		t.Fatal(err)
	}
	m := slotModel(slices.Clone(slots))
	set := func(name string, slot int, vals ...uint16) {
		t.Helper()
		for len(m) < slot+len(vals) {
			m = append(m, 0)
		}
		copy(m[slot:], vals)
		c.set(uint32(slot), vals)
		m.check(t, name, c)
	}
	gen := c.chunks[0].gen
	set("the same prints", 80, m[80:120]...)
	if c.chunks[0].gen != gen {
		t.Error("a set of the same prints wrote the chunk again")
	}
	set("one chunk", 40, 5, 5, 0, 9, 64, 1)
	set("over the end of a chunk", chunkSize-3, 7, 8, 0, 7, 7, 12)
	set("no prints", 3*chunkSize+100, make([]uint16, 40)...)
	set("past the last slot", len(m)+chunkSize+17, 4, 0, 6)
	newPrint := uint16(prints + 3)
	set("a new print", 200, newPrint, newPrint, 2)
	if c.prints != prints+3 {
		t.Errorf("%d prints after a new print, want %d", c.prints, prints+3)
	}
	// A print that left a chunk has no slots there.
	last := uint32(len(m) - 1)
	set("the only slot of a chunk goes", int(last)-2, 0, 0, 0)
	if got := c.bitmap(5).Contains(last); got {
		t.Error("the print has a slot that it left")
	}
	// More chunks than a row of the chunk bits has room for.
	far := (c.width*64 + 2) * chunkSize
	set("a new row width", far, 3, 3, 3)
	if n := c.rows(2); n != 1 {
		t.Errorf("print 2 is in %d chunks, want 1", n)
	}
}

// TestApplyOnLoaded checks that the rows of a delta change a loaded index,
// with its chunk slots and packed columns, as they change a built index.
func TestApplyOnLoaded(t *testing.T) {
	later := time.Date(2026, 11, 2, 5, 0, 0, 0, time.UTC)
	rows := []DeltaRow{
		{Seq: 8, Deck: Deck{
			ID: deckC, Name: "Gamma, the New", Expansion: 341,
			Houses: []string{"Dis", "Logos", "Brobnar"},
			Cards:  []string{mvPit, mvNew, mvTroll}, Fetched: later,
		}},
		{Seq: 9, Deck: Deck{
			ID: deckA, Name: "Alpha Renamed", Expansion: 341,
			Houses: []string{"Brobnar", "Dis", "Logos"},
			Cards:  []string{mvAccess, mvPit}, Fetched: later,
		}},
	}
	x := fixture(t)
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	y, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if y.chunks == nil || y.s.SlotPrint != nil || y.s.NameCol.lens == nil {
		t.Fatal("the loaded index does not have the chunks and the packed columns")
	}
	if n, m := x.Apply(rows), y.Apply(rows); n != 2 || m != 2 {
		t.Fatalf("applied %d and %d rows", n, m)
	}
	if d := Diff(y, x); d != "" {
		t.Errorf("%s differs after the delta", d)
	}
	for _, q := range []string{
		``, `card(n:troll)`, `card(n:pitlord)`, `card(n:unknown)`, `-card(n:troll)`,
		`name:"gamma the new"`, `name:alpha`, `name:"alpha the bold"`, `sort:name`,
	} {
		if got, want := ids(t, y, q), ids(t, x, q); !slices.Equal(got, want) {
			t.Errorf("Search(%q) = %v on the loaded index, want %v", q, got, want)
		}
	}
	if v, _ := y.Deck(deckA); v.Name != "Alpha Renamed" || len(v.Cards) != 2 {
		t.Errorf("deck A = %q with %d cards", v.Name, len(v.Cards))
	}
	// The changed index writes a snapshot that loads to the same index.
	buf.Reset()
	if err := y.Write(&buf); err != nil {
		t.Fatal(err)
	}
	z, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if d := Diff(z, x); d != "" {
		t.Errorf("%s differs after a write and a load", d)
	}
}

// TestStringsPack checks the packed form of a string column.
func TestStringsPack(t *testing.T) {
	long := strings.Repeat("x", 255)
	var c Strings
	var want []string
	for i := range 70 {
		s := strings.Repeat("ab", i%7)
		if i == 40 {
			s = long
		}
		c.Append(s)
		want = append(want, s)
	}
	// A changed value leaves its old bytes, so the values are not in order.
	c.Set(3, "changed")
	want[3] = "changed"
	check := func(c *Strings, step string) {
		t.Helper()
		if c.Len() != len(want) {
			t.Fatalf("%s: %d values, want %d", step, c.Len(), len(want))
		}
		for i, w := range want {
			if got := c.Get(i); got != w {
				t.Fatalf("%s: value %d = %q, want %q", step, i, got, w)
			}
		}
	}
	c.pack()
	if c.lens == nil || c.Refs != nil {
		t.Fatal("the column did not pack")
	}
	check(&c, "packed")
	c.Set(17, "seventeen")
	want[17] = "seventeen"
	c.Set(0, "")
	want[0] = ""
	c.Append("tail")
	c.Append("")
	c.Set(len(want)+1, "tail 2")
	want = append(want, "tail", "tail 2")
	check(&c, "changed")
	if c.Compare(17, 3) <= 0 {
		t.Errorf("Compare of %q and %q", want[17], want[3])
	}
	u := c.unpacked()
	if u.lens != nil || len(u.Refs) != len(want) {
		t.Fatal("unpacked gave a packed column")
	}
	check(&u, "unpacked")

	var wide Strings
	wide.Append(long + "x")
	wide.pack()
	if wide.lens != nil || wide.Get(0) != long+"x" {
		t.Error("a column with a value of 256 bytes packed")
	}
	var empty Strings
	empty.pack()
	empty.Append("a")
	if empty.Len() != 1 || empty.Get(0) != "a" {
		t.Error("an empty packed column lost an appended value")
	}
}

// TestHourTable checks the table of the registration hours.
func TestHourTable(t *testing.T) {
	start := uint32(time.Date(2018, 11, 1, 0, 0, 0, 0, time.UTC).Unix())
	// 3 decks in the first hour, none in the next two, then 50 more.
	secs := []uint32{start + 11, start + 500, start + 3599}
	for i := range uint32(50) {
		secs = append(secs, start+3*hourSeconds+i*300)
	}
	tab := packHours(secs)
	if tab == nil {
		t.Fatal("no table of sorted hours")
	}
	if tab.decks() != len(secs) {
		t.Fatalf("%d decks, want %d", tab.decks(), len(secs))
	}
	for d, sec := range secs {
		if got := tab.at(uint32(d)); got != hourOf(sec) {
			t.Errorf("deck %d is at %d, want %d", d, got, hourOf(sec))
		}
	}
	s := snapshot{Seen: slices.Clone(secs)}
	s.packSeen()
	if s.hours == nil || len(s.Seen) != 0 {
		t.Fatal("packSeen left the column")
	}
	s.Seen = append(s.Seen, 42)
	want := make([]uint32, len(secs))
	copy(want, secs)
	for i := range want {
		want[i] = hourOf(want[i])
	}
	want = append(want, 42)
	if got := s.seenValues(); !slices.Equal(got, want) {
		t.Errorf("seenValues = %v, want %v", got, want)
	}
	if got := s.registered(uint32(len(secs))); got != 42 {
		t.Errorf("the added deck is at %d", got)
	}

	if packHours([]uint32{start + 2*hourSeconds, start}) != nil {
		t.Error("a table of hours that are not in order")
	}
	if packHours([]uint32{start, start + 100*hourSeconds}) != nil {
		t.Error("a table that is larger than its column")
	}
	if packHours(nil) != nil {
		t.Error("a table of no decks")
	}
}

// TestRegisteredHours checks the registration filter and the time of a
// deck on a loaded index with the hour table, and on its new decks.
func TestRegisteredHours(t *testing.T) {
	start := time.Date(2019, 6, 15, 7, 0, 0, 0, time.UTC)
	b := NewBuilder(fixtureDataset(), fixtureMVCards(), nil)
	var all []string
	for i := range 12 {
		id := fmt.Sprintf("aaaaaaaa-0000-0000-0000-00000000%04d", 100+i)
		all = append(all, id)
		b.Add(Deck{ID: id, Name: "Deck", Expansion: 341, Fetched: start})
		// 4 decks in each of 3 hours, 10 minutes apart.
		at := start.Add(time.Duration(i/4)*time.Hour + time.Duration(i%4)*10*time.Minute)
		if !b.SetRegistered(id, at) {
			t.Fatalf("SetRegistered did not find %s", id)
		}
	}
	built, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := built.Write(&buf); err != nil {
		t.Fatal(err)
	}
	x, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if x.s.hours == nil {
		t.Fatal("the loaded index has no hour table")
	}
	if d := Diff(x, built); d != "" {
		t.Errorf("%s differs after the load", d)
	}
	fetched := time.Date(2026, 11, 2, 9, 40, 0, 0, time.UTC)
	x.Apply(
		[]DeltaRow{{Seq: 1, Deck: Deck{ID: deckC, Name: "New", Expansion: 341, Fetched: fetched}}},
	)
	newest := func(ids []string) []string {
		out := slices.Clone(ids)
		slices.Reverse(out)
		return out
	}
	for q, want := range map[string][]string{
		`registered=2019-06-15T07`:                  newest(all[:4]),
		`registered>=2019-06-15T08 registered<2026`: newest(all[4:]),
		`registered>2019-06-15T08`:                  append([]string{deckC}, newest(all[8:])...),
		`registered=2019-06-15`:                     newest(all),
		`registered!=2019-06-15T08`:                 append(append([]string{deckC}, newest(all[8:])...), newest(all[:4])...),
		`registered>=2026-11-02T09`:                 {deckC},
		`registered>=2026-11-02T10`:                 nil,
	} {
		if got := ids(t, x, q); !slices.Equal(got, want) {
			t.Errorf("Search(%q) = %v, want %v", q, got, want)
		}
	}
	for i, id := range all {
		v, _ := x.Deck(id)
		if want := start.Add(time.Duration(i/4) * time.Hour); !v.Registered.Equal(want) {
			t.Errorf("deck %d registered = %s, want %s", i, v.Registered, want)
		}
	}
	if v, _ := x.Deck(deckC); !v.Registered.Equal(fetched.Truncate(time.Hour)) {
		t.Errorf("the new deck registered = %s", v.Registered)
	}
}

// TestColumnPack checks a column with two values in each byte: it keeps
// every value, and it goes back to one byte per deck for a value over 15.
func TestColumnPack(t *testing.T) {
	want := []uint16{0, 15, 3, 0, 7}
	c := columnOf(want)
	c.pack()
	if c.small == nil || c.narrow != nil || c.len() != len(want) {
		t.Fatalf("the column did not pack: %+v", c)
	}
	check := func(step string) {
		t.Helper()
		if got := c.values(); !slices.Equal(got, want) {
			t.Fatalf("%s: values %v, want %v", step, got, want)
		}
		for d, w := range want {
			if got := c.at(uint32(d)); got != w {
				t.Fatalf("%s: value %d = %d, want %d", step, d, got, w)
			}
		}
	}
	check("packed")
	c.set(1, 2)
	c.set(4, 15)
	want[1], want[4] = 2, 15
	c.grow()
	c.grow()
	c.set(6, 9)
	want = append(want, 0, 9)
	check("changed")
	got := c.match(newStop(context.Background()), func(v int) bool { return v >= 9 })
	if !got.Equals(roaring.BitmapOf(4, 6)) {
		t.Errorf("match = %v", got.ToArray())
	}
	if b := c.bytes(); len(b) != len(want) || b[6] != 9 {
		t.Errorf("bytes = %v", b)
	}
	c.set(2, 16)
	want[2] = 16
	if c.small != nil || c.narrow == nil {
		t.Fatalf("the column is packed with a value over 15: %+v", c)
	}
	check("unpacked")
	c.set(0, 300)
	want[0] = 300
	check("wide")

	big := columnOf([]uint16{1, 16})
	big.pack()
	if big.small != nil {
		t.Error("a column with a value over 15 packed")
	}
}

// TestPrintsOr checks that the join of the prints gives the slots of their
// bitmaps, with a search of the entries and with a pass over them, also
// after changes of the slots.
func TestPrintsOr(t *testing.T) {
	slots, prints := slotFixture()
	c, err := newChunkSlots(slots, prints)
	if err != nil {
		t.Fatal(err)
	}
	x := &Index{chunks: c}
	// A slot moves from print 4 to print 5, and print 6 loses a slot.
	c.set(x.printBM(4).Minimum(), []uint16{6})
	c.set(x.printBM(6).Maximum(), []uint16{0})
	st := newStop(context.Background())
	defer func(rows int) { walkRows = rows }(walkRows)
	for _, join := range [][]int{{4, 5, 6, 7}, {4, 7}, {1, 2, 3, 9, prints}, {0}, nil} {
		want := roaring.New()
		for _, i := range join {
			want.Or(x.printBM(i))
		}
		for _, limit := range []int{0, 1 << 40} {
			walkRows = limit
			if got := x.printsOr(st, join); !got.Equals(want) {
				t.Errorf("printsOr(%v) from %d rows has %d slots, want %d", join, limit,
					got.GetCardinality(), want.GetCardinality())
			}
		}
	}
	// The join reads its array containers itself if roaring does not. The
	// sparse print has an array container in each chunk.
	want := roaring.New()
	for slot, p := range slots {
		if p == 1 {
			want.Add(uint32(slot))
		}
	}
	j := c.join([]int{0})
	if got := j.arrays(j.buf[portableHead+portableEntry*len(c.chunks):]); !got.Equals(want) {
		t.Errorf("the array containers have %d slots, want %d", got.GetCardinality(),
			want.GetCardinality())
	}
}

// TestStringsReader checks that a reader gives the values of a packed and
// of a changed column in their order.
func TestStringsReader(t *testing.T) {
	var c Strings
	var want []string
	for i := range 40 {
		want = append(want, strings.Repeat("n", i%5))
		c.Append(want[i])
	}
	read := func(step string) {
		t.Helper()
		r := c.reader()
		for i, w := range want {
			if got := string(r.next()); got != w {
				t.Fatalf("%s: value %d = %q, want %q", step, i, got, w)
			}
		}
	}
	read("references")
	c.pack()
	read("packed")
	c.Set(7, "seven")
	c.Append("tail")
	want[7] = "seven"
	want = append(want, "tail")
	read("changed")
}

// TestWordKeys checks that the one column of word keys has the key of each
// name, that it takes the memory of the folded names when the keys fit,
// and that it is a new column when they do not.
func TestWordKeys(t *testing.T) {
	names := []string{
		"alpha the bold", "wild “century” kjell", "it's", "", "a  b", "bomb-arang, the 2nd",
		"三国 · 志", "plain", "trailing ", "o'k",
	}
	fold := func() *Strings {
		var c Strings
		for _, n := range names {
			c.Append(n)
		}
		return &c
	}
	check := func(name string, got Strings) {
		t.Helper()
		if got.Len() != len(names) {
			t.Fatalf("%s: %d keys, want %d", name, got.Len(), len(names))
		}
		for i, n := range names {
			if want := string(nameKey(nil, []byte(n))); got.Get(i) != want {
				t.Errorf("%s: key %d = %q, want %q", name, i, got.Get(i), want)
			}
		}
	}

	folded := fold()
	check("copy", wordKeys(folded, buildKeys(folded), false))
	for i, n := range names {
		if folded.Get(i) != n {
			t.Fatalf("a copy changed the folded name %d to %q", i, folded.Get(i))
		}
	}

	data := &folded.Data[0]
	over := wordKeys(folded, buildKeys(folded), true)
	check("over", over)
	if &over.Data[0] != data {
		t.Error("the keys did not take the memory of the folded names")
	}
	over.pack()
	check("packed", over)

	// A changed name is not in its order.
	folded = fold()
	folded.Set(1, names[1])
	if k := buildKeys(folded); keysFit(folded, k) {
		t.Error("the keys fit a column with a changed value")
	} else {
		check("changed", wordKeys(folded, k, true))
	}

	// A key that is longer than its name does not fit.
	folded = fold()
	k := buildKeys(folded)
	long := nameKeys{keyed: k.keyed}
	for i := range k.keys.Len() {
		long.keys.Append(k.keys.Get(i) + " and more than the name")
	}
	if keysFit(folded, long) {
		t.Error("the keys fit with a key that is longer than its name")
	}
	got := wordKeys(folded, long, true)
	for i, n := range names {
		if folded.Get(i) != n {
			t.Fatalf("the long keys changed the folded name %d to %q", i, folded.Get(i))
		}
	}
	if got.Len() != len(names) || got.Get(7) != "plain" ||
		!strings.HasSuffix(got.Get(2), "more than the name") {
		t.Errorf("long keys = %q, %q", got.Get(2), got.Get(7))
	}
}

// TestLoadedNames checks that a loaded index with name ranks has the word
// keys and not the folded names, and that a delta on it gives the ranks,
// the searches, the twins and the snapshot of a built index.
func TestLoadedNames(t *testing.T) {
	decks := nameDecks(400)
	x := buildDecks(t, decks)
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	y, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if y.folded != nil || y.keys.lens == nil || y.keys.Len() != len(decks) {
		t.Fatalf("loaded index: folded names %v, %d keys", y.folded != nil, y.keys.Len())
	}
	later := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	houses, cards := []string{"Brobnar", "Dis", "Logos"}, []string{mvTroll, mvPit}
	rows := []DeltaRow{
		// The same name, a name that only changes the case, and a new name.
		{Seq: 2, Deck: Deck{ID: decks[5].ID, Name: decks[5].Name, Expansion: 341, Fetched: later}},
		{Seq: 3, Deck: Deck{
			ID: decks[6].ID, Name: strings.ToUpper(decks[6].Name), Expansion: 341, Fetched: later,
		}},
		{
			Seq:  4,
			Deck: Deck{ID: decks[7].ID, Name: "Zeta, the “Last”", Expansion: 341, Fetched: later},
		},
		// A base deck, and then its twin deck.
		{Seq: 5, Deck: Deck{
			ID: twinBaseDeck, Name: "Pastoral Éstelle", Expansion: darkTidings,
			Houses: houses, Cards: cards, Fetched: later,
		}},
		{Seq: 6, Deck: Deck{
			ID: twinOtherSet, Name: "Pastoral, Estelle", Expansion: darkTidings,
			Houses: houses, Cards: cards, Fetched: later,
		}},
	}
	twin := []DeltaRow{{Seq: 7, Deck: Deck{
		ID: twinEvil, Name: "Evil Twin of Pastoral Estelle", Expansion: darkTidings,
		Houses: houses, Cards: cards, Fetched: later,
	}}}
	for _, z := range []*Index{x, y} {
		if n := z.Apply(rows) + z.Apply(twin); n != len(rows)+1 {
			t.Fatalf("applied %d rows", n)
		}
	}
	if y.folded != nil {
		t.Error("a delta made the folded names")
	}
	// The new name and the 3 new decks have no rank.
	if got := y.byName.unranked.ToArray(); len(got) != 4 ||
		!slices.Equal(got, x.byName.unranked.ToArray()) {
		t.Errorf("unranked decks = %v, want %v", got, x.byName.unranked.ToArray())
	}
	if d := Diff(y, x); d != "" {
		t.Errorf("%s differs after the delta", d)
	}
	for i := range y.keys.Len() {
		if !bytes.Equal(y.keys.Bytes(i), x.keys.Bytes(i)) {
			t.Errorf("key %d = %q, want %q", i, y.keys.Bytes(i), x.keys.Bytes(i))
		}
	}
	// The name with the same fold is the base deck: the name with the same
	// key and another fold is not.
	for _, z := range []*Index{x, y} {
		if got := twinIDs(z, twinEvil); !slices.Equal(got, []string{twinBaseDeck}) {
			t.Errorf("Twins(evil) = %v", got)
		}
	}
	for _, q := range []string{
		`name:"zeta the last"`, `name="zeta the last"`, `name:zeta`, `name:pastoral`,
		`name="pastoral estelle"`, `-name:name`, `name:name1 sort:name`, `is:twin sort:name`,
	} {
		if got, want := ids(t, y, q), ids(t, x, q); !slices.Equal(got, want) {
			t.Errorf("Search(%q) = %v on the loaded index, want %v", q, head(got), head(want))
		}
	}
	buf.Reset()
	if err := y.Write(&buf); err != nil {
		t.Fatal(err)
	}
	z, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if d := Diff(z, x); d != "" {
		t.Errorf("%s differs after a write and a load", d)
	}
	if !z.byName.unranked.IsEmpty() {
		t.Errorf("unranked decks after a load = %v", z.byName.unranked.ToArray())
	}
	sameBuilt(t, "write of a loaded index", z, x)
	x.byName = nameOrder{}
	sameNamePages(t, "loaded names", y, x)
}

// TestChunkSlotsApply checks the slots in an apply: a pin gives the prints
// of a deck, a set shows in the prints at once, and the entries of a
// changed chunk are made one time, at the end.
func TestChunkSlotsApply(t *testing.T) {
	slots, prints := slotFixture()
	c, err := newChunkSlots(slots, prints)
	if err != nil {
		t.Fatal(err)
	}
	m := slotModel(slices.Clone(slots))
	read := func(slot int) []uint16 {
		out := make([]uint16, Stride)
		c.read(uint32(slot), out)
		return out
	}
	// Deck 1638 starts in the first chunk and ends in the second chunk.
	for _, d := range []int{3, 1638} {
		if got := read(d * Stride); !slices.Equal(got, m[d*Stride:(d+1)*Stride]) {
			t.Errorf("read of deck %d = %v, want %v", d, got, m[d*Stride:(d+1)*Stride])
		}
	}
	if got := read(len(m) - 10); !slices.Equal(got[:10], m[len(m)-10:]) ||
		slices.ContainsFunc(got[10:], func(p uint16) bool { return p != 0 }) {
		t.Errorf("read over the last slot = %v", got)
	}

	gen := c.chunks[0].gen
	c.pin(3)
	c.pin(5)
	if c.set(3*Stride, m[3*Stride:4*Stride]) {
		t.Error("a set of the prints of a pinned deck reports a change")
	}
	next := slices.Repeat([]uint16{9, 0, 64, 5}, Stride/4)
	copy(m[3*Stride:], next)
	copy(m[5*Stride:], next)
	if !c.set(3*Stride, next) || !c.set(5*Stride, next) {
		t.Error("a set of other prints reports no change")
	}
	if c.chunks[0].gen != gen {
		t.Error("a set made the entries of the chunk before the end of the apply")
	}
	for _, d := range []int{3, 4, 5} {
		for i := range Stride {
			slot := d*Stride + i
			if got := c.print(uint32(slot)); got != m[slot] {
				t.Fatalf(
					"slot %d has print %d before the end of the apply, want %d",
					slot,
					got,
					m[slot],
				)
			}
		}
		if got := read(d * Stride); !slices.Equal(got, m[d*Stride:(d+1)*Stride]) {
			t.Errorf("read of deck %d before the end of the apply = %v", d, got)
		}
	}
	// A pass over the entries makes the entries of the changed chunks.
	m.check(t, "before the end of the apply", c)
	if c.chunks[0].gen != gen+1 {
		t.Errorf("the chunk has %d changes after 2 sets, want 1", c.chunks[0].gen-gen)
	}
	c.done()
	if len(c.pins) != 0 || len(c.dirty) != 0 {
		t.Errorf("%d pins and %d changed chunks after the apply", len(c.pins), len(c.dirty))
	}
	m.check(t, "after the apply", c)

	// An apply keeps only dirtyMax changed chunks: set then makes their
	// entries.
	many, err := newChunkSlots(make([]uint16, (dirtyMax+2)<<chunkBits), 4)
	if err != nil {
		t.Fatal(err)
	}
	for k := range dirtyMax + 2 {
		many.set(uint32(k<<chunkBits+7), []uint16{3})
		if len(many.dirty) > dirtyMax {
			t.Fatalf("%d changed chunks wait, want %d or fewer", len(many.dirty), dirtyMax)
		}
	}
	many.done()
	if n := many.bitmap(2).GetCardinality(); n != dirtyMax+2 {
		t.Errorf("the print has %d slots after %d sets", n, dirtyMax+2)
	}
}

// TestSlotJoinSparse checks the join of prints with few slots in one
// chunk, which puts their values in one order without a test of each word.
func TestSlotJoinSparse(t *testing.T) {
	slots := make([]uint16, 2<<chunkBits)
	want := roaring.New()
	for i := 0; i < len(slots); i += 997 {
		slots[i] = uint16(1 + i/997%3)
		if slots[i] != 2 {
			want.Add(uint32(i))
		}
	}
	c, err := newChunkSlots(slots, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer func(rows int) { walkRows = rows }(walkRows)
	for _, limit := range []int{0, 1 << 40} {
		walkRows = limit
		// The prints are not in their order, and one is there twice.
		if got := c.join([]int{2, 0, 2}).bitmap(); !got.Equals(want) {
			t.Errorf("join from %d rows has %d slots, want %d", limit, got.GetCardinality(),
				want.GetCardinality())
		}
	}
}
