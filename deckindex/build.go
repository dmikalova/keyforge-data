package deckindex

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/cardquery"
	"github.com/dmikalova/keyforge-data/derive"
	"github.com/dmikalova/keyforge-data/query"
	"github.com/dmikalova/keyforge-data/sets"
)

// The stat keys of the deck columns.
const (
	statType      = "type:"
	statRarity    = "rarity:"
	statMavericks = "mavericks"
	statLegacies  = "legacies"
	statUniques   = "uniques"
	statAnomalies = "anomalies"
	statEnhanced  = "enhanced"
	statAccolades = "accolades"
	statAember    = "aember"
	statPower     = "power"
	statArmor     = "armor"
	statBonus     = "icons"
)

// Builder makes an index from decks. Add keeps one copy of each deck: the
// newest fetch. The first fetch is the time the deck was first seen.
//
// A build holds millions of decks, so the builder keeps each one packed: the
// strings of the deck (card IDs, houses, accolades, bonus icons) are numbers
// in one string table, and the times are numbers. Build unpacks one deck at
// a time. A packed deck is about 300 bytes; a Deck with its strings was
// about 2.2 KB.
type Builder struct {
	ds        *card.Dataset
	mvCards   map[string]MVCard
	accolades map[string]Accolade
	decks     map[[16]byte]packedDeck
	strs      strTable
	built     bool
}

// packedDeck is one deck in the builder. words holds the string lists of
// the deck as numbers of the string table (Builder.pack).
type packedDeck struct {
	name      string
	words     []uint32
	fetched   int64
	seen      int64
	fetchedNs int32
	seenNs    int32
	expansion int32
	rebuilt   bool
}

func (p *packedDeck) fetchedTime() time.Time { return time.Unix(p.fetched, int64(p.fetchedNs)) }

func (p *packedDeck) seenTime() time.Time { return time.Unix(p.seen, int64(p.seenNs)) }

func (p *packedDeck) setSeen(t time.Time) {
	p.seen, p.seenNs = t.Unix(), int32(t.Nanosecond())
}

// strTable numbers the strings of the decks. Each string is stored once.
type strTable struct {
	idx  map[string]uint32
	strs []string
}

func (t *strTable) id(s string) uint32 {
	if i, ok := t.idx[s]; ok {
		return i
	}
	if t.idx == nil {
		t.idx = map[string]uint32{}
	}
	i := uint32(len(t.strs))
	t.strs = append(t.strs, s)
	t.idx[s] = i
	return i
}

// The words of a packed deck start with one count for each list, in this
// order. The bonus list has, for each bonus, the card ID, the icon count,
// and the icons.
const (
	wordHouses = iota
	wordCards
	wordLegacy
	wordAccolades
	wordAccoladeNames
	wordProphecies
	wordBonus
	wordLists
)

// NewBuilder returns a builder. mvCards are the Master Vault card objects
// by ID, and accolades are the Master Vault accolades by ID.
func NewBuilder(
	ds *card.Dataset,
	mvCards map[string]MVCard,
	accolades map[string]Accolade,
) *Builder {
	return &Builder{
		ds:        ds,
		mvCards:   mvCards,
		accolades: accolades,
		decks:     map[[16]byte]packedDeck{},
	}
}

// pack returns the packed form of a deck. Its first fetch is its fetch.
func (b *Builder) pack(d Deck) packedDeck {
	n := wordLists + len(d.Houses) + len(d.Cards) + len(d.Legacy) + len(d.Accolades) +
		len(d.AccoladeNames) + len(d.Prophecies)
	for _, bo := range d.Bonus {
		n += 2 + len(bo.Icons)
	}
	w := make([]uint32, wordLists, n)
	w[wordHouses] = uint32(len(d.Houses))
	w[wordCards] = uint32(len(d.Cards))
	w[wordLegacy] = uint32(len(d.Legacy))
	w[wordAccolades] = uint32(len(d.Accolades))
	w[wordAccoladeNames] = uint32(len(d.AccoladeNames))
	w[wordProphecies] = uint32(len(d.Prophecies))
	w[wordBonus] = uint32(len(d.Bonus))
	lists := [][]string{d.Houses, d.Cards, d.Legacy, d.Accolades, d.AccoladeNames, d.Prophecies}
	for _, list := range lists {
		for _, s := range list {
			w = append(w, b.strs.id(s))
		}
	}
	for _, bo := range d.Bonus {
		w = append(w, b.strs.id(bo.CardID), uint32(len(bo.Icons)))
		for _, ic := range bo.Icons {
			w = append(w, b.strs.id(ic))
		}
	}
	p := packedDeck{
		name:      d.Name,
		words:     w,
		fetched:   d.Fetched.Unix(),
		fetchedNs: int32(d.Fetched.Nanosecond()),
		expansion: int32(d.Expansion),
		rebuilt:   d.Rebuilt,
	}
	p.setSeen(d.Fetched)
	return p
}

