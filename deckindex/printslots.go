package deckindex

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/RoaringBitmap/roaring/v2"
)

// frozenSlots holds the slot bitmaps of the prints of a loaded snapshot in
// one byte slice. Each print has its bitmap there in the portable roaring
// format, and a view reads it without a copy.
//
// The roaring bitmaps of the prints of the full catalog have 4.9 million
// containers. Each container is two heap objects with pointers, about 80
// bytes past its values: 370 MiB that the garbage collector also scans.
// The byte slice has the values and 8 bytes for each container, and no
// pointers.
//
// The slots of a frozen print do not change. Apply keeps its changes in
// Index.plus and Index.minus.
type frozenSlots struct {
	data []byte
	// off is the start of each print in data, and then the end of the last
	// print. A print without frozen slots has an empty range.
	off []uint64
}

const (
	// chunkBits is the number of low bits of a slot in one container.
	chunkBits = 16
	// arrayMax is the largest number of values of an array container. A
	// container with more values is a bitmap container, which a view reads
	// as 64-bit words: they would need an alignment that the layout does
	// not give. A print with such a container stays a bitmap.
	arrayMax = 4096
	// frozenCookie starts a roaring bitmap without run containers.
	frozenCookie = 12346
	// frozenHead is the size of the cookie and the container count.
	frozenHead = 8
	// frozenEntry is the size of the key, the count and the offset of one
	// container.
	frozenEntry = 8
)

// freezeSlots makes the frozen slot bitmaps of n prints from the slot
// prints. It also returns a list of n bitmaps: nil for a frozen print, and
// the bitmap of a print that cannot freeze.
func freezeSlots(slotPrint []uint16, n int) (*frozenSlots, []*roaring.Bitmap, error) {
	c := newFreezeCounts(n)
	if err := c.count(slotPrint); err != nil {
		return nil, nil, err
	}
	f := &frozenSlots{off: make([]uint64, n+1)}
	for p := range n {
		size := uint64(0)
		if c.conts[p] > 0 && !c.big[p] {
			size = frozenHead + frozenEntry*uint64(c.conts[p]) + 2*uint64(c.vals[p])
			// Each print starts at a multiple of 8, as an allocation does.
			size = (size + 7) &^ 7
		}
		f.off[p+1] = f.off[p] + size
	}
	f.data = make([]byte, f.off[n])
	live := make([]*roaring.Bitmap, n)
	if err := c.fill(f, slotPrint, live); err != nil {
		return nil, nil, err
	}
	return f, live, nil
}

// freezeCounts are the counters of freezeSlots, one value for each print.
type freezeCounts struct {
	// conts and vals are the containers and the values of the print.
	conts, vals []uint32
	// last is the container of the newest value, plus 1.
	last []uint32
	// cur is the number of values in that container.
	cur []uint32
	// big marks a print with more than arrayMax values in one container.
	big []bool
}

func newFreezeCounts(n int) *freezeCounts {
	return &freezeCounts{
		conts: make([]uint32, n),
		vals:  make([]uint32, n),
		last:  make([]uint32, n),
		cur:   make([]uint32, n),
		big:   make([]bool, n),
	}
}

// count counts the containers and the values of each print.
func (c *freezeCounts) count(slotPrint []uint16) error {
	for slot, p := range slotPrint {
		if p == 0 {
			continue
		}
		pi := int(p - 1)
		if pi >= len(c.conts) {
			return errors.New("deckindex: a slot print is outside the print slots")
		}
		chunk := uint32(slot>>chunkBits) + 1
		if c.last[pi] != chunk {
			c.last[pi] = chunk
			c.conts[pi]++
			c.cur[pi] = 0
		}
		c.cur[pi]++
		c.vals[pi]++
		if c.cur[pi] > arrayMax {
			c.big[pi] = true
		}
	}
	return nil
}

