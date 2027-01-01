package deckindex

import (
	"bufio"
	"bytes"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/RoaringBitmap/roaring/v2"
	"github.com/klauspost/compress/zstd"

	"github.com/dmikalova/keyforge-data/card"
)

// streamMagic starts a snapshot of format 3, before the zstd stream.
//
// Format 2 was one gob value. The gob decoder reads a whole value into a
// buffer before it decodes it, so the load of 3.6M decks held the encoded
// snapshot and the index together: a peak of about 3 GB for a heap of 1.3
// GiB. Format 3 is a stream of small gob values: each column goes in
// chunks, so the load holds one chunk at a time.
var streamMagic = []byte("KFDI3\n")

// streamFormat is the format version of streamMagic.
const streamFormat = 3

// The chunk lengths of the columns, in elements.
const (
	chunkSmall   = 1 << 12 // cards, prints
	chunkColumn  = 1 << 20 // the uint16 and uint32 columns
	chunkBytes   = 1 << 22 // the byte columns
	chunkBitmaps = 1 << 8  // slot bitmaps
)

// streamWriter writes gob values and keeps the first error.
type streamWriter struct {
	enc *gob.Encoder
	err error
}

func (w *streamWriter) put(v any) {
	if w.err == nil {
		w.err = w.enc.Encode(v)
	}
}

// putChunks writes the length of a slice, then the slice in chunks.
func putChunks[T any](w *streamWriter, s []T, chunk int) {
	w.put(len(s))
	for i := 0; i < len(s); i += chunk {
		w.put(s[i:min(i+chunk, len(s))])
	}
}

// streamReader reads gob values and keeps the first error.
type streamReader struct {
	dec *gob.Decoder
	err error
}

func (r *streamReader) get(v any) {
	if r.err == nil {
		r.err = r.dec.Decode(v)
	}
}

// getChunks reads a slice that putChunks wrote.
func getChunks[T any](r *streamReader) []T {
	var n int
	r.get(&n)
	return getChunksOf[T](r, n)
}

// getChunksOf reads the n values of a slice that putChunks wrote, after
// the length.
func getChunksOf[T any](r *streamReader, n int) []T {
	if r.err != nil || n == 0 {
		return nil
	}
	out := make([]T, 0, n)
	for len(out) < n && r.err == nil {
		var c []T
		r.get(&c)
		if r.err == nil && len(c) == 0 {
			r.err = errors.New("deckindex: empty chunk")
		}
		out = append(out, c...)
	}
	return out
}

// writeStream writes the snapshot in format 3, after streamMagic.
func writeStream(w io.Writer, s *snapshot) error {
	return writeStreamParts(w, s, true)
}

// writeStreamParts writes the snapshot. Without withOrder it leaves out the
// bonus orders, as a writer from before them did.
func writeStreamParts(w io.Writer, s *snapshot, withOrder bool) error {
	if _, err := w.Write(streamMagic); err != nil {
		return err
	}
	zw, err := zstd.NewWriter(w, zstd.WithEncoderLevel(zstd.SpeedDefault))
	if err != nil {
		return err
	}
	sw := &streamWriter{enc: gob.NewEncoder(zw)}
	h := s.Header
	h.Format = streamFormat
	sw.put(h)
	putChunks(sw, s.Cards, chunkSmall)
	sw.put(s.Sets)
	sw.put(s.Labels)
	putChunks(sw, s.Prints, chunkSmall)
	sw.put(s.Houses)
	sw.put(s.Accolades)
	putChunks(sw, s.DeckIDs, chunkColumn)
	names := s.NameCol.unpacked()
	putChunks(sw, names.Data, chunkBytes)
	putChunks(sw, names.Refs, chunkColumn)
	putChunks(sw, s.Expansion, chunkColumn)
	putChunks(sw, s.DeckHouses, chunkBytes)
	putChunks(sw, s.seenValues(), chunkColumn)
	putChunks(sw, s.Fetched, chunkColumn)
	stats := slices.Sorted(maps.Keys(s.stats))
	sw.put(stats)
	for _, k := range stats {
		putChunks(sw, s.stats[k].values(), chunkColumn)
	}
	putChunks(sw, s.SlotPrint, chunkColumn)
	putChunks(sw, s.PrintSlots, chunkBitmaps)
	sw.put(legacyOf(s))
	icons := slices.Sorted(maps.Keys(s.Bonus))
	sw.put(icons)
	for _, k := range icons {
		putChunks(sw, s.Bonus[k], chunkBitmaps)
	}
	putChunks(sw, s.AccoladeDecks, chunkBitmaps)
	// The bonus orders come last: a reader from before them stops at the
	// accolades, and readStream reads a snapshot without them.
	if withOrder {
		slots, idx := bonusOrderColumns(s.BonusOrder)
		sw.put(s.BonusOrders)
		putChunks(sw, slots, chunkColumn)
		putChunks(sw, idx, chunkColumn)
		// The name ranks come after the bonus orders, for the same reason.
		if len(s.NameRank) > 0 {
			putChunks(sw, s.NameRank, chunkColumn)
		}
	}
	if sw.err != nil {
		_ = zw.Close()
		return fmt.Errorf("deckindex: encode: %w", sw.err)
	}
	return zw.Close()
}