// unpack returns the deck of a packed deck.
func (b *Builder) unpack(id [16]byte, p packedDeck) Deck {
	w := p.words
	at := wordLists
	list := func(n uint32) []string {
		if n == 0 {
			return nil
		}
		out := make([]string, n)
		for i := range out {
			out[i] = b.strs.strs[w[at]]
			at++
		}
		return out
	}
	d := Deck{
		ID:        FormatID(id),
		Name:      p.name,
		Expansion: int(p.expansion),
		Fetched:   p.fetchedTime(),
		Rebuilt:   p.rebuilt,
	}
	d.Houses = list(w[wordHouses])
	d.Cards = list(w[wordCards])
	d.Legacy = list(w[wordLegacy])
	d.Accolades = list(w[wordAccolades])
	d.AccoladeNames = list(w[wordAccoladeNames])
	d.Prophecies = list(w[wordProphecies])
	if n := w[wordBonus]; n > 0 {
		d.Bonus = make([]Bonus, n)
		for i := range d.Bonus {
			d.Bonus[i].CardID = b.strs.strs[w[at]]
			k := w[at+1]
			at += 2
			d.Bonus[i].Icons = list(k)
		}
	}
	return d
}

// Add adds one fetch of a deck.
func (b *Builder) Add(d Deck) {
	id, ok := ParseID(d.ID)
	if !ok {
		return
	}
	cur, ok := b.decks[id]
	if !ok {
		b.decks[id] = b.pack(d)
		return
	}
	if d.Fetched.Before(cur.seenTime()) {
		cur.setSeen(d.Fetched)
	}
	// A Master Vault fetch replaces a rebuilt deck, and a rebuilt deck never
	// replaces a Master Vault fetch, at any fetch time.
	replace := !d.Fetched.Before(cur.fetchedTime())
	if d.Rebuilt != cur.rebuilt {
		replace = cur.rebuilt
	}
	if !replace {
		b.decks[id] = b.orderFrom(id, cur, d)
		return
	}
	if len(d.AccoladeNames) == 0 || len(d.Prophecies) == 0 {
		old := b.unpack(id, cur)
		// A fetch that does not show the accolade names keeps the names of
		// an older fetch with the same accolades.
		if len(d.AccoladeNames) == 0 && slices.Equal(d.Accolades, old.Accolades) {
			d.AccoladeNames = old.AccoladeNames
		}
		// A fetch that does not show the prophecy order (a feed page) keeps
		// the order of an older fetch with the same prophecies.
		if len(d.Prophecies) == 0 {
			d.Prophecies = keptProphecies(d, old)
		}
	}
	p := b.pack(d)
	p.seen, p.seenNs = cur.seen, cur.seenNs
	b.decks[id] = p
}

// orderFrom returns the kept fetch cur with the prophecy order of an older
// fetch d, when cur has no order (a feed page) and d has the order of the
// same prophecies.
func (b *Builder) orderFrom(id [16]byte, cur packedDeck, d Deck) packedDeck {
	if len(d.Prophecies) == 0 || cur.words[wordProphecies] > 0 {
		return cur
	}
	kept := b.unpack(id, cur)
	if kept.Prophecies = keptProphecies(kept, d); len(kept.Prophecies) == 0 {
		return cur
	}
	p := b.pack(kept)
	p.seen, p.seenNs = cur.seen, cur.seenNs
	return p
}

