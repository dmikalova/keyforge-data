package deckindex

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"maps"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/RoaringBitmap/roaring/v2"
	"github.com/klauspost/compress/zstd"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/sets"
)

// sectionMagic starts a snapshot of format 4.
//
// Format 4 keeps the built index: the columns, the bitmaps, and the parts
// that a load of format 3 made again (the folded names, the deck ID
// lookup, the house and set bitmaps, all the slots, the name ranks). The
// file is a gob meta frame and then sections. Each section is one zstd
// frame with a part of one column, so several goroutines decompress and
// decode the sections while the next sections download.
var sectionMagic = []byte("KFDI4\n")

// sectionsFormat is the first format of the sections. Format 5 has the
// same file layout, with one more column: the prophecy pairs.
const sectionsFormat = 4

// pairsFormat is the first format with the prophecy pairs.
const pairsFormat = 5

// keysFormat is the first format with the word keys of the deck names.
const keysFormat = 6

// uniqueFormat is the first format with the unique copies.
const uniqueFormat = 7

// slotsFormat is the first format without the print slot bitmaps: the load
// makes them from the slot prints (chunkslots.go).
const slotsFormat = 8

// wordsFormat is the first format with the deck names as numbers of words,
// and with the parts that the load made from the slots.
const wordsFormat = 10

// sectionBytes is about the raw size of one section. A variable, so that
// a test can make many sections.
var sectionBytes = 8 << 20

// maxFrame is the largest compressed frame that a reader accepts.
const maxFrame = 1 << 30

// The kinds of the columns.
const (
	kindU8 = iota + 1
	kindU16
	kindU32
	kindU64
	kindID
	kindBitmaps
)

// colMeta describes one column of format 4.
type colMeta struct {
	Name string
	Kind int
	Len  int
}

// secMeta is one section: Count values of a column from Start.
type secMeta struct {
	Col   int
	Start int
	Count int
}

// statMeta describes one stat column. A wide column keeps 2 bytes a deck.
type statMeta struct {
	Name string
	Wide bool
}

// meta4 is the first frame of format 4: the small parts of the snapshot
// and the list of the sections.
type meta4 struct {
	Header      Header
	Cards       []card.Card
	Sets        []sets.Set
	Labels      map[string]map[string]string
	Prints      []Print
	Houses      []string
	Accolades   []Accolade
	BonusOrders []string
	Stats       []statMeta
	Icons       []string
	// SetKeys are the expansions of the set bitmaps, in their order.
	SetKeys  []uint16
	Columns  []colMeta
	Sections []secMeta
	// Variants are the copy counts of the variants (variantRows), and
	// IconOrders the icon orders by number. A snapshot without them loads
	// too: TrackUnique counts the variants.
	Variants   []variantRow
	IconOrders []string
	// Packets are the Menagerie packets of the decks (packetRows).
	Packets *packetRows
	// PrintSlots is the number of print slot bitmaps, from slotsFormat.
	PrintSlots int
	// Forms are the word forms of the deck names (nameWords.forms), and
	// Layouts the pod layouts (podLayout.ends), from wordsFormat.
	Forms   []wordForm
	Layouts [][4]uint8
}

// built is the part of an index that a load of format 4 does not make.
type built struct {
	folded   Strings
	lookup   []uint32
	houseBM  []*roaring.Bitmap
	setBM    map[uint16]*roaring.Bitmap
	nameRank []uint32
	// keys is empty before keysFormat: the load makes the keys.
	keys nameKeys
	// chunks has the slots of a load.
	chunks *chunkSlots
	// The other parts are in a snapshot from wordsFormat.
	words     *nameWords
	perm      []uint32
	same      dense
	layout    *podLayout
	copies    copySets
	twins     *roaring.Bitmap
	twinPairs []uint32
}

// field is a column and the slice that holds it: a *[]uint8, *[]uint16,
// *[]uint32, *[]uint64, *[][16]byte, or *[]*roaring.Bitmap. The slot prints
// of a load go to a *slotLoader.
type field struct {
	name string
	ref  any
}

