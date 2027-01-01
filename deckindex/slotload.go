package deckindex

import (
	"encoding/binary"
	"errors"
	"sync"
)

// slotLoader makes the chunk slots from the sections of the slot prints,
// while the rest of a snapshot downloads. It never has the column of all the
// slot prints: that column and the chunks together were the peak of the
// memory of a load.
type slotLoader struct {
	mu     sync.Mutex
	c      *chunkSlots
	prints []uint16
	// parts has the chunks with slots from a part of their sections.
	parts map[int]*chunkPart
	done  int
}

// chunkPart is a chunk that waits for the rest of its slots.
type chunkPart struct {
	prints []uint16
	have   int
}

// newSlotLoader returns a loader of n slots. No print is at or over limit.
func newSlotLoader(n, limit int) *slotLoader {
	return &slotLoader{c: emptyChunkSlots(n, limit), parts: map[int]*chunkPart{}}
}

// add takes the slot prints of a section, from slot start.
func (l *slotLoader) add(raw []byte, start int) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.prints == nil {
		l.prints = make([]uint16, chunkSize)
	}
	for len(raw) > 0 {
		k, low := start>>chunkBits, start&(chunkSize-1)
		size := min(chunkSize, l.c.slots-k<<chunkBits)
		n := min(size-low, len(raw)/2)
		whole := n == size
		prints := l.prints[:size]
		if !whole {
			part := l.parts[k]
			if part == nil {
				part = &chunkPart{prints: make([]uint16, size)}
				l.parts[k] = part
			}
			part.have += n
			prints, whole = part.prints, part.have == size
		}
		for i := range n {
			prints[low+i] = binary.LittleEndian.Uint16(raw[2*i:])
		}
		if whole {
			if err := l.c.load(k, prints); err != nil {
				return err
			}
			delete(l.parts, k)
			l.done++
		}
		raw, start = raw[2*n:], start+n
	}
	return nil
}

// slots returns the chunk slots after the last section.
func (l *slotLoader) slots() (*chunkSlots, error) {
	if l.done != len(l.c.chunks) || len(l.parts) > 0 {
		return nil, errors.New("deckindex: the sections do not have every slot print")
	}
	return l.c, nil
}
