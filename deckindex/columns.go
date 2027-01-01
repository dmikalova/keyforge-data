package deckindex

import (
	"bytes"
	"math"
	"math/bits"
	"slices"

	"github.com/RoaringBitmap/roaring/v2"
)

// Strings is a column of strings in one byte slice, with no pointers: the
// garbage collector does not scan it, and each value costs 8 bytes plus its
// bytes. A value is a reference to a range of Data: the start in the low 40
// bits and the length in the high 24 bits.
//
// Set appends the new bytes and moves the reference, so a changed value
// leaves its old bytes. Changes are rare (a refreshed deck), and the next
// snapshot drops the old bytes.
//
// A loaded index packs the column (pack): each value then costs its bytes
// and 1.25 bytes more. The packed values are in Data in their order. lens
// has the length of each value, and starts the start of each 16th value.
// The 3.6M deck names have two such columns (the names and their word
// keys), and the references of a column were 28 MiB.
type Strings struct {
	Data []byte
	Refs []uint64

	lens   []uint8
	starts []uint32
	// changed marks the packed values that Set changed, and over has
	// their new bytes.
	changed dense
	over    map[uint32][]byte
	// tail has the values that Append added to a packed column.
	tail *Strings
}

const (
	refStartBits = 40
	refStartMask = 1<<refStartBits - 1
	maxStringLen = 1<<24 - 1
	// packStep is the number of packed values between two starts.
	packStep = 16
)

// Len returns the number of values.
func (c *Strings) Len() int {
	if c.lens == nil {
		return len(c.Refs)
	}
	if c.tail == nil {
		return len(c.lens)
	}
	return len(c.lens) + c.tail.Len()
}

// bytes returns the number of bytes that the column keeps for its values.
func (c *Strings) bytes() int {
	if c.tail == nil {
		return len(c.Data)
	}
	return len(c.Data) + len(c.tail.Data)
}

// Append adds a value at the end.
func (c *Strings) Append(s string) {
	if c.lens != nil {
		if c.tail == nil {
			c.tail = &Strings{}
		}
		c.tail.Append(s)
		return
	}
	c.Refs = append(c.Refs, 0)
	c.Set(len(c.Refs)-1, s)
}

// Set changes the value at i.
func (c *Strings) Set(i int, s string) {
	if len(s) > maxStringLen {
		s = s[:maxStringLen]
	}
	if c.lens != nil {
		c.setPacked(i, s)
		return
	}
	start := uint64(len(c.Data))
	c.Data = append(c.Data, s...)
	c.Refs[i] = uint64(len(s))<<refStartBits | start
}

// setPacked changes the value at i of a packed column.
func (c *Strings) setPacked(i int, s string) {
	if i >= len(c.lens) {
		c.tail.Set(i-len(c.lens), s)
		return
	}
	if c.over == nil {
		c.changed = newDense(len(c.lens))
		c.over = map[uint32][]byte{}
	}
	c.changed.set(uint32(i))
	c.over[uint32(i)] = []byte(s)
}

// Bytes returns the value at i. The caller must not change it.
func (c *Strings) Bytes(i int) []byte {
	if c.lens == nil {
		r := c.Refs[i]
		start := r & refStartMask
		return c.Data[start : start+r>>refStartBits]
	}
	if i >= len(c.lens) {
		return c.tail.Bytes(i - len(c.lens))
	}
	if c.changed != nil && c.changed.has(uint32(i)) {
		return c.over[uint32(i)]
	}
	first := i &^ (packStep - 1)
	start := uint64(c.starts[i/packStep])
	for _, n := range c.lens[first:i] {
		start += uint64(n)
	}
	return c.Data[start : start+uint64(c.lens[i])]
}

// stringsReader reads the values of a column in their order. A read of a
// packed value by its index adds up to 15 lengths, and the reader adds one.
type stringsReader struct {
	c *Strings
	i int
	// start is the start of value i in the packed bytes.
	start uint64
}

// reader returns a reader from the first value.
func (c *Strings) reader() stringsReader { return stringsReader{c: c} }

// next returns the next value. The caller must not change it.
func (r *stringsReader) next() []byte {
	c, i := r.c, r.i
	r.i++
	if i >= len(c.lens) {
		return c.Bytes(i)
	}
	start := r.start
	r.start += uint64(c.lens[i])
	if c.changed != nil && c.changed.has(uint32(i)) {
		return c.over[uint32(i)]
	}
	return c.Data[start:r.start]
}

// Get returns the value at i.
func (c *Strings) Get(i int) string { return string(c.Bytes(i)) }

// Compare compares the values at i and j.
func (c *Strings) Compare(i, j int) int { return bytes.Compare(c.Bytes(i), c.Bytes(j)) }

// pack moves the column to the packed form. A column with a value of more
// than 255 bytes, or with 4 GiB of bytes, stays as it is.
func (c *Strings) pack() {
	if c.lens != nil {
		return
	}
	total, ordered := uint64(0), true
	for _, r := range c.Refs {
		n := r >> refStartBits
		if n > math.MaxUint8 {
			return
		}
		ordered = ordered && r&refStartMask == total
		total += n
	}
	if total > math.MaxUint32 {
		return
	}
	if !ordered {
		// A changed value left its old bytes, or the values are not in
		// their order: write them again.
		data := make([]byte, 0, total)
		for i := range c.Refs {
			data = append(data, c.Bytes(i)...)
		}
		c.Data = data
	}
	c.Data = c.Data[:total]
	c.lens = make([]uint8, len(c.Refs))
	c.starts = make([]uint32, (len(c.Refs)+packStep-1)/packStep)
	start := uint64(0)
	for i, r := range c.Refs {
		if i%packStep == 0 {
			c.starts[i/packStep] = uint32(start)
		}
		c.lens[i] = uint8(r >> refStartBits)
		start += r >> refStartBits
	}
	c.Refs = nil
}

