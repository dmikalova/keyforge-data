package deckindex

import (
	"bytes"
	"cmp"
	"errors"
	"math/bits"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dmikalova/keyforge-data/query"
)

// nameWords has the deck names of a loaded index as the numbers of their
// words.
//
// The 3.6M names have 14.9M words, and only 1.26M different ones. A name is
// its words with one space between them, so a name with two spaces in a row
// has an empty word, and each name comes back byte for byte. The word key of
// a name (nameKey) is the keys of its words, so the name search finds the
// words that have the text, and then the names that have the words.
//
// The names and their word keys were 217 MiB in two columns, and are 70 MiB
// in this form.
type nameWords struct {
	// keys has the word key of each word. The most frequent words come
	// first, so that a search reads few cache lines for most words.
	keys Strings
	// form has the place in forms, plus 1, of the form of each word. A word
	// with form 0 is in raw.
	form  []uint8
	forms []wordForm
	raw   Strings
	// tokens has 3 bytes for each word of each name: the number of the word,
	// and lastWord for the last word of a name.
	tokens []uint8
	// starts has the place in tokens of each nameStep-th name.
	starts []uint32
	// spaced has the words whose key has a space, as of "a,b", and blank the
	// words without a key.
	spaced, blank []uint32
	// base is the number of names in tokens, and n the number of names.
	base, n int
	// over has the names that Apply changed or added.
	over map[uint32]string
}

// wordForm makes a word from its key: a text before it and after it, and an
// uppercase first letter.
type wordForm struct {
	Prefix, Suffix string
	Title          bool
}

const (
	tokenBytes = 3
	lastWord   = 1 << 23
	// nameStep is the number of names between two starts.
	nameStep = 16
	// keepMost is the share of the names above which a phrase is faster with
	// a pass over the words than with the key of each name.
	keepMost = 16
)

var errWords = errors.New("deckindex: the words of the deck names are bad")

// newNameWords makes the words of n names.
func newNameWords(n int, name func(d int) string) (*nameWords, error) {
	type word struct {
		text string
		id   uint32
		n    int
	}
	byText := map[string]*word{}
	for d := range n {
		for w := range strings.SplitSeq(name(d), " ") {
			if e := byText[w]; e != nil {
				e.n++
			} else {
				w = strings.Clone(w)
				byText[w] = &word{text: w, n: 1}
			}
		}
	}
	if len(byText) >= lastWord {
		return nil, errWords
	}
	words := make([]*word, 0, len(byText))
	for _, e := range byText {
		words = append(words, e)
	}
	slices.SortFunc(words, func(a, b *word) int {
		return cmp.Or(cmp.Compare(b.n, a.n), cmp.Compare(a.text, b.text))
	})
	w := &nameWords{form: make([]uint8, len(words)), base: n, n: n}
	places := map[wordForm]uint8{}
	for i, e := range words {
		e.id = uint32(i)
		key := string(nameKey(nil, []byte(query.Fold(e.text))))
		w.keys.Append(key)
		f, ok := formOf(e.text, key)
		place := places[f]
		if ok && place == 0 && len(w.forms) < 255 {
			w.forms = append(w.forms, f)
			place = uint8(len(w.forms))
			places[f] = place
		}
		if !ok || place == 0 {
			w.raw.Append(e.text)
			continue
		}
		w.raw.Append("")
		w.form[i] = place
	}
	for d := range n {
		for text := range strings.SplitSeq(name(d), " ") {
			id := byText[text].id
			w.tokens = append(w.tokens, uint8(id), uint8(id>>8), uint8(id>>16))
		}
		w.tokens[len(w.tokens)-1] |= lastWord >> 16
	}
	return w, w.finish()
}

// formOf returns the form that makes the word from its key.
func formOf(text, key string) (wordForm, bool) {
	if key == "" {
		return wordForm{}, false
	}
	for _, title := range []bool{true, false} {
		k := string(appendWord(nil, key, wordForm{Title: title}))
		if before, after, ok := strings.Cut(text, k); ok {
			return wordForm{Prefix: before, Suffix: after, Title: title}, true
		}
	}
	return wordForm{}, false
}

// appendWord appends the word of a key and its form to dst.
func appendWord(dst []byte, key string, f wordForm) []byte {
	dst = append(dst, f.Prefix...)
	if f.Title {
		r, size := utf8.DecodeRuneInString(key)
		dst = utf8.AppendRune(dst, unicode.ToUpper(r))
		key = key[size:]
	}
	dst = append(dst, key...)
	return append(dst, f.Suffix...)
}

