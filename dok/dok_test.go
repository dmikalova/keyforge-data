package dok

import (
	"archive/zip"
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

// export makes a DoK export zip with the lines as its decks.
func export(t *testing.T, lines ...string) *zip.Reader {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, err := zw.Create(decksFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(f, strings.Join(lines, "\n")+"\n"); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	r, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestExportToSmallFile(t *testing.T) {
	decks, err := ReadExport(export(
		t,
		`{"keyforgeId":"BB","id":9,"importDateTime":"2026-12-31T02:22:04.816502Z","sasValues":{"id":1}}`,
		`{"keyforgeId":"aa","id":2,"importDateTime":null,"sasValues":null}`,
		`{"keyforgeId":"cc","id":4,"importDateTime":"2019-06-01T10:09:05.449Z"}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	want := []Deck{
		{Seq: 2, ID: "aa"},
		{Seq: 4, ID: "cc", Imported: time.Date(2019, 6, 1, 10, 9, 5, 449e6, time.UTC)},
		{Seq: 9, ID: "bb", Imported: time.Date(2026, 12, 31, 2, 22, 4, 816502e3, time.UTC)},
	}
	if !slices.Equal(decks, want) {
		t.Errorf("export = %v, want %v", decks, want)
	}
	var buf bytes.Buffer
	if err := Write(&buf, decks); err != nil {
		t.Fatal(err)
	}
	var got []Deck
	for d, err := range Read(&buf) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, d)
	}
	if !slices.Equal(got, want) {
		t.Errorf("small file = %v, want %v", got, want)
	}
}

func TestReadExportErrors(t *testing.T) {
	for name, lines := range map[string][]string{
		"same number": {`{"keyforgeId":"aa","id":1}`, `{"keyforgeId":"bb","id":1}`},
		"same deck":   {`{"keyforgeId":"aa","id":1}`, `{"keyforgeId":"AA","id":2}`},
		"no number":   {`{"keyforgeId":"aa"}`},
		"no deck":     {`{"id":1}`},
	} {
		if _, err := ReadExport(export(t, lines...)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestCompare(t *testing.T) {
	seqs := make([]int64, 1000)
	for i := range seqs {
		seqs[i] = int64(i*7 + 1)
	}
	if o := Compare(seqs); !o.Pass() || o.InOrder != 1000 || o.Reverse != 1 || o.ShiftMax != 0 {
		t.Errorf("same order = %+v, want a pass with no shift", o)
	}
	early := slices.Clone(seqs)
	early[900] = 0
	if o := Compare(early); !o.Pass() || o.InOrder != 999 || o.ShiftMax != 900 {
		t.Errorf("one early deck = %+v, want a pass with a shift of 900", o)
	}
	block := slices.Clone(seqs)
	slices.Reverse(block[500:510])
	if o := Compare(block); o.Pass() || o.Reverse != 10 {
		t.Errorf("reversed block = %+v, want no pass", o)
	}
	moved := slices.Concat(seqs[500:], seqs[:500])
	if o := Compare(moved); o.Pass() || o.InOrder != 500 {
		t.Errorf("moved half = %+v, want no pass", o)
	}
	if o := Compare(nil); o.Pass() {
		t.Errorf("no decks = %+v, want no pass", o)
	}
}
