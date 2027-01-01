package deckindex

import (
	"encoding/binary"
	"math/bits"
	"slices"

	"github.com/RoaringBitmap/roaring/v2"
)

// slotJoin makes the bitmap of the slots of some entries, one chunk after
// the other. The slots of a chunk are one container of the bitmap.
//
// A slot has one print, so the entries of a chunk have no slot in common,
// and the sum of their sizes is the size of the container. The join writes
// an array container in the portable format of roaring, which the bitmap
// then reads without a copy. A chunk with more than arrayMost values goes
// to a bitset of all the slots, and roaring makes its container.
type slotJoin struct {
	c *chunkSlots
	// buf has room for the largest header, and then the array containers.
	buf []byte
	// keys has the chunk and the number of values minus 1 of each array
	// container.
	keys []uint16
	// big has the slots of the chunks with more than arrayMost values. It
	// is nil before the first of them.
	big dense
	// merge has the values of one chunk with more than one entry, and some
	// the words of merge with a value.
	merge [chunkSize / 64]uint64
	some  [chunkSize / 64 / 64]uint64
	// total is the number of slots.
	total int
}

// arrayMost is the largest number of values of a chunk that the join
// writes as an array container. The portable format has room for 4,096,
// but a fuller chunk costs less in the bitset: one write for each value,
// and no pass that puts the values in their order.
const arrayMost = 1023

// join returns the join of the entries of the prints.
func (c *chunkSlots) join(prints []int) *slotJoin {
	j := &slotJoin{c: c, buf: make([]byte, portableHead+portableEntry*len(c.chunks))}
	c.eachChunk(prints, j.add)
	return j
}

// add adds entries of chunk k: each value is the place of an entry. The
// chunks come in their order, each one time, as eachChunk gives them.
func (j *slotJoin) add(k int, entries []uint32) {
	ch := &j.c.chunks[k]
	n := 0
	for _, e := range entries {
		n += len(ch.entry(int(e)))
	}
	j.total += n
	switch {
	case n == 0:
	case n > arrayMost:
		if j.big == nil {
			j.big = newDense(len(j.c.chunks) << chunkBits)
		}
		words := j.big[k<<(chunkBits-6):]
		for _, e := range entries {
			for _, low := range ch.entry(int(e)) {
				words[low>>6] |= 1 << (low & 63)
			}
		}
	case len(entries) == 1:
		j.array(k, n)
		out := j.buf[len(j.buf)-2*n:]
		for i, low := range ch.entry(int(entries[0])) {
			binary.LittleEndian.PutUint16(out[2*i:], low)
		}
	default:
		j.array(k, n)
		j.sorted(ch, entries, j.buf[len(j.buf)-2*n:])
	}
}

// sorted writes the values of the entries of a chunk to out, in their
// order. A bitset puts the values of the entries in one order. Most words
// of the bitset stay empty, and a test of each word is slow: some has one
// bit for each word with a value.
func (j *slotJoin) sorted(ch *slotChunk, entries []uint32, out []byte) {
	for _, e := range entries {
		for _, low := range ch.entry(int(e)) {
			j.merge[low>>6] |= 1 << (low & 63)
			j.some[low>>12] |= 1 << (low >> 6 & 63)
		}
	}
	at := 0
	for s, used := range j.some[:] {
		for ; used != 0; used &= used - 1 {
			w := s<<6 | bits.TrailingZeros64(used)
			for word := j.merge[w]; word != 0; word &= word - 1 {
				binary.LittleEndian.PutUint16(out[at:], uint16(w<<6|bits.TrailingZeros64(word)))
				at += 2
			}
			j.merge[w] = 0
		}
		j.some[s] = 0
	}
}

// array starts the array container of chunk k with n values, and makes
// room for its values at the end of buf.
func (j *slotJoin) array(k, n int) {
	j.keys = append(j.keys, uint16(k), uint16(n-1))
	j.buf = slices.Grow(j.buf, 2*n)
	j.buf = j.buf[:len(j.buf)+2*n]
}

// bitmap returns the bitmap of the slots. The join is not for use after
// it: the bitmap reads the array containers in the buffer of the join.
func (j *slotJoin) bitmap() *roaring.Bitmap {
	out := roaring.New()
	if conts := len(j.keys) / 2; conts > 0 {
		// The header is before the containers, at the end of its room.
		head := portableHead + portableEntry*conts
		buf := j.buf[portableHead+portableEntry*len(j.c.chunks)-head:]
		binary.LittleEndian.PutUint32(buf, portableCookie)
		binary.LittleEndian.PutUint32(buf[4:], uint32(conts))
		at := head
		for i := range conts {
			binary.LittleEndian.PutUint16(buf[portableHead+4*i:], j.keys[2*i])
			binary.LittleEndian.PutUint16(buf[portableHead+4*i+2:], j.keys[2*i+1])
			binary.LittleEndian.PutUint32(buf[portableHead+4*conts+4*i:], uint32(at))
			at += 2 * (int(j.keys[2*i+1]) + 1)
		}
		if _, err := out.FromUnsafeBytes(buf); err != nil {
			out = j.arrays(buf[head:])
		}
	}
	if j.big != nil {
		out.Or(j.big.bitmap())
	}
	return out
}

// arrays returns the bitmap of the array containers in data, one value
// after the other. It is for a buffer that roaring does not read.
func (j *slotJoin) arrays(data []byte) *roaring.Bitmap {
	out := roaring.New()
	var slots []uint32
	for i := 0; i < len(j.keys); i += 2 {
		slots = slots[:0]
		for range int(j.keys[i+1]) + 1 {
			slots = append(
				slots,
				uint32(j.keys[i])<<chunkBits|uint32(binary.LittleEndian.Uint16(data)),
			)
			data = data[2:]
		}
		out.AddMany(slots)
	}
	return out
}
