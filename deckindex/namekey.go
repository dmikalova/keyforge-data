package deckindex

import (
	"bytes"
	"unicode/utf8"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/query"
)

// nameKeys are the word keys of the deck names that are not their own key:
// about half of the names have punctuation, such as a comma or a quote. A
// name search compares the folded names of the other decks.
//
// keyed and keys come from the snapshot (format 6) or from the load, and
// do not change. keys has one value for each deck of keyed, in deck order.
// A delta that names a deck puts the deck in over: its key there wins, and
// an empty key means that the folded name is the key.
type nameKeys struct {
	keyed *roaring.Bitmap
	keys  Strings
	over  map[uint32][]byte
}

// buildKeys makes the word keys of the folded names.
func buildKeys(folded *Strings) nameKeys {
	k := nameKeys{keyed: roaring.New(), over: map[uint32][]byte{}}
	var buf []byte
	for i := range folded.Len() {
		f := folded.Bytes(i)
		if !isPunct(f) {
			continue
		}
		k.keyed.Add(uint32(i))
		buf = nameKey(buf[:0], f)
		k.keys.Append(string(buf))
	}
	return k
}

// set records the folded name of a deck after the load.
func (k *nameKeys) set(d uint32, folded string) {
	if k.over == nil {
		k.over = map[uint32][]byte{}
	}
	f := []byte(folded)
	if !isPunct(f) {
		if k.keyed.Contains(d) {
			k.over[d] = nil
		} else {
			delete(k.over, d)
		}
		return
	}
	k.over[d] = nameKey(nil, f)
}

// names matches the deck names by their word keys, so punctuation and
// spacing do not count: "wild century kjell" finds Wild “Century” Kjell,
// and "its" finds It’s.
func (x *Index) names(st *stop, op query.Op, text string) *roaring.Bitmap {
	want := nameKey(nil, []byte(query.Fold(text)))
	exact := op == query.OpEq
	match := func(n []byte) bool {
		if exact {
			return bytes.Equal(n, want)
		}
		return bytes.Contains(n, want)
	}
	size := x.folded.Len()
	out := newDense(size)
	k := &x.keys
	// One pass: a deck of keyed reads its stored key, and any other deck
	// its folded name. The iterator gives the keyed decks in deck order.
	it := k.keyed.Iterator()
	next := uint32(size)
	if it.HasNext() {
		next = it.Next()
	}
	names, keys := x.folded.reader(), k.keys.reader()
	for i := range uint32(size) {
		st.tick(1)
		n := names.next()
		if i == next {
			n = keys.next()
			next = uint32(size)
			if it.HasNext() {
				next = it.Next()
			}
		}
		if match(n) {
			out.set(i)
		}
	}
	// A delta changed these names after the load.
	for d, key := range k.over {
		if int(d) >= size {
			continue
		}
		if key == nil {
			key = x.folded.Bytes(int(d))
		}
		if match(key) {
			out.set(d)
		} else {
			out.clear(d)
		}
	}
	bm := out.bitmap()
	if op == query.OpNe {
		return roaring.AndNot(x.all, bm)
	}
	return bm
}

// isPunct reports whether a folded name differs from its word key.
func isPunct(folded []byte) bool {
	prev := byte(' ')
	for _, c := range folded {
		if !isKeyByte(c) && (c != ' ' || prev == ' ') {
			return true
		}
		prev = c
	}
	return prev == ' ' && len(folded) > 0
}

// nameKey appends the word key of a folded name to dst, the same form as
// query.FoldWords: an apostrophe and a hyphen inside a word go, and other
// punctuation is a space. One space separates the words. Fold leaves
// non-ASCII bytes only in letters of other scripts, so they stay.
func nameKey(dst, folded []byte) []byte {
	space := false
	for i, c := range folded {
		switch {
		case isKeyByte(c):
			if space && len(dst) > 0 {
				dst = append(dst, ' ')
			}
			space = false
			dst = append(dst, c)
		case c == '\'':
		case c == '-' && i > 0 && i < len(folded)-1 &&
			isKeyByte(folded[i-1]) && isKeyByte(folded[i+1]):
		default:
			space = true
		}
	}
	return dst
}

func isKeyByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c >= utf8.RuneSelf
}