// unpacked returns the column with references, for a writer of a snapshot.
// It is the column itself, or a copy of a packed column.
func (c *Strings) unpacked() Strings {
	if c.lens == nil {
		return *c
	}
	n := c.Len()
	out := Strings{Data: make([]byte, 0, len(c.Data)), Refs: make([]uint64, n)}
	for i := range n {
		b := c.Bytes(i)
		out.Refs[i] = uint64(len(b))<<refStartBits | uint64(len(out.Data))
		out.Data = append(out.Data, b...)
	}
	return out
}

// dense is a bitset of decks that a scan fills one bit at a time. A scan
// sets bits in a plain slice and makes one roaring bitmap at the end, which
// is much faster than an Add for each match.
type dense []uint64

func newDense(n int) dense { return make(dense, (n+63)/64) }

func (d dense) set(i uint32) { d[i/64] |= 1 << (i % 64) }

func (d dense) has(i uint32) bool { return d[i/64]&(1<<(i%64)) != 0 }

// count returns the number of set bits.
func (d dense) count() int {
	n := 0
	for _, w := range d {
		n += bits.OnesCount64(w)
	}
	return n
}

func (d dense) bitmap() *roaring.Bitmap { return roaring.FromDense(d, false) }

// column is a column of counts, one per deck. It keeps one byte per deck
// until a value is over 255, and then two bytes. Most stat columns never
// get a value over 255, so they take half the memory.
//
// A loaded index packs a column without a value over 15 (pack): small then
// has two values in each byte. 9 of the 20 stat columns of the full catalog
// are such columns, for example the mavericks and the anomalies of a deck.
type column struct {
	narrow []uint8
	wide   []uint16
	small  []uint8
	// n is the number of values of small.
	n int
}

// smallMax is the largest value of a packed column.
const smallMax = 15

// newColumn returns a column of n zeros.
func newColumn(n int) *column { return &column{narrow: make([]uint8, n)} }

// columnOf returns the column of the values. It keeps vals when a value is
// over 255.
func columnOf(vals []uint16) *column {
	if slices.ContainsFunc(vals, func(v uint16) bool { return v > 0xff }) {
		return &column{wide: vals}
	}
	c := newColumn(len(vals))
	for i, v := range vals {
		c.narrow[i] = uint8(v)
	}
	return c
}

// pack moves a column of one byte per deck to two values in each byte,
// when no value is over smallMax.
func (c *column) pack() {
	if c.narrow == nil ||
		slices.ContainsFunc(c.narrow, func(v uint8) bool { return v > smallMax }) {
		return
	}
	// Room to grow, as the other columns of a loaded index have.
	small := make([]uint8, (len(c.narrow)+1)/2, (cap(c.narrow)+1)/2)
	for d, v := range c.narrow {
		small[d/2] |= v << (4 * (d % 2))
	}
	c.small, c.n, c.narrow = small, len(c.narrow), nil
}

// unpack moves a packed column back to one byte per deck.
func (c *column) unpack() {
	c.narrow, c.small, c.n = c.bytes(), nil, 0
}

// bytes returns the values of a column without a value over 255, one byte
// per deck, or nil for a wide column. It is a new slice for a packed
// column.
func (c *column) bytes() []uint8 {
	if c.small == nil {
		return c.narrow
	}
	out := make([]uint8, c.n, c.n+c.n/16)
	for d := range out {
		out[d] = c.small[d/2] >> (4 * (d % 2)) & smallMax
	}
	return out
}

func (c *column) len() int {
	switch {
	case c.wide != nil:
		return len(c.wide)
	case c.small != nil:
		return c.n
	}
	return len(c.narrow)
}

// at returns the value of a deck.
func (c *column) at(d uint32) uint16 {
	switch {
	case c.wide != nil:
		return c.wide[d]
	case c.small != nil:
		return uint16(c.small[d/2] >> (4 * (d % 2)) & smallMax)
	}
	return uint16(c.narrow[d])
}

// set changes the value of a deck.
func (c *column) set(d uint32, v uint16) {
	if c.small != nil {
		if v <= smallMax {
			shift := 4 * (d % 2)
			c.small[d/2] = c.small[d/2]&^(smallMax<<shift) | uint8(v)<<shift
			return
		}
		c.unpack()
	}
	switch {
	case c.wide != nil:
		c.wide[d] = v
	case v <= 0xff:
		c.narrow[d] = uint8(v)
	default:
		c.wide = c.values()
		c.narrow = nil
		c.wide[d] = v
	}
}

// grow adds a zero at the end.
func (c *column) grow() {
	switch {
	case c.wide != nil:
		c.wide = append(c.wide, 0)
	case c.small != nil:
		if c.n%2 == 0 {
			c.small = append(c.small, 0)
		}
		c.n++
	default:
		c.narrow = append(c.narrow, 0)
	}
}

// values returns the values as a new slice, or the wide slice.
func (c *column) values() []uint16 {
	if c.wide != nil {
		return c.wide
	}
	out := make([]uint16, c.len())
	for d := range out {
		out[d] = c.at(uint32(d))
	}
	return out
}
