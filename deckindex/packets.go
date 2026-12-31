package deckindex

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/query"
)

// FieldPacket is the field of the Menagerie packets of a deck (SetPackets):
// packet:"Capture Chaos". A group name, such as Leader, matches each packet
// of the group.
const FieldPacket = "packet"

// packetSet is the slug of the set whose decks have packets.
const packetSet = "menagerie"

// packetModel is the packets of the Menagerie decks, from the packets of
// the card dataset. A build finds them and the snapshot holds them
// (packetRows). SetPackets takes the packets of a newer dataset, and Apply
// keeps the new decks up to date.
type packetModel struct {
	ps        []card.Packet
	confirmed map[string][]string
	// names are the values of FieldPacket: each packet name and each group
	// name, sorted.
	names []string
	// decks are the decks of each packet, by its normalized name. A group
	// name has the decks of all its packets.
	decks map[string]*roaring.Bitmap
	// of are the packet indexes of each deck.
	of map[uint32][]int
}

// packetGroup returns the group of a packet name, such as Leader for
// "Leader: Saurus Rex", or "" for a name without a group.
func packetGroup(name string) string {
	g, _, ok := strings.Cut(name, ": ")
	if !ok {
		return ""
	}
	return g
}

// SetPackets sets the Menagerie packets and the confirmed packets of the
// decks (card.Dataset.Packets and ConfirmedPackets), and finds the packets
// of every Menagerie deck. A later call replaces them. The packets that the
// index has change nothing, so a dataset that the snapshot was built with
// does not lock the index.
func (x *Index) SetPackets(ps []card.Packet, confirmed map[string][]string) {
	if x.hasPackets(ps, confirmed) {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.packets = newPacketModel(ps, confirmed)
	if bm := x.packetDeckSet(); bm != nil {
		for it := bm.Iterator(); it.HasNext(); {
			x.findPackets(it.Next())
		}
	}
	x.schema = newDeckSchema(x)
	x.cache.clear()
	x.sortCache.clear()
}

// hasPackets reports whether the index has these packets.
func (x *Index) hasPackets(ps []card.Packet, confirmed map[string][]string) bool {
	x.mu.RLock()
	m := x.packets
	x.mu.RUnlock()
	if m == nil || !maps.EqualFunc(m.confirmed, confirmed, slices.Equal) {
		return false
	}
	// The JSON is the same for an empty list and a nil list. A snapshot does
	// not keep that difference.
	a, errA := json.Marshal(m.ps)
	b, errB := json.Marshal(ps)
	return errA == nil && errB == nil && bytes.Equal(a, b)
}

// newPacketModel makes the model of the packets, without decks.
func newPacketModel(ps []card.Packet, confirmed map[string][]string) *packetModel {
	m := &packetModel{
		ps:        ps,
		confirmed: confirmed,
		decks:     map[string]*roaring.Bitmap{},
		of:        map[uint32][]int{},
	}
	for _, p := range ps {
		for _, n := range []string{p.Name, packetGroup(p.Name)} {
			if n != "" && !slices.Contains(m.names, n) {
				m.names = append(m.names, n)
				m.decks[query.Normalize(n)] = roaring.New()
			}
		}
	}
	slices.SortFunc(m.names, func(a, b string) int {
		return strings.Compare(query.Fold(a), query.Fold(b))
	})
	return m
}

// add adds deck d with its packet indexes to the model.
func (m *packetModel) add(d uint32, is []int) {
	if len(is) == 0 {
		return
	}
	m.of[d] = is
	for _, i := range is {
		n := m.ps[i].Name
		m.decks[query.Normalize(n)].Add(d)
		if g := packetGroup(n); g != "" {
			m.decks[query.Normalize(g)].Add(d)
		}
	}
}

// packetRows is the packet model in a snapshot (meta4.Packets). A snapshot
// without it loads too, and has no packets before SetPackets.
type packetRows struct {
	Packets   []card.Packet
	Confirmed map[string][]string
	// Decks are the decks with packets, in order. Counts has the number of
	// packets of each deck, and Indexes their indexes, one deck after the
	// other.
	Decks   []uint32
	Counts  []uint8
	Indexes []uint16
}

// packetRows returns the packet model for a snapshot, or nil.
func (x *Index) packetRows() *packetRows {
	if x.packets == nil {
		return nil
	}
	r := &packetRows{
		Packets:   x.packets.ps,
		Confirmed: x.packets.confirmed,
		Decks:     slices.Sorted(maps.Keys(x.packets.of)),
	}
	for _, d := range r.Decks {
		is := x.packets.of[d]
		r.Counts = append(r.Counts, uint8(len(is)))
		for _, i := range is {
			r.Indexes = append(r.Indexes, uint16(i))
		}
	}
	return r
}

// loadPackets makes the packet model from the rows of a snapshot. It drops
// rows that do not fit together, and SetPackets then finds the packets.
func (x *Index) loadPackets() {
	r := x.s.packets
	x.s.packets = nil
	if r == nil || len(r.Decks) != len(r.Counts) {
		return
	}
	m := newPacketModel(r.Packets, r.Confirmed)
	at := 0
	for i, d := range r.Decks {
		end := at + int(r.Counts[i])
		if end > len(r.Indexes) || int(d) >= len(x.s.DeckIDs) {
			return
		}
		is := make([]int, 0, r.Counts[i])
		for _, p := range r.Indexes[at:end] {
			if int(p) >= len(m.ps) {
				return
			}
			is = append(is, int(p))
		}
		m.add(d, is)
		at = end
	}
	x.packets = m
}

// packetDeckSet returns the decks of the packet set, or nil.
func (x *Index) packetDeckSet() *roaring.Bitmap {
	for _, s := range x.s.Sets {
		if s.Slug == packetSet {
			return x.setBM[uint16(s.Expansion)]
		}
	}
	return nil
}

// findPackets finds the packets of deck d again. A deck of another set has
// none.
func (x *Index) findPackets(d uint32) {
	m := x.packets
	for _, i := range m.of[d] {
		x.removePacketDeck(m.ps[i].Name, d)
	}
	delete(m.of, d)
	if bm := x.packetDeckSet(); bm == nil || !bm.Contains(d) {
		return
	}
	m.add(d, card.PacketsOf(m.ps, m.confirmed[FormatID(x.s.DeckIDs[d])], x.packetDeck(d)))
}

// removePacketDeck removes deck d from a packet and its group.
func (x *Index) removePacketDeck(name string, d uint32) {
	m := x.packets
	m.decks[query.Normalize(name)].Remove(d)
	if g := packetGroup(name); g != "" {
		m.decks[query.Normalize(g)].Remove(d)
	}
}

// packetDeck is the part of deck d that the packet models read: the titles,
// the houses and the traits of the cards, and the title of the token
// creature. A token copy is a copy outside the deck cards or a token
// creature card, as in the packet analysis (kfdata packets).
func (x *Index) packetDeck(d uint32) card.PacketDeck {
	var pd card.PacketDeck
	for i := range uint32(Stride) {
		p := x.s.SlotPrint[d*Stride+i]
		if p == 0 {
			continue
		}
		pr := x.s.Prints[p-1]
		it := x.items[p-1]
		if it.Card == nil {
			continue
		}
		if pr.NonDeck || it.Card.HasFlag("tokencreature") {
			pd.Token = it.Card.Title
			continue
		}
		pd.AddIn(it.Card.Title, pr.DeckHouse, it.Card.Traits)
	}
	return pd
}

// packetDecks returns the decks of a packet or group name.
func (x *Index) packetDecks(v string) *roaring.Bitmap {
	if x.packets != nil {
		if bm := x.packets.decks[query.Normalize(v)]; bm != nil {
			return bm
		}
	}
	return roaring.New()
}

// packetNames returns the values of FieldPacket.
func (x *Index) packetNames() []string {
	if x.packets == nil {
		return nil
	}
	return x.packets.names
}

// DeckPackets returns the Menagerie packets of a deck, in the order of the
// packets of SetPackets. A name that a deck has twice, such as a Leader
// confirmation, comes twice.
func (x *Index) DeckPackets(id string) []card.Packet {
	key, ok := ParseID(id)
	if !ok {
		return nil
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	if x.packets == nil {
		return nil
	}
	d, ok := x.byID.find(x.s.DeckIDs, key)
	if !ok {
		return nil
	}
	var out []card.Packet
	for _, i := range x.packets.of[d] {
		out = append(out, x.packets.ps[i])
	}
	return out
}
