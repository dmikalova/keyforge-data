// Package deckindex is the deck catalog of decks.keyforge.cards: an
// in-memory index of every deck, with roaring bitmaps at the slot level
// (ADR 0009).
//
// A slot is one card copy in one deck. The slot ID is deck*Stride + i, so
// the deck of a slot is slot/Stride. Each Master Vault card object (a
// Print) has a bitmap of its slots. A card subquery evaluates to a slot
// bitmap, so all of its terms apply to one copy.
//
// kfdata build-index makes a snapshot from the raw store (Builder) and
// writes it with Write. The service reads it with Load at boot, and then
// applies the newer deck_delta rows with Apply.
package deckindex

import (
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/cardquery"
	"github.com/dmikalova/keyforge-data/query"
	"github.com/dmikalova/keyforge-data/sets"
)

// Stride is the number of slots of one deck. A deck has 36 cards, and the
// other slots are for the token creature and later extras.
const Stride = 40

// format is the version of the snapshot format. Load reads the versions
// from minFormat to format. Format 1 kept the deck names as strings.
// Format 2 was one gob value. Format 3 is a stream of chunks (stream.go).
// Format 4 is the built index in zstd sections (sections.go). Format 5 adds
// the deck bitmap of the known prophecy pairs (snapshot.ProphecyPairs).
// Format 6 adds the word keys of the deck names with punctuation (nameKeys).
// Format 7 adds the slot bitmap of the unique copies (snapshot.Unique).
// Format 8 drops the print slots: the load makes them from the slot prints.
// Format 9 has the same layout. The Seen column holds the estimated
// registration time of ADR 0017 and not the first fetch, and the decks are
// in the order of that time.
// Format 10 has the deck names as numbers of words (nameWords), and the parts
// that the load made from the slots: the name order, the pod layouts, the
// copy sets and the twins. It has no bitmap of all the slots.
const (
	format    = 10
	minFormat = 1
	// writeFormat is the format that Write writes. It is not over the format
	// that each site reads: deploy the readers before it changes.
	writeFormat = 10
)

// Header describes a snapshot.
type Header struct {
	Format int `json:"format"`
	// Version changes when the content changes.
	Version string `json:"version"`
	// Built is the time of the build.
	Built time.Time `json:"built"`
	// DeltaSeq is the highest deck_delta sequence number that the raw store
	// had when the build started. The service applies the rows after it.
	DeltaSeq int64 `json:"deltaSeq"`
	// Dataset is the version of the card dataset that the build used.
	Dataset string `json:"dataset"`
	// Decks is the number of decks.
	Decks int `json:"decks"`
}

// Print is one Master Vault card object: one card in one printing, with
// the facts of the object.
type Print struct {
	// MVID is the Master Vault card object ID.
	MVID string
	// Card is the index of the card in Cards.
	Card int32
	// Printing is the index of the printing in the card's printings, or -1.
	Printing int16
	// DeckHouse is the house slug that the copy is in.
	DeckHouse string
	// Maverick is the flag of Master Vault, also for some copies of a card
	// without a house.
	Maverick bool
	Anomaly  bool
	Enhanced bool
	// NonDeck is true for an object that is not one of the 36 cards, for
	// example the token creature of the deck.
	NonDeck bool
	// Moved is true if the index moved the copies of the print to another
	// house of their deck (correctHouses). The moved copies of a card object
	// have their own print, and MVHouse is the house that Master Vault gives
	// them, or "".
	Moved   bool
	MVHouse string
}

// key is the key of a print in printBuilder.printIdx and Index.byMVID: the
// card object, and the house of a moved copy.
func (p Print) key() string {
	if !p.Moved {
		return p.MVID
	}
	return p.MVID + "@" + p.DeckHouse
}

// mvHouse is the house that Master Vault gives a copy.
func (p Print) mvHouse() string {
	if p.Moved {
		return p.MVHouse
	}
	return p.DeckHouse
}

// Accolade is a Master Vault accolade, for example a tournament win.
type Accolade struct {
	ID    string
	Name  string
	Image string
}

