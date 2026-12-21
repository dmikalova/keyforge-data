package packets

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// The rules are the hand-maintained packet dataset in sources/packets. A
// person edits them in a spreadsheet (Google Sheets) and exports them as
// TSV. The rules decide the packets of the decks (Detect). The statistics
// only suggest changes (Suggest).
const (
	// PacketListFile has one row per packet: the columns packet,
	// description, pool_min, titular and note, and the optional columns
	// house, max, last, pod and double.
	PacketListFile = "packet-list.tsv"
	// PacketCardsFile has one row per packet and card: the columns packet,
	// card, role, legacy and note.
	PacketCardsFile = "packet-cards.tsv"
	// CardSourcesFile has one row per card: the columns card, source and
	// note. It tells if a card comes only from a packet.
	CardSourcesFile = "card-sources.tsv"
)

// Role is the kind of a rule row: how a card of the row counts as
// evidence of the packet. Add a new role here, in roleWeight and in
// Detection.model.
type Role string

const (
	// RoleAnchor is a card that is enough alone.
	RoleAnchor Role = "anchor"
	// RoleCore is a card that a deck with the packet usually has. One core
	// card is not enough alone.
	RoleCore Role = "core"
	// RolePool is a card of the list that the packet picks from. The packet
	// adds pool_min or more of the list.
	RolePool Role = "pool"
	// RoleWeak is a card that the packet decks have more often than other
	// decks, but too often in other decks to be a pool card. 2 or more
	// weak cards add weakWeight, once. With one core card, this is Fill: it
	// fills a deck with fewer than 2 packets, but it is not Enough.
	RoleWeak Role = "weak"
	// RoleTrait names a trait in the card column. Each card title of the
	// deck with the trait counts as a pool card.
	RoleTrait Role = "trait"
	// RoleMember is a card of the packet that the rules do not count: other
	// decks have it often too, or another card of the packet is enough. It
	// records the packet pool, and it counts for nothing. The published model
	// lists it with no weight, so the sites show it in the packet.
	RoleMember Role = "member"
	// RoleIgnore is a card that is not in the packet, but that comes with
	// it. It counts for nothing, and the suggestions leave it out.
	RoleIgnore Role = "ignore"
)

// Legacy is the legacy column of a rule row: how a legacy copy of the
// card counts.
type Legacy string

const (
	// LegacyAuto (an empty cell) follows the card source: a card that
	// comes only from a packet is strong evidence.
	LegacyAuto Legacy = ""
	// LegacyYes makes a legacy copy strong evidence for the packet.
	LegacyYes Legacy = "yes"
	// LegacyOnly counts only a legacy copy, and as strong evidence.
	LegacyOnly Legacy = "only"
	// LegacyNo never makes the card strong evidence for the packet, for
	// example a card that the lists of several packets have.
	LegacyNo Legacy = "no"
)

// Source tells where a deck gets a card from.
type Source string

const (
	// SourceUnknown (an empty cell) is not known yet.
	SourceUnknown Source = ""
	// SourcePacket is a card that only a packet brings: it never comes
	// from the normal deck generation.
	SourcePacket Source = "packet"
	// SourcePool is a card that also comes from the normal deck
	// generation (the Menagerie pool).
	SourcePool Source = "pool"
)

// The score of a packet in a deck is the sum of the evidence of its rows.
// A deck has the packet if the score is Enough or more.
const (
	// Enough is the least score of a deck with the packet.
	Enough = 1.0
	// Fill is the least score of a packet that is not titular and that
	// fills a deck with fewer than 2 packets (Rules.Assign): for example
	// one core card that only a packet brings.
	Fill = coreWeight + strongWeight
	// anchorWeight is the evidence of an anchor card. With strongWeight, an
	// anchor that only a packet brings is Enough alone. Another anchor is
	// Fill alone: it fills a deck with fewer than 2 packets.
	anchorWeight = 0.75
	// coreWeight is the evidence of a core card.
	coreWeight = 0.5
	// poolWeight is the evidence of pool_min or more pool cards.
	poolWeight = 0.5
	// weakWeight is the evidence of 2 or more weak cards (weakMin).
	weakWeight = 0.25
	// weakMin is the least number of weak cards that count.
	weakMin = 2
	// weakManyMin is the number of weak cards that count as much as a core
	// card more: 4 different Total Exhaustion weak cards are in 13% of its
	// decks and in 1.7% of the other Unfathomable decks.
	weakManyMin = 4
	// strongWeight is the extra evidence of a core or pool card that is
	// strong evidence (RuleRow.strong).
	strongWeight = 0.25
)

// RuleRow is one row of the packet cards file.
type RuleRow struct {
	Card   string
	Role   Role
	Legacy Legacy
	Note   string
}

