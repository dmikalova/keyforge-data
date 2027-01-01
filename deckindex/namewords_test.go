package deckindex

import (
	"bytes"
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-data/query"
)

// wordNames returns names with each form of a word: an empty name, double
// spaces, punctuation, other scripts, more affixes than forms has room for,
// and a word that is too long for a packed length.
func wordNames() []string {
	names := []string{
		"", " ", "  ", "a", " a ", "a  b", "Beta of the “Vault”", "It’s a test",
		"Rock-Hard, Kjell", "ROCK HARD", "rock-hard", "-rock hard-", "O'Neil", "“”", "!",
		"Éstelle d’Été", "Евгений Злой", "恶 双生", "ŉ", "ßtraße", "İstanbul", "ǆ",
		"a,b c", "ab c", "the of", "of the", "of the vault of the", "The  Vault",
		strings.Repeat("x", 300) + " y", "q " + strings.Repeat("“", 300) + "z",
	}
	for i := range 400 {
		affix := strings.NewReplacer("0", "!", "1", ".", "2", "(").
			Replace(strconv.FormatInt(int64(i), 3))
		names = append(names, fmt.Sprintf("%sword%d%s", affix, i, affix))
	}
	r := rand.New(rand.NewPCG(3, 4))
	for range 1500 {
		parts := make([]string, 1+r.IntN(5))
		for i := range parts {
			parts[i] = names[r.IntN(len(names))]
		}
		names = append(names, strings.Join(parts, " "))
	}
	return names
}

// TestNameWords checks that each name and each word key comes back from the
// words, and that the form of a word is right for it.
func TestNameWords(t *testing.T) {
	t.Parallel()

	names := wordNames()
	w, err := newNameWords(len(names), func(d int) string { return names[d] })
	if err != nil {
		t.Fatal(err)
	}
	if len(w.forms) != 255 {
		t.Errorf("%d forms, want 255", len(w.forms))
	}
	for d, name := range names {
		if got := w.get(uint32(d)); got != name {
			t.Errorf("name %d = %q, want %q", d, got, name)
		}
		key, want := w.appendKey(nil, w.start(d)), nameKey(nil, []byte(query.Fold(name)))
		if !bytes.Equal(key, want) {
			t.Errorf("key of %q = %q, want %q", name, key, want)
		}
	}
}

// TestNameWordsSearch checks each search against a pass over the keys, also
// with names that changed.
func TestNameWordsSearch(t *testing.T) {
	t.Parallel()

	names := wordNames()
	w, err := newNameWords(len(names), func(d int) string { return names[d] })
	if err != nil {
		t.Fatal(err)
	}
	names = slices.Clone(names)
	change := func(d int, name string) {
		for d >= len(names) {
			names = append(names, "")
			w.grow()
		}
		names[d] = name
		w.set(uint32(d), name)
	}
	check := func(when string) {
		t.Helper()
		st := newStop(context.Background())
		for _, text := range []string{
			"", "a", "b", "vault", "of the", "the of", "f t", "rock hard", "rockhard", "rock-hard",
			"ab", "a b", "its", "xx y", "estelle", "злой", "zzz", "word", "1word", "d 1",
			strings.Repeat("x", 300), "of the vault of the", "f the vault of th", "a b vault",
			"a b vault of the va", "the the", "b c", "a a", "злой a", "the of a", "b c of",
			"a b a b a b a", "a a a", "a a a a a a",
		} {
			for _, exact := range []bool{false, true} {
				want := nameKey(nil, []byte(query.Fold(text)))
				got := w.search(st, want, exact)
				matches := func(key []byte) bool {
					return !exact && bytes.Contains(key, want) || exact && bytes.Equal(key, want)
				}
				// A pass over the words gives the same names as the keys.
				scan := got
				if len(want) > 0 {
					scan = w.phrase(st, bytes.Split(want, []byte(" ")), exact, matches)
				}
				for d, name := range names {
					key := nameKey(nil, []byte(query.Fold(name)))
					hit := matches(key)
					if got.has(uint32(d)) != hit {
						t.Errorf("%s: %q (exact %v) finds %q: %v", when, text, exact, name, !hit)
					}
					_, changed := w.over[uint32(d)]
					one := !exact && !bytes.Contains(want, []byte(" "))
					if !one && !changed && scan.has(uint32(d)) != hit {
						t.Errorf(
							"%s: a pass for %q (exact %v) finds %q: %v",
							when,
							text,
							exact,
							name,
							!hit,
						)
					}
				}
			}
		}
	}
	check("new")
	change(3, "Of the New Vault")
	change(6, "nothing")
	change(len(names)+2, "rock hard")
	check("changed")
	for d, name := range names {
		if got := w.get(uint32(d)); got != name {
			t.Errorf("name %d after a change = %q, want %q", d, got, name)
		}
	}
}

// TestNameWordsBad checks that columns that do not fit together give an
// error, and not a panic in a later search.
func TestNameWordsBad(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(w *nameWords){
		"a word outside the words":  func(w *nameWords) { w.tokens[1] = 0xff },
		"a cut token":               func(w *nameWords) { w.tokens = w.tokens[1:] },
		"no last word":              func(w *nameWords) { w.tokens[len(w.tokens)-1] = 0 },
		"one more name":             func(w *nameWords) { w.base++ },
		"a form outside the forms":  func(w *nameWords) { w.form[0] = 200 },
		"fewer forms than words":    func(w *nameWords) { w.form = w.form[1:] },
		"no tokens":                 func(w *nameWords) { w.tokens = nil },
		"fewer raw words than keys": func(w *nameWords) { w.raw = Strings{} },
	} {
		names := []string{"Alpha, the Bold", "Beta"}
		w, err := newNameWords(len(names), func(d int) string { return names[d] })
		if err != nil {
			t.Fatal(err)
		}
		w.keys, w.raw = w.keys.unpacked(), w.raw.unpacked()
		change(w)
		if err := w.finish(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
