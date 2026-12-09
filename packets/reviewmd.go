package packets

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

// DecklistURL returns the deck list image of a deck on decks.keyforge.cards.
func DecklistURL(id string) string { return SiteDeckURL(id) + "/decklist.jpg" }

// WriteReviewMarkdown writes the decks with n packets as a Markdown page
// for a person to check: each deck has a heading with a link to its deck
// page, its houses, its packets and possible packets, and its deck list
// image. A Markdown preview shows the images. The decks are in the order of
// their names.
func (x *Detection) WriteReviewMarkdown(w io.Writer, n int) error {
	var decks []int
	for d := range x.Decks {
		if len(x.Assigned[d]) == n {
			decks = append(decks, d)
		}
	}
	slices.SortFunc(
		decks,
		func(a, b int) int { return strings.Compare(x.Decks[a].Name, x.Decks[b].Name) },
	)
	if _, err := fmt.Fprintf(
		w,
		"# Decks with %d packets\n\n%d decks.\n",
		n,
		len(decks),
	); err != nil {
		return err
	}
	for _, d := range decks {
		if err := x.writeDeckMarkdown(w, d, nil); err != nil {
			return err
		}
	}
	return nil
}

// WriteTestMarkdown writes the confirmed decks where the packets differ
// from the confirmed packets, as a Markdown page like WriteReviewMarkdown.
// Each deck also has its confirmed packets, the missed packets and the
// extra packets.
func (x *Detection) WriteTestMarkdown(w io.Writer, e Eval, seeds []Seed) error {
	confirmed := map[string][]string{}
	for _, s := range seeds {
		if !slices.Contains(confirmed[s.Deck], s.Packet) {
			confirmed[s.Deck] = append(confirmed[s.Deck], s.Packet)
		}
	}
	missed, extra := map[string][]string{}, map[string][]string{}
	for _, name := range slices.Sorted(maps.Keys(e.Packets)) {
		pe := e.Packets[name]
		for _, id := range pe.Missed {
			missed[id] = append(missed[id], name)
		}
		for _, id := range pe.Extra {
			extra[id] = append(extra[id], name)
		}
	}
	var decks []int
	for d, dk := range x.Decks {
		if len(missed[dk.ID]) > 0 || len(extra[dk.ID]) > 0 {
			decks = append(decks, d)
		}
	}
	slices.SortFunc(
		decks,
		func(a, b int) int { return strings.Compare(x.Decks[a].Name, x.Decks[b].Name) },
	)
	if _, err := fmt.Fprintf(
		w,
		"# Confirmed decks with other packets\n\n%d decks.\n",
		len(decks),
	); err != nil {
		return err
	}
	for _, d := range decks {
		id := x.Decks[d].ID
		lines := []string{
			"- **Confirmed:** " + strings.Join(confirmed[id], "; "),
			"- **Missed:** " + strings.Join(missed[id], "; "),
			"- **Extra:** " + strings.Join(extra[id], "; "),
		}
		if err := x.writeDeckMarkdown(w, d, lines); err != nil {
			return err
		}
	}
	return nil
}

// writeDeckMarkdown writes one deck of a review page: the heading, the
// lines before the packet lines, the packets and the deck list image.
func (x *Detection) writeDeckMarkdown(w io.Writer, d int, lines []string) error {
	dk := x.Decks[d]
	url := SiteDeckURL(dk.ID)
	name := mdText(dk.Name)
	var b strings.Builder
	fmt.Fprintf(&b, "\n## [%s](%s)\n\n", name, url)
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	fmt.Fprintf(&b, "- **Houses:** %s\n", strings.Join(dk.Houses, ", "))
	fmt.Fprintf(&b, "- **Packets:** %s\n", x.scoreList(d, x.Assigned[d], "; "))
	possible := x.scoreList(d, x.possible(d), "; ")
	if possible == "" {
		possible = "none"
	}
	fmt.Fprintf(&b, "- **Possible:** %s\n", possible)
	fmt.Fprintf(&b, "\n[![%s](%s)](%s)\n", name, DecklistURL(dk.ID), url)
	_, err := io.WriteString(w, b.String())
	return err
}

// mdText makes a deck name safe in the text of a Markdown link.
func mdText(s string) string {
	return strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`, "\n", " ").Replace(s)
}