// keptProphecies returns the prophecy order of the fetch old for the fetch
// d, when every prophecy of old is a card of d. It returns nil otherwise.
func keptProphecies(d, old Deck) []string {
	if len(old.Prophecies) == 0 {
		return nil
	}
	for _, id := range old.Prophecies {
		if !slices.Contains(d.Cards, id) {
			return nil
		}
	}
	return old.Prophecies
}

// Len returns the number of decks.
func (b *Builder) Len() int { return len(b.decks) }

// errBuilt is the error of a second Build: Build frees the packed decks.
var errBuilt = errors.New("deckindex: the builder was built")

// Build makes the index. The decks are in the order of their first fetch,
// so the newest deck has the highest index. Build frees the decks of the
// builder as it adds them to the index, so a builder builds once.
func (b *Builder) Build(deltaSeq int64) (*Index, error) {
	if b.built {
		return nil, errBuilt
	}
	b.built = true
	ids := make([][16]byte, 0, len(b.decks))
	for id := range b.decks {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, c [16]byte) int {
		da, dc := b.decks[a], b.decks[c]
		if r := da.seenTime().Compare(dc.seenTime()); r != 0 {
			return r
		}
		return slices.Compare(a[:], c[:])
	})
	s := snapshot{
		Header: Header{
			Format:   format,
			Built:    time.Now().UTC(),
			DeltaSeq: deltaSeq,
			Dataset:  b.ds.Version,
			Decks:    len(ids),
		},
		Labels:        b.ds.Labels,
		stats:         map[string]*column{},
		Legacy:        roaring.New(),
		ProphecyPairs: roaring.New(),
		Bonus:         map[string][]*roaring.Bitmap{},
		Accolades:     nil,
	}
	x := &Index{
		s:        s,
		byMVID:   map[string]uint16{},
		houseIdx: map[string]uint8{},
		accIdx:   map[string]int{},
	}
	pb := newPrintBuilder(b.ds, b.mvCards)
	x.s.Sets = usedSets(b.ds, b.decks)
	hash := sha256.New()
	if _, err := io.WriteString(hash, b.ds.Version); err != nil {
		return nil, err
	}
	for _, id := range ids {
		p := b.decks[id]
		d := b.unpack(id, p)
		// The packed words are not needed again: let the GC take them.
		p.words, p.name = nil, ""
		b.decks[id] = p
		hash.Write(id[:])
		var ts [8]byte
		binary.LittleEndian.PutUint64(ts[:], uint64(d.Fetched.Unix()))
		hash.Write(ts[:])
		binary.LittleEndian.PutUint64(ts[:], uint64(p.seen))
		hash.Write(ts[:])
		x.appendDeck(id, d, p.seenTime(), pb, b.accolades)
	}
	x.s.Cards, x.s.Prints = pb.cards, pb.prints
	x.s.Header.Version = hex.EncodeToString(hash.Sum(nil))[:12]
	y, err := newIndex(x.s, nil)
	if err != nil {
		return nil, err
	}
	y.markUnique()
	y.byName = newNameOrder(nameRanks(y.folded), len(y.s.DeckIDs))
	if len(b.ds.Packets) > 0 {
		y.SetPackets(b.ds.Packets, b.ds.ConfirmedPackets)
	}
	return y, nil
}

// usedSets returns the sets that the decks use, oldest first.
func usedSets(ds *card.Dataset, decks map[[16]byte]packedDeck) []sets.Set {
	used := map[int]bool{}
	for _, d := range decks {
		used[int(d.expansion)] = true
	}
	var out []sets.Set
	known := ds.Sets
	if len(known) == 0 {
		known = sets.All
	}
	for _, s := range known {
		if used[s.Expansion] {
			out = append(out, s)
			delete(used, s.Expansion)
		}
	}
	// The sets that the dataset does not list, in expansion order: a map
	// gives a random order, and the snapshot would change between builds.
	for _, exp := range slices.Sorted(maps.Keys(used)) {
		if s, ok := sets.ByExpansion(exp); ok {
			out = append(out, s)
		}
	}
	return bySetNumber(out)
}