func legacyOf(s *snapshot) *roaring.Bitmap {
	if s.Legacy == nil {
		return roaring.New()
	}
	return s.Legacy
}

func uniqueOf(s *snapshot) *roaring.Bitmap {
	if s.Unique == nil {
		return roaring.New()
	}
	return s.Unique
}

func pairsOf(s *snapshot) *roaring.Bitmap {
	if s.ProphecyPairs == nil {
		return roaring.New()
	}
	return s.ProphecyPairs
}

// readStream reads a snapshot of format 3, after streamMagic.
func readStream(r io.Reader) (snapshot, error) {
	zr, err := zstd.NewReader(r, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true))
	if err != nil {
		return snapshot{}, err
	}
	defer zr.Close()
	sr := &streamReader{dec: gob.NewDecoder(zr)}
	var s snapshot
	sr.get(&s.Header)
	if sr.err == nil && s.Header.Format != streamFormat {
		return snapshot{}, fmt.Errorf("%w %d", ErrFormat, s.Header.Format)
	}
	s.Cards = getChunks[card.Card](sr)
	sr.get(&s.Sets)
	sr.get(&s.Labels)
	s.Prints = getChunks[Print](sr)
	sr.get(&s.Houses)
	sr.get(&s.Accolades)
	s.DeckIDs = getChunks[[16]byte](sr)
	s.NameCol.Data = getChunks[byte](sr)
	s.NameCol.Refs = getChunks[uint64](sr)
	s.Expansion = getChunks[uint16](sr)
	s.DeckHouses = getChunks[uint8](sr)
	s.Seen = getChunks[uint32](sr)
	s.Fetched = getChunks[uint32](sr)
	var stats []string
	sr.get(&stats)
	s.stats = make(map[string]*column, len(stats))
	for _, k := range stats {
		s.stats[k] = columnOf(getChunks[uint16](sr))
	}
	s.SlotPrint = getChunks[uint16](sr)
	s.PrintSlots = getChunks[*roaring.Bitmap](sr)
	s.Legacy = roaring.New()
	sr.get(s.Legacy)
	var icons []string
	sr.get(&icons)
	s.Bonus = make(map[string][]*roaring.Bitmap, len(icons))
	for _, k := range icons {
		s.Bonus[k] = getChunks[*roaring.Bitmap](sr)
	}
	s.AccoladeDecks = getChunks[*roaring.Bitmap](sr)
	if sr.err == nil && readBonusOrder(sr, &s) {
		s.NameRank = readNameRank(sr)
	}
	if sr.err != nil {
		return snapshot{}, fmt.Errorf("deckindex: decode: %w", sr.err)
	}
	return s, nil
}

