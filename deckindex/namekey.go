package deckindex

import (
	"bytes"
	"math"
	"unicode/utf8"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/query"
)

// nameKeys are the word keys of a snapshot (format 6): the keys of the deck
// names that are not their own key. About half of the names have
// punctuation, such as a comma or a quote. keys has one value for each deck
// of keyed, in deck order.
type nameKeys struct {
	keyed *roaring.Bitmap
	keys  Strings
}

// buildKeys makes the word keys of the folded names.
func buildKeys(folded *Strings) nameKeys {
	k := nameKeys{keyed: roaring.New()}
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

// wordKeys returns the word key of every deck: the key of k for a deck of
// keyed, and the folded name for any other deck. A name search reads this
// one column.
//
// With over, the result takes the memory of folded when it can, and the
// caller must not read folded again. A key is not longer than its folded
// name, so the keys fit in the bytes of the names before them.
func wordKeys(folded *Strings, k nameKeys, over bool) Strings {
	var out Strings
	if over && keysFit(folded, k) {
		out = Strings{Data: folded.Data[:0], Refs: folded.Refs[:0]}
	} else {
		out = Strings{
			Data: make([]byte, 0, folded.bytes()),
			Refs: make([]uint64, 0, folded.Len()),
		}
	}
	it, keys := k.keyed.Iterator(), k.keys.reader()
	next := uint32(math.MaxUint32)
	if it.HasNext() {
		next = it.Next()
	}
	names := folded.reader()
	for i := range folded.Len() {
		key := names.next()
		if uint32(i) == next {
			key = keys.next()
			next = math.MaxUint32
			if it.HasNext() {
				next = it.Next()
			}
		}
		ref := uint64(len(key))<<refStartBits | uint64(len(out.Data))
		out.Data = append(out.Data, key...)
		out.Refs = append(out.Refs, ref)
	}
	return out
}

// keysFit reports whether wordKeys can write the keys over the folded
// names: the names are in their order, and no key is longer than its name.
func keysFit(folded *Strings, k nameKeys) bool {
	if folded.lens != nil {
		return false
	}
	it, at := k.keyed.Iterator(), 0
	next := uint32(math.MaxUint32)
	if it.HasNext() {
		next = it.Next()
	}
	end := uint64(0)
	for i, r := range folded.Refs {
		if r&refStartMask != end {
			return false
		}
		n := r >> refStartBits
		end += n
		if uint32(i) != next {
			continue
		}
		if at >= k.keys.Len() || uint64(len(k.keys.Bytes(at))) > n {
			return false
		}
		at++
		next = math.MaxUint32
		if it.HasNext() {
			next = it.Next()
		}
	}
	return true
}

// name returns the name of a deck.
func (x *Index) name(d uint32) string {
	if x.words != nil {
		return x.words.get(d)
	}
	return x.s.NameCol.Get(int(d))
}

// nameStrings returns the names as a column, for a writer of a snapshot
// before wordsFormat.
func (x *Index) nameStrings() Strings {
	if x.words == nil {
		return x.s.NameCol.unpacked()
	}
	var out Strings
	for d := range x.words.n {
		out.Append(x.words.get(uint32(d)))
	}
	return out
}

// keyIs reports whether the word key of a deck is key.
func (x *Index) keyIs(d uint32, key []byte) bool {
	if x.words == nil {
		return bytes.Equal(x.keys.Bytes(int(d)), key)
	}
	return bytes.Equal(nameKey(nil, x.foldedName(d)), key)
}

// foldedName returns the folded name of a deck. A loaded index with name
// ranks does not keep the folded names, and folds the name again: only a
// changed deck and a deck without a rank need it.
func (x *Index) foldedName(d uint32) []byte {
	if x.folded != nil {
		return x.folded.Bytes(int(d))
	}
	return []byte(query.Fold(x.name(d)))
}

// foldedNames returns the folded name of every deck, for a writer of a
// snapshot.
func (x *Index) foldedNames() Strings {
	if x.folded != nil {
		return x.folded.unpacked()
	}
	names := x.nameStrings()
	return foldNames(&names)
}

// growNames adds a deck without a name to the name columns.
func (x *Index) growNames() {
	if x.folded != nil {
		x.folded.Append("")
	}
	if x.words == nil {
		x.keys.Append("")
	}
}

// setName sets the name columns of a deck after its name changed from was.
// A new deck or a new folded name has no correct rank.
func (x *Index) setName(d uint32, was, name string) {
	f := query.Fold(name)
	if x.byName.ok() &&
		(int(d) >= len(x.byName.perm) || was != name && query.Fold(was) != f) {
		x.byName.unranked.Add(d)
	}
	if x.folded != nil {
		x.folded.Set(int(d), f)
	}
	if x.words != nil {
		return
	}
	// A refresh seldom changes the name, and a change of a packed value
	// stays in memory until the next snapshot.
	if key := nameKey(nil, []byte(f)); !bytes.Equal(x.keys.Bytes(int(d)), key) {
		x.keys.Set(int(d), string(key))
	}
}

// names matches the deck names by their word keys, so punctuation and
// spacing do not count: "wild century kjell" finds Wild “Century” Kjell,
// and "its" finds It’s.
func (x *Index) names(st *stop, op query.Op, text string) *roaring.Bitmap {
	want := nameKey(nil, []byte(query.Fold(text)))
	exact := op == query.OpEq
	if x.words != nil {
		bm := x.words.search(st, want, exact).bitmap()
		if op == query.OpNe {
			return roaring.AndNot(x.all, bm)
		}
		return bm
	}
	size := x.keys.Len()
	out := newDense(size)
	keys := x.keys.reader()
	for i := range uint32(size) {
		st.tick(1)
		n := keys.next()
		if exact && bytes.Equal(n, want) || !exact && bytes.Contains(n, want) {
			out.set(i)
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