// bySetNumber sorts sets by set number, the Master Vault expansion. It is
// about the release order. A snapshot of an older build can list a set out
// of order, such as Unchained 2022 at the end.
func bySetNumber(ss []sets.Set) []sets.Set {
	return slices.SortedStableFunc(slices.Values(ss), func(a, b sets.Set) int {
		return cmp.Compare(a.Expansion, b.Expansion)
	})
}

// printBuilder makes the prints and the cards that the decks use.
type printBuilder struct {
	mvCards map[string]MVCard
	byMVID  map[string]printRef
	cardIdx map[string]int32
	dsCards []card.Card
	// bySetNumber and byTitle find the card of a Master Vault card object
	// that the dataset does not list, such as a maverick: its own ID, but
	// the set, number, and title of the card.
	bySetNumber map[string][]printRef
	byTitle     map[string][]printRef
	cards       []card.Card
	prints      []Print
	printIdx    map[string]uint16
	// sets are the set slugs with a printing in the dataset.
	sets map[string]bool
}

type printRef struct {
	card     int
	printing int
}

func newPrintBuilder(ds *card.Dataset, mvCards map[string]MVCard) *printBuilder {
	pb := &printBuilder{
		mvCards:  mvCards,
		byMVID:   map[string]printRef{},
		cardIdx:  map[string]int32{},
		dsCards:  ds.Cards,
		printIdx: map[string]uint16{},
	}
	pb.indexCards()
	return pb
}

// indexCards makes the lookups of the dataset cards.
func (pb *printBuilder) indexCards() {
	pb.bySetNumber = map[string][]printRef{}
	pb.byTitle = map[string][]printRef{}
	pb.sets = map[string]bool{}
	for ci := range pb.dsCards {
		c := &pb.dsCards[ci]
		t := query.Fold(c.Title)
		pb.byTitle[t] = append(pb.byTitle[t], printRef{card: ci, printing: -1})
		for pi, p := range c.Printings {
			pb.sets[p.Set] = true
			for _, id := range p.MVIDs {
				pb.byMVID[id] = printRef{card: ci, printing: pi}
			}
			k := setNumber(p.Set, p.Number)
			pb.bySetNumber[k] = append(pb.bySetNumber[k], printRef{card: ci, printing: pi})
		}
	}
}

// match finds the dataset card of a Master Vault card object that the
// dataset does not list by its ID: the card with the same set, number, and
// title, or else the only card with the title.
func (pb *printBuilder) match(mv MVCard) (printRef, bool) {
	title := query.Fold(mv.Title)
	if title == "" {
		return printRef{}, false
	}
	if s, ok := sets.ByExpansion(mv.Expansion); ok {
		for _, r := range pb.bySetNumber[setNumber(s.Slug, mv.Number)] {
			if query.Fold(pb.dsCards[r.card].Title) == title {
				return r, true
			}
		}
	}
	if refs := pb.byTitle[title]; len(refs) == 1 {
		r := refs[0]
		r.printing = 0
		for pi, p := range pb.dsCards[r.card].Printings {
			if s, ok := sets.ByExpansion(mv.Expansion); ok && p.Set == s.Slug {
				r.printing = pi
			}
		}
		return r, true
	}
	return printRef{}, false
}

// print returns the index of the print of a Master Vault card ID, and adds
// it when it is new. It reports false when the index is full.
func (pb *printBuilder) print(mvid string) (uint16, bool) {
	if i, ok := pb.printIdx[mvid]; ok {
		return i, true
	}
	if len(pb.prints) >= 1<<16-1 {
		return 0, false
	}
	mv := pb.mvCards[mvid]
	p := Print{MVID: mvid, Printing: -1}
	ref, ok := pb.byMVID[mvid]
	if !ok {
		ref, ok = pb.match(mv)
	}
	if ok {
		c := &pb.dsCards[ref.card]
		p.Card = pb.addCard(c)
		p.Printing = int16(ref.printing)
	} else {
		p.Card = pb.addCard(synthCard(mvid, mv))
		p.Printing = 0
	}
	p.DeckHouse = houseSlug(mv.House)
	if p.DeckHouse == "" {
		p.DeckHouse = pb.cards[p.Card].House
	}
	p.Maverick = mv.IsMaverick
	p.Anomaly = mv.IsAnomaly
	p.Enhanced = mv.IsEnhanced
	p.NonDeck = mv.IsNonDeck
	i := uint16(len(pb.prints))
	pb.prints = append(pb.prints, p)
	pb.printIdx[mvid] = i
	return i, true
}

