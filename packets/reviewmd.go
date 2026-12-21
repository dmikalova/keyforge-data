package packets

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

// DecklistURL returns the deck list image of a deck on decks.keyforge.cards,
// with a cache key v (letters and digits). The site redirects any v other than the current image
// version to the current image, so a new key gives the newest image. The
// GitHub image proxy keeps an image by its URL, so a new key makes it get the
// image again.
func DecklistURL(id, key string) string {
	return SiteDeckURL(id) + "/decklist.jpg?v=" + key
}

// keyMark is the place of the cache key in a review page before writeKeyed.
// A deck name has no NUL character.
const keyMark = "\x00key\x00"

// writeKeyed writes a review page with the cache key of its deck list
// images: a short hash of the page. The key changes when the page changes.
func writeKeyed(w io.Writer, page string) error {
	sum := sha256.Sum256([]byte(page))
	key := hex.EncodeToString(sum[:])[:10]
	_, err := io.WriteString(w, strings.ReplaceAll(page, keyMark, key))
	return err
}

// WriteReviewMarkdown writes the decks with n packet candidates as a Markdown page
// for a person to check: each deck has a heading with a link to its deck
// page, its houses, its packets and possible packets, and its deck list
// image. A Markdown preview shows the images. The decks are in the order of
// their names.
func (x *Detection) WriteReviewMarkdown(w io.Writer, n int) error {
	var decks []int
	for d := range x.Decks {
		if len(x.candidates(d)) == n {
			decks = append(decks, d)
		}
	}
	slices.SortFunc(
		decks,
		func(a, b int) int { return strings.Compare(x.Decks[a].Name, x.Decks[b].Name) },
	)
	var b strings.Builder
	if _, err := fmt.Fprintf(
		&b,
		"# Decks with %d packet candidates\n\n%d decks.\n",
		n,
		len(decks),
	); err != nil {
		return err
	}
	for _, d := range decks {
		if err := x.writeDeckMarkdown(&b, d, nil); err != nil {
			return err
		}
	}
	return writeKeyed(w, b.String())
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
	var b strings.Builder
	if _, err := fmt.Fprintf(
		&b,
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
		if err := x.writeDeckMarkdown(&b, d, lines); err != nil {
			return err
		}
	}
	return writeKeyed(w, b.String())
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
	fmt.Fprintf(&b, "- **Candidates:** %s\n", x.packetList(d, x.candidates(d)))
	fmt.Fprintf(&b, "- **Packets:** %s\n", x.packetList(d, x.Assigned[d]))
	possible := x.scoreList(d, x.possible(d), "; ")
	if possible == "" {
		possible = "none"
	}
	fmt.Fprintf(&b, "- **Possible:** %s\n", possible)
	fmt.Fprintf(&b, "\n[![%s](%s)](%s)\n", name, DecklistURL(dk.ID, keyMark), url)
	_, err := io.WriteString(w, b.String())
	return err
}

// mdText makes a deck name safe in the text of a Markdown link.
func mdText(s string) string {
	return strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`, "\n", " ").Replace(s)
}

// packetList is a packet line of a deck on a review page: each packet of
// idx with its score, "required" for a packet with a Sure card in the deck,
// "dropped" for a candidate that the deck does not get (the 2 strongest
// win), and "guess" for a packet that is not a candidate (the last step).
func (x *Detection) packetList(d int, idx []int) string {
	pd := x.Decks[d].PacketDeck()
	parts := make([]string, 0, len(idx))
	for _, i := range idx {
		marks := []string{fmt.Sprintf("%.2f", x.Scores[d][i])}
		if x.Models[i].Sure(pd) {
			marks = append(marks, "**required**")
		}
		if !slices.Contains(x.Assigned[d], i) {
			marks = append(marks, "**dropped**")
		}
		if !slices.Contains(x.candidates(d), i) {
			marks = append(marks, "**guess**")
		}
		parts = append(
			parts,
			fmt.Sprintf("%s (%s)", x.Rules.Packets[i].Name, strings.Join(marks, ", ")),
		)
	}
	return strings.Join(parts, "; ")
}