// finish checks the columns, and makes the parts that the snapshot does not
// have.
func (w *nameWords) finish() error {
	words := w.keys.Len()
	if w.raw.Len() != words || len(w.form) != words || len(w.tokens)%tokenBytes != 0 {
		return errWords
	}
	for _, f := range w.form {
		if int(f) > len(w.forms) {
			return errWords
		}
	}
	w.keys.pack()
	w.raw.pack()
	for i, r := uint32(0), w.keys.reader(); int(i) < words; i++ {
		switch key := r.next(); {
		case len(key) == 0:
			w.blank = append(w.blank, i)
		case bytes.IndexByte(key, ' ') >= 0:
			w.spaced = append(w.spaced, i)
		}
	}
	w.starts = make([]uint32, 0, w.base/nameStep+1)
	names, first := 0, true
	for at := 0; at < len(w.tokens); at += tokenBytes {
		if first && names%nameStep == 0 {
			w.starts = append(w.starts, uint32(at))
		}
		t := w.token(at)
		if int(t&(lastWord-1)) >= words {
			return errWords
		}
		if first = t&lastWord != 0; first {
			names++
		}
	}
	if names != w.base || !first {
		return errWords
	}
	return nil
}

func (w *nameWords) token(at int) uint32 {
	t := w.tokens[at : at+tokenBytes : at+tokenBytes]
	return uint32(t[0]) | uint32(t[1])<<8 | uint32(t[2])<<16
}

// start returns the place in tokens of the first word of a name.
func (w *nameWords) start(d int) int {
	at := int(w.starts[d/nameStep])
	for skip := d % nameStep; skip > 0; at += tokenBytes {
		if w.tokens[at+2]&(lastWord>>16) != 0 {
			skip--
		}
	}
	return at
}

// get returns the name of a deck.
func (w *nameWords) get(d uint32) string {
	if s, ok := w.over[d]; ok || int(d) >= w.base {
		return s
	}
	var buf [64]byte
	out := buf[:0]
	for at := w.start(int(d)); ; at += tokenBytes {
		t := w.token(at)
		id := int(t & (lastWord - 1))
		if f := w.form[id]; f != 0 {
			out = appendWord(out, w.keys.Get(id), w.forms[f-1])
		} else {
			out = append(out, w.raw.Bytes(id)...)
		}
		if t&lastWord != 0 {
			return string(out)
		}
		out = append(out, ' ')
	}
}

// grow adds a deck without a name.
func (w *nameWords) grow() {
	w.change(uint32(w.n), "")
	w.n++
}

// set changes the name of a deck.
func (w *nameWords) set(d uint32, name string) {
	if w.get(d) != name {
		w.change(d, name)
	}
}

func (w *nameWords) change(d uint32, name string) {
	if w.over == nil {
		w.over = map[uint32]string{}
	}
	w.over[d] = name
}

// appendKey appends the word key of a name in tokens to dst. at is the place
// of its first word.
func (w *nameWords) appendKey(dst []byte, at int) []byte {
	for ; ; at += tokenBytes {
		t := w.token(at)
		if key := w.keys.Bytes(int(t & (lastWord - 1))); len(key) > 0 {
			if len(dst) > 0 {
				dst = append(dst, ' ')
			}
			dst = append(dst, key...)
		}
		if t&lastWord != 0 {
			return dst
		}
	}
}

// search returns the decks whose word key has want, or is want if exact.
func (w *nameWords) search(st *stop, want []byte, exact bool) dense {
	matches := func(key []byte) bool {
		if exact {
			return bytes.Equal(key, want)
		}
		return bytes.Contains(key, want)
	}
	// A part of want between two spaces is in one word of the name. The
	// longest part is in few words, and mostly in few names.
	parts := bytes.Split(want, []byte(" "))
	out := w.withWord(st, w.wordsWith(slices.MaxFunc(parts, func(a, b []byte) int {
		return cmp.Compare(len(a), len(b))
	})))
	if exact || len(parts) > 1 {
		if len(want) > 0 && out.count() > w.n/keepMost {
			out = w.phrase(st, parts, exact, matches)
		} else {
			w.keep(st, out, matches)
		}
	}
	for d, name := range w.over {
		out[d/64] &^= 1 << (d % 64)
		if matches(nameKey(nil, []byte(query.Fold(name)))) {
			out.set(d)
		}
	}
	return out
}

