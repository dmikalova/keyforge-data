// Package dok reads the order and the import dates of the decks from the
// data export of Decks of KeyForge (DoK), for the registration dates (ADR
// 0017). It keeps the deck ID, the import number and the import time, and
// nothing else of the export.
//
// The export is a zip with decks.ndjson: one deck for each line. The import
// writes a small file: tab-separated lines with the import number, the deck
// ID and the import time, in the order of the import number, with zstd.
package dok

import (
	"archive/zip"
	"bufio"
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"iter"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

// decksFile is the file of the export with the decks.
const decksFile = "decks.ndjson"

// maxLine is the longest line of the files that the readers accept.
const maxLine = 1 << 20

// Deck is one deck of the export.
type Deck struct {
	// Seq is the number that DoK gave the deck at its import. The numbers
	// have gaps, so only their order counts.
	Seq int64
	// ID is the Master Vault deck ID.
	ID string
	// Imported is the time of the import. It is zero for the decks from
	// before 2019-06-01.
	Imported time.Time
}

// ReadExport reads the decks of the export and sorts them by Seq. It is an
// error if two decks have the same number or the same ID.
func ReadExport(z *zip.Reader) ([]Deck, error) {
	f, err := z.Open(decksFile)
	if err != nil {
		return nil, fmt.Errorf("dok: %w", err)
	}
	defer func() { _ = f.Close() }()
	var out []Deck
	sc := newScanner(f)
	for sc.Scan() {
		var d struct {
			Seq      int64      `json:"id"`
			ID       string     `json:"keyforgeId"`
			Imported *time.Time `json:"importDateTime"`
		}
		if err := json.Unmarshal(sc.Bytes(), &d); err != nil {
			return nil, fmt.Errorf("dok: %s line %d: %w", decksFile, len(out)+1, err)
		}
		if d.Seq <= 0 || d.ID == "" {
			return nil, fmt.Errorf("dok: %s line %d has no id", decksFile, len(out)+1)
		}
		deck := Deck{Seq: d.Seq, ID: strings.ToLower(d.ID)}
		if d.Imported != nil {
			deck.Imported = d.Imported.UTC()
		}
		out = append(out, deck)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("dok: read %s: %w", decksFile, err)
	}
	slices.SortFunc(out, func(a, b Deck) int { return cmp.Compare(a.Seq, b.Seq) })
	return out, checkUnique(out)
}

func checkUnique(decks []Deck) error {
	ids := make(map[string]struct{}, len(decks))
	for i, d := range decks {
		if i > 0 && decks[i-1].Seq == d.Seq {
			return fmt.Errorf("dok: two decks have the number %d", d.Seq)
		}
		if _, ok := ids[d.ID]; ok {
			return fmt.Errorf("dok: the deck %s is in the export two times", d.ID)
		}
		ids[d.ID] = struct{}{}
	}
	return nil
}

// Write writes the decks to the small file.
func Write(w io.Writer, decks []Deck) error {
	zw, err := zstd.NewWriter(w, zstd.WithEncoderLevel(zstd.SpeedBetterCompression))
	if err != nil {
		return err
	}
	bw := bufio.NewWriter(zw)
	for _, d := range decks {
		at := ""
		if !d.Imported.IsZero() {
			at = d.Imported.Format(time.RFC3339Nano)
		}
		// The writer keeps its first error, and Flush returns it.
		_, _ = fmt.Fprintf(bw, "%d\t%s\t%s\n", d.Seq, d.ID, at)
	}
	return errors.Join(bw.Flush(), zw.Close())
}

// Read yields the decks of the small file, in the order of Seq. It stops
// after an error.
func Read(r io.Reader) iter.Seq2[Deck, error] {
	return func(yield func(Deck, error) bool) {
		zr, err := zstd.NewReader(r)
		if err != nil {
			yield(Deck{}, err)
			return
		}
		defer zr.Close()
		sc := newScanner(zr)
		for n := 1; sc.Scan(); n++ {
			d, err := parseLine(sc.Text())
			if err != nil {
				yield(Deck{}, fmt.Errorf("dok: line %d: %w", n, err))
				return
			}
			if !yield(d, nil) {
				return
			}
		}
		if err := sc.Err(); err != nil {
			yield(Deck{}, fmt.Errorf("dok: %w", err))
		}
	}
}

func parseLine(line string) (Deck, error) {
	f := strings.Split(line, "\t")
	if len(f) != 3 {
		return Deck{}, fmt.Errorf("%d fields, want 3", len(f))
	}
	seq, err := strconv.ParseInt(f[0], 10, 64)
	if err != nil {
		return Deck{}, err
	}
	d := Deck{Seq: seq, ID: f[1]}
	if f[2] != "" {
		if d.Imported, err = time.Parse(time.RFC3339Nano, f[2]); err != nil {
			return Deck{}, err
		}
	}
	return d, nil
}

func newScanner(r io.Reader) *bufio.Scanner {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), maxLine)
	return sc
}