// snapshot is the part of the index that a snapshot file holds.
type snapshot struct {
	Header Header
	// Cards are the cards of the prints.
	Cards  []card.Card
	Sets   []sets.Set
	Labels map[string]map[string]string
	Prints []Print
	// Houses are the house slugs of the decks.
	Houses    []string
	Accolades []Accolade

	// The deck columns, one value per deck.
	DeckIDs [][16]byte
	// Names are the deck names of format 1. Load moves them to NameCol.
	Names []string
	// NameCol are the deck names.
	NameCol   Strings
	Expansion []uint16
	// DeckHouses has 3 house indexes per deck.
	DeckHouses []uint8
	// Seen is the registration time of each deck, in Unix seconds: the
	// start of the hour of the estimate of the deck-dates file, or of the
	// first fetch (format 8 and before: always the first fetch). The query
	// calls it registered. A loaded snapshot has the decks of hours here
	// only after them: read a deck with registered.
	Seen []uint32
	// hours has the registration hours of a loaded snapshot (packSeen).
	hours *hourTable
	// Fetched is the newest fetch of each deck, in Unix seconds.
	Fetched []uint32
	// Stats are the stat columns of format 1 and 2. readGob moves them to
	// stats.
	Stats map[string][]uint16
	// stats are the counts and totals per deck by stat key. Format 3
	// writes them as uint16 columns.
	stats map[string]*column

	// SlotPrint is the print of each slot, plus 1. 0 is an empty slot. An
	// index has it only in the build and in the load: Index.chunks then
	// has the slots (slotPrint, printBM).
	SlotPrint []uint16
	// PrintSlots is the slot bitmap of each print in a snapshot before
	// slotsFormat.
	PrintSlots []*roaring.Bitmap
	// Legacy is the slot bitmap of the legacy copies.
	Legacy *roaring.Bitmap
	// Unique is the slot bitmap of the unique copies (markUnique, and
	// uniqueUpdate for the deltas).
	Unique *roaring.Bitmap
	// Bonus is the slot bitmaps of the bonus icons by icon: Bonus[icon][k]
	// has the slots with more than k icons of the kind.
	Bonus map[string][]*roaring.Bitmap
	// BonusOrders are the orders of the bonus icons of the copies with icons
	// of two or more kinds, as Master Vault gives them: "dis,power".
	BonusOrders []string
	// BonusOrder maps such a slot to its entry of BonusOrders.
	BonusOrder map[uint32]uint16
	// AccoladeDecks is the deck bitmap of each accolade.
	AccoladeDecks []*roaring.Bitmap
	// ProphecyPairs is the deck bitmap of the decks whose prophecy slots
	// are in the Master Vault order (Deck.Prophecies). In these decks, the
	// first two prophecy slots are the two sides of one prophecy card, and
	// the next two the sides of the other card. A snapshot from before
	// format 5 has none.
	ProphecyPairs *roaring.Bitmap
	// NameRank is the rank of the folded name of each deck, for sort:name
	// (nameorder.go). A snapshot from before it has none.
	NameRank []uint32
	// variants and iconOrders are the variant counts of the meta of a
	// snapshot (meta4.Variants). newIndex moves them to variantCounts.
	variants   []variantRow
	iconOrders []string
	// packets is the packet model of the meta (meta4.Packets). newIndex
	// moves it to Index.packets.
	packets *packetRows
}

// Index is a loaded deck catalog. It is safe for concurrent use.
type Index struct {
	mu sync.RWMutex
	s  snapshot

	// chunks has the print of each slot and the slots of each print. It
	// is nil in the build, before newIndex.
	chunks *chunkSlots
	// layout has the pod layout of each deck.
	layout *podLayout
	// copies has the copies that a query would find in a pass over the
	// decks.
	copies copySets

	byID   deckLookup
	byMVID map[string]uint16
	// folded has the folded deck names. It is nil in a loaded index with
	// name ranks: foldedName folds a name again.
	folded *Strings
	// keys has the word key of each deck, for the name search.
	keys Strings
	// words has the deck names of an index from a snapshot with words. The
	// name column and the keys are then empty.
	words    *nameWords
	items    []*cardquery.Item
	cards    *query.Registry[*cardquery.Item]
	schema   *deckSchema
	all      *roaring.Bitmap
	houseBM  []*roaring.Bitmap
	setBM    map[uint16]*roaring.Bitmap
	houseIdx map[string]uint8
	accIdx   map[string]int
	delta    int64
	// byName is the order of sort:name.
	byName    nameOrder
	cache     *lru
	sortCache *lru
	// orderIdx finds an entry of s.BonusOrders by its text.
	orderIdx map[string]uint16
	// variantCounts counts the copies of each variant (variants.Key.AnySet),
	// so that Apply can move the unique marks. TrackUnique makes it.
	variantCounts map[variantID]variantCount
	// vids numbers the variants (variantTable).
	vids *variantIDs
	// packets are the Menagerie packets of the decks, or nil before
	// SetPackets.
	packets *packetModel
	// twins pairs the twin decks with their base decks (findTwins).
	twins twinState
}

// ErrFormat is the error of a snapshot in another format version.
var ErrFormat = errors.New("deckindex: unknown snapshot format")

// Write writes the snapshot of the index in the newest format: the built
// index in zstd sections, with the name ranks of every deck.
func (x *Index) Write(w io.Writer) error {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return x.writeSections(w, writeFormat)
}