// fill writes the bitmap of each print to its range of f.data, and makes
// the bitmaps of the big prints in live. The slots come in order, so each
// print gets its containers and its values in order.
func (c *freezeCounts) fill(f *frozenSlots, slotPrint []uint16, live []*roaring.Bitmap) error {
	n := len(c.conts)
	// next is the place of the next value of each print in f.data.
	next := make([]uint64, n)
	for p := range n {
		c.last[p] = 0
		if f.off[p+1] == f.off[p] {
			continue
		}
		head := f.data[f.off[p]:]
		binary.LittleEndian.PutUint32(head, frozenCookie)
		binary.LittleEndian.PutUint32(head[4:], c.conts[p])
		next[p] = f.off[p] + frozenHead + frozenEntry*uint64(c.conts[p])
		// conts now counts the containers that fill has started.
		c.conts[p] = 0
	}
	bigSlots := map[int][]uint32{}
	for slot, p := range slotPrint {
		if p == 0 {
			continue
		}
		pi := int(p - 1)
		if c.big[pi] {
			bigSlots[pi] = append(bigSlots[pi], uint32(slot))
			continue
		}
		c.put(f, pi, uint32(slot), next)
	}
	for p := range n {
		if end := f.off[p+1]; end > f.off[p] && (next[p]+7)&^7 != end {
			return fmt.Errorf("deckindex: the frozen slots of print %d end at %d, want %d",
				p, next[p], end)
		}
	}
	for pi, slots := range bigSlots {
		live[pi] = roaring.New()
		live[pi].AddMany(slots)
	}
	return nil
}

// put writes one slot of a print.
func (c *freezeCounts) put(f *frozenSlots, pi int, slot uint32, next []uint64) {
	base := f.off[pi]
	total := uint64(binary.LittleEndian.Uint32(f.data[base+4:]))
	chunk := slot>>chunkBits + 1
	if c.last[pi] != chunk {
		c.last[pi] = chunk
		k := uint64(c.conts[pi])
		c.conts[pi]++
		c.cur[pi] = 0
		binary.LittleEndian.PutUint16(f.data[base+frozenHead+4*k:], uint16(slot>>chunkBits))
		binary.LittleEndian.PutUint32(
			f.data[base+frozenHead+4*total+4*k:], uint32(next[pi]-base))
	}
	// The format keeps the number of values of a container minus 1.
	k := uint64(c.conts[pi] - 1)
	binary.LittleEndian.PutUint16(f.data[base+frozenHead+4*k+2:], uint16(c.cur[pi]))
	c.cur[pi]++
	binary.LittleEndian.PutUint16(f.data[next[pi]:], uint16(slot))
	next[pi] += 2
}

// view returns the slot bitmap of print p. The bitmap reads f.data, so the
// caller must not change it: a change makes a copy of the container.
func (f *frozenSlots) view(p int) *roaring.Bitmap {
	bm := roaring.New()
	if f == nil || p+1 >= len(f.off) || f.off[p] == f.off[p+1] {
		return bm
	}
	// freezeSlots checked the layout, so the read does not fail.
	if _, err := bm.FromUnsafeBytes(f.data[f.off[p]:f.off[p+1]]); err != nil {
		return roaring.New()
	}
	return bm
}

// printBM returns the slot bitmap of print i. The caller must not change
// it.
func (x *Index) printBM(i int) *roaring.Bitmap {
	if i >= len(x.s.PrintSlots) {
		return roaring.New()
	}
	if bm := x.s.PrintSlots[i]; bm != nil {
		return bm
	}
	bm := x.frozen.view(i)
	pi := uint16(i)
	if m := x.minus[pi]; m != nil && !m.IsEmpty() {
		bm = roaring.AndNot(bm, m)
	}
	if p := x.plus[pi]; p != nil && !p.IsEmpty() {
		bm = roaring.Or(bm, p)
	}
	return bm
}

// printBitmaps returns the slot bitmap of each print, for a writer of an
// old format and for a comparison.
func (x *Index) printBitmaps() []*roaring.Bitmap {
	out := make([]*roaring.Bitmap, len(x.s.PrintSlots))
	for i := range out {
		out[i] = x.printBM(i)
	}
	return out
}

