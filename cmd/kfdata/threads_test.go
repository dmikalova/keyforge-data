package main

import (
	"io"
	"path/filepath"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/overrides"
)

// TestThreadsAddKeepsNotes checks that adding a thread keeps the curated
// notes of _threads.json.
func TestThreadsAddKeepsNotes(t *testing.T) {
	dir := t.TempDir()
	note := overrides.NoteRule{
		Kind:  "special",
		Title: "Exchange Officer",
		Text:  "Always a Maverick",
	}
	if err := overrides.Save(
		dir,
		overrides.ThreadsFile,
		overrides.File{Notes: []overrides.NoteRule{note}},
	); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, overrides.ThreadsFile+".json")
	threads, err := readThreads(file)
	if err != nil {
		t.Fatal(err)
	}
	cards := []card.Card{{Title: "Faygin"}, {Title: "Urchin"}}
	if err := threadsAdd(
		io.Discard,
		file,
		cards,
		threads,
		"Pair",
		[]string{"Faygin", "Urchin"},
	); err != nil {
		t.Fatal(err)
	}
	f, err := overrides.Load(dir, overrides.ThreadsFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Threads) != 1 || len(f.Notes) != 1 || f.Notes[0] != note {
		t.Errorf("threads %+v notes %+v", f.Threads, f.Notes)
	}
}