// sectionParts holds the slices of the columns of format 4, for a write and
// for a read.
type sectionParts struct {
	s         *snapshot
	b         *built
	legacy    []*roaring.Bitmap
	pairs     []*roaring.Bitmap
	unique    []*roaring.Bitmap
	allSlots  []*roaring.Bitmap
	setBMs    []*roaring.Bitmap
	bonusSlot []uint32
	bonusIdx  []uint16
	keyed     []*roaring.Bitmap
	slots     *slotLoader
	// sets has the outside copies, the wrong copies and the twins.
	sets []*roaring.Bitmap
}

// fields returns the columns in file order. The deck IDs come first, so
// that LoadIDs can stop after them.
func (p *sectionParts) fields(m *meta4) []field {
	s, b := p.s, p.b
	slotPrint := field{"slotprint", &s.SlotPrint}
	if p.slots != nil {
		slotPrint.ref = p.slots
	}
	fs := []field{{"ids", &s.DeckIDs}}
	if m.Header.Format >= slotsFormat {
		// The slot prints come early, so that the load makes the print
		// slots while the rest downloads.
		fs = append(fs, slotPrint)
	}
	fs = append(fs, p.nameFields(m)...)
	fs = append(fs, []field{
		{"expansion", &s.Expansion},
		{"deckhouses", &s.DeckHouses},
		{"seen", &s.Seen},
		{"fetched", &s.Fetched},
	}...)
	for _, st := range m.Stats {
		c := s.stats[st.Name]
		if st.Wide {
			fs = append(fs, field{"stat." + st.Name, &c.wide})
		} else {
			fs = append(fs, field{"stat." + st.Name, &c.narrow})
		}
	}
	if m.Header.Format < slotsFormat {
		fs = append(fs,
			slotPrint,
			field{"printslots", &s.PrintSlots},
		)
	}
	fs = append(fs, field{"legacy", &p.legacy})
	if m.Header.Format >= pairsFormat {
		fs = append(fs, field{"prophecypairs", &p.pairs})
	}
	if m.Header.Format >= uniqueFormat {
		fs = append(fs, field{"unique", &p.unique})
	}
	for _, k := range m.Icons {
		bms := s.Bonus[k]
		fs = append(fs, field{"bonus." + k, &bms})
		s.Bonus[k] = bms
	}
	if m.Header.Format >= wordsFormat {
		fs = append(fs,
			field{"layout", &b.layout.code},
			field{"copies.amber", &b.copies.amber},
			field{"copies.sets", &p.sets},
			field{"twins.pairs", &b.twinPairs},
		)
	}
	fs = append(fs,
		field{"accolades", &s.AccoladeDecks},
		field{"bonusorder.slots", &p.bonusSlot},
		field{"bonusorder.idx", &p.bonusIdx},
		field{"housebm", &b.houseBM},
		field{"setbm", &p.setBMs},
	)
	if m.Header.Format < wordsFormat {
		fs = append(fs, field{"allslots", &p.allSlots})
	}
	return fs
}

// nameFields returns the columns of the deck names, and the deck lookup.
func (p *sectionParts) nameFields(m *meta4) []field {
	s, b := p.s, p.b
	if m.Header.Format >= wordsFormat {
		return []field{
			{"word.key.data", &b.words.keys.Data},
			{"word.key.refs", &b.words.keys.Refs},
			{"word.raw.data", &b.words.raw.Data},
			{"word.raw.refs", &b.words.raw.Refs},
			{"word.form", &b.words.form},
			{"name.words", &b.words.tokens},
			{"lookup", &b.lookup},
			{"name.order", &b.perm},
			{"name.same", (*[]uint64)(&b.same)},
		}
	}
	fs := []field{
		{"name.data", &s.NameCol.Data},
		{"name.refs", &s.NameCol.Refs},
		{"fold.data", &b.folded.Data},
		{"fold.refs", &b.folded.Refs},
		{"lookup", &b.lookup},
		{"namerank", &b.nameRank},
	}
	if m.Header.Format >= keysFormat {
		fs = append(fs,
			field{"keyed", &p.keyed},
			field{"key.data", &b.keys.keys.Data},
			field{"key.refs", &b.keys.keys.Refs},
		)
	}
	return fs
}