// RulePacket is one packet of the rules.
type RulePacket struct {
	Name        string
	Description string
	// PoolMin is the least number of pool cards that count as evidence.
	PoolMin int
	// Titular marks a packet of one titular card that a deck can also get
	// without the packet. It only fills a deck up to 2 packets.
	Titular bool
	// House is the house of the cards of the packet: a card counts only in
	// this house. Empty is any house.
	House string
	// Last marks a last-resort packet (card.Packet.Last): it fills a deck only
	// if the other rules leave the deck with 1 packet.
	Last bool
	// Pod marks a packet whose cards count only in one house of the deck
	// (card.Packet.Pod).
	Pod bool
	// Max is the most times that a deck has the packet, once per house (0
	// is 1): 2 for Leader.
	Max int
	// Double marks a packet that a deck without another packet has twice
	// (card.Packet.Double).
	Double bool
	Note   string
	Rows   []RuleRow
}

// CardSource is one row of the card sources file.
type CardSource struct {
	Source Source
	Note   string
}

// Rules are the packet rules.
type Rules struct {
	Packets []*RulePacket
	// Sources are the card sources by card title.
	Sources map[string]CardSource
}

// Packet returns the packet with a name, or nil.
func (r *Rules) Packet(name string) *RulePacket {
	for _, p := range r.Packets {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// Titular returns the names of the titular packets.
func (r *Rules) Titular() map[string]bool {
	out := map[string]bool{}
	for _, p := range r.Packets {
		if p.Titular {
			out[p.Name] = true
		}
	}
	return out
}

// Ignored returns the cards of the ignore rows, by packet name.
func (r *Rules) Ignored() map[string][]string {
	out := map[string][]string{}
	for _, p := range r.Packets {
		for _, row := range p.Rows {
			if row.Role == RoleIgnore {
				out[p.Name] = append(out[p.Name], row.Card)
			}
		}
	}
	return out
}

// Has reports whether a packet has a row for a card, of any role.
func (p *RulePacket) Has(title string) bool {
	return slices.ContainsFunc(p.Rows, func(r RuleRow) bool { return r.Card == title })
}

// table is a TSV file with a header row.
type table struct {
	name string
	cols map[string]int
	rows [][]string
	// lines are the line numbers of the rows, for the errors.
	lines []int
}

// readTable reads a TSV file. It needs the columns of want in the header,
// in any order. Other columns stay unread, so a person can add columns.
func readTable(dir, name string, want ...string) (*table, error) {
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return parseTable(f, name, want...)
}

func parseTable(r io.Reader, name string, want ...string) (*table, error) {
	t := &table{name: name, cols: map[string]int{}}
	sc := bufio.NewScanner(r)
	line := 0
	for sc.Scan() {
		line++
		cells := strings.Split(strings.TrimRight(sc.Text(), "\r"), "\t")
		if line == 1 {
			for i, h := range cells {
				t.cols[strings.ToLower(strings.TrimSpace(h))] = i
			}
			continue
		}
		if strings.TrimSpace(strings.Join(cells, "")) == "" {
			continue
		}
		t.rows = append(t.rows, cells)
		t.lines = append(t.lines, line)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	for _, c := range want {
		if _, ok := t.cols[c]; !ok {
			return nil, fmt.Errorf("%s: no column %q", name, c)
		}
	}
	return t, nil
}

// get returns the trimmed cell of a column in row i.
func (t *table) get(i int, col string) string {
	c, ok := t.cols[col]
	if !ok || c >= len(t.rows[i]) {
		return ""
	}
	return strings.TrimSpace(t.rows[i][c])
}

func (t *table) errf(i int, format string, args ...any) error {
	return fmt.Errorf("%s:%d: %s", t.name, t.lines[i], fmt.Sprintf(format, args...))
}

// flag reads a yes/no cell: "yes", "y", "x", "true" or "1" is yes.
func flag(s string) bool {
	switch strings.ToLower(s) {
	case "yes", "y", "x", "true", "1":
		return true
	}
	return false
}

// ReadRules reads the rule files of a directory. A missing card sources
// file has no rows.
func ReadRules(dir string) (*Rules, error) {
	list, err := readTable(dir, PacketListFile, "packet", "description", "pool_min", "titular")
	if err != nil {
		return nil, err
	}
	cards, err := readTable(dir, PacketCardsFile, "packet", "card", "role", "legacy")
	if err != nil {
		return nil, err
	}
	sources, err := readTable(dir, CardSourcesFile, "card", "source")
	if errors.Is(err, os.ErrNotExist) {
		sources, err = &table{name: CardSourcesFile}, nil
	}
	if err != nil {
		return nil, err
	}
	return parseRules(list, cards, sources)
}

func parseRules(list, cards, sources *table) (*Rules, error) {
	r := &Rules{Sources: map[string]CardSource{}}
	for _, step := range []func() error{
		func() error { return r.parseList(list) },
		func() error { return r.parseCards(cards) },
		func() error { return r.parseSources(sources) },
		r.checkMix,
	} {
		if err := step(); err != nil {
			return nil, err
		}
	}
	// The models are in the order of the names (Detection.Published).
	slices.SortFunc(
		r.Packets,
		func(a, b *RulePacket) int { return strings.Compare(a.Name, b.Name) },
	)
	return r, nil
}

// parseList reads the rows of the packet list file.
func (r *Rules) parseList(list *table) error {
	for i := range list.rows {
		p := &RulePacket{
			Name:        Canonical(list.get(i, "packet")),
			Description: list.get(i, "description"),
			Titular:     flag(list.get(i, "titular")),
			Last:        flag(list.get(i, "last")),
			Pod:         flag(list.get(i, "pod")),
			Double:      flag(list.get(i, "double")),
			House:       strings.ToLower(list.get(i, "house")),
			Note:        list.get(i, "note"),
		}
		if p.Name == "" {
			return list.errf(i, "no packet name")
		}
		if r.Packet(p.Name) != nil {
			return list.errf(i, "packet %q twice", p.Name)
		}
		for _, col := range []string{"pool_min", "max"} {
			s := list.get(i, col)
			if s == "" {
				continue
			}
			n, err := strconv.Atoi(s)
			if err != nil || n < 0 {
				return list.errf(i, "%s %q is not a number", col, s)
			}
			if col == "max" {
				p.Max = n
			} else {
				p.PoolMin = n
			}
		}
		r.Packets = append(r.Packets, p)
	}
	return nil
}

// parseCards reads the rows of the packet cards file.
func (r *Rules) parseCards(cards *table) error {
	for i := range cards.rows {
		p := r.Packet(Canonical(cards.get(i, "packet")))
		if p == nil {
			return cards.errf(i, "packet %q is not in %s", cards.get(i, "packet"), PacketListFile)
		}
		row := RuleRow{
			Card:   cards.get(i, "card"),
			Role:   Role(strings.ToLower(cards.get(i, "role"))),
			Legacy: Legacy(strings.ToLower(cards.get(i, "legacy"))),
			Note:   cards.get(i, "note"),
		}
		if _, ok := roleWeight[row.Role]; !ok {
			return cards.errf(
				i,
				"role %q is not one of anchor, core, pool, trait, member, ignore",
				row.Role,
			)
		}
		if !slices.Contains([]Legacy{LegacyAuto, LegacyYes, LegacyOnly, LegacyNo}, row.Legacy) {
			return cards.errf(i, "legacy %q is not empty, yes, only or no", row.Legacy)
		}
		if row.Role == RoleTrait {
			row.Card = strings.ToLower(row.Card)
		}
		switch {
		case row.Card == "":
			return cards.errf(i, "no card")
		case p.Has(row.Card):
			return cards.errf(i, "%s has %q twice", p.Name, row.Card)
		}
		p.Rows = append(p.Rows, row)
	}
	return nil
}

// parseSources reads the rows of the card sources file.
func (r *Rules) parseSources(sources *table) error {
	for i := range sources.rows {
		c := sources.get(i, "card")
		s := Source(strings.ToLower(sources.get(i, "source")))
		if !slices.Contains([]Source{SourceUnknown, SourcePacket, SourcePool}, s) {
			return sources.errf(i, "source %q is not empty, packet or pool", s)
		}
		if _, ok := r.Sources[c]; ok {
			return sources.errf(i, "card %q twice", c)
		}
		r.Sources[c] = CardSource{Source: s, Note: sources.get(i, "note")}
	}
	return nil
}

// checkMix returns an error for a packet with a trait row and pool rows, or
// with 2 trait rows. The published model (card.PacketCard) has one list or
// one trait per feature, not a mix.
func (r *Rules) checkMix() error {
	for _, p := range r.Packets {
		pool, traits := 0, 0
		for _, row := range p.Rows {
			switch row.Role {
			case RolePool:
				pool++
			case RoleTrait:
				traits++
			}
		}
		if traits > 1 || traits == 1 && pool > 0 {
			return fmt.Errorf("%s: packet %s mixes pool and trait rows", PacketCardsFile, p.Name)
		}
	}
	return nil
}

// roleWeight is the evidence of one card of each role. A pool or trait
// card counts toward the pool group (poolWeight) instead.
var roleWeight = map[Role]float64{
	RoleAnchor: anchorWeight,
	RoleCore:   coreWeight,
	RolePool:   0,
	RoleWeak:   0,
	RoleTrait:  0,
	RoleMember: 0,
	RoleIgnore: 0,
}

// strong reports whether a legacy copy of the card of the row is strong
// evidence for the packet:
//   - legacy yes or only: yes.
//   - legacy no: never.
//   - an empty legacy cell: if the card source is "packet".
func (r *Rules) strong(row RuleRow) bool {
	switch row.Legacy {
	case LegacyYes, LegacyOnly:
		return true
	case LegacyNo:
		return false
	}
	return r.Sources[row.Card].Source == SourcePacket
}

// sole reports whether p is the only packet with a row for the card that
// can count in the same house: another packet with the card in another
// House does not share it.
func (r *Rules) sole(p *RulePacket, title string) bool {
	for _, q := range r.Packets {
		if q == p || q.House != "" && p.House != "" && q.House != p.House {
			continue
		}
		for _, row := range q.Rows {
			if row.Card == title && row.Role != RoleIgnore {
				return false
			}
		}
	}
	return true
}