// movedPrint returns the print of the copies of print pi that the index
// moves to another house of their deck (correctHouses), and adds it when it
// is new. It reports false when the index is full.
func (pb *printBuilder) movedPrint(pi uint16, house string) (uint16, bool) {
	p := pb.prints[pi]
	p.MVHouse, p.DeckHouse, p.Moved = p.mvHouse(), house, true
	if i, ok := pb.printIdx[p.key()]; ok {
		return i, true
	}
	if len(pb.prints) >= 1<<16-1 {
		return 0, false
	}
	i := uint16(len(pb.prints))
	pb.prints = append(pb.prints, p)
	pb.printIdx[p.key()] = i
	return i, true
}

func (pb *printBuilder) addCard(c *card.Card) int32 {
	if i, ok := pb.cardIdx[c.ID]; ok {
		return i
	}
	i := int32(len(pb.cards))
	pb.cards = append(pb.cards, *c)
	pb.cardIdx[c.ID] = i
	return i
}

// synthPrefix starts the ID of a card that synthCard makes.
const synthPrefix = "mv-"

// unknownTitle is the title of a card object that Master Vault sends without
// data (OddMissingData).
const unknownTitle = "Unknown card"

// synthCard makes a card for a Master Vault card object that the dataset
// does not have yet, for example a card of a new set.
func synthCard(mvid string, mv MVCard) *card.Card {
	title := mv.Title
	if title == "" {
		title = unknownTitle
	}
	c := &card.Card{
		ID:        synthPrefix + mvid,
		Title:     title,
		Folded:    strings.ToLower(title),
		House:     houseSlug(mv.House),
		Type:      strings.ToLower(mv.Type),
		Text:      derive.Text(mv.Text),
		Aember:    mv.Amber,
		Keywords:  derive.CardKeywords(derive.Text(mv.Text)),
		Abilities: derive.CardAbilities(derive.Text(mv.Text)),
	}
	if mv.Power != nil {
		c.Power = &card.Power{N: *mv.Power}
	}
	if mv.Armor != nil {
		c.Armor = *mv.Armor
	}
	for t := range strings.SplitSeq(mv.Traits, "•") {
		if t = strings.ToLower(strings.TrimSpace(t)); t != "" {
			c.Traits = append(c.Traits, t)
		}
	}
	setSlug := ""
	if s, ok := sets.ByExpansion(mv.Expansion); ok {
		setSlug = s.Slug
	}
	c.Printings = []card.Printing{{
		Set:    setSlug,
		Number: mv.Number,
		Rarity: mv.Rarity,
		MVIDs:  []string{mvid},
	}}
	return c
}

// appendDeck adds a deck at the next index.
func (x *Index) appendDeck(
	id [16]byte,
	d Deck,
	seen time.Time,
	pb *printBuilder,
	acc map[string]Accolade,
) {
	di := uint32(len(x.s.DeckIDs))
	x.s.DeckIDs = append(x.s.DeckIDs, id)
	if x.words != nil {
		x.words.grow()
	} else {
		x.s.NameCol.Append("")
	}
	x.s.Expansion = append(x.s.Expansion, uint16(d.Expansion))
	x.s.DeckHouses = append(x.s.DeckHouses, 0, 0, 0)
	x.s.Seen = append(x.s.Seen, hourOf(unix(seen)))
	x.s.Fetched = append(x.s.Fetched, unix(d.Fetched))
	if x.chunks == nil {
		x.s.SlotPrint = append(x.s.SlotPrint, make([]uint16, Stride)...)
	}
	for _, col := range x.s.stats {
		col.grow()
	}
	x.fillDeck(di, d, pb, acc)
}