// addSlot adds a slot to print pi, and adds the print when it is new.
func (x *Index) addSlot(pi uint16, slot uint32) {
	for int(pi) >= len(x.s.PrintSlots) {
		x.s.PrintSlots = append(x.s.PrintSlots, roaring.New())
	}
	if bm := x.s.PrintSlots[pi]; bm != nil {
		bm.Add(slot)
		return
	}
	// A slot that Apply took from the frozen print goes back.
	if m := x.minus[pi]; m != nil && m.CheckedRemove(slot) {
		return
	}
	x.plus = addTo(x.plus, pi, slot)
}

// removeSlot removes a slot from print pi.
func (x *Index) removeSlot(pi uint16, slot uint32) {
	if int(pi) >= len(x.s.PrintSlots) {
		return
	}
	if bm := x.s.PrintSlots[pi]; bm != nil {
		bm.Remove(slot)
		return
	}
	if p := x.plus[pi]; p != nil && p.CheckedRemove(slot) {
		return
	}
	x.minus = addTo(x.minus, pi, slot)
}

// addTo adds a slot to the bitmap of print pi in m, and makes m and the
// bitmap when they are missing.
func addTo(m map[uint16]*roaring.Bitmap, pi uint16, slot uint32) map[uint16]*roaring.Bitmap {
	if m == nil {
		m = map[uint16]*roaring.Bitmap{}
	}
	bm := m[pi]
	if bm == nil {
		bm = roaring.New()
		m[pi] = bm
	}
	bm.Add(slot)
	return m
}

// denseOrBytes is the size of the frozen slots from which printsOr joins
// the prints in a bitset: about 500,000 slots. A variable, so that a test
// can join a small fixture in a bitset.
var denseOrBytes uint64 = 1 << 20

// printsOr returns the slots of the prints.
//
// A query such as type:creature matches half of the 52,000 prints. A join
// of that many bitmaps took 1 to 2 s. The frozen slots of the prints go to
// one bitset of all the slots in a tenth of that time, and the join makes
// no bitmap of a print.
func (x *Index) printsOr(st *stop, prints []int) *roaring.Bitmap {
	size := uint64(0)
	for _, i := range prints {
		if x.frozen != nil && i+1 < len(x.frozen.off) {
			size += x.frozen.off[i+1] - x.frozen.off[i]
		}
	}
	if size < denseOrBytes {
		bms := make([]*roaring.Bitmap, len(prints))
		for k, i := range prints {
			bms[k] = x.printBM(i)
		}
		return roaring.FastOr(bms...)
	}
	out := newDense(len(x.s.SlotPrint))
	for _, i := range prints {
		if x.changedPrint(i) {
			// A slot holds one print, so a slot that left this print is
			// not in the bitmap of another print of the join.
			it := x.printBM(i).Iterator()
			for it.HasNext() {
				st.tick(1)
				out.set(it.Next())
			}
			continue
		}
		st.tick(x.frozen.fill(out, i))
	}
	return out.bitmap()
}

// changedPrint reports whether print i is a bitmap, or a frozen print with
// changes of Apply.
func (x *Index) changedPrint(i int) bool {
	if i >= len(x.s.PrintSlots) || x.s.PrintSlots[i] != nil {
		return true
	}
	pi := uint16(i)
	if m := x.minus[pi]; m != nil && !m.IsEmpty() {
		return true
	}
	p := x.plus[pi]
	return p != nil && !p.IsEmpty()
}

// fill sets the slots of print p in out and returns their number.
func (f *frozenSlots) fill(out dense, p int) int {
	if p+1 >= len(f.off) || f.off[p] == f.off[p+1] {
		return 0
	}
	b := f.data[f.off[p]:f.off[p+1]]
	conts := int(binary.LittleEndian.Uint32(b[4:]))
	vals := b[frozenHead+frozenEntry*conts:]
	total := 0
	for k := range conts {
		entry := b[frozenHead+4*k:]
		high := uint32(binary.LittleEndian.Uint16(entry)) << chunkBits
		n := int(binary.LittleEndian.Uint16(entry[2:])) + 1
		for j := range n {
			out.set(high | uint32(binary.LittleEndian.Uint16(vals[2*j:])))
		}
		vals = vals[2*n:]
		total += n
	}
	return total
}