// Load reads a snapshot that Write wrote, or a snapshot of an older format.
// A snapshot of format 4 has the built parts of the index, so the load
// does not make them again.
func Load(r io.Reader) (*Index, error) {
	s, b, err := readSnapshot(r)
	if err != nil {
		return nil, err
	}
	return newIndex(s, b)
}

// newIndex makes the derived maps and bitmaps of a snapshot. It takes the
// built parts from b, or makes them if b is nil.
func newIndex(s snapshot, b *built) (*Index, error) {
	if s.stats == nil {
		s.stats = map[string]*column{}
	}
	if s.Bonus == nil {
		s.Bonus = map[string][]*roaring.Bitmap{}
	}
	if s.Legacy == nil {
		s.Legacy = roaring.New()
	}
	if s.ProphecyPairs == nil {
		s.ProphecyPairs = roaring.New()
	}
	if s.Unique == nil {
		s.Unique = roaring.New()
	}
	x := &Index{
		s:         s,
		byMVID:    make(map[string]uint16, len(s.Prints)),
		setBM:     map[uint16]*roaring.Bitmap{},
		houseIdx:  map[string]uint8{},
		accIdx:    map[string]int{},
		delta:     s.Header.DeltaSeq,
		cache:     newLRU(cacheEntries, cacheBytes),
		sortCache: newLRU(sortEntries, sortCacheBytes),
	}
	for i, p := range s.Prints {
		x.byMVID[p.key()] = uint16(i)
	}
	for i, h := range s.Houses {
		x.houseIdx[h] = uint8(i)
	}
	for i, a := range s.Accolades {
		x.accIdx[a.ID] = i
	}
	if len(x.s.Names) > 0 && x.s.NameCol.Len() == 0 {
		for _, n := range x.s.Names {
			x.s.NameCol.Append(n)
		}
	}
	x.s.Names = nil
	x.s.Header.Format = writeFormat
	if err := x.makeChunks(b); err != nil {
		return nil, err
	}
	// The packets come first: rebuildCards makes the schema with their names.
	x.loadPackets()
	if err := x.rebuildCards(); err != nil {
		return nil, err
	}
	x.loadVariants()
	if b != nil {
		x.byID = deckLookup{sorted: b.lookup, added: map[[16]byte]uint32{}}
		x.houseBM, x.setBM = b.houseBM, b.setBM
		x.all = roaring.New()
		x.all.AddRange(0, uint64(len(x.s.DeckIDs)))
		x.s.packSeen()
		for _, c := range x.s.stats {
			c.pack()
		}
		if b.words != nil {
			x.words, x.copies = b.words, b.copies
			x.byName = orderOf(b.perm, b.same, len(x.s.DeckIDs))
			x.loadTwins(b.twins, b.twinPairs)
			return x, nil
		}
		x.folded = &b.folded
		x.byName = newNameOrder(b.nameRank, len(x.s.DeckIDs))
		x.s.NameCol.pack()
		// The twins read the folded names: pair them before the names go.
		x.findTwins()
		x.packNames(b.keys)
		x.makeCopySets()
		return x, nil
	}
	x.byID = newDeckLookup(s.DeckIDs)
	folded := foldNames(&x.s.NameCol)
	x.folded = &folded
	x.keys = wordKeys(x.folded, buildKeys(x.folded), false)
	x.byName = newNameOrder(x.s.NameRank, len(x.s.DeckIDs))
	x.s.NameRank = nil
	x.rebuildDeckBitmaps()
	x.findTwins()
	x.makeCopySets()
	return x, nil
}

// makeChunks makes the chunk slots and the pod layouts. A load of sections
// has the chunks, and any other snapshot has the column of the slot prints.
func (x *Index) makeChunks(b *built) error {
	if b != nil {
		x.chunks, x.layout = b.chunks, b.layout
	} else {
		limit := len(x.s.PrintSlots)
		if limit == 0 {
			for _, p := range x.s.SlotPrint {
				limit = max(limit, int(p))
			}
		}
		c, err := newChunkSlots(x.s.SlotPrint, limit)
		if err != nil {
			return err
		}
		x.chunks = c
	}
	x.s.SlotPrint, x.s.PrintSlots = nil, nil
	if x.layout == nil {
		x.layout = x.newPodLayout()
	}
	return nil
}