// inferLegacy returns the legacy copies of a rebuilt deck by Master Vault
// card ID, for a deck whose record has no set_era_cards. A copy is legacy
// when its card object is from another expansion than the deck, and the
// card has no printing in the deck's set: a reprint in the deck's set is
// not legacy. The token creature, the reference cards, and the anomalies
// are not legacy.
//
// A set without a printing in the dataset, such as Unchained 2022, has no
// legacy copies: its decks reuse the card objects of other sets, and
// without its printings a reprint and a legacy copy look the same.
func inferLegacy(d Deck, pb *printBuilder) map[string]int {
	set, ok := sets.ByExpansion(d.Expansion)
	if !ok || !pb.sets[set.Slug] {
		return nil
	}
	out := map[string]int{}
	for _, mvid := range d.Cards {
		mc, ok := pb.mvCards[mvid]
		if !ok || mc.Expansion == d.Expansion || mc.IsNonDeck || mc.IsAnomaly {
			continue
		}
		if pi, ok := pb.print(mvid); ok && printedIn(&pb.cards[pb.prints[pi].Card], set.Slug) {
			continue
		}
		out[mvid]++
	}
	return out
}

// printedIn reports whether a card has a printing in a set.
func printedIn(c *card.Card, set string) bool {
	return slices.ContainsFunc(c.Printings, func(p card.Printing) bool { return p.Set == set })
}

// fillDeck sets the columns, slots, and accolades of deck di from d. The
// deck's slots must be empty.
func (x *Index) fillDeck(di uint32, d Deck, pb *printBuilder, acc map[string]Accolade) {
	for i := range 3 {
		h := ""
		if i < len(d.Houses) {
			h = houseSlug(d.Houses[i])
		}
		x.s.DeckHouses[di*3+uint32(i)] = x.house(h)
	}
	if x.words != nil {
		x.words.set(di, d.Name)
	} else {
		x.s.NameCol.Set(int(di), d.Name)
	}
	x.s.Expansion[di] = uint16(d.Expansion)
	x.s.Fetched[di] = unix(d.Fetched)

	legacy := counts(d.Legacy)
	if d.Rebuilt && len(d.Legacy) == 0 {
		legacy = inferLegacy(d, pb)
	}
	copies := pb.deckCopies(d, legacy)
	if pb.pairsKnown(d, copies) {
		x.s.ProphecyPairs.Add(di)
	}
	slices.SortStableFunc(copies, compareCopies)
	if len(copies) > Stride {
		copies = copies[:Stride]
	}
	bonus := map[string][]string{}
	for _, b := range d.Bonus {
		bonus[b.CardID] = append(bonus[b.CardID], strings.Join(b.Icons, ","))
	}
	stats := map[string]int{}
	var prints [Stride]uint16
	for i, c := range copies {
		slot := di*Stride + uint32(i)
		prints[i] = c.print + 1
		p := pb.prints[c.print]
		if legacy[p.MVID] > 0 {
			legacy[p.MVID]--
			x.s.Legacy.Add(slot)
			stats[statLegacies]++
		}
		if icons := bonus[p.MVID]; len(icons) > 0 {
			bonus[p.MVID] = icons[1:]
			n := x.addBonus(slot, strings.Split(icons[0], ","))
			stats[statBonus] += n
			if n > 0 {
				stats[statEnhanced]++
			}
		} else if p.Enhanced {
			stats[statEnhanced]++
		}
		addCardStats(stats, &pb.cards[p.Card], p)
	}
	x.setSlots(di, prints[:])
	accolades := d.Accolades
	if len(d.AccoladeNames) > 0 {
		accolades = d.AccoladeNames
	}
	for _, a := range accolades {
		ai := x.accolade(a, acc)
		x.s.AccoladeDecks[ai].Add(di)
		stats[statAccolades]++
	}
	for k, v := range stats {
		x.stat(k).set(di, uint16(min(v, 1<<16-1)))
	}
}

// printingOf is the printing of a card object, or nil.
func printingOf(c *card.Card, p Print) *card.Printing {
	if p.Printing >= 0 && int(p.Printing) < len(c.Printings) {
		return &c.Printings[p.Printing]
	}
	return nil
}

