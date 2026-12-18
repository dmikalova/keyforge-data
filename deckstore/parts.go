package deckstore

import (
	"context"
	"io"
	"time"
)

// The parts of a parallel download: partBytes each, and up to partsAhead
// parts in flight. One GCS stream gives less than the bandwidth of the
// instance, so several range reads fill it. The parts in flight take at
// most partBytes*partsAhead of memory (64 MiB). Four 16 MiB streams
// waited 6.4 s for a 617 MB snapshot on Cloud Run, so the memory is in
// more, smaller parts.
const (
	partBytes  = 8 << 20
	partsAhead = 8
)

// rangeOpener opens a range of an object.
type rangeOpener func(ctx context.Context, off, n int64) (io.ReadCloser, error)

// part is the result of the read of one part.
type part struct {
	b   []byte
	err error
}

// partsReader reads an object in order, from parts that it downloads in
// parallel. It is not safe for concurrent use.
type partsReader struct {
	ctx    context.Context
	cancel context.CancelFunc
	open   rangeOpener
	size   int64
	// next is the offset of the next part to start.
	next int64
	// pending are the parts in flight, in order.
	pending []chan part
	cur     []byte
	err     error
	// wait is the time that Read waited for the network.
	wait time.Duration
}

// newPartsReader starts the download of an object of size bytes.
func newPartsReader(ctx context.Context, open rangeOpener, size int64) *partsReader {
	ctx, cancel := context.WithCancel(ctx)
	r := &partsReader{ctx: ctx, cancel: cancel, open: open, size: size}
	r.fill()
	return r
}

// fill starts parts until partsAhead are in flight.
func (r *partsReader) fill() {
	for len(r.pending) < partsAhead && r.next < r.size {
		c := make(chan part, 1)
		off, n := r.next, min(partBytes, r.size-r.next)
		go func() { c <- readPart(r.ctx, r.open, off, n) }()
		r.pending = append(r.pending, c)
		r.next += n
	}
}

// readPart reads n bytes from off.
func readPart(ctx context.Context, open rangeOpener, off, n int64) part {
	rc, err := open(ctx, off, n)
	if err != nil {
		return part{err: err}
	}
	defer func() { _ = rc.Close() }()
	b := make([]byte, n)
	if _, err := io.ReadFull(rc, b); err != nil {
		return part{err: err}
	}
	return part{b: b}
}

func (r *partsReader) Read(p []byte) (int, error) {
	for len(r.cur) == 0 {
		if r.err != nil {
			return 0, r.err
		}
		if len(r.pending) == 0 {
			r.err = io.EOF
			continue
		}
		start := time.Now()
		pt := <-r.pending[0]
		r.wait += time.Since(start)
		r.pending = r.pending[1:]
		r.cur, r.err = pt.b, pt.err
		if r.err == nil {
			r.err = r.ctx.Err()
		}
		r.fill()
	}
	n := copy(p, r.cur)
	r.cur = r.cur[n:]
	return n, nil
}

// Close stops the download.
func (r *partsReader) Close() error {
	r.cancel()
	return nil
}
