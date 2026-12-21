package packets

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
)

// SiteDeckURL returns the deck page of a deck on decks.keyforge.cards. The
// page moves to the path with the name slug.
func SiteDeckURL(id string) string { return "https://decks.keyforge.cards/d/" + id }

// possibleScore is the least score of a packet that the review files show
// as possible: half of the evidence of a packet.
const possibleScore = Enough / 2

// ReviewCounts returns the numbers of packet candidates of the decks that do not
// have exactly 2, smallest first. Each number has a review file
// (WriteReviewTSV).
func (x *Detection) ReviewCounts() []int {
	var out []int
	for d := range x.Assigned {
		if n := len(x.candidates(d)); n != 2 && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// possible returns the packets of deck d with a score of possibleScore or
// more that the deck does not get, best first. One card that a normal deck
// also gets is not enough: the deck must have a packet-only card of the
// packet, or 2 or more features of its model. Dino-Beast alone does not
// make Auto-Frog possible.
func (x *Detection) possible(d int) []int {
	var out []int
	pd := x.Decks[d].PacketDeck()
	for i, s := range x.Scores[d] {
		if s >= possibleScore && !slices.Contains(x.Assigned[d], i) && evidence(x.Models[i], pd) {
			out = append(out, i)
		}
	}
	slices.SortStableFunc(out, func(a, b int) int {
		switch {
		case x.Scores[d][a] > x.Scores[d][b]:
			return -1
		case x.Scores[d][a] < x.Scores[d][b]:
			return 1
		}
		return 0
	})
	return out
}

// WriteReviewTSV writes the decks with n packet candidates, for a person to
// check.
// The file is for a spreadsheet: a paste or an import into Google Sheets
// makes the deck name a link to the deck page. The columns are:
//   - Notes: empty, for the notes of the person who checks the deck.
//   - Deck: a HYPERLINK formula with the deck page and the deck name.
//   - Houses: the houses of the deck.
//   - Confident: the packet candidates of the deck, with their scores.
//   - Possible: the other packets with a score of possibleScore or more.
//     The deck must have more than one normal card of the packet (possible).
//
// The rows are in the order of the deck names.
func (x *Detection) WriteReviewTSV(w io.Writer, n int) error {
	type row struct{ name, line string }
	var rows []row
	for d, dk := range x.Decks {
		if len(x.candidates(d)) != n {
			continue
		}
		cols := []string{
			"",
			fmt.Sprintf(`=HYPERLINK("%s","%s")`, SiteDeckURL(dk.ID), sheetText(dk.Name)),
			strings.Join(dk.Houses, ", "),
			x.scoreList(d, x.candidates(d), "; "),
			x.scoreList(d, x.possible(d), "; "),
		}
		rows = append(rows, row{dk.Name, strings.Join(cols, "\t")})
	}
	slices.SortFunc(rows, func(a, b row) int { return strings.Compare(a.name, b.name) })
	if _, err := fmt.Fprintln(w, "Notes\tDeck\tHouses\tConfident\tPossible"); err != nil {
		return err
	}
	for _, rw := range rows {
		if _, err := fmt.Fprintln(w, rw.line); err != nil {
			return err
		}
	}
	return nil
}

// scoreList returns the packet names with their scores in deck d, such as
// "Keyraken (1.50); Varad (1.00)".
func (x *Detection) scoreList(d int, idx []int, sep string) string {
	parts := make([]string, 0, len(idx))
	for _, i := range idx {
		parts = append(parts, fmt.Sprintf("%s (%.2f)", x.Rules.Packets[i].Name, x.Scores[d][i]))
	}
	return strings.Join(parts, sep)
}

// WriteDeckTSV writes one line per deck: the deck ID, the first two
// packets with their scores, the number of packets, and the other packets
// and possible packets with their scores.
func (x *Detection) WriteDeckTSV(w io.Writer) error {
	if _, err := fmt.Fprintln(
		w,
		"deck_id\tpacket1\tscore1\tpacket2\tscore2\tpackets\tmore",
	); err != nil {
		return err
	}
	for d, dk := range x.Decks {
		a := x.Assigned[d]
		cols := []string{dk.ID}
		for k := range 2 {
			if k < len(a) {
				cols = append(
					cols,
					x.Rules.Packets[a[k]].Name,
					fmt.Sprintf("%.2f", x.Scores[d][a[k]]),
				)
			} else {
				cols = append(cols, "", "")
			}
		}
		cols = append(cols, strconv.Itoa(len(a)))
		var more []string
		for _, i := range slices.Concat(a[min(2, len(a)):], x.possible(d)) {
			more = append(more, fmt.Sprintf("%s=%.2f", x.Rules.Packets[i].Name, x.Scores[d][i]))
		}
		cols = append(cols, strings.Join(more, "; "))
		if _, err := fmt.Fprintln(w, strings.Join(cols, "\t")); err != nil {
			return err
		}
	}
	return nil
}

// cellText makes a text safe in a TSV cell: a tab or a line break becomes a
// space.
func cellText(s string) string {
	return strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(s)
}

// sheetText makes a text safe in a quoted string of a sheet formula in a
// TSV cell: cellText, and a double quote becomes two.
func sheetText(s string) string {
	return strings.ReplaceAll(cellText(s), `"`, `""`)
}

// WritePacketsTSV writes one row for each packet of the rules, for a
// person to check the packets in a spreadsheet. The columns are:
//   - Notes: empty, for the notes of the person who checks the packet.
//   - Packet, Description, Confidence (card.Packet.Confidence).
//   - Titular, Pool min: the columns of the packet list.
//   - Decks: the decks with the packet.
//   - Confirmed: the confirmed decks of the packet that the data has, and
//     Missed and Extra: the result of the test (Evaluate).
//   - Anchors, Core, Pool, Weak, Member, Ignore: the cards of each role, each with the
//     number of packet decks that have it and its source: "packet" for a
//     card that only a packet brings, "pool" for a card that also comes
//     from the normal deck generation. A trait row is "trait:<trait>".
//
// The rows are in the order of the packet names.
func (x *Detection) WritePacketsTSV(w io.Writer, e Eval) error {
	if _, err := fmt.Fprintln(w, "Notes\tPacket\tDescription\tConfidence\tTitular\tPool min\t"+
		"Decks\tConfirmed\tMissed\tExtra\tAnchors\tCore\tPool\tWeak\tMember\tIgnore"); err != nil {
		return err
	}
	idx := make([]int, len(x.Rules.Packets))
	for i := range idx {
		idx[i] = i
	}
	slices.SortFunc(idx, func(a, b int) int {
		return strings.Compare(x.Rules.Packets[a].Name, x.Rules.Packets[b].Name)
	})
	for _, i := range idx {
		p := x.Rules.Packets[i]
		decks := x.DecksOf(i)
		pe := e.Packets[p.Name]
		if pe == nil {
			pe = &PacketEval{}
		}
		titular := ""
		if p.Titular {
			titular = "yes"
		}
		cols := []string{
			"", cellText(p.Name), cellText(p.Description), confidence(p), titular,
			strconv.Itoa(p.PoolMin), strconv.Itoa(len(decks)), strconv.Itoa(pe.Confirmed),
			strconv.Itoa(len(pe.Missed)), strconv.Itoa(len(pe.Extra)),
		}
		for _, role := range []Role{RoleAnchor, RoleCore, RolePool, RoleWeak, RoleMember, RoleIgnore} {
			cols = append(cols, x.cardList(p, role, decks))
		}
		if _, err := fmt.Fprintln(w, strings.Join(cols, "\t")); err != nil {
			return err
		}
	}
	return nil
}

// cardList returns the cards of a role of a packet with their deck counts
// in decks and their sources, such as "Keyfrog (178, packet); Dino-Beast
// (40, pool)". The pool role also lists the trait rows.
func (x *Detection) cardList(p *RulePacket, role Role, decks []int) string {
	var parts []string
	for _, row := range p.Rows {
		switch {
		case row.Role == RoleTrait && role == RolePool:
			parts = append(parts, "trait:"+row.Card)
			continue
		case row.Role != role:
			continue
		}
		n := 0
		for _, d := range decks {
			if slices.ContainsFunc(
				x.Decks[d].Cards,
				func(c Copy) bool { return c.Title == row.Card },
			) {
				n++
			}
		}
		label := strconv.Itoa(n)
		if s := x.Rules.Sources[row.Card].Source; s != SourceUnknown {
			label += ", " + string(s)
		}
		parts = append(parts, fmt.Sprintf("%s (%s)", cellText(row.Card), label))
	}
	return strings.Join(parts, "; ")
}

// DeckURL returns the deck page of a deck on Decks of KeyForge.
func DeckURL(id string) string { return "https://decksofkeyforge.com/decks/" + id }

// evidence reports whether a deck has more than one card of evidence for a
// packet: a packet-only card, or 2 or more features of the model.
func evidence(p card.Packet, d card.PacketDeck) bool {
	fs := p.Features(d)
	return len(fs) >= 2 ||
		slices.ContainsFunc(fs, func(c card.PacketCard) bool { return c.PacketOnly })
}
