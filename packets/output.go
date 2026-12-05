package packets

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

// DeckURL returns the Decks of KeyForge link of a deck.
func DeckURL(id string) string { return "https://decksofkeyforge.com/decks/" + id }

// File is the packet data file (sources/packets/packets.json).
type File struct {
	// Decks is the number of Menagerie decks of the analysis.
	Decks   int          `json:"decks"`
	Packets []PacketJSON `json:"packets"`
}

// PacketJSON is one packet of the data file. A deck has the packet if it
// has the anchors, or enough of the core cards (Rate and Base give the
// naive Bayes weights).
type PacketJSON struct {
	Name string `json:"name"`
	// Description is the text of the reference card, or null.
	Description *string `json:"description"`
	// Known is false for a packet that the analysis found without a name.
	Known      bool       `json:"known"`
	Anchors    []CardStat `json:"anchors"`
	Core       []CardStat `json:"core"`
	Optional   []CardStat `json:"optional"`
	Decks      int        `json:"decks"`
	Seeds      int        `json:"seeds"`
	SeedHits   int        `json:"seedHits"`
	Confidence string     `json:"confidence"`
	Examples   []string   `json:"examples"`
}

func round(v float64, digits int) float64 {
	f := math.Pow(10, float64(digits))
	return math.Round(v*f) / f
}

func roundStats(s []CardStat) []CardStat {
	out := make([]CardStat, len(s))
	for i, c := range s {
		c.Rate = round(c.Rate, 3)
		c.Base = round(c.Base, 4)
		c.Lift = round(c.Lift, 1)
		c.Purity = round(c.Purity, 3)
		c.Maverick = round(c.Maverick, 3)
		c.Legacy = round(c.Legacy, 3)
		c.OutOfHouse = round(c.OutOfHouse, 3)
		if c.Q > 0 {
			c.Q = float64(float32(c.Q))
		}
		out[i] = c
	}
	return out
}

func (r *Result) examples(p *Packet, n int) []string {
	// Decks with a token creature come first: their owners can read the
	// packet description on its reference card.
	decks := slices.Clone(p.Decks)
	slices.SortStableFunc(decks, func(a, b int) int {
		return cmp.Compare(tokenRank(r.m.decks[a]), tokenRank(r.m.decks[b]))
	})
	var out []string
	for _, d := range decks {
		if len(out) == n {
			break
		}
		out = append(out, r.m.decks[d].ID)
	}
	if out == nil {
		out = []string{}
	}
	return out
}

// JSON returns the data file.
func (r *Result) JSON() File {
	f := File{Decks: len(r.m.decks)}
	for _, p := range r.Packets {
		pj := PacketJSON{
			Name: p.Name, Known: p.Known,
			Anchors: roundStats(p.Anchors), Core: roundStats(p.Core),
			Optional: roundStats(p.Optional), Decks: len(p.Decks), Seeds: len(p.Seeds),
			SeedHits: p.SeedHits, Confidence: p.Confidence, Examples: r.examples(p, 5),
		}
		if p.Description != "" {
			d := p.Description
			pj.Description = &d
		}
		f.Packets = append(f.Packets, pj)
	}
	return f
}