// readSnapshot reads a snapshot of any format from minFormat to format. A
// snapshot of format 4 also gives the built parts of the index.
func readSnapshot(r io.Reader) (snapshot, *built, error) {
	br := bufio.NewReaderSize(r, 1<<20)
	head, err := br.Peek(len(streamMagic))
	if err == nil && bytes.Equal(head, sectionMagic) {
		if _, err := br.Discard(len(sectionMagic)); err != nil {
			return snapshot{}, nil, err
		}
		return readSections(br)
	}
	if err == nil && bytes.Equal(head, streamMagic) {
		if _, err := br.Discard(len(streamMagic)); err != nil {
			return snapshot{}, nil, err
		}
		s, err := readStream(br)
		return s, nil, err
	}
	s, err := readGob(br)
	return s, nil, err
}

// readGob reads a snapshot of format 1 or 2: one gob value.
func readGob(r io.Reader) (snapshot, error) {
	zr, err := zstd.NewReader(r)
	if err != nil {
		return snapshot{}, err
	}
	defer zr.Close()
	var s snapshot
	if err := gob.NewDecoder(zr).Decode(&s); err != nil {
		return snapshot{}, fmt.Errorf("deckindex: decode: %w", err)
	}
	if s.Header.Format < minFormat || s.Header.Format >= streamFormat {
		return snapshot{}, fmt.Errorf("%w %d", ErrFormat, s.Header.Format)
	}
	s.stats = make(map[string]*column, len(s.Stats))
	for k, vals := range s.Stats {
		s.stats[k] = columnOf(vals)
	}
	s.Stats = nil
	return s, nil
}

// LoadIDs reads the header and the deck IDs of a snapshot, without the rest
// of the index. Format 3 has the deck IDs near the start, so the read stops
// there: data.keyforge.cards keeps the known decks in about 60 MB in place
// of the whole index. An older format is read whole.
func LoadIDs(r io.Reader) (Header, [][16]byte, error) {
	br := bufio.NewReader(r)
	head, err := br.Peek(len(streamMagic))
	if err == nil && bytes.Equal(head, sectionMagic) {
		if _, err := br.Discard(len(sectionMagic)); err != nil {
			return Header{}, nil, err
		}
		return loadIDsSections(br)
	}
	if err != nil || !bytes.Equal(head, streamMagic) {
		s, err := readGob(br)
		return s.Header, s.DeckIDs, err
	}
	if _, err := br.Discard(len(streamMagic)); err != nil {
		return Header{}, nil, err
	}
	zr, err := zstd.NewReader(br, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true))
	if err != nil {
		return Header{}, nil, err
	}
	defer zr.Close()
	sr := &streamReader{dec: gob.NewDecoder(zr)}
	var s snapshot
	sr.get(&s.Header)
	_ = getChunks[card.Card](sr)
	sr.get(&s.Sets)
	sr.get(&s.Labels)
	_ = getChunks[Print](sr)
	sr.get(&s.Houses)
	sr.get(&s.Accolades)
	ids := getChunks[[16]byte](sr)
	if sr.err != nil {
		return Header{}, nil, fmt.Errorf("deckindex: decode: %w", sr.err)
	}
	return s.Header, ids, nil
}

// readBonusOrder reads the bonus orders at the end of a stream. A snapshot
// from before them ends after the accolades. It returns true if it read
// them.
func readBonusOrder(sr *streamReader, s *snapshot) bool {
	var orders []string
	if err := sr.dec.Decode(&orders); err != nil {
		if !errors.Is(err, io.EOF) {
			sr.err = err
		}
		return false
	}
	slots := getChunks[uint32](sr)
	idx := getChunks[uint16](sr)
	if sr.err != nil {
		return false
	}
	if len(slots) != len(idx) {
		sr.err = errors.New("deckindex: bonus order columns differ in length")
		return false
	}
	s.BonusOrders = orders
	s.BonusOrder = make(map[uint32]uint16, len(slots))
	for i, slot := range slots {
		s.BonusOrder[slot] = idx[i]
	}
	return true
}

// readNameRank reads the name ranks after the bonus orders. A snapshot from
// before them ends after the bonus orders, and has no ranks.
func readNameRank(sr *streamReader) []uint32 {
	var n int
	if err := sr.dec.Decode(&n); err != nil {
		if !errors.Is(err, io.EOF) {
			sr.err = err
		}
		return nil
	}
	return getChunksOf[uint32](sr, n)
}