// addCardStats adds the counts and totals of one copy.
// A copy outside the 36 cards (the token creature, a prophecy, the archon
// power, the tide) counts only in its type.
func addCardStats(stats map[string]int, c *card.Card, p Print) {
	stats[statType+c.Type]++
	if p.NonDeck || c.HasFlag(cardquery.FlagReference) {
		return
	}
	if p.Printing >= 0 && int(p.Printing) < len(c.Printings) {
		if r := strings.ToLower(c.Printings[p.Printing].Rarity); r != "" {
			stats[statRarity+r]++
		}
	}
	if p.Maverick {
		stats[statMavericks]++
	}
	if p.Anomaly {
		stats[statAnomalies]++
	}
	stats[statAember] += c.Aember
	if c.Power != nil && !c.Power.X {
		stats[statPower] += c.Power.N
		stats[statArmor] += c.Armor
	}
}

func counts(ids []string) map[string]int {
	out := map[string]int{}
	for _, id := range ids {
		out[id]++
	}
	return out
}

// addBonus adds the bonus icons of a slot and returns their number.
func (x *Index) addBonus(slot uint32, icons []string) int {
	n := map[string]int{}
	total := 0
	var order []string
	for _, ic := range icons {
		if ic = strings.ToLower(strings.TrimSpace(ic)); ic != "" {
			n[ic]++
			total++
			order = append(order, ic)
		}
	}
	if len(n) > 1 {
		x.setBonusOrder(slot, order)
	}
	for ic, k := range n {
		bms := x.s.Bonus[ic]
		for len(bms) < k {
			bms = append(bms, roaring.New())
		}
		x.s.Bonus[ic] = bms
		for i := range k {
			bms[i].Add(slot)
		}
	}
	return total
}

// stat returns the column of a stat key, and adds it when it is new.
func (x *Index) stat(k string) *column {
	col, ok := x.s.stats[k]
	if !ok {
		col = newColumn(len(x.s.DeckIDs))
		x.s.stats[k] = col
	}
	return col
}

// house returns the index of a house slug, and adds it when it is new.
func (x *Index) house(slug string) uint8 {
	if i, ok := x.houseIdx[slug]; ok {
		return i
	}
	i := uint8(len(x.s.Houses))
	x.s.Houses = append(x.s.Houses, slug)
	x.houseIdx[slug] = i
	if x.houseBM != nil {
		x.houseBM = append(x.houseBM, roaring.New())
	}
	return i
}

// accolade returns the index of an accolade, and adds it when it is new. An
// accolade without a name gets its name when acc has it: an older snapshot
// or an earlier deck can add the ID before a fetch brings the name.
func (x *Index) accolade(id string, acc map[string]Accolade) int {
	if i, ok := x.accIdx[id]; ok {
		if a, known := acc[id]; known && x.s.Accolades[i].Name == UnknownAccolade {
			x.s.Accolades[i] = a
		}
		return i
	}
	a, ok := acc[id]
	if !ok {
		// A deck links its accolades by IDs that are not the names. Without
		// the accolade objects of the fetch, the name is not known.
		a = Accolade{ID: id, Name: UnknownAccolade}
	}
	i := len(x.s.Accolades)
	x.s.Accolades = append(x.s.Accolades, a)
	x.s.AccoladeDecks = append(x.s.AccoladeDecks, roaring.New())
	x.accIdx[id] = i
	return i
}

func unix(t time.Time) uint32 {
	if t.IsZero() || t.Unix() < 0 {
		return 0
	}
	return uint32(t.Unix())
}

// setNumber is the key of a printing by set and number. Leading zeros do
// not count: "050" is "50".
func setNumber(set, number string) string {
	n := strings.TrimLeft(strings.ToLower(number), "0")
	return set + "#" + n
}

// deckCopy is one copy of a deck in fillDeck: its print, the index of its
// house in the deck's houses (3 for a copy outside them), and its title.
type deckCopy struct {
	print uint16
	house int
	title string
	// prophecy is the place of a prophecy in the Master Vault order, from 1,
	// or 0 for another card (prophecyPlace).
	prophecy int
}