// WriteJSON writes the data file.
func (r *Result) WriteJSON(w io.Writer) error {
	b, err := json.Marshal(r.JSON(), jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	_, err = w.Write(append(b, '\n'))
	return err
}

// WriteDeckTSV writes one line per deck: the deck ID, the best two packets
// with their scores, the number of confident packets, and the other packets
// with a posterior of 0.5 or more. A score is the log odds of the packet:
// 0 is a posterior of 0.5, and 4.6 is 0.99.
func (r *Result) WriteDeckTSV(w io.Writer) error {
	if _, err := fmt.Fprintln(
		w,
		"deck_id\tpacket1\tscore1\tpacket2\tscore2\tconfident\tmore",
	); err != nil {
		return err
	}
	for d, dk := range r.m.decks {
		assigned := r.Assigned(d)
		cols := []string{dk.ID}
		for k := range 2 {
			if k < len(assigned) {
				i := assigned[k]
				cols = append(cols, r.Packets[i].Name, fmt.Sprintf("%.1f", r.Post[d][i]))
			} else {
				cols = append(cols, "", "")
			}
		}
		cols = append(cols, strconv.Itoa(len(r.Found(d, r.opts.Confident))))
		var more []string
		for _, i := range r.Found(d, 0.5) {
			if slices.Contains(assigned, i) {
				continue
			}
			more = append(more, fmt.Sprintf("%s=%.1f", r.Packets[i].Name, r.Post[d][i]))
		}
		cols = append(cols, strings.Join(more, "; "))
		if _, err := fmt.Fprintln(w, strings.Join(cols, "\t")); err != nil {
			return err
		}
	}
	return nil
}

// Counts returns the number of decks by number of packets with a posterior
// of at least minPost.
func (r *Result) Counts(minPost float64) map[int]int {
	out := map[int]int{}
	for d := range r.m.decks {
		out[len(r.Found(d, minPost))]++
	}
	return out
}

// WriteReport writes the review report for people.
func (r *Result) WriteReport(w io.Writer) error {
	var b strings.Builder
	fmt.Fprintf(
		&b,
		"decks %d, cards %d, packets %d\n",
		len(r.m.decks),
		len(r.m.names),
		len(r.Packets),
	)
	h := r.Holdout
	fmt.Fprintf(&b, "held-out: TP %d FP %d FN %d unmodelled %d precision %.3f recall %.3f\n",
		h.TP, h.FP, h.FN, h.Unmodelled, h.Precision(), h.Recall())
	for _, row := range r.HoldoutRows {
		fmt.Fprintf(&b, "  %s\n", row)
	}
	for _, t := range []float64{0.5, r.opts.Confident} {
		c := r.Counts(t)
		keys := make([]int, 0, len(c))
		for k := range c {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		fmt.Fprintf(&b, "packets per deck (posterior >= %g):", t)
		for _, k := range keys {
			fmt.Fprintf(&b, " %d:%d", k, c[k])
		}
		fmt.Fprintln(&b)
	}
	assigned, third := map[int]int{}, 0
	for d := range r.m.decks {
		assigned[len(r.Assigned(d))]++
		if len(r.Found(d, r.opts.Confident)) >= 3 {
			third++
		}
	}
	fmt.Fprintf(&b, "assigned packets per deck: 0:%d 1:%d 2:%d; decks with 3+ confident: %d\n",
		assigned[0], assigned[1], assigned[2], third)
	for _, p := range r.Packets {
		fmt.Fprintf(&b, "\n== %s [%s] decks %d seeds %d/%d blocks %d iter %d", p.Name, p.Confidence,
			len(p.Decks), p.SeedHits, len(p.Seeds), p.Blocks, p.Iterations)
		if len(p.Missing) > 0 {
			fmt.Fprintf(&b, " missing %v", p.Missing)
		}
		fmt.Fprintln(&b)
		if p.Description != "" {
			fmt.Fprintf(&b, "   desc: %s\n", p.Description)
		}
		if len(p.Start) > 0 {
			fmt.Fprintf(&b, "   start: %s\n", r.cardNames(p.Start))
		}
		for _, g := range []struct {
			label string
			s     []CardStat
		}{{"anchor", p.Anchors}, {"core", p.Core}, {"optional", p.Optional}} {
			for _, s := range g.s {
				fmt.Fprintf(
					&b,
					"   %-8s %-34s in %4d rate %.2f base %.4f lift %6.1f pur %.2f q %.1e mav %.2f leg %.2f ooh %.2f\n",
					g.label,
					s.Card,
					s.In,
					s.Rate,
					s.Base,
					s.Lift,
					s.Purity,
					s.Q,
					s.Maverick,
					s.Legacy,
					s.OutOfHouse,
				)
			}
		}
		if len(p.Guess) > 0 {
			fmt.Fprintf(&b, "   guess: %s\n", strings.Join(p.Guess, " | "))
		}
		fmt.Fprintf(&b, "   examples: %s\n", strings.Join(r.examples(p, 3), " "))
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func (r *Result) cardNames(cs []int) string {
	var out []string
	for _, c := range cs {
		out = append(out, r.m.names[c])
	}
	return strings.Join(out, " + ")
}

// tokenRank is 0 for a deck with a token creature and 1 for a deck without.
func tokenRank(d Deck) int {
	if d.TokenCreature() != "" {
		return 0
	}
	return 1
}
