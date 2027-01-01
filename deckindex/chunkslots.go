package deckindex

import (
	"errors"
	"math/bits"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/RoaringBitmap/roaring/v2"
)

// chunkSlots holds the print of each slot of an index, and the slots of
// each print, in one structure.
//
// A chunk is 65,536 slots, the range of one roaring container. An entry is
// the slots of one print in one chunk. The entries of a chunk are in the
// order of their prints, and the values of an entry are the low 16 bits of
// its slots in their order.
//
// The full catalog has 4.9 million entries and 131 million slots with a
// print: 288 MiB. The column of the slot prints (282 MiB) and the slot
// bitmaps of the prints (288 MiB) had the same content twice.
//
//   - The slots of a print: in says which chunks have the print, and a
//     search finds its entry in each of them.
//   - The print of a slot: table decodes the chunk of the slot to one
//     value for each slot, and keeps the last tables.
//
// Apply changes the decoded chunk of a deck that gets other cards, and
// makes the entries of each changed chunk one time, after its last row.
type chunkSlots struct {
	// slots is the number of slots, and prints the number of prints.
	slots, prints int
	chunks        []slotChunk
	// in has one row of width words for each print, with one bit for each
	// chunk. A bit is set if the chunk has the print, or had it before a
	// change.
	in    []uint64
	width int
	// tables has the last decoded chunks, by the low bits of the chunk.
	tables [tableCount]atomic.Pointer[slotTable]
	// dirty has the decoded chunks that set changed: flush makes their
	// entries. Only Apply has dirty chunks, and it has none when it ends.
	dirty map[int][]uint16
	// pins has the prints of the slots of the known decks of an apply, by
	// deck: pin. scratch is the decoded chunk scratchOf, for pin.
	pins      map[uint32]*[Stride]uint16
	scratch   []uint16
	scratchOf int
	enc       chunkEncoder
}

// slotChunk is one chunk. An entry is its print in the high 16 bits, and
// the place of its first value in vals in the low 16 bits: the search of a
// print then reads the place from the same memory. gen counts the changes.
type slotChunk struct {
	entries []uint32
	vals    []uint16
	gen     uint32
}

// slotTable is a decoded chunk: the print of each slot, plus 1.
type slotTable struct {
	chunk  int
	gen    uint32
	prints []uint16
}

const (
	// chunkBits is the number of low bits of a slot in one container.
	chunkBits = 16
	chunkSize = 1 << chunkBits
	// tableCount is the number of decoded chunks that stay in memory:
	// 128 KiB each. A page of decks in the order of their registration
	// reads one or two chunks.
	tableCount = 8
	// portableCookie starts a roaring bitmap without run containers.
	portableCookie = 12346
	// portableHead is the size of the cookie and the container count, and
	// portableEntry the size of the key, the count and the offset of one
	// container.
	portableHead  = 8
	portableEntry = 8
	// spareChunks is the room of a row of in for new chunks: 64 chunks are
	// 104,000 decks.
	spareChunks = 64
	// dirtyMax is the largest number of changed chunks that wait for
	// flush: 4 MiB of decoded chunks. The new decks of a delta are in one
	// or two chunks.
	dirtyMax = 32
)

// chunkEncoder has the buffers that make a chunk from its slot prints.
type chunkEncoder struct {
	// n is the number of slots of each print in the chunk, and then the
	// place of its next value.
	n []uint32
	// seen is a bitset of the prints of the chunk.
	seen []uint64
}

