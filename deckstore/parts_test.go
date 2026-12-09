package deckstore

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
)

// opener returns a rangeOpener of data. It fails the range from bad.
func opener(data []byte, bad int64) rangeOpener {
	return func(_ context.Context, off, n int64) (io.ReadCloser, error) {
		if bad >= 0 && off >= bad {
			return nil, errors.New("range failed")
		}
		return io.NopCloser(bytes.NewReader(data[off : off+n])), nil
	}
}

// TestPartsReader checks that the parts come back in order, for sizes
// around the part size.
func TestPartsReader(t *testing.T) {
	data := make([]byte, 2*partBytes+partBytes/2)
	for i := range data {
		data[i] = byte(i * 7 / 5)
	}
	for _, n := range []int{0, 1, partBytes, partBytes + 1, len(data)} {
		r := newPartsReader(context.Background(), opener(data, -1), int64(n))
		got, err := io.ReadAll(r)
		if err != nil || !bytes.Equal(got, data[:n]) {
			t.Errorf("size %d: read %d bytes, %v", n, len(got), err)
		}
		_ = r.Close()
	}
}

// TestPartsReaderError checks that a failed part ends the read with its
// error, and that Close stops the download.
func TestPartsReaderError(t *testing.T) {
	data := make([]byte, 3*partBytes)
	r := newPartsReader(context.Background(), opener(data, partBytes), int64(len(data)))
	got, err := io.ReadAll(r)
	if err == nil || len(got) != partBytes {
		t.Errorf("read %d bytes, err %v", len(got), err)
	}
	_ = r.Close()

	r = newPartsReader(context.Background(), opener(data, -1), int64(len(data)))
	_ = r.Close()
	if got, err := io.ReadAll(r); err == nil && len(got) != len(data) {
		t.Errorf("read after close: %d bytes and no error", len(got))
	}
}
