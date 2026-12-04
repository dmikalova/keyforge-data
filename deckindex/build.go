package deckindex

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"slices"
	"strings"
	"time"
	"unique"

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
type Builder struct {
	ds        *card.Dataset
	mvCards   map[string]MVCard
	accolades map[string]Accolade
	decks     map[[16]byte]*buildDeck
}

type buildDeck struct {
	Deck
	seen time.Time
}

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
		decks:     map[[16]byte]*buildDeck{},
	}
}

// Add adds one fetch of a deck.
func (b *Builder) Add(d Deck) {
	id, ok := ParseID(d.ID)
	if !ok {
		return
	}
	intern(&d)
	cur := b.decks[id]
	if cur == nil {
		b.decks[id] = &buildDeck{Deck: d, seen: d.Fetched}
		return
	}
	if d.Fetched.Before(cur.seen) {
		cur.seen = d.Fetched
	}
	// A Master Vault fetch replaces a rebuilt deck, and a rebuilt deck never
	// replaces a Master Vault fetch, at any fetch time.
	replace := !d.Fetched.Before(cur.Fetched)
	if d.Rebuilt != cur.Rebuilt {
		replace = cur.Rebuilt
	}
	if replace {
		// A fetch that does not show the accolade names keeps the names of
		// an older fetch with the same accolades.
		if len(d.AccoladeNames) == 0 && slices.Equal(d.Accolades, cur.Accolades) {
			d.AccoladeNames = cur.AccoladeNames
		}
		seen := cur.seen
		cur.Deck = d
		cur.seen = seen
	}
}

// intern makes the repeated strings of a deck share one copy: the card
// IDs, the houses, and the accolades. A build of millions of decks holds
// each card ID millions of times, and a copy for each took most of the
// build memory.
func intern(d *Deck) {
	in := func(list []string) {
		for i, s := range list {
			list[i] = unique.Make(s).Value()
		}
	}
	in(d.Houses)
	in(d.Cards)
	in(d.Legacy)
	in(d.Accolades)
	in(d.AccoladeNames)
	for i := range d.Bonus {
		d.Bonus[i].CardID = unique.Make(d.Bonus[i].CardID).Value()
		in(d.Bonus[i].Icons)
	}
}

// Len returns the number of decks.
func (b *Builder) Len() int { return len(b.decks) }

// Build makes the index. The decks are in the order of their first fetch,
// so the newest deck has the highest index.
func (b *Builder) Build(deltaSeq int64) (*Index, error) {
	ids := make([][16]byte, 0, len(b.decks))
	for id := range b.decks {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, c [16]byte) int {
		da, dc := b.decks[a], b.decks[c]
		if r := da.seen.Compare(dc.seen); r != 0 {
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
		Labels:    b.ds.Labels,
		stats:     map[string]*column{},
		Legacy:    roaring.New(),
		Bonus:     map[string][]*roaring.Bitmap{},
		Accolades: nil,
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
		d := b.decks[id]
		hash.Write(id[:])
		var ts [8]byte
		binary.LittleEndian.PutUint64(ts[:], uint64(d.Fetched.Unix()))
		hash.Write(ts[:])
		x.appendDeck(id, d.Deck, d.seen, pb, b.accolades)
	}
	x.s.Cards, x.s.Prints = pb.cards, pb.prints
	x.s.Header.Version = hex.EncodeToString(hash.Sum(nil))[:12]
	return newIndex(x.s)
}

// usedSets returns the sets that the decks use, oldest first.
func usedSets(ds *card.Dataset, decks map[[16]byte]*buildDeck) []sets.Set {
	used := map[int]bool{}
	for _, d := range decks {
		used[d.Expansion] = true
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
	for exp := range used {
		if s, ok := sets.ByExpansion(exp); ok {
			out = append(out, s)
		}
	}
	return out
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
	for ci := range pb.dsCards {
		c := &pb.dsCards[ci]
		t := query.Fold(c.Title)
		pb.byTitle[t] = append(pb.byTitle[t], printRef{card: ci, printing: -1})
		for pi, p := range c.Printings {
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

func (pb *printBuilder) addCard(c *card.Card) int32 {
	if i, ok := pb.cardIdx[c.ID]; ok {
		return i
	}
	i := int32(len(pb.cards))
	pb.cards = append(pb.cards, *c)
	pb.cardIdx[c.ID] = i
	return i
}

// synthCard makes a card for a Master Vault card object that the dataset
// does not have yet, for example a card of a new set.
func synthCard(mvid string, mv MVCard) *card.Card {
	title := mv.Title
	if title == "" {
		title = "Unknown card"
	}
	c := &card.Card{
		ID:        "mv-" + mvid,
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
	x.s.NameCol.Append("")
	x.s.Expansion = append(x.s.Expansion, uint16(d.Expansion))
	x.s.DeckHouses = append(x.s.DeckHouses, 0, 0, 0)
	x.s.Seen = append(x.s.Seen, unix(seen))
	x.s.Fetched = append(x.s.Fetched, unix(d.Fetched))
	x.s.SlotPrint = append(x.s.SlotPrint, make([]uint16, Stride)...)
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
func inferLegacy(d Deck, pb *printBuilder) map[string]int {
	set, ok := sets.ByExpansion(d.Expansion)
	if !ok {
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
	x.s.NameCol.Set(int(di), d.Name)
	x.s.Expansion[di] = uint16(d.Expansion)
	x.s.Fetched[di] = unix(d.Fetched)

	type copyOf struct {
		print uint16
		house int
		title string
	}
	copies := make([]copyOf, 0, len(d.Cards))
	for _, mvid := range d.Cards {
		pi, ok := pb.print(mvid)
		if !ok {
			continue
		}
		p := pb.prints[pi]
		house := len(d.Houses)
		for i, h := range d.Houses {
			if houseSlug(h) == p.DeckHouse {
				house = i
			}
		}
		copies = append(copies, copyOf{print: pi, house: house, title: pb.cards[p.Card].Title})
	}
	slices.SortStableFunc(copies, func(a, b copyOf) int {
		return cmp.Or(cmp.Compare(a.house, b.house), cmp.Compare(a.title, b.title))
	})
	if len(copies) > Stride {
		copies = copies[:Stride]
	}
	legacy := counts(d.Legacy)
	if d.Rebuilt && len(d.Legacy) == 0 {
		legacy = inferLegacy(d, pb)
	}
	bonus := map[string][]string{}
	for _, b := range d.Bonus {
		bonus[b.CardID] = append(bonus[b.CardID], strings.Join(b.Icons, ","))
	}
	stats := map[string]int{}
	for i, c := range copies {
		slot := di*Stride + uint32(i)
		x.s.SlotPrint[slot] = c.print + 1
		x.printSlots(c.print).Add(slot)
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

func (x *Index) printSlots(pi uint16) *roaring.Bitmap {
	for int(pi) >= len(x.s.PrintSlots) {
		x.s.PrintSlots = append(x.s.PrintSlots, roaring.New())
	}
	return x.s.PrintSlots[pi]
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

// accolade returns the index of an accolade, and adds it when it is new.
func (x *Index) accolade(id string, acc map[string]Accolade) int {
	if i, ok := x.accIdx[id]; ok {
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
