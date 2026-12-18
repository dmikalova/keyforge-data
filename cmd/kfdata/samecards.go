package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/dmikalova/keyforge-data/deckindex"
)

// decksSite is the deck page origin of the report links.
const decksSite = "https://decks.keyforge.cards/d/"

// sameCards writes the report of the decks with the same cards: the exact
// copies, and the decks that are the same if an evil twin counts as its
// normal card. It puts the groups that the deck names do not pair first.
func sameCards(ctx context.Context, log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("same-cards", flag.ContinueOnError)
	index := fs.String(
		"index",
		"gs://mklv-keyforge-data/decks/index",
		"deck index: a bucket prefix or a file",
	)
	out := fs.String("out", "tmp/same-cards.md", "report file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	x, err := openIndex(ctx, *index)
	if err != nil {
		return err
	}
	exact := x.SameCards(deckindex.CardKey)
	normal := x.SameCards(deckindex.NormalCardKey)
	f, err := os.Create(*out)
	if err != nil {
		return err
	}
	writeSameCards(f, x.Header(), exact, normal)
	log.Info("same cards", "out", *out, "exact", len(exact), "with evil twins", len(normal))
	return f.Close()
}

func writeSameCards(w io.Writer, h deckindex.Header, exact, normal []deckindex.SameCardsGroup) {
	_, _ = fmt.Fprintf(w, "# Decks with the same cards\n\n")
	_, _ = fmt.Fprintf(w, "Deck index %s, built %s, %d decks.\n\n",
		h.Version, h.Built.Format("2006-01-02 15:04"), h.Decks)
	_, _ = fmt.Fprintf(w, "A group has the same cards in the same houses. \"Named\" groups are\n"+
		"twins that the deck names already pair (is:twin).\n\n")
	section(w, "Same cards, not named", exact, false)
	section(w, "Same cards if an evil twin is its normal card, not named",
		newGroups(normal, exact), false)
	section(w, "Named twins with the same cards", exact, true)
	_, _ = fmt.Fprintf(w, "## Counts\n\n")
	_, _ = fmt.Fprintf(w, "- Same cards: %d groups, %d named.\n", len(exact), named(exact))
	_, _ = fmt.Fprintf(w, "- Same cards with evil twins as normal cards: %d groups, %d named.\n",
		len(normal), named(normal))
}

// newGroups returns the groups of normal that are not exact copies.
func newGroups(normal, exact []deckindex.SameCardsGroup) []deckindex.SameCardsGroup {
	seen := map[string]bool{}
	for _, g := range exact {
		for _, d := range g.Decks {
			seen[d.ID] = true
		}
	}
	var out []deckindex.SameCardsGroup
	for _, g := range normal {
		for _, d := range g.Decks {
			if !seen[d.ID] {
				out = append(out, g)
				break
			}
		}
	}
	return out
}

func section(w io.Writer, title string, gs []deckindex.SameCardsGroup, isNamed bool) {
	_, _ = fmt.Fprintf(w, "## %s\n\n", title)
	n := 0
	for _, g := range gs {
		if g.Named != isNamed {
			continue
		}
		n++
		for i, d := range g.Decks {
			mark := "  "
			if i == 0 {
				mark = "- "
			}
			_, _ = fmt.Fprintf(w, "%s[%s](%s%s) (%s)\n", mark, d.Name, decksSite, d.ID, d.Set.Code)
		}
	}
	if n == 0 {
		_, _ = fmt.Fprintf(w, "None.\n")
	}
	_, _ = fmt.Fprintln(w)
}

func named(gs []deckindex.SameCardsGroup) int {
	n := 0
	for _, g := range gs {
		if g.Named {
			n++
		}
	}
	return n
}
