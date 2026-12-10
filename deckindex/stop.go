package deckindex

import (
	"context"

	"github.com/RoaringBitmap/roaring/v2"
)

// stopEvery is the number of work units between two checks of the context
// of a search. A unit is about one deck in a scan of every deck, so a check
// comes about every 65,000 decks: a few milliseconds of one CPU.
const stopEvery = 1 << 16

// The work units of the steps that cost more than one deck.
const (
	// unitsItem is the cost of the test of one card object.
	unitsItem = 256
)

// stop ends a search whose context is done. The loops of a search call
// tick with their work, and tick checks the context after stopEvery units.
// A nil stop never ends: the calls outside a search pass nil.
//
// A done context makes tick panic with stopped. Search recovers it and
// returns the context error. A step keeps its result in a cache only after
// it ends, so a stopped search leaves no part of a result in a cache.
type stop struct {
	ctx context.Context
	n   int
	// user holds the decks of the user terms of the query. A search with
	// user terms is private: its results never go in a cache that other
	// searches read.
	user map[UserTerm]*roaring.Bitmap
}

// stopped is the panic value of a stop: the error of the context.
type stopped struct{ err error }

func newStop(ctx context.Context) *stop { return &stop{ctx: ctx} }

// tick adds units of work and checks the context after stopEvery units.
func (s *stop) tick(units int) {
	if s == nil {
		return
	}
	s.n += units
	if s.n < stopEvery {
		return
	}
	s.n = 0
	s.check()
}

// check checks the context now.
func (s *stop) check() {
	if s == nil {
		return
	}
	if err := s.ctx.Err(); err != nil {
		panic(stopped{err: err})
	}
}

// stopErr returns the context error of a recovered stop, and nil for no
// panic. It panics again with any other value. Use it in a defer:
//
//	defer func() {
//		if e := stopErr(recover()); e != nil {
//			err = e
//		}
//	}()
func stopErr(p any) error {
	if p == nil {
		return nil
	}
	s, ok := p.(stopped)
	if !ok {
		panic(p)
	}
	return s.err
}

// private reports whether the search has user terms.
func (s *stop) private() bool { return s != nil && s.user != nil }

// userDecks returns the decks of a user term.
func (s *stop) userDecks(t UserTerm) *roaring.Bitmap {
	if s == nil || s.user[t] == nil {
		return roaring.New()
	}
	return s.user[t]
}
