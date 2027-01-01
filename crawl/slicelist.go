package crawl

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"iter"
	"strconv"
	"strings"

	"github.com/klauspost/compress/zstd"
)

// SliceListHeader is the first line of the slice list file.
const SliceListHeader = "#expansion\thouses\tsearch\tcount\topen\tpriority\thours\tpages"

// ListedSlice is one line of the scored slice list that the dates job writes
// and the crawler reads (ADR 0017, "den"). The lines are in the order of
// their score: the first slice goes first.
type ListedSlice struct {
	OrderSlice
	// Open is the number of decks without a feed place that the slice
	// reaches, when the slices before it are read. Priority is the number
	// of those that the model marks as urgent.
	Open, Priority int
	// Hours is the bound of those decks that a feed place can remove, in
	// hours. Pages is the cost of the slice in feed pages.
	Hours int64
	Pages int
}

// WriteSliceList writes the list: zstd, tab-separated, a first line that
// starts with #.
func WriteSliceList(w io.Writer, list []ListedSlice) error {
	zw, err := zstd.NewWriter(w)
	if err != nil {
		return err
	}
	bw := bufio.NewWriter(zw)
	_, _ = bw.WriteString(SliceListHeader + "\n")
	for _, s := range list {
		_, _ = fmt.Fprintf(bw, "%d\t%s\t%s\t%d\t%d\t%d\t%d\t%d\n",
			s.Expansion, strings.Join(s.Houses, ","), s.Search, s.Count,
			s.Open, s.Priority, s.Hours, s.Pages)
	}
	return errors.Join(bw.Flush(), zw.Close())
}

// ReadSliceList yields the slices of the list in its order. It stops after
// an error.
func ReadSliceList(r io.Reader) iter.Seq2[ListedSlice, error] {
	return func(yield func(ListedSlice, error) bool) {
		zr, err := zstd.NewReader(r)
		if err != nil {
			yield(ListedSlice{}, err)
			return
		}
		defer zr.Close()
		sc := bufio.NewScanner(zr)
		for n := 1; sc.Scan(); n++ {
			line := sc.Text()
			if strings.HasPrefix(line, "#") {
				continue
			}
			s, err := parseListed(line)
			if err != nil {
				yield(ListedSlice{}, fmt.Errorf("slice list line %d: %w", n, err))
				return
			}
			if !yield(s, nil) {
				return
			}
		}
		if err := sc.Err(); err != nil {
			yield(ListedSlice{}, fmt.Errorf("slice list: %w", err))
		}
	}
}

func parseListed(line string) (ListedSlice, error) {
	f := strings.Split(line, "\t")
	if len(f) != 8 {
		return ListedSlice{}, fmt.Errorf("%d fields, want 8", len(f))
	}
	var s ListedSlice
	nums := []*int{&s.Expansion, nil, nil, &s.Count, &s.Open, &s.Priority, nil, &s.Pages}
	for i, dst := range nums {
		if dst == nil {
			continue
		}
		v, err := strconv.Atoi(f[i])
		if err != nil {
			return ListedSlice{}, err
		}
		*dst = v
	}
	var err error
	if s.Hours, err = strconv.ParseInt(f[6], 10, 64); err != nil {
		return ListedSlice{}, err
	}
	if f[1] != "" {
		s.Houses = strings.Split(f[1], ",")
	}
	s.Search = f[2]
	if s.Expansion == 0 {
		return ListedSlice{}, errors.New("no expansion")
	}
	return s, nil
}