// newChunkSlots makes the chunk slots of the slot prints. No print is at
// or over limit.
func newChunkSlots(slotPrint []uint16, limit int) (*chunkSlots, error) {
	c := emptyChunkSlots(len(slotPrint), limit)
	for k := range c.chunks {
		table := slotPrint[k*chunkSize : min((k+1)*chunkSize, len(slotPrint))]
		if err := c.load(k, table); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// emptyChunkSlots returns the chunk slots of n slots, before load.
func emptyChunkSlots(n, limit int) *chunkSlots {
	chunks := (n + chunkSize - 1) / chunkSize
	c := &chunkSlots{
		slots:     n,
		chunks:    make([]slotChunk, chunks),
		width:     (chunks + spareChunks + 63) / 64,
		scratchOf: -1,
	}
	c.addPrints(limit)
	return c
}

// load makes chunk k from the prints of its slots.
func (c *chunkSlots) load(k int, table []uint16) error {
	for _, p := range table {
		if int(p) > c.prints {
			return errors.New("deckindex: a slot print is outside the prints")
		}
	}
	c.chunks[k] = c.encode(k, table)
	return nil
}

// addPrints makes room for n prints.
func (c *chunkSlots) addPrints(n int) {
	if n <= c.prints {
		return
	}
	c.prints = n
	c.in = append(c.in, make([]uint64, n*c.width-len(c.in))...)
	c.enc.n = append(c.enc.n, make([]uint32, n-len(c.enc.n))...)
	c.enc.seen = append(c.enc.seen, make([]uint64, (n+63)/64-len(c.enc.seen))...)
}

// addChunks makes room for n chunks.
func (c *chunkSlots) addChunks(n int) {
	for len(c.chunks) < n {
		c.chunks = append(c.chunks, slotChunk{})
	}
	if n <= c.width*64 {
		return
	}
	width := (n + spareChunks + 63) / 64
	in := make([]uint64, c.prints*width)
	for p := range c.prints {
		copy(in[p*width:], c.in[p*c.width:(p+1)*c.width])
	}
	c.in, c.width = in, width
}

// encode makes chunk k from the print of each of its slots, plus 1. The
// prints are under c.prints.
func (c *chunkSlots) encode(k int, table []uint16) slotChunk {
	e := &c.enc
	entries, vals := 0, 0
	for _, p := range table {
		if p == 0 {
			continue
		}
		if e.n[p-1] == 0 {
			e.seen[(p-1)>>6] |= 1 << ((p - 1) & 63)
			entries++
		}
		e.n[p-1]++
		vals++
	}
	ch := slotChunk{
		entries: make([]uint32, 0, entries),
		vals:    make([]uint16, vals),
		gen:     c.chunks[k].gen + 1,
	}
	start := uint32(0)
	for w, word := range e.seen {
		for word != 0 {
			p := w<<6 | bits.TrailingZeros64(word)
			word &= word - 1
			ch.entries = append(ch.entries, uint32(p)<<16|start)
			c.in[p*c.width+k>>6] |= 1 << (k & 63)
			// n is now the place of the next value of the print.
			start, e.n[p] = start+e.n[p], start
		}
		e.seen[w] = 0
	}
	for low, p := range table {
		if p == 0 {
			continue
		}
		ch.vals[e.n[p-1]] = uint16(low)
		e.n[p-1]++
	}
	for _, entry := range ch.entries {
		e.n[entry>>16] = 0
	}
	return ch
}

// entry returns the values of entry i.
func (ch *slotChunk) entry(i int) []uint16 {
	start := ch.entries[i] & 0xffff
	if i+1 < len(ch.entries) {
		return ch.vals[start : ch.entries[i+1]&0xffff]
	}
	return ch.vals[start:]
}

// decode writes the print of each slot of the chunk, plus 1, to table. The
// table has chunkSize values.
func (ch *slotChunk) decode(table []uint16) {
	clear(table)
	for i, entry := range ch.entries {
		p := uint16(entry>>16) + 1
		for _, low := range ch.entry(i) {
			table[low] = p
		}
	}
}

// table returns the decoded chunk k. The caller must not change it.
func (c *chunkSlots) table(k int) []uint16 {
	if len(c.dirty) > 0 {
		if t, ok := c.dirty[k]; ok {
			return t
		}
	}
	cell := &c.tables[k%tableCount]
	ch := &c.chunks[k]
	if t := cell.Load(); t != nil && t.chunk == k && t.gen == ch.gen {
		return t.prints
	}
	t := &slotTable{chunk: k, gen: ch.gen, prints: make([]uint16, chunkSize)}
	ch.decode(t.prints)
	cell.Store(t)
	return t.prints
}

// print returns the print of a slot, plus 1, or 0 for a slot without a
// print.
func (c *chunkSlots) print(slot uint32) uint16 {
	if len(c.pins) > 0 {
		if p, ok := c.pins[slot/Stride]; ok {
			return p[slot%Stride]
		}
	}
	if int(slot) >= c.slots {
		return 0
	}
	return c.table(int(slot >> chunkBits))[slot&(chunkSize-1)]
}

// tablePool has tables for the decode of a chunk that read does not keep.
var tablePool = sync.Pool{New: func() any { return new([chunkSize]uint16) }}

// read writes the print of each slot from slot, plus 1, to out.
//
// It is for the slots of one deck. A page of decks in the order of their
// names has each deck in another chunk, so read keeps no decoded chunk: it
// decodes to a table of the pool, which makes no garbage.
func (c *chunkSlots) read(slot uint32, out []uint16) {
	clear(out)
	if p, ok := c.pins[slot/Stride]; ok && slot%Stride == 0 {
		copy(out, p[:])
		return
	}
	end := min(int(slot)+len(out), c.slots)
	for at := int(slot); at < end; {
		k := at >> chunkBits
		n := min(end, (k+1)<<chunkBits) - at
		low := at & (chunkSize - 1)
		part := out[at-int(slot):][:n]
		if t, ok := c.dirty[k]; ok {
			copy(part, t[low:])
		} else if t := c.tables[k%tableCount].Load(); t != nil && t.chunk == k && t.gen == c.chunks[k].gen {
			copy(part, t.prints[low:])
		} else {
			t, ok := tablePool.Get().(*[chunkSize]uint16)
			if !ok {
				t = new([chunkSize]uint16)
			}
			c.chunks[k].decode(t[:])
			copy(part, t[low:])
			tablePool.Put(t)
		}
		at += n
	}
}

// pin reads the prints of the slots of deck d one time for all the reads
// of an apply: done removes them. The caller holds the write lock.
//
// A row of a known deck reads its slots for the unique marks, for the
// prophecy order and for the test of its cards, and the end of the apply
// reads them again. The decode of the chunk of a deck takes 40 µs, and the
// known decks of a delta are in many chunks.
func (c *chunkSlots) pin(d uint32) {
	if c == nil {
		return
	}
	if _, ok := c.pins[d]; ok {
		return
	}
	p := new([Stride]uint16)
	first := int(d) * Stride
	end := min(first+Stride, c.slots)
	for at := first; at < end; {
		k := at >> chunkBits
		n := min(end, (k+1)<<chunkBits) - at
		low := at & (chunkSize - 1)
		table, changed := c.dirty[k]
		if !changed {
			if k != c.scratchOf {
				if c.scratch == nil {
					c.scratch = make([]uint16, chunkSize)
				}
				c.chunks[k].decode(c.scratch)
				c.scratchOf = k
			}
			table = c.scratch
		}
		copy(p[at-first:], table[low:low+n])
		at += n
	}
	if c.pins == nil {
		c.pins = map[uint32]*[Stride]uint16{}
	}
	c.pins[d] = p
}

// done ends an apply: it makes the entries of the changed chunks, and
// removes the pins.
func (c *chunkSlots) done() {
	if c == nil {
		return
	}
	c.flush()
	clear(c.pins)
}

// set changes the prints of the slots from slot, and reports whether a
// slot got another print. Each value is a print plus 1, or 0. The caller
// holds the write lock of the index, and calls done before it releases
// the lock.
func (c *chunkSlots) set(slot uint32, prints []uint16) bool {
	if p, ok := c.pins[slot/Stride]; ok && slot%Stride == 0 && len(prints) == Stride {
		// Most rows of a delta are a new fetch of a known deck with the
		// same cards: the pin shows that, and no chunk changes.
		if slices.Equal(p[:], prints) {
			return false
		}
		copy(p[:], prints)
	}
	for _, p := range prints {
		c.addPrints(int(p))
	}
	end := int(slot) + len(prints)
	c.slots = max(c.slots, end)
	c.addChunks((end + chunkSize - 1) >> chunkBits)
	changed := false
	for at := int(slot); at < end; {
		k := at >> chunkBits
		n := min(end, (k+1)<<chunkBits) - at
		low := at & (chunkSize - 1)
		if table := c.table(k); !slices.Equal(table[low:low+n], prints[:n]) {
			// No reader has the table: the caller holds the write lock.
			copy(table[low:], prints[:n])
			if c.dirty == nil {
				c.dirty = map[int][]uint16{}
			}
			c.dirty[k] = table
			changed = true
		}
		prints, at = prints[n:], at+n
	}
	if len(c.dirty) > dirtyMax {
		c.flush()
	}
	return changed
}

// flush makes the entries of the chunks that set changed. A new deck
// changes the last chunk, and the entries of a full chunk take 0.3 ms: one
// time for the rows of an apply, and not one time for each row.
func (c *chunkSlots) flush() {
	if c == nil || len(c.dirty) == 0 {
		return
	}
	for k, table := range c.dirty {
		c.chunks[k] = c.encode(k, table)
		c.tables[k%tableCount].Store(&slotTable{chunk: k, gen: c.chunks[k].gen, prints: table})
	}
	clear(c.dirty)
	c.scratchOf = -1
}

// decodeTo writes the print of each slot of chunk k, plus 1, to table: the
// table has chunkSize values.
func (c *chunkSlots) decodeTo(k int, table []uint16) {
	if t, ok := c.dirty[k]; ok {
		copy(table, t)
		return
	}
	c.chunks[k].decode(table)
}

// flat returns the print of each slot, plus 1: the column of the slot
// prints of a snapshot.
func (c *chunkSlots) flat(spare int) []uint16 {
	out := make([]uint16, c.slots, c.slots+spare)
	table := make([]uint16, chunkSize)
	for k := range c.chunks {
		c.decodeTo(k, table)
		copy(out[k<<chunkBits:], table)
	}
	return out
}

// row returns the chunk bits of print p.
func (c *chunkSlots) row(p int) []uint64 {
	if c == nil || p < 0 || p >= c.prints {
		return nil
	}
	return c.in[p*c.width : (p+1)*c.width]
}

// rows returns the number of chunks of print p, or a few more after a
// change.
func (c *chunkSlots) rows(p int) int {
	n := 0
	for _, w := range c.row(p) {
		n += bits.OnesCount64(w)
	}
	return n
}

// walkRows is the number of entries from which eachChunk reads every entry
// of every chunk. The search of an entry takes about 50 ns, and the pass
// over the 4.9 million entries 3 ms. A variable, so that a test can read a
// small fixture both ways.
var walkRows = 64_000

// eachChunk calls f for each chunk with entries of the prints: the places
// of these entries in the chunk. The chunks come in their order, and f must
// not keep the places.
//
// The entries and the values of one chunk are together in the memory, so a
// pass in the order of the chunks reads them from the processor cache. A
// pass in the order of the prints would read each chunk again for each
// print.
func (c *chunkSlots) eachChunk(prints []int, f func(k int, entries []uint32)) {
	c.flush()
	rows := 0
	for _, p := range prints {
		rows += c.rows(p)
	}
	if rows >= walkRows {
		match := c.match(prints)
		var entries []uint32
		for k := range c.chunks {
			entries = entries[:0]
			for i, entry := range c.chunks[k].entries {
				if match[entry>>16] {
					entries = append(entries, uint32(i))
				}
			}
			if len(entries) > 0 {
				f(k, entries)
			}
		}
		return
	}
	pairs := c.pairs(prints, rows)
	for len(pairs) > 0 {
		k := int(pairs[0] >> 16)
		n := 1
		for n < len(pairs) && int(pairs[n]>>16) == k {
			n++
		}
		// The prints of the chunk are in their order, as its entries are:
		// the search of a print starts at the entry of the print before.
		entries, found, from := c.chunks[k].entries, pairs[:0], 0
		for _, pair := range pairs[:n] {
			at, ok := slices.BinarySearchFunc(entries[from:], uint16(pair),
				func(entry uint32, p uint16) int { return int(entry>>16) - int(p) })
			from += at
			if ok {
				found = append(found, uint32(from))
			}
		}
		if len(found) > 0 {
			f(k, found)
		}
		pairs = pairs[n:]
	}
}

// pairs returns a pair for each chunk of each print, in the order of the
// chunks and then of the prints. A pair is the chunk in the high 16 bits
// and the print in the low 16 bits. rows is the number of pairs.
func (c *chunkSlots) pairs(prints []int, rows int) []uint32 {
	if !slices.IsSorted(prints) {
		prints = slices.Sorted(slices.Values(prints))
	}
	pairs := make([]uint32, 0, rows)
	// at has the number of pairs of the chunk before each chunk, and then
	// the place of the next pair of each chunk.
	at := make([]uint32, len(c.chunks)+1)
	for i, p := range prints {
		if i > 0 && p == prints[i-1] {
			continue
		}
		for w, word := range c.row(p) {
			for ; word != 0; word &= word - 1 {
				k := w<<6 | bits.TrailingZeros64(word)
				pairs = append(pairs, uint32(k)<<16|uint32(p))
				at[k+1]++
			}
		}
	}
	for k := range c.chunks {
		at[k+1] += at[k]
	}
	out := make([]uint32, len(pairs))
	for _, pair := range pairs {
		out[at[pair>>16]] = pair
		at[pair>>16]++
	}
	return out
}

// bitmap returns the slot bitmap of print p: a new bitmap.
func (c *chunkSlots) bitmap(p int) *roaring.Bitmap { return c.join([]int{p}).bitmap() }

// walk calls f with each entry: its print, the first slot of its chunk,
// and its values. The entries come in the order of the chunks.
func (c *chunkSlots) walk(f func(p uint16, base uint32, vals []uint16)) {
	c.flush()
	for k := range c.chunks {
		ch := &c.chunks[k]
		for i, entry := range ch.entries {
			f(uint16(entry>>16), uint32(k)<<chunkBits, ch.entry(i))
		}
	}
}

// slotReader reads the prints of slots in their order. It decodes a chunk
// to its own table, so a pass over many chunks makes no table for each of
// them, as slotPrint does.
type slotReader struct {
	x     *Index
	chunk int
	table []uint16
}

// reader returns a reader of the slot prints. The caller holds a lock of
// the index for the life of the reader, and no slot changes in that time.
func (x *Index) reader() *slotReader { return &slotReader{x: x, chunk: -1} }

// print returns the print of a slot, plus 1, or 0 for a slot without a
// print.
func (r *slotReader) print(slot uint32) uint16 {
	c := r.x.chunks
	if r.x.s.SlotPrint != nil || c == nil {
		return r.x.slotPrint(slot)
	}
	if int(slot) >= c.slots {
		return 0
	}
	if k := int(slot >> chunkBits); k != r.chunk {
		if r.table == nil {
			r.table = make([]uint16, chunkSize)
		}
		c.decodeTo(k, r.table)
		r.chunk = k
	}
	return r.table[slot&(chunkSize-1)]
}

// slotPrint returns the print of a slot, plus 1, or 0 for a slot without
// a print.
func (x *Index) slotPrint(slot uint32) uint16 {
	// An index in the build or in the load has the column of the slot
	// prints.
	if x.s.SlotPrint != nil {
		if int(slot) < len(x.s.SlotPrint) {
			return x.s.SlotPrint[slot]
		}
		return 0
	}
	if x.chunks != nil {
		return x.chunks.print(slot)
	}
	return 0
}

// deckPrints returns the print of each slot of deck d, plus 1, or 0 for a
// slot without a print.
func (x *Index) deckPrints(d uint32) (out [Stride]uint16) {
	if sp := x.s.SlotPrint; sp != nil {
		if first := int(d) * Stride; first < len(sp) {
			copy(out[:], sp[first:])
		}
		return out
	}
	if x.chunks != nil {
		x.chunks.read(d*Stride, out[:])
	}
	return out
}

// setSlots sets the prints of the slots of deck d: a print plus 1 for
// each slot, or 0.
func (x *Index) setSlots(d uint32, prints []uint16) {
	if x.chunks == nil {
		copy(x.s.SlotPrint[d*Stride:], prints)
		return
	}
	x.chunks.set(d*Stride, prints)
	if x.layout != nil {
		x.layout.set(x, d, prints)
	}
}

// slotCount returns the number of slots.
func (x *Index) slotCount() int {
	if x.chunks != nil {
		return x.chunks.slots
	}
	return len(x.s.SlotPrint)
}

// slotPrints returns the column of the slot prints, for a writer of a
// snapshot and for a comparison.
func (x *Index) slotPrints() []uint16 {
	if x.chunks != nil {
		return x.chunks.flat(0)
	}
	return x.s.SlotPrint
}

// printCount returns the number of prints that can have slots.
func (x *Index) printCount() int {
	if x.chunks != nil {
		return x.chunks.prints
	}
	return 0
}

// printBM returns the slot bitmap of print i: a new bitmap.
func (x *Index) printBM(i int) *roaring.Bitmap {
	if x.chunks == nil {
		return roaring.New()
	}
	return x.chunks.bitmap(i)
}

// printBitmaps returns the slot bitmap of each print, for a writer of an
// old format.
func (x *Index) printBitmaps() []*roaring.Bitmap {
	out := make([]*roaring.Bitmap, x.printCount())
	for i := range out {
		out[i] = x.printBM(i)
	}
	return out
}

// addPrintCounts adds 1 to the count of a deck for each of its copies of
// the prints. It reads the entries of the prints, and makes no bitmap.
func (x *Index) addPrintCounts(st *stop, counts []uint16, prints []int) {
	c := x.chunks
	if c == nil {
		return
	}
	c.eachChunk(prints, func(k int, entries []uint32) {
		ch := &c.chunks[k]
		base := uint32(k) << chunkBits
		for _, e := range entries {
			vals := ch.entry(int(e))
			st.tick(len(vals))
			for _, v := range vals {
				if d := (base | uint32(v)) / Stride; int(d) < len(counts) && counts[d] < 1<<16-1 {
					counts[d]++
				}
			}
		}
	})
}

// match marks the prints in a list with one value for each print.
func (c *chunkSlots) match(prints []int) []bool {
	match := make([]bool, c.prints)
	for _, i := range prints {
		if i >= 0 && i < len(match) {
			match[i] = true
		}
	}
	return match
}

// printsOr returns the slots of the prints.
//
// A query such as type:creature matches half of the 52,000 prints. A join
// of that many bitmaps took 1 to 2 s. The join makes the containers of the
// result from the entries of one chunk after the other, and makes no bitmap
// of a print.
func (x *Index) printsOr(st *stop, prints []int) *roaring.Bitmap {
	if x.chunks == nil {
		return roaring.New()
	}
	j := x.chunks.join(prints)
	st.tick(j.total)
	return j.bitmap()
}