// kindOf returns the kind and the length of a column, and the raw size of
// one value (0 for bitmaps).
func kindOf(ref any) (kind, n, size int) {
	switch r := ref.(type) {
	case *slotLoader:
		return kindU16, r.c.slots, 2
	case *[]uint8:
		return kindU8, len(*r), 1
	case *[]uint16:
		return kindU16, len(*r), 2
	case *[]uint32:
		return kindU32, len(*r), 4
	case *[]uint64:
		return kindU64, len(*r), 8
	case *[][16]byte:
		return kindID, len(*r), 16
	case *[]*roaring.Bitmap:
		return kindBitmaps, len(*r), 0
	}
	panic(fmt.Sprintf("deckindex: no kind for %T", ref))
}

// writeSections writes the index in format version, from sectionsFormat.
func (x *Index) writeSections(w io.Writer, version int) error {
	s := x.s
	s.stats = map[string]*column{}
	m := meta4{
		Header:      s.Header,
		Cards:       s.Cards,
		Sets:        s.Sets,
		Labels:      s.Labels,
		Prints:      s.Prints,
		Houses:      s.Houses,
		Accolades:   s.Accolades,
		BonusOrders: s.BonusOrders,
		Icons:       slices.Sorted(maps.Keys(s.Bonus)),
		SetKeys:     slices.Sorted(maps.Keys(x.setBM)),
	}
	m.Variants, m.IconOrders = x.variantRows()
	m.Packets = x.packetRows()
	m.Header.Format = version
	s.SlotPrint = x.slotPrints()
	m.PrintSlots = x.printCount()
	if version < slotsFormat {
		s.PrintSlots = x.printBitmaps()
	}
	for _, k := range slices.Sorted(maps.Keys(x.s.stats)) {
		c := x.s.stats[k]
		// A copy of the column, so fields does not change the index.
		s.stats[k] = &column{narrow: c.bytes(), wide: c.wide}
		m.Stats = append(m.Stats, statMeta{Name: k, Wide: c.wide != nil})
	}
	// A loaded index has packed columns: the file has every value.
	s.Seen = x.s.seenValues()
	b := &built{lookup: x.byID.sorted, houseBM: x.houseBM}
	if len(x.byID.added) > 0 {
		b.lookup = newDeckLookup(s.DeckIDs).sorted
	}
	p := &sectionParts{s: &s, b: b, legacy: []*roaring.Bitmap{legacyOf(&s)}}
	p.pairs = []*roaring.Bitmap{pairsOf(&s)}
	p.unique = []*roaring.Bitmap{uniqueOf(&s)}
	if version >= wordsFormat {
		if err := x.writeWords(p, &m); err != nil {
			return err
		}
	} else {
		s.NameCol = x.nameStrings()
		b.folded = x.foldedNames()
		b.nameRank = x.writeRanks(&b.folded)
		b.keys = buildKeys(&b.folded)
		p.keyed = []*roaring.Bitmap{b.keys.keyed}
		p.allSlots = []*roaring.Bitmap{x.copySlots()}
	}
	for _, k := range m.SetKeys {
		p.setBMs = append(p.setBMs, x.setBM[k])
	}
	p.bonusSlot, p.bonusIdx = bonusOrderColumns(s.BonusOrder)
	fs := p.fields(&m)
	for i, f := range fs {
		kind, n, size := kindOf(f.ref)
		m.Columns = append(m.Columns, colMeta{Name: f.name, Kind: kind, Len: n})
		m.Sections = append(m.Sections, splitColumn(i, f.ref, n, size)...)
	}

	if _, err := w.Write(sectionMagic); err != nil {
		return err
	}
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedBestCompression))
	if err != nil {
		return err
	}
	defer func() { _ = enc.Close() }()
	var raw bytes.Buffer
	if err := gob.NewEncoder(&raw).Encode(&m); err != nil {
		return fmt.Errorf("deckindex: encode: %w", err)
	}
	if err := writeFrame(w, enc, raw.Bytes()); err != nil {
		return err
	}
	var buf []byte
	for _, sec := range m.Sections {
		buf = appendValues(buf[:0], fs[sec.Col].ref, sec.Start, sec.Count)
		if err := writeFrame(w, enc, buf); err != nil {
			return err
		}
	}
	return nil
}

