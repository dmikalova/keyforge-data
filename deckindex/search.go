package deckindex

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/query"
	"github.com/dmikalova/keyforge-data/sets"
)

// Summary is one deck in a result list.
type Summary struct {
	ID        string
	Name      string
	Set       sets.Set
	Houses    []string
	Accolades int
	Seen      time.Time
	Fetched   time.Time
	// Stats are the counts and totals of the deck by stat key.
	Stats map[string]int
}

// Count is one facet value and its number of decks in a result.
type Count struct {
	Value string
	Label string
	N     int
}

// Result is one page of a search.
type Result struct {
	Query *query.Query
	// Total is the number of matching decks.
	Total int
	Decks []Summary
	// Sets and Houses count the matching decks by set and by house.
	Sets   []Count
	Houses []Count
}

// Search runs a deck query and returns the page of decks from offset. The
// default order is the newest deck first. A user term (is:mine, tag:,
// note:) matches no deck: use SearchFor.
func (x *Index) Search(ctx context.Context, src string, offset, limit int) (*Result, error) {
	return x.SearchFor(ctx, src, offset, limit, nil)
}

// SearchFor is Search with the decks of the user terms from user. A nil
// user matches no deck. The results of a query with a user term stay out
// of the caches.
func (x *Index) SearchFor(
	ctx context.Context,
	src string,
	offset, limit int,
	user UserDecks,
) (_ *Result, err error) {
	q, err := x.Parse(src)
	if err != nil {
		return nil, err
	}
	found, err := userDecks(ctx, q, user)
	if err != nil {
		return nil, err
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	st := newStop(ctx)
	if found != nil {
		st.user = make(map[UserTerm]*roaring.Bitmap, len(found))
		for t, ids := range found {
			st.user[t] = x.deckSet(ids)
		}
	}
	defer func() {
		if e := stopErr(recover()); e != nil {
			err = e
		}
	}()
	bm := x.match(st, q.Root)
	r := &Result{Query: q, Total: int(bm.GetCardinality())}
	for _, d := range x.page(st, q, bm, offset, limit) {
		r.Decks = append(r.Decks, x.summary(d))
	}
	r.Sets, r.Houses = x.facets(bm)
	return r, nil
}

// page returns the decks of one page in the query's order.
func (x *Index) page(st *stop, q *query.Query, bm *roaring.Bitmap, offset, limit int) []uint32 {
	if offset < 0 || limit <= 0 || offset >= int(bm.GetCardinality()) {
		return nil
	}
	key, _ := q.Directive(DirSort)
	desc := key == "" || key == "seen" || isStatSort(key)
	if o, ok := q.Directive(DirOrder); ok {
		desc = o == "desc"
	}
	if key == "" || key == "seen" {
		return walk(bm, offset, limit, desc)
	}
	if key == "name" && x.byName.ok() {
		return x.namePage(st, q, bm, offset, limit, desc)
	}
	sorted := x.sorted(st, q, bm, key, desc)
	end := min(offset+limit, len(sorted))
	return slices.Clone(sorted[offset:end])
}

// walk returns limit decks from offset in index order.
func walk(bm *roaring.Bitmap, offset, limit int, desc bool) []uint32 {
	out := make([]uint32, 0, limit)
	i := 0
	if desc {
		it := bm.ReverseIterator()
		for it.HasNext() && len(out) < limit {
			d := it.Next()
			if i >= offset {
				out = append(out, d)
			}
			i++
		}
		return out
	}
	it := bm.Iterator()
	if offset > 0 {
		v, err := bm.Select(uint32(offset))
		if err == nil {
			it.AdvanceIfNeeded(v)
		}
	}
	for it.HasNext() && len(out) < limit {
		out = append(out, it.Next())
	}
	return out
}

// isStatSort reports whether a sort key sorts by a number: every key but
// seen, name, set, and random. A number sort puts the largest first.
func isStatSort(key string) bool {
	return !slices.Contains([]string{"", "seen", "name", "set", "random"}, key)
}

// sortColumn returns the number of each deck for a sort key: a deck
// column, a count by type or rarity, the number of cards with a keyword
// (keyword:<keyword>), a bonus icon total of the deck (bonus:<icon>), or
// the bonus icon total of the best pod (podbonus:<icon>).
func (x *Index) sortColumn(st *stop, key string) *column {
	if icon, ok := strings.CutPrefix(key, FieldPodBonus+":"); ok {
		return &column{wide: x.podBonusCounts(st, icon)}
	}
	if icon, ok := strings.CutPrefix(key, FieldBonus+":"); ok {
		return &column{wide: x.bonusCounts(st, icon)}
	}
	if kw, ok := strings.CutPrefix(key, FieldKeyword+":"); ok {
		return &column{wide: x.cardCounts(st, &query.Term{Field: FieldKeyword, Key: kw})}
	}
	return x.statCol(statKeyOf(key))
}

// sorted returns every matching deck in the order of a sort key. The cache
// keeps the order of the last queries.
func (x *Index) sorted(
	st *stop,
	q *query.Query,
	bm *roaring.Bitmap,
	key string,
	desc bool,
) []uint32 {
	ck := q.String() + "|" + key + "|" + strconv.FormatBool(desc) + "|" +
		strconv.FormatInt(x.delta, 10)
	if v, ok := x.sortCache.get(ck); ok && !st.private() {
		return v.([]uint32)
	}
	decks := bm.ToArray()
	var less func(a, b uint32) int
	switch key {
	case "name":
		less = func(a, b uint32) int { return x.folded.Compare(int(a), int(b)) }
	case "set":
		less = func(a, b uint32) int {
			return cmp.Compare(x.setOrder(x.s.Expansion[a]), x.setOrder(x.s.Expansion[b]))
		}
	case "random":
		seed, _ := q.Directive(DirSeed)
		less = func(a, b uint32) int { return cmp.Compare(mix(a, seed), mix(b, seed)) }
	default:
		col := x.sortColumn(st, key)
		less = func(a, b uint32) int {
			if col == nil {
				return 0
			}
			return cmp.Compare(col.at(a), col.at(b))
		}
	}
	// A tie goes to the newer deck, so the order is total and the sort does
	// not need to be stable.
	slices.SortFunc(decks, func(a, b uint32) int {
		st.tick(1)
		r := less(a, b)
		if desc {
			r = -r
		}
		if r == 0 {
			return cmp.Compare(b, a)
		}
		return r
	})
	if !st.private() {
		x.sortCache.put(ck, decks)
	}
	return decks
}

func statKeyOf(sortKey string) string {
	for _, f := range numberFields {
		if f.name == sortKey {
			return f.stat
		}
	}
	return sortKey
}

func (x *Index) setOrder(exp uint16) int {
	for i, s := range x.s.Sets {
		if s.Expansion == int(exp) {
			return i
		}
	}
	return len(x.s.Sets)
}

// mix is a stable hash of a deck and a seed, for sort:random.
func mix(d uint32, seed string) uint64 {
	h := uint64(14695981039346656037)
	for i := range len(seed) {
		h ^= uint64(seed[i])
		h *= 1099511628211
	}
	h ^= uint64(d)
	h *= 1099511628211
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	return h
}

func (x *Index) facets(bm *roaring.Bitmap) ([]Count, []Count) {
	var setCounts, houseCounts []Count
	for _, s := range x.s.Sets {
		if sb := x.setBM[uint16(s.Expansion)]; sb != nil {
			if n := int(bm.AndCardinality(sb)); n > 0 {
				setCounts = append(setCounts, Count{Value: s.Code, Label: s.Name, N: n})
			}
		}
	}
	fold := !x.onlyMCW(bm)
	folded := false
	for i, h := range x.s.Houses {
		if h == "" {
			continue
		}
		if fold && (h == marsHouse || marsFactions[h]) {
			if !folded {
				folded = true
				if n := int(bm.AndCardinality(x.marsDecks())); n > 0 {
					houseCounts = append(houseCounts,
						Count{Value: marsHouse, Label: x.HouseName(marsHouse), N: n})
				}
			}
			continue
		}
		if n := int(bm.AndCardinality(x.houseBM[i])); n > 0 {
			houseCounts = append(houseCounts, Count{Value: h, Label: x.HouseName(h), N: n})
		}
	}
	slices.SortFunc(houseCounts, func(a, b Count) int { return cmp.Compare(a.Label, b.Label) })
	return setCounts, houseCounts
}

func (x *Index) summary(d uint32) Summary {
	s := Summary{
		ID:      FormatID(x.s.DeckIDs[d]),
		Name:    x.s.NameCol.Get(int(d)),
		Seen:    time.Unix(int64(x.s.Seen[d]), 0).UTC(),
		Fetched: time.Unix(int64(x.s.Fetched[d]), 0).UTC(),
		Stats:   map[string]int{},
	}
	s.Set, _ = x.SetOfExpansion(int(x.s.Expansion[d]))
	for _, h := range x.s.DeckHouses[d*3 : d*3+3] {
		if int(h) < len(x.s.Houses) && x.s.Houses[h] != "" {
			s.Houses = append(s.Houses, x.s.Houses[h])
		}
	}
	for k, col := range x.s.stats {
		if v := col.at(d); v > 0 {
			s.Stats[k] = int(v)
		}
	}
	s.Accolades = s.Stats[statAccolades]
	return s
}

// Copy is one card copy in a deck.
type Copy struct {
	Card     *card.Card
	Printing *card.Printing
	Print    Print
	Legacy   bool
	// Bonus are the bonus icons of the copy, one entry per icon.
	Bonus []string
	// Slot is the place of the copy in its deck, for CardMatches.
	Slot int
}

// View is one deck with its cards.
type View struct {
	Summary
	Cards     []Copy
	Accolades []Accolade
}

// Deck returns a deck by its Master Vault ID.
func (x *Index) Deck(id string) (*View, bool) {
	key, ok := ParseID(id)
	if !ok {
		return nil, false
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	d, ok := x.byID.find(x.s.DeckIDs, key)
	if !ok {
		return nil, false
	}
	v := &View{Summary: x.summary(d)}
	for i := range uint32(Stride) {
		slot := d*Stride + i
		p := x.s.SlotPrint[slot]
		if p == 0 {
			continue
		}
		pr := x.s.Prints[p-1]
		it := x.items[p-1]
		pr.Maverick = it.Maverick
		c := Copy{
			Card:     it.Card,
			Printing: it.Printing,
			Print:    pr,
			Legacy:   x.s.Legacy.Contains(slot),
			Slot:     int(i),
		}
		c.Bonus = x.slotBonus(slot)
		v.Cards = append(v.Cards, c)
	}
	for i, bm := range x.s.AccoladeDecks {
		if bm.Contains(d) {
			v.Accolades = append(v.Accolades, x.s.Accolades[i])
		}
	}
	return v, true
}

// Has reports whether the index has a deck.
func (x *Index) Has(id string) bool {
	key, ok := ParseID(id)
	if !ok {
		return false
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	_, ok = x.byID.find(x.s.DeckIDs, key)
	return ok
}

// Distribution returns the number of decks with each count of cards with a
// keyword (field "keyword:<keyword>") or a trait (field "trait:<trait>"):
// out[n] is the number of decks with n such cards. The sum is the number
// of decks. One call reads the cards once, as one search of the field
// does, so a caller can get each share of the field from one call. ok is
// false for another field.
func (x *Index) Distribution(field string) (out []int, ok bool) {
	name, key, found := strings.Cut(field, ":")
	if !found || key == "" || (name != FieldKeyword && name != FieldTrait) {
		return nil, false
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	for _, n := range x.cardCounts(nil, &query.Term{Field: name, Key: key}) {
		for int(n) >= len(out) {
			out = append(out, 0)
		}
		out[n]++
	}
	return out, true
}
