package deckindex

import (
	"slices"
	"testing"

	"github.com/RoaringBitmap/roaring/v2"
)

// TestColumnWidens checks that a stat column keeps one byte per deck until
// a value is over 255, and keeps every value when it widens.
func TestColumnWidens(t *testing.T) {
	c := newColumn(3)
	c.set(0, 7)
	c.set(1, 255)
	c.grow()
	if c.wide != nil || c.len() != 4 || c.at(1) != 255 {
		t.Fatalf("narrow column %+v", c)
	}
	c.set(2, 300)
	if c.narrow != nil || !slices.Equal(c.values(), []uint16{7, 255, 300, 0}) {
		t.Fatalf("wide column %+v", c)
	}
	c.grow()
	if c.len() != 5 || c.at(4) != 0 {
		t.Fatalf("grown wide column %+v", c)
	}
	if columnOf([]uint16{1, 2}).wide != nil || columnOf([]uint16{1, 256}).narrow != nil {
		t.Errorf("columnOf picked the wrong width")
	}
}

// TestDeckLookup checks the sorted deck IDs and the decks added after the
// load.
func TestDeckLookup(t *testing.T) {
	ids := [][16]byte{{9}, {1}, {5, 1}, {5}, {0, 0, 0, 0, 0, 0, 0, 0, 3}}
	l := newDeckLookup(ids)
	for i, id := range ids {
		if d, ok := l.find(ids, id); !ok || d != uint32(i) {
			t.Errorf("find %v = %d %v, want %d", id, d, ok, i)
		}
	}
	if _, ok := l.find(ids, [16]byte{4}); ok {
		t.Errorf("found a missing deck")
	}
	ids = append(ids, [16]byte{2})
	l.add(ids[5], 5)
	if d, ok := l.find(ids, [16]byte{2}); !ok || d != 5 {
		t.Errorf("added deck = %d %v", d, ok)
	}
}

// TestLRUBytes checks that the cache drops the oldest entries over its
// byte limit, and does not keep a value larger than the limit.
func TestLRUBytes(t *testing.T) {
	c := newLRU(10, 100)
	c.put("a", make([]uint32, 10))
	c.put("b", make([]uint32, 10))
	c.put("c", make([]uint32, 10))
	if _, ok := c.get("a"); ok {
		t.Errorf("kept a over the limit")
	}
	if _, ok := c.get("c"); !ok || c.bytes != 80 {
		t.Errorf("c missing, bytes %d", c.bytes)
	}
	c.put("big", make([]uint32, 30))
	if _, ok := c.get("big"); ok {
		t.Errorf("kept a value over the limit")
	}
	bm := roaring.BitmapOf(1, 2, 3)
	c.put("bm", bm)
	if v, ok := c.get("bm"); !ok || v.(*roaring.Bitmap) != bm {
		t.Errorf("bitmap missing")
	}
	c.clear()
	if c.bytes != 0 || len(c.keys) != 0 {
		t.Errorf("clear left %d bytes", c.bytes)
	}
}
