package deckindex

import (
	"bytes"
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
type Strings struct {
	Data []byte
	Refs []uint64
}

const (
	refStartBits = 40
	refStartMask = 1<<refStartBits - 1
	maxStringLen = 1<<24 - 1
)

// Len returns the number of values.
func (c *Strings) Len() int { return len(c.Refs) }

// Append adds a value at the end.
func (c *Strings) Append(s string) {
	c.Refs = append(c.Refs, 0)
	c.Set(len(c.Refs)-1, s)
}

// Set changes the value at i.
func (c *Strings) Set(i int, s string) {
	if len(s) > maxStringLen {
		s = s[:maxStringLen]
	}
	start := uint64(len(c.Data))
	c.Data = append(c.Data, s...)
	c.Refs[i] = uint64(len(s))<<refStartBits | start
}

// Bytes returns the value at i. The caller must not change it.
func (c *Strings) Bytes(i int) []byte {
	r := c.Refs[i]
	start := r & refStartMask
	return c.Data[start : start+r>>refStartBits]
}

// Get returns the value at i.
func (c *Strings) Get(i int) string { return string(c.Bytes(i)) }

// Compare compares the values at i and j.
func (c *Strings) Compare(i, j int) int { return bytes.Compare(c.Bytes(i), c.Bytes(j)) }

// dense is a bitset of decks that a scan fills one bit at a time. A scan
// sets bits in a plain slice and makes one roaring bitmap at the end, which
// is much faster than an Add for each match.
type dense []uint64

func newDense(n int) dense { return make(dense, (n+63)/64) }

func (d dense) set(i uint32) { d[i/64] |= 1 << (i % 64) }

func (d dense) clear(i uint32) { d[i/64] &^= 1 << (i % 64) }

func (d dense) bitmap() *roaring.Bitmap { return roaring.FromDense(d, false) }

// column is a column of counts, one per deck. It keeps one byte per deck
// until a value is over 255, and then two bytes. Most stat columns never
// get a value over 255, so they take half the memory.
type column struct {
	narrow []uint8
	wide   []uint16
}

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

func (c *column) len() int {
	if c.wide != nil {
		return len(c.wide)
	}
	return len(c.narrow)
}

// at returns the value of a deck.
func (c *column) at(d uint32) uint16 {
	if c.wide != nil {
		return c.wide[d]
	}
	return uint16(c.narrow[d])
}

// set changes the value of a deck.
func (c *column) set(d uint32, v uint16) {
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
	if c.wide != nil {
		c.wide = append(c.wide, 0)
		return
	}
	c.narrow = append(c.narrow, 0)
}

// values returns the values as a new slice, or the wide slice.
func (c *column) values() []uint16 {
	if c.wide != nil {
		return c.wide
	}
	out := make([]uint16, len(c.narrow))
	for i, v := range c.narrow {
		out[i] = uint16(v)
	}
	return out
}
