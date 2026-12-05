package packets

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

// The statistics only suggest changes to the rules. A person reads the
// suggestions and edits the rule files. Nothing here changes the packets
// of a deck.

// suggestMin is the least number of packet decks of a suggested card.
const suggestMin = 3

// suggestTop is the most suggested cards of one packet.
const suggestTop = 15

// WriteSuggestions writes the suggestion report. res is the statistical
// analysis of the same decks (Analyze). The report has 3 parts:
//  1. For each packet: the cards that its decks (the decks of the rules
//     and the confirmed decks) have far more often than the other decks,
//     and that its rows do not name.
//  2. The decks that the rules do not explain: the cards outside the
//     Menagerie pool (legacy copies) that no packet of the deck names, and
//     the decks without a packet.
//  3. The candidate unknown packets of the analysis, and the packets of
//     the analysis that the rules do not have.
func (x *Detection) WriteSuggestions(w io.Writer, res *Result, seeds []Seed) error {
	var b strings.Builder
	x.suggestCards(&b, res, seeds)
	x.suggestUnexplained(&b)
	x.suggestUnknown(&b, res)
	_, err := io.WriteString(w, b.String())
	return err
}

func (x *Detection) suggestCards(b *strings.Builder, res *Result, seeds []Seed) {
	m := res.m
	byID := m.byID()
	o := res.opts
	fmt.Fprintln(b, "# 1. Cards to check: enriched in the packet decks, not in the rules")
	fmt.Fprintln(b, "#    in = packet decks with the card, lift = rate over all decks,")
	fmt.Fprintln(b, "#    purity = share of the decks with the card that have the packet.")
	for i, p := range x.Rules.Packets {
		set := x.DecksOf(i)
		for _, s := range seeds {
			if d, ok := byID[s.Deck]; ok && s.Packet == p.Name && !slices.Contains(set, d) {
				set = append(set, d)
			}
		}
		if len(set) == 0 {
			continue
		}
		var lines []string
		for _, s := range m.enrich(set) {
			if len(lines) == suggestTop {
				break
			}
			title, token := strings.CutSuffix(s.Card, tokenSuffix)
			if s.Q > o.CoreQ || s.Lift < o.MinLift || s.Rate < o.CoreRate || s.In < suggestMin ||
				strings.HasPrefix(s.Card, traitPrefix) || p.Has(title) || x.inTrait(p, title) {
				continue
			}
			src := string(x.Rules.Sources[title].Source)
			if token {
				src = "token"
			}
			lines = append(
				lines,
				fmt.Sprintf("  %-34s in %4d/%-4d rate %.2f lift %6.1f purity %.2f legacy %.2f %s",
					title, s.In, len(set), s.Rate, s.Lift, s.Purity, s.Legacy, src),
			)
		}
		if len(lines) == 0 {
			continue
		}
		fmt.Fprintf(b, "\n## %s (%d decks)\n%s\n", p.Name, len(set), strings.Join(lines, "\n"))
	}
}

// tokenSuffix is the end of the feature name of a token creature
// (Copy.Feature).
const tokenSuffix = " (token)"

// inTrait reports whether a card has the trait of a trait row of p.
func (x *Detection) inTrait(p *RulePacket, title string) bool {
	for _, row := range p.Rows {
		if row.Role == RoleTrait && slices.Contains(x.traits[title], row.Card) {
			return true
		}
	}
	return false
}

// unexplained is one legacy card that no packet of a deck names.
type unexplained struct {
	// decks is the number of decks, none the number of them without a
	// packet, and ids the first deck IDs.
	decks, none int
	ids         []string
}

// unexplainedCards returns the legacy cards that no packet of a deck
// names, by title.
func (x *Detection) unexplainedCards() map[string]*unexplained {
	cards := map[string]*unexplained{}
	for d, dk := range x.Decks {
		seen := map[string]bool{}
		for _, c := range dk.Cards {
			if !c.Legacy || seen[c.Title] || x.named(d, c.Title) {
				continue
			}
			seen[c.Title] = true
			a := cards[c.Title]
			if a == nil {
				a = &unexplained{}
				cards[c.Title] = a
			}
			a.decks++
			if len(a.ids) < 3 {
				a.ids = append(a.ids, dk.ID)
			}
			if len(x.Assigned[d]) == 0 {
				a.none++
			}
		}
	}
	return cards
}

func (x *Detection) suggestUnexplained(b *strings.Builder) {
	cards := x.unexplainedCards()
	fmt.Fprintln(b, "\n# 2. Decks that the rules do not explain")
	fmt.Fprintln(
		b,
		"#    Legacy cards (outside the Menagerie pool) that no packet of the deck names.",
	)
	fmt.Fprintln(
		b,
		"#    decks = decks with the card unexplained; none = of them, decks with no packet.",
	)
	titles := slices.Collect(maps.Keys(cards))
	slices.SortFunc(titles, func(a, b string) int {
		if c := cmp.Compare(cards[b].decks, cards[a].decks); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	for _, t := range titles {
		a := cards[t]
		if a.decks < suggestMin {
			continue
		}
		var links []string
		for _, id := range a.ids {
			links = append(links, SiteDeckURL(id))
		}
		fmt.Fprintf(
			b,
			"  %-34s decks %4d none %4d  %s\n",
			t,
			a.decks,
			a.none,
			strings.Join(links, " "),
		)
	}
	var empty []int
	for d := range x.Decks {
		if len(x.Assigned[d]) == 0 {
			empty = append(empty, d)
		}
	}
	fmt.Fprintf(b, "\n## Decks with no packet: %d\n", len(empty))
	for _, d := range empty {
		var leg []string
		for _, c := range x.Decks[d].Cards {
			if c.Legacy && !slices.Contains(leg, c.Title) {
				leg = append(leg, c.Title)
			}
		}
		fmt.Fprintf(b, "  %s  possible: %s  legacy: %s\n", SiteDeckURL(x.Decks[d].ID),
			x.scoreList(d, x.possible(d), ", "), strings.Join(leg, ", "))
	}
}

// named reports whether a packet of deck d has a row for a card.
func (x *Detection) named(d int, title string) bool {
	for _, i := range x.Assigned[d] {
		if x.Rules.Packets[i].Has(title) {
			return true
		}
	}
	return false
}

func (x *Detection) suggestUnknown(b *strings.Builder, res *Result) {
	fmt.Fprintln(
		b,
		"\n# 3. Candidate packets of the statistical analysis that the rules do not have",
	)
	for _, p := range res.Packets {
		if x.Rules.Packet(p.Name) != nil {
			continue
		}
		var cards []string
		for _, g := range [][]CardStat{p.Anchors, p.Core, p.Optional} {
			for _, s := range g {
				cards = append(cards, fmt.Sprintf("%s (%d)", s.Card, s.In))
			}
		}
		fmt.Fprintf(b, "\n## %s [%s] %d decks\n  cards: %s\n  examples:", p.Name, p.Confidence,
			len(p.Decks), strings.Join(cards, "; "))
		for _, id := range res.examples(p, 3) {
			fmt.Fprintf(b, " %s", SiteDeckURL(id))
		}
		fmt.Fprintln(b)
	}
}