// rebuildCards makes the card query items and registry from the prints.
func (x *Index) rebuildCards() error {
	first := make([]string, len(x.s.Cards))
	for i := range x.s.Cards {
		if ps := x.s.Cards[i].Printings; len(ps) > 0 {
			first[i] = ps[0].Set
		}
	}
	x.items = make([]*cardquery.Item, len(x.s.Prints))
	for i, p := range x.s.Prints {
		c := &x.s.Cards[p.Card]
		it := &cardquery.Item{
			Card:      c,
			FirstSet:  first[p.Card],
			DeckHouse: p.DeckHouse,
			Maverick:  p.Maverick,
			Anomaly:   p.Anomaly,
			Enhanced:  p.Enhanced,
			NonDeck:   p.NonDeck,
		}
		it.Printing = printingOf(c, p)
		if p.Moved {
			it.House = p.DeckHouse
		}
		x.items[i] = it
	}
	reg, err := cardquery.New(x.items, x.setValues(), x.setNames)
	if err != nil {
		return err
	}
	x.cards = reg
	x.schema = newDeckSchema(x)
	return nil
}

// rebuildDeckBitmaps makes the deck bitmaps of the houses and the sets.
func (x *Index) rebuildDeckBitmaps() {
	n := len(x.s.DeckIDs)
	x.all = roaring.New()
	x.all.AddRange(0, uint64(n))
	x.houseBM = make([]*roaring.Bitmap, len(x.s.Houses))
	for i := range x.houseBM {
		x.houseBM[i] = roaring.New()
	}
	x.setBM = map[uint16]*roaring.Bitmap{}
	for d := range n {
		x.indexDeckColumns(uint32(d))
	}
}

func (x *Index) indexDeckColumns(d uint32) {
	for _, h := range x.s.DeckHouses[d*3 : d*3+3] {
		if int(h) < len(x.houseBM) {
			x.houseBM[h].Add(d)
		}
	}
	exp := x.s.Expansion[d]
	bm := x.setBM[exp]
	if bm == nil {
		bm = roaring.New()
		x.setBM[exp] = bm
	}
	bm.Add(d)
}

// Header returns the snapshot header, with the deck count and the delta
// cursor of now.
func (x *Index) Header() Header {
	x.mu.RLock()
	defer x.mu.RUnlock()
	h := x.s.Header
	h.Decks = len(x.s.DeckIDs)
	h.DeltaSeq = x.delta
	return h
}

// Labels returns the dataset labels by kind and value.
func (x *Index) Labels() map[string]map[string]string { return x.s.Labels }

// Sets returns the sets that the decks use, oldest first.
func (x *Index) Sets() []sets.Set { return x.s.Sets }

// HouseName returns the name of a house slug for people.
func (x *Index) HouseName(slug string) string {
	if n := x.s.Labels["houses"][slug]; n != "" {
		return n
	}
	return slug
}

// SetOfExpansion returns the set of a Master Vault expansion ID.
func (x *Index) SetOfExpansion(exp int) (sets.Set, bool) {
	for _, s := range x.s.Sets {
		if s.Expansion == exp {
			return s, true
		}
	}
	return sets.ByExpansion(exp)
}

func (x *Index) setValues() []string {
	var out []string
	for _, s := range x.s.Sets {
		out = append(out, s.Code, s.Slug, s.Name)
	}
	return out
}

func (x *Index) setNames(slug string) []string {
	for _, s := range x.s.Sets {
		if s.Slug == slug {
			return []string{s.Code, s.Slug, s.Name}
		}
	}
	return []string{slug}
}

// ParseID reads a Master Vault deck ID, a UUID, in any case and with or
// without hyphens.
func ParseID(s string) ([16]byte, bool) {
	var id [16]byte
	s = strings.ReplaceAll(strings.TrimSpace(s), "-", "")
	if len(s) != 32 {
		return id, false
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return id, false
	}
	copy(id[:], b)
	return id, true
}

// FormatID writes a deck ID in the Master Vault form.
func FormatID(id [16]byte) string {
	h := hex.EncodeToString(id[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// packNames makes the word keys of a loaded index, and packs the name
// columns. It drops the folded names when the index has the name ranks:
// the two columns of the names and the keys were 177 MiB for 3.6M decks,
// and the one column of the keys is 100 MiB.
func (x *Index) packNames(k nameKeys) {
	if k.keyed == nil {
		k = buildKeys(x.folded)
	}
	if !x.byName.ok() {
		// A search without the ranks sorts by the folded names.
		x.keys = wordKeys(x.folded, k, false)
		x.folded.pack()
	} else {
		x.keys = wordKeys(x.folded, k, true)
		x.folded = nil
	}
	x.keys.pack()
}

// foldNames makes the folded deck names. A fold seldom changes the length
// of a name, so the column gets the size of the names: a column that grows
// by append can keep up to twice its bytes.
func foldNames(names *Strings) Strings {
	n := names.Len()
	folded := Strings{
		Data: make([]byte, 0, len(names.Data)+len(names.Data)/64),
		Refs: make([]uint64, 0, n),
	}
	for i := range n {
		folded.Append(query.Fold(names.Get(i)))
	}
	if cap(folded.Data) > len(folded.Data)*9/8 {
		folded.Data = slices.Clone(folded.Data)
	}
	return folded
}
