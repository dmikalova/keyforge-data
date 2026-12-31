package dates

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"iter"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/klauspost/compress/zstd"
)

// header is the first line of the deck-dates file.
const header = "#id\testimate\tbound\trule\tmodel"

// Row is one line of the deck-dates file.
type Row struct {
	// ID is the Master Vault deck ID.
	ID string
	// Estimate is the estimated registration time, in Unix seconds.
	Estimate int64
	// Bound is the time between the earliest and the latest possible
	// registration, in seconds.
	Bound int64
	Rule  Rule
	// Model is the model version.
	Model int
}

// Write writes the file: zstd, one line for each deck, tab-separated, in the
// order of the decks of each set sequence. The first line starts with #. The
// estimate is in Unix seconds, and the bound in seconds.
func Write(w io.Writer, in *Input, res *Result) error {
	zw, err := zstd.NewWriter(w, zstd.WithEncoderLevel(zstd.SpeedBetterCompression))
	if err != nil {
		return err
	}
	bw := bufio.NewWriter(zw)
	_, _ = bw.WriteString(header + "\n")
	for _, s := range slices.Sorted(maps.Keys(res.Sets)) {
		for _, i := range res.Sets[s] {
			d := res.Dates[i]
			// The writer keeps its first error, and Flush returns it.
			_, _ = fmt.Fprintf(bw, "%s\t%d\t%d\t%s\t%d\n",
				in.Decks[i].ID, d.Estimate, d.Latest-d.Earliest, d.Rule, ModelVersion)
		}
	}
	return errors.Join(bw.Flush(), zw.Close())
}

// Read yields the rows of the file. It stops after an error.
func Read(r io.Reader) iter.Seq2[Row, error] {
	return func(yield func(Row, error) bool) {
		zr, err := zstd.NewReader(r)
		if err != nil {
			yield(Row{}, err)
			return
		}
		defer zr.Close()
		sc := bufio.NewScanner(zr)
		sc.Buffer(make([]byte, 64*1024), 1<<20)
		for n := 1; sc.Scan(); n++ {
			line := sc.Text()
			if strings.HasPrefix(line, "#") {
				continue
			}
			row, err := parseRow(line)
			if err != nil {
				yield(Row{}, fmt.Errorf("dates: line %d: %w", n, err))
				return
			}
			if !yield(row, nil) {
				return
			}
		}
		if err := sc.Err(); err != nil {
			yield(Row{}, fmt.Errorf("dates: %w", err))
		}
	}
}

func parseRow(line string) (Row, error) {
	f := strings.Split(line, "\t")
	if len(f) != 5 {
		return Row{}, fmt.Errorf("%d fields, want 5", len(f))
	}
	var row Row
	var err error
	row.ID = f[0]
	if row.Estimate, err = strconv.ParseInt(f[1], 10, 64); err != nil {
		return Row{}, err
	}
	if row.Bound, err = strconv.ParseInt(f[2], 10, 64); err != nil {
		return Row{}, err
	}
	if row.Rule = ParseRule(f[3]); row.Rule == 0 {
		return Row{}, fmt.Errorf("unknown rule %q", f[3])
	}
	if row.Model, err = strconv.Atoi(f[4]); err != nil {
		return Row{}, err
	}
	return row, nil
}
