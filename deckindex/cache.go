package deckindex

import (
	"slices"
	"sync"

	"github.com/RoaringBitmap/roaring/v2"
)

// The memory limits of the caches. A slot bitmap of a broad card query
// can take 20 MB, and a sorted result of every deck takes 14.5 MB, so a
// limit by the number of entries alone does not limit the memory. The
// decks site runs near its memory limit (GOMEMLIMIT), so the caches stay
// small: 112 MB together.
const (
	cacheEntries   = 256
	cacheBytes     = 64 << 20
	sortEntries    = 16
	sortCacheBytes = 48 << 20
)

// lru is a small cache of bitmaps and sorted results by key. It drops the
// oldest entries when it has more than max entries or more than maxBytes.
type lru struct {
	mu       sync.Mutex
	max      int
	maxBytes int
	bytes    int
	keys     []string
	items    map[string]cached
}

type cached struct {
	v    any
	size int
}

func newLRU(n, maxBytes int) *lru {
	return &lru{max: n, maxBytes: maxBytes, items: map[string]cached{}}
}

// sizeOf returns the bytes of a cached value.
func sizeOf(v any) int {
	switch v := v.(type) {
	case *roaring.Bitmap:
		return int(v.GetSizeInBytes())
	case []uint32:
		return 4 * len(v)
	case *column:
		return len(v.narrow) + 2*len(v.wide) + len(v.small)
	}
	return 0
}

func (c *lru) get(k string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.items[k]
	if ok {
		i := slices.Index(c.keys, k)
		c.keys = append(slices.Delete(c.keys, i, i+1), k)
	}
	return e.v, ok
}

// put adds a value. A value larger than the limit is not kept.
func (c *lru) put(k string, v any) {
	size := sizeOf(v)
	if size > c.maxBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.items[k]; ok {
		c.bytes -= old.size
	} else {
		c.keys = append(c.keys, k)
	}
	c.items[k] = cached{v: v, size: size}
	c.bytes += size
	for len(c.keys) > c.max || c.bytes > c.maxBytes {
		c.bytes -= c.items[c.keys[0]].size
		delete(c.items, c.keys[0])
		c.keys = c.keys[1:]
	}
}

func (c *lru) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.keys = nil
	c.bytes = 0
	c.items = map[string]cached{}
}