// wordsWith returns the words whose key has part.
func (w *nameWords) wordsWith(part []byte) dense {
	out := newDense(w.keys.Len())
	if w.keys.lens == nil || len(part) == 0 {
		for i, r := 0, w.keys.reader(); i < w.keys.Len(); i++ {
			if bytes.Contains(r.next(), part) {
				out.set(uint32(i))
			}
		}
		return out
	}
	// One search of the bytes of all the keys is faster than a search of
	// each key. A find over the end of a key does not count.
	data, word, end := w.keys.Data, 0, int(w.keys.lens[0])
	for at := 0; ; {
		i := bytes.Index(data[at:], part)
		if i < 0 {
			return out
		}
		at += i
		for end <= at {
			word++
			end += int(w.keys.lens[word])
		}
		if at+len(part) <= end {
			out.set(uint32(word))
			at = end
		} else {
			at++
		}
	}
}

// withWord returns the names with one or more of the words.
func (w *nameWords) withWord(st *stop, words dense) dense {
	out := newDense(w.n)
	d := uint32(0)
	// The loop has no branch on a word: half of them would be wrong guesses
	// of the processor.
	for t := w.tokens; len(t) >= tokenBytes; t = t[tokenBytes:] {
		id := uint32(t[0]) | uint32(t[1])<<8 | uint32(t[2]&(lastWord>>16-1))<<16
		hit := words[id/64] >> (id % 64) & 1
		out[d/64] |= hit << (d % 64)
		d += uint32(t[2] >> 7)
	}
	st.tick(w.base)
	return out
}

// The bits of a word in a phrase search: bit i for a word that can be part
// i of the phrase, from 1.
const (
	phraseParts = 5
	wordSpaced  = 1 << 6
	wordBlank   = 1 << 7
)

// phrase returns the names that have the parts in a row, or only the parts
// if exact.
func (w *nameWords) phrase(
	st *stop,
	parts [][]byte,
	exact bool,
	matches func(key []byte) bool,
) dense {
	long := len(parts) > phraseParts
	if long {
		parts = parts[:phraseParts]
	}
	out, check := w.scan(w.phraseWords(parts, exact), len(parts), exact && !long)
	st.tick(w.base)
	if long {
		for i := range out {
			out[i] |= check[i]
		}
		w.keep(st, out, matches)
		return out
	}
	for i := range out {
		check[i] &^= out[i]
	}
	w.keep(st, check, matches)
	for i := range out {
		out[i] |= check[i]
	}
	return out
}

// phraseWords returns the bits of each word. The first part is the end of a
// word and the last part is the start of one. Any other part, and each part
// if exact, is a whole word.
func (w *nameWords) phraseWords(parts [][]byte, exact bool) []uint8 {
	bits := make([]uint8, w.keys.Len())
	r := w.keys.reader()
	for i := range bits {
		key := r.next()
		for k, part := range parts {
			if len(key) >= len(part) && bytes.Equal(key[:len(part)], part) &&
				(len(key) == len(part) || k == len(parts)-1 && !exact) {
				bits[i] |= 2 << k
			}
		}
		if !exact && bytes.HasSuffix(key, parts[0]) {
			bits[i] |= 2
		}
	}
	for _, i := range w.spaced {
		bits[i] = wordSpaced
	}
	for _, i := range w.blank {
		bits[i] = wordBlank
	}
	return bits
}

// scan returns the names with n parts in a row, and the names with a spaced
// word: the bits of a spaced word do not tell if it has more than one part.
//
// Bit i of the state says that the last words are the first i parts. The
// loop has no branch on a word, as in withWord.
func (w *nameWords) scan(bits []uint8, n int, exact bool) (out, check dense) {
	out, check = newDense(w.n), newDense(w.n)
	// A phrase can start at each word, and be found at each word. An exact
	// name starts at the first word and ends at the last one.
	anywhere := uint32(1)
	if exact {
		anywhere = 0
	}
	d, state := uint32(0), uint32(1)
	for t := w.tokens; len(t) >= tokenBytes; t = t[tokenBytes:] {
		id := uint32(t[0]) | uint32(t[1])<<8 | uint32(t[2]&(lastWord>>16-1))<<16
		b, last := uint32(bits[id]), uint32(t[2]>>7)
		blank := -(b >> 7)
		state = state<<1&b&^blank | state&blank | anywhere
		out[d/64] |= uint64(state>>n&1&(anywhere|last)) << (d % 64)
		check[d/64] |= uint64(b>>6&1) << (d % 64)
		state = state&(last-1) | last
		d += last
	}
	return out, check
}

// keep removes the names of out whose key does not match.
func (w *nameWords) keep(st *stop, out dense, matches func(key []byte) bool) {
	var key []byte
	for i := range out {
		for word := out[i]; word != 0; word &= word - 1 {
			d := i*64 + bits.TrailingZeros64(word)
			key = w.appendKey(key[:0], w.start(d))
			if !matches(key) {
				out[i] &^= 1 << (d % 64)
			}
			st.tick(1)
		}
	}
}
