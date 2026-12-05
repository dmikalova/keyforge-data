package packets

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// SiteDeckURL returns the deck page of a deck on decks.keyforge.cards. The
// page moves to the path with the name slug.
func SiteDeckURL(id string) string { return "https://decks.keyforge.cards/d/" + id }

// ReviewCounts returns the numbers of confident packets of the decks that
// do not have exactly 2, smallest first. Each number has a review file
// (WriteReviewTSV).
func (r *Result) ReviewCounts() []int {
	var out []int
	for d := range r.m.decks {
		if n := len(r.Found(d, r.opts.Confident)); n != 2 && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// WriteReviewTSV writes the decks with n confident packets, for a person to
// check. The file is for a spreadsheet: a paste or an import into Google
// Sheets makes the deck name a link to the deck page. The columns are:
//   - Notes: empty, for the notes of the person who checks the deck.
//   - Deck: a HYPERLINK formula with the deck page and the deck name.
//   - Houses: the houses of the deck.
//   - Confident: the packets with a posterior of at least Options.Confident,
//     with their log odds.
//   - Possible: the other packets with a posterior of at least 0.5.
//
// The rows are in the order of the deck names.
func (r *Result) WriteReviewTSV(w io.Writer, n int) error {
	type row struct{ name, line string }
	var rows []row
	for d, dk := range r.m.decks {
		conf := r.Found(d, r.opts.Confident)
		if len(conf) != n {
			continue
		}
		var possible []int
		for _, i := range r.Found(d, 0.5) {
			if !slices.Contains(conf, i) {
				possible = append(possible, i)
			}
		}
		cols := []string{
			"",
			fmt.Sprintf(`=HYPERLINK("%s","%s")`, SiteDeckURL(dk.ID), sheetText(dk.Name)),
			strings.Join(dk.Houses, ", "),
			r.scoreList(d, conf),
			r.scoreList(d, possible),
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

// scoreList returns the packet names with their log odds in deck d, such
// as "Keyraken (65.9); Varad (9.5)".
func (r *Result) scoreList(d int, idx []int) string {
	parts := make([]string, 0, len(idx))
	for _, i := range idx {
		parts = append(parts, fmt.Sprintf("%s (%.1f)", r.Packets[i].Name, r.Post[d][i]))
	}
	return strings.Join(parts, "; ")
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

// WritePacketsTSV writes one row for each packet, for a person to check
// the cards of the packets in a spreadsheet. The columns are:
//   - Notes: empty, for the notes of the person who checks the packet.
//   - Packet, Description, Confidence.
//   - Decks: the decks with a confident packet.
//   - Confirmed: the confirmed decks (the seeds) that the data has.
//   - Anchors, Core, Optional: the cards, each with the number of the
//     packet decks that have it.
//
// The rows are in the order of the packet names.
func (r *Result) WritePacketsTSV(w io.Writer) error {
	ps := slices.Clone(r.Packets)
	slices.SortFunc(ps, func(a, b *Packet) int { return strings.Compare(a.Name, b.Name) })
	if _, err := fmt.Fprintln(w, "Notes\tPacket\tDescription\tConfidence\tDecks\tConfirmed\t"+
		"Anchors\tCore\tOptional"); err != nil {
		return err
	}
	for _, p := range ps {
		cols := []string{
			"",
			cellText(p.Name),
			cellText(p.Description),
			p.Confidence,
			strconv.Itoa(len(p.Decks)),
			strconv.Itoa(len(p.Seeds)),
			cardList(p.Anchors),
			cardList(p.Core),
			cardList(p.Optional),
		}
		if _, err := fmt.Fprintln(w, strings.Join(cols, "\t")); err != nil {
			return err
		}
	}
	return nil
}

// cardList returns the card titles with their deck counts, such as
// "Keyfrog (178); Dino-Beast (40)".
func cardList(cs []CardStat) string {
	parts := make([]string, 0, len(cs))
	for _, c := range cs {
		parts = append(parts, fmt.Sprintf("%s (%d)", cellText(c.Card), c.In))
	}
	return strings.Join(parts, "; ")
}