// compareCopies orders the copies of a deck: by house, then by title. The
// prophecies come after the other cards of their house, in the Master Vault
// order. That order pairs them: the first two prophecies are the two sides
// of one card, and the next two are the two sides of the other card.
func compareCopies(a, b deckCopy) int {
	return cmp.Or(
		cmp.Compare(a.house, b.house),
		cmp.Compare(a.prophecy, b.prophecy),
		cmp.Compare(a.title, b.title),
	)
}

// prophecyPlace returns the place of the prophecy mvid, from 1: its place in
// the Master Vault order of the deck (Deck.Prophecies), or nth, its place in
// the card list, when the deck has no order. Master Vault sends the card
// list in number order, which is not the order of the pairs.
func prophecyPlace(order []string, mvid string, nth int) int {
	if i := slices.Index(order, mvid); i >= 0 {
		return i + 1
	}
	return nth
}

// deckCopies returns the copies of deck d. It moves the copies that Master
// Vault keeps in the house of their old printing (correctHouses). legacy
// counts the legacy copies by card object.
func (pb *printBuilder) deckCopies(d Deck, legacy map[string]int) []deckCopy {
	houses := make([]string, len(d.Houses))
	for i, h := range d.Houses {
		houses[i] = houseSlug(h)
	}
	houseIndex := func(h string) int {
		if i := slices.Index(houses, h); i >= 0 {
			return i
		}
		return len(houses)
	}
	copies := make([]deckCopy, 0, len(d.Cards))
	hc := make([]houseCopy, 0, len(d.Cards))
	left := maps.Clone(legacy)
	prophecies := 0
	for _, mvid := range d.Cards {
		pi, ok := pb.print(mvid)
		if !ok {
			continue
		}
		p := pb.prints[pi]
		card := &pb.cards[p.Card]
		dc := deckCopy{print: pi, house: houseIndex(p.DeckHouse), title: card.Title}
		if card.Group == groupProphecy {
			prophecies++
			dc.prophecy = prophecyPlace(d.Prophecies, mvid, prophecies)
		}
		copies = append(copies, dc)
		c := houseCopy{card: &pb.cards[p.Card], house: p.DeckHouse, nonDeck: p.NonDeck}
		if left[mvid] > 0 {
			left[mvid]--
			c.legacy = true
		}
		hc = append(hc, c)
	}
	if correctHouses(houses, hc) == 0 {
		return copies
	}
	for i := range copies {
		if hc[i].house == pb.prints[copies[i].print].DeckHouse {
			continue
		}
		if pi, ok := pb.movedPrint(copies[i].print, hc[i].house); ok {
			copies[i].print, copies[i].house = pi, houseIndex(hc[i].house)
		}
	}
	return copies
}

// pairsKnown reports whether the copies of deck d have the prophecy pairs:
// the deck has the Master Vault order, and the order has each prophecy.
func (pb *printBuilder) pairsKnown(d Deck, copies []deckCopy) bool {
	if len(d.Prophecies) == 0 {
		return false
	}
	for _, c := range copies {
		if c.prophecy > 0 && !slices.Contains(d.Prophecies, pb.prints[c.print].MVID) {
			return false
		}
	}
	return true
}

// SetRegistered sets the registration time of a deck that the builder has
// (ADR 0017), and reports whether it has the deck. Call it after the Add of
// all fetches: Add keeps the earliest fetch as the time of a deck, and this
// replaces it with the estimate. The index order is the order of this time.
func (b *Builder) SetRegistered(id string, t time.Time) bool {
	key, ok := ParseID(id)
	if !ok {
		return false
	}
	p, ok := b.decks[key]
	if !ok {
		return false
	}
	p.setSeen(t)
	b.decks[key] = p
	return true
}

// SeeFetch tells the builder about a fetch of a deck whose record the
// compaction removed (raw.Place.Removed). It lowers the first fetch of the
// deck, like Add does for a record, and it reports whether the builder has
// the deck. Call it after the Add of all records. It does not change the
// newest fetch: the compaction keeps the newest record of a deck.
func (b *Builder) SeeFetch(id string, t time.Time) bool {
	key, ok := ParseID(id)
	if !ok {
		return false
	}
	p, ok := b.decks[key]
	if !ok {
		return false
	}
	if t.Before(p.seenTime()) {
		p.setSeen(t)
		b.decks[key] = p
	}
	return true
}