// writeWords makes the parts of wordsFormat.
func (x *Index) writeWords(p *sectionParts, m *meta4) error {
	b := p.b
	words, err := newNameWords(len(x.s.DeckIDs), func(d int) string { return x.name(uint32(d)) })
	if err != nil {
		return err
	}
	words.keys, words.raw = words.keys.unpacked(), words.raw.unpacked()
	b.words, m.Forms = words, words.forms
	order := x.byName
	if !order.ok() || !order.unranked.IsEmpty() {
		folded := x.foldedNames()
		order = newNameOrder(nameRanks(&folded), len(x.s.DeckIDs))
	}
	b.perm, b.same = order.perm, order.same
	b.layout, m.Layouts = x.layout, x.layout.ends
	b.copies = x.copies
	p.sets = []*roaring.Bitmap{x.copies.outside, x.copies.wrong, x.twins.all}
	b.twinPairs = x.twinPairs()
	return nil
}

// splitColumn returns the sections of a column of n values.
func splitColumn(col int, ref any, n, size int) []secMeta {
	var out []secMeta
	if size > 0 {
		per := max(1, sectionBytes/size)
		for i := 0; i < n; i += per {
			out = append(out, secMeta{Col: col, Start: i, Count: min(per, n-i)})
		}
		return out
	}
	bms := *ref.(*[]*roaring.Bitmap)
	start, bytes := 0, 0
	for i, bm := range bms {
		if bm != nil {
			bytes += int(bm.GetSerializedSizeInBytes())
		}
		if bytes >= sectionBytes {
			out = append(out, secMeta{Col: col, Start: start, Count: i + 1 - start})
			start, bytes = i+1, 0
		}
	}
	if start < n {
		out = append(out, secMeta{Col: col, Start: start, Count: n - start})
	}
	return out
}

// writeFrame writes the compressed length and then one zstd frame.
func writeFrame(w io.Writer, enc *zstd.Encoder, raw []byte) error {
	frame := enc.EncodeAll(raw, nil)
	var n [8]byte
	binary.LittleEndian.PutUint64(n[:], uint64(len(frame)))
	if _, err := w.Write(n[:]); err != nil {
		return err
	}
	_, err := w.Write(frame)
	return err
}

// appendValues appends count values of a column from start, little endian.
// A bitmap is its length (4 bytes) and its portable form.
func appendValues(buf []byte, ref any, start, count int) []byte {
	switch r := ref.(type) {
	case *[]uint8:
		return append(buf, (*r)[start:start+count]...)
	case *[]uint16:
		for _, v := range (*r)[start : start+count] {
			buf = binary.LittleEndian.AppendUint16(buf, v)
		}
	case *[]uint32:
		for _, v := range (*r)[start : start+count] {
			buf = binary.LittleEndian.AppendUint32(buf, v)
		}
	case *[]uint64:
		for _, v := range (*r)[start : start+count] {
			buf = binary.LittleEndian.AppendUint64(buf, v)
		}
	case *[][16]byte:
		for _, v := range (*r)[start : start+count] {
			buf = append(buf, v[:]...)
		}
	case *[]*roaring.Bitmap:
		for _, bm := range (*r)[start : start+count] {
			if bm == nil {
				bm = roaring.New()
			}
			b, err := bm.ToBytes()
			if err != nil {
				// ToBytes writes to memory: it does not fail.
				panic(err)
			}
			buf = binary.LittleEndian.AppendUint32(buf, uint32(len(b)))
			buf = append(buf, b...)
		}
	}
	return buf
}

// sectionReader reads the frames of format 4.
type sectionReader struct {
	r *bufio.Reader
}

// frame reads the next compressed frame.
func (sr sectionReader) frame() ([]byte, error) {
	var n [8]byte
	if _, err := io.ReadFull(sr.r, n[:]); err != nil {
		return nil, err
	}
	size := binary.LittleEndian.Uint64(n[:])
	if size > maxFrame {
		return nil, fmt.Errorf("deckindex: frame of %d bytes", size)
	}
	b := make([]byte, size)
	if _, err := io.ReadFull(sr.r, b); err != nil {
		return nil, err
	}
	return b, nil
}

