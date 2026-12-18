package deckindex

import (
	"errors"
	"fmt"
	"sync"

	"github.com/RoaringBitmap/roaring/v2"
)

// slotRebuild makes the print slot bitmaps from the slot prints while the
// load decodes the other sections. A snapshot of slotsFormat leaves the
// bitmaps out: they are 40% of the snapshot bytes, and the slot prints
// hold the same facts.
type slotRebuild struct {
	slots *[]uint16
	// col is the column of the slot prints in the fields of the snapshot.
	col int
	bms []*roaring.Bitmap
	// mu guards queue and closed. done never waits for run, so the
	// decode workers do not wait for the rebuild.
	mu     sync.Mutex
	queue  []secMeta
	closed bool
	// wake tells run that the queue changed.
	wake     chan struct{}
	finished chan error
	// next is the first slot that run has not added.
	next int
	// pending are the decoded sections after next, by start.
	pending map[int]int
	// bufs collect the slots of each print in one bitmap container, so
	// that AddMany adds each container in one step.
	bufs    [][]uint32
	touched []int
}

// newSlotRebuild returns a rebuild of n print slot bitmaps from the slot
// prints. The slice of the slot prints must have its full length.
func newSlotRebuild(slots *[]uint16, col, n int) *slotRebuild {
	r := &slotRebuild{
		slots:    slots,
		col:      col,
		bms:      make([]*roaring.Bitmap, n),
		wake:     make(chan struct{}, 1),
		finished: make(chan error, 1),
		pending:  map[int]int{},
		bufs:     make([][]uint32, n),
	}
	for i := range r.bms {
		r.bms[i] = roaring.New()
	}
	return r
}

// done reports a decoded section of the slot prints.
func (r *slotRebuild) done(sec secMeta) {
	r.mu.Lock()
	r.queue = append(r.queue, sec)
	r.mu.Unlock()
	r.signal()
}

// signal wakes run, or leaves a wake that it has not taken yet.
func (r *slotRebuild) signal() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// take returns the queued sections, and whether wait has closed the queue.
func (r *slotRebuild) take() ([]secMeta, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	q := r.queue
	r.queue = nil
	return q, r.closed
}

// run adds the decoded sections in slot order, until wait closes the
// queue.
func (r *slotRebuild) run() {
	var err error
	for {
		<-r.wake
		q, closed := r.take()
		for _, sec := range q {
			r.pending[sec.Start] = sec.Count
		}
		if err == nil {
			err = r.addPending()
		}
		if closed {
			break
		}
	}
	if err == nil {
		r.flush()
		if r.next != len(*r.slots) {
			err = fmt.Errorf("deckindex: %d of %d slot prints made the print slots",
				r.next, len(*r.slots))
		}
	}
	r.finished <- err
}

// addPending adds the pending sections that follow next.
func (r *slotRebuild) addPending() error {
	for {
		count, ok := r.pending[r.next]
		if !ok {
			return nil
		}
		delete(r.pending, r.next)
		if err := r.add(r.next, count); err != nil {
			return err
		}
		r.next += count
	}
}

// add adds count slots from start. Slots arrive in order, so each bitmap
// gets its values in order.
func (r *slotRebuild) add(start, count int) error {
	for i, p := range (*r.slots)[start : start+count] {
		slot := start + i
		if slot&0xffff == 0 {
			r.flush()
		}
		if p == 0 {
			continue
		}
		pi := int(p - 1)
		if pi >= len(r.bms) {
			return errors.New("deckindex: a slot print is outside the print slots")
		}
		if len(r.bufs[pi]) == 0 {
			r.touched = append(r.touched, pi)
		}
		r.bufs[pi] = append(r.bufs[pi], uint32(slot))
	}
	return nil
}

// flush adds the collected slots to their bitmaps.
func (r *slotRebuild) flush() {
	for _, pi := range r.touched {
		r.bms[pi].AddMany(r.bufs[pi])
		r.bufs[pi] = r.bufs[pi][:0]
	}
	r.touched = r.touched[:0]
}

// wait ends the rebuild after the last section and returns its error.
func (r *slotRebuild) wait() error {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	r.signal()
	err := <-r.finished
	r.bufs = nil
	return err
}
