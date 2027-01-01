package deckindex

import (
	"encoding/binary"
	"math/rand/v2"
	"testing"
)

// TestSlotLoader checks the chunks from sections in any order, with ends
// inside a chunk.
func TestSlotLoader(t *testing.T) {
	t.Parallel()

	slots, prints := slotFixture()
	slots = slots[:len(slots)-1000]
	raw := make([]byte, 0, 2*len(slots))
	for _, p := range slots {
		raw = binary.LittleEndian.AppendUint16(raw, p)
	}
	for _, size := range []int{1000, chunkSize / 2, chunkSize, chunkSize + 7, 3 * chunkSize, len(slots)} {
		starts := []int{}
		for at := 0; at < len(slots); at += size {
			starts = append(starts, at)
		}
		rand.New(rand.NewPCG(1, uint64(size))).Shuffle(len(starts), func(i, j int) {
			starts[i], starts[j] = starts[j], starts[i]
		})
		l := newSlotLoader(len(slots), prints)
		for i, at := range starts {
			if i == len(starts)-1 {
				if _, err := l.slots(); err == nil {
					t.Errorf("sections of %d: no error before the last section", size)
				}
			}
			if err := l.add(raw[2*at:2*min(at+size, len(slots))], at); err != nil {
				t.Fatal(err)
			}
		}
		c, err := l.slots()
		if err != nil {
			t.Fatal(err)
		}
		slotModel(slots).check(t, "loaded", c)
	}
	if err := newSlotLoader(len(slots), 3).add(raw, 0); err == nil {
		t.Error("a slot print outside the prints: no error")
	}
}