// meta reads the meta frame and checks the columns.
func (sr sectionReader) meta(dec *zstd.Decoder) (*meta4, error) {
	f, err := sr.frame()
	if err != nil {
		return nil, err
	}
	raw, err := dec.DecodeAll(f, nil)
	if err != nil {
		return nil, err
	}
	var m meta4
	if err := gob.NewDecoder(bytes.NewReader(raw)).Decode(&m); err != nil {
		return nil, err
	}
	if m.Header.Format < sectionsFormat || m.Header.Format > format {
		return nil, fmt.Errorf("%w %d", ErrFormat, m.Header.Format)
	}
	for _, sec := range m.Sections {
		if sec.Col < 0 || sec.Col >= len(m.Columns) || sec.Start < 0 || sec.Count < 0 ||
			sec.Start+sec.Count > m.Columns[sec.Col].Len {
			return nil, errors.New("deckindex: a section is outside its column")
		}
	}
	return &m, nil
}

// readSections reads a snapshot of format 4 or 5, after sectionMagic. The
// workers decompress and decode the sections while the reader reads the
// next ones.
func readSections(br *bufio.Reader) (snapshot, *built, error) {
	sr := sectionReader{r: br}
	dec, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true))
	if err != nil {
		return snapshot{}, nil, err
	}
	defer dec.Close()
	m, err := sr.meta(dec)
	if err != nil {
		return snapshot{}, nil, fmt.Errorf("deckindex: decode: %w", err)
	}
	s := snapshot{
		Header:      m.Header,
		Cards:       m.Cards,
		Sets:        bySetNumber(m.Sets),
		Labels:      m.Labels,
		Prints:      m.Prints,
		Houses:      m.Houses,
		Accolades:   m.Accolades,
		BonusOrders: m.BonusOrders,
		stats:       map[string]*column{},
		Bonus:       map[string][]*roaring.Bitmap{},
		variants:    m.Variants,
		iconOrders:  m.IconOrders,
		packets:     m.Packets,
	}
	for _, st := range m.Stats {
		s.stats[st.Name] = &column{}
	}
	b := &built{}
	p := &sectionParts{s: &s, b: b}
	if m.Header.Format >= wordsFormat {
		b.words = &nameWords{forms: m.Forms}
		b.layout = &podLayout{ends: m.Layouts}
	}
	for _, c := range m.Columns {
		if c.Name == "slotprint" {
			p.slots = newSlotLoader(c.Len, printLimit(m))
		}
	}
	fs := p.fields(m)
	if len(fs) != len(m.Columns) {
		return snapshot{}, nil, errors.New("deckindex: the columns differ from the meta")
	}
	for i, f := range fs {
		c := m.Columns[i]
		if kind, _, _ := kindOf(f.ref); c.Name != f.name || c.Kind != kind {
			return snapshot{}, nil, fmt.Errorf(
				"deckindex: column %d is %s, want %s",
				i,
				c.Name,
				f.name,
			)
		}
		spare := allocSpare
		if strings.HasPrefix(f.name, "word.") || strings.HasPrefix(f.name, "name.") {
			// A new name does not go in these columns.
			spare = 0
		}
		alloc(f.ref, c.Len, spare)
	}
	if err := decodeSections(sr, m, fs); err != nil {
		return snapshot{}, nil, fmt.Errorf("deckindex: decode: %w", err)
	}
	if p.slots == nil {
		return snapshot{}, nil, errors.New("deckindex: no slot prints")
	}
	if b.chunks, err = p.slots.slots(); err != nil {
		return snapshot{}, nil, err
	}
	// The bonus lists are values in the map: fields read them into its
	// own slices.
	for _, k := range m.Icons {
		s.Bonus[k] = bitmapsField(fs, "bonus."+k)
	}
	if err := p.finish(m); err != nil {
		return snapshot{}, nil, err
	}
	return s, b, nil
}

// printLimit returns the number of prints that can have slots. A snapshot
// from slotsFormat leaves the print slots out: they are 40% of its bytes, and
// the slot prints hold the same facts.
func printLimit(m *meta4) int {
	if m.Header.Format >= slotsFormat {
		return m.PrintSlots
	}
	for _, c := range m.Columns {
		if c.Name == "printslots" {
			return c.Len
		}
	}
	return 0
}

// bitmapsField returns the bitmaps of a named field.
func bitmapsField(fs []field, name string) []*roaring.Bitmap {
	for _, f := range fs {
		if f.name == name {
			if r, ok := f.ref.(*[]*roaring.Bitmap); ok {
				return *r
			}
		}
	}
	return nil
}

// finish moves the read columns to their places in the snapshot.
func (p *sectionParts) finish(m *meta4) error {
	s, b := p.s, p.b
	if len(p.legacy) != 1 || len(p.setBMs) != len(m.SetKeys) ||
		len(p.bonusSlot) != len(p.bonusIdx) {
		return errors.New("deckindex: bad bitmap counts")
	}
	s.Legacy = p.legacy[0]
	s.ProphecyPairs = roaring.New()
	if m.Header.Format >= pairsFormat {
		if len(p.pairs) != 1 {
			return errors.New("deckindex: bad bitmap counts")
		}
		s.ProphecyPairs = p.pairs[0]
	}
	s.Unique = roaring.New()
	if m.Header.Format >= uniqueFormat {
		if len(p.unique) != 1 {
			return errors.New("deckindex: bad bitmap counts")
		}
		s.Unique = p.unique[0]
	}
	if m.Header.Format >= keysFormat && m.Header.Format < wordsFormat {
		if len(p.keyed) != 1 || int(p.keyed[0].GetCardinality()) != b.keys.keys.Len() {
			return errors.New("deckindex: the name keys differ in length")
		}
		b.keys.keyed = p.keyed[0]
	}
	b.setBM = make(map[uint16]*roaring.Bitmap, len(m.SetKeys))
	for i, k := range m.SetKeys {
		b.setBM[k] = p.setBMs[i]
	}
	s.BonusOrder = make(map[uint32]uint16, len(p.bonusSlot))
	for i, slot := range p.bonusSlot {
		s.BonusOrder[slot] = p.bonusIdx[i]
	}
	n := len(s.DeckIDs)
	if len(b.lookup) != n || len(b.houseBM) != len(s.Houses) {
		return errors.New("deckindex: the built columns differ in length")
	}
	if m.Header.Format >= wordsFormat {
		return p.finishWords(n)
	}
	if s.NameCol.Len() != n || b.folded.Len() != n {
		return errors.New("deckindex: the built columns differ in length")
	}
	return nil
}

// finishWords moves the columns of wordsFormat to their places.
func (p *sectionParts) finishWords(n int) error {
	b := p.b
	if len(p.sets) != 3 || len(b.perm) != n || len(b.same) != (n+63)/64 ||
		len(b.layout.code) != n || len(b.twinPairs)%2 != 0 {
		return errors.New("deckindex: the built columns differ in length")
	}
	for _, c := range b.layout.code {
		if c != podMixed && int(c) >= len(b.layout.ends) {
			return errors.New("deckindex: a pod layout is outside the layouts")
		}
	}
	// A search reads these decks without a check.
	outside := func(d uint32) bool { return int(d) >= n }
	if slices.ContainsFunc(b.perm, outside) || slices.ContainsFunc(b.twinPairs, outside) {
		return errors.New("deckindex: a deck of a built column is outside the decks")
	}
	b.copies.outside, b.copies.wrong, b.twins = p.sets[0], p.sets[1], p.sets[2]
	b.words.base, b.words.n = n, n
	return b.words.finish()
}

// alloc makes the slice of a column of n values.
func alloc(ref any, n, spare int) {
	// Leave room to grow: without it the first delta Apply after a load
	// copies every column, which is most of the heap.
	c := n + min(n/16, spare)
	switch r := ref.(type) {
	case *slotLoader:
		// The loader has its chunks.
	case *[]uint8:
		*r = make([]uint8, n, c)
	case *[]uint16:
		*r = make([]uint16, n, c)
	case *[]uint32:
		*r = make([]uint32, n, c)
	case *[]uint64:
		*r = make([]uint64, n, c)
	case *[][16]byte:
		*r = make([][16]byte, n, c)
	case *[]*roaring.Bitmap:
		*r = make([]*roaring.Bitmap, n, c)
	}
}

// allocSpare is the most spare values that alloc gives a column.
const allocSpare = 1 << 16

// job is one section to decode.
type job struct {
	sec   secMeta
	frame []byte
}

// decodeSections reads the sections and decodes them on several
// goroutines. Each section fills its own range of a column.
func decodeSections(sr sectionReader, m *meta4, fs []field) error {
	workers := max(2, runtime.GOMAXPROCS(0))
	jobs := make(chan job, workers)
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		first   error
		stopped = make(chan struct{})
	)
	fail := func(err error) {
		mu.Lock()
		defer mu.Unlock()
		if first == nil {
			first = err
			close(stopped)
		}
	}
	for range workers {
		wg.Go(func() {
			dec, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1),
				zstd.WithDecoderLowmem(true))
			if err != nil {
				fail(err)
				return
			}
			defer dec.Close()
			var raw []byte
			for j := range jobs {
				if raw, err = dec.DecodeAll(j.frame, raw[:0]); err != nil {
					fail(err)
					continue
				}
				if err := decodeValues(
					raw,
					fs[j.sec.Col].ref,
					j.sec.Start,
					j.sec.Count,
				); err != nil {
					fail(fmt.Errorf("%s: %w", fs[j.sec.Col].name, err))
					continue
				}
			}
		})
	}
	var err error
	for _, sec := range m.Sections {
		var f []byte
		if f, err = sr.frame(); err != nil {
			break
		}
		select {
		case jobs <- job{sec: sec, frame: f}:
		case <-stopped:
		}
		if isClosed(stopped) {
			break
		}
	}
	close(jobs)
	wg.Wait()
	if first != nil {
		return first
	}
	return err
}

func isClosed(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// decodeValues decodes count values of a column from start.
func decodeValues(raw []byte, ref any, start, count int) error {
	_, _, size := kindOf(ref)
	if size > 0 && len(raw) != count*size {
		return fmt.Errorf("section of %d bytes, want %d", len(raw), count*size)
	}
	switch r := ref.(type) {
	case *slotLoader:
		return r.add(raw, start)
	case *[]uint8:
		copy((*r)[start:start+count], raw)
	case *[]uint16:
		dst := (*r)[start : start+count]
		for i := range dst {
			dst[i] = binary.LittleEndian.Uint16(raw[2*i:])
		}
	case *[]uint32:
		dst := (*r)[start : start+count]
		for i := range dst {
			dst[i] = binary.LittleEndian.Uint32(raw[4*i:])
		}
	case *[]uint64:
		dst := (*r)[start : start+count]
		for i := range dst {
			dst[i] = binary.LittleEndian.Uint64(raw[8*i:])
		}
	case *[][16]byte:
		dst := (*r)[start : start+count]
		for i := range dst {
			copy(dst[i][:], raw[16*i:])
		}
	case *[]*roaring.Bitmap:
		dst := (*r)[start : start+count]
		for i := range dst {
			if len(raw) < 4 {
				return errors.New("short bitmap section")
			}
			n := int(binary.LittleEndian.Uint32(raw))
			if len(raw) < 4+n {
				return errors.New("short bitmap")
			}
			bm := roaring.New()
			if err := bm.UnmarshalBinary(raw[4 : 4+n]); err != nil {
				return err
			}
			dst[i] = bm
			raw = raw[4+n:]
		}
	}
	return nil
}

// loadIDsSections reads the header and the deck IDs of format 4, and stops
// after them.
func loadIDsSections(br *bufio.Reader) (Header, [][16]byte, error) {
	sr := sectionReader{r: br}
	dec, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true))
	if err != nil {
		return Header{}, nil, err
	}
	defer dec.Close()
	m, err := sr.meta(dec)
	if err != nil {
		return Header{}, nil, fmt.Errorf("deckindex: decode: %w", err)
	}
	var ids [][16]byte
	if len(m.Columns) == 0 || m.Columns[0].Name != "ids" {
		return Header{}, nil, errors.New("deckindex: no deck IDs")
	}
	alloc(&ids, m.Columns[0].Len, 0)
	for _, sec := range m.Sections {
		if sec.Col != 0 {
			break
		}
		f, err := sr.frame()
		if err != nil {
			return Header{}, nil, err
		}
		raw, err := dec.DecodeAll(f, nil)
		if err != nil {
			return Header{}, nil, err
		}
		if err := decodeValues(raw, &ids, sec.Start, sec.Count); err != nil {
			return Header{}, nil, err
		}
	}
	return m.Header, ids, nil
}
