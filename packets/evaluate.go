package packets

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// Eval is the test of the packets of the decks against the confirmed
// decks. The confirmed decks are a test set only: the rules do not read
// them.
type Eval struct {
	Total Score
	// Packets are the results by packet name.
	Packets map[string]*PacketEval
}

// PacketEval is the test result of one packet.
type PacketEval struct {
	// Confirmed is the number of confirmed decks of the packet.
	Confirmed int
	// Found is the number of confirmed decks of the packet that get it.
	Found int
	// Missed are the confirmed decks of the packet that do not get it.
	Missed []string
	// Extra are the confirmed decks that get the packet, but that a person
	// confirmed with other packets.
	Extra []string
	// Unmodelled is true for a confirmed packet that the rules do not know.
	Unmodelled bool
}

// Evaluate tests packets against the confirmed decks. packets returns the
// packet names of a deck ID, and ok false for a deck that the data does
// not have. known reports whether the rules know a packet.
func Evaluate(
	seeds []Seed,
	packets func(id string) ([]string, bool),
	known func(string) bool,
) Eval {
	e := Eval{Packets: map[string]*PacketEval{}}
	get := func(name string) *PacketEval {
		if e.Packets[name] == nil {
			e.Packets[name] = &PacketEval{}
		}
		return e.Packets[name]
	}
	labels := map[string][]string{}
	var ids []string
	for _, s := range seeds {
		if _, ok := labels[s.Deck]; !ok {
			ids = append(ids, s.Deck)
		}
		if !slices.Contains(labels[s.Deck], s.Packet) {
			labels[s.Deck] = append(labels[s.Deck], s.Packet)
		}
	}
	for _, id := range ids {
		found, ok := packets(id)
		if !ok {
			continue
		}
		for _, name := range labels[id] {
			pe := get(name)
			pe.Confirmed++
			switch {
			case !known(name):
				pe.Unmodelled = true
				e.Total.Unmodelled++
			case slices.Contains(found, name):
				pe.Found++
				e.Total.TP++
			default:
				pe.Missed = append(pe.Missed, id)
				e.Total.FN++
			}
		}
		for _, name := range found {
			if !slices.Contains(labels[id], name) {
				get(name).Extra = append(get(name).Extra, id)
				e.Total.FP++
			}
		}
	}
	return e
}

// Evaluate tests the packets of the rules against the confirmed decks.
func (x *Detection) Evaluate(seeds []Seed) Eval {
	byID := map[string]int{}
	for d, dk := range x.Decks {
		byID[dk.ID] = d
	}
	return Evaluate(seeds, func(id string) ([]string, bool) {
		d, ok := byID[id]
		if !ok {
			return nil, false
		}
		return x.Names(d), true
	}, func(name string) bool {
		p := x.Rules.Packet(name)
		return p != nil && confidence(p) != "none"
	})
}

// Write writes the test result: the totals, then one line for each packet
// with a miss or an extra deck, with the deck links.
func (e Eval) Write(w io.Writer) error {
	var b strings.Builder
	t := e.Total
	fmt.Fprintf(&b, "confirmed labels: found %d, missed %d, extra %d, unmodelled %d\n",
		t.TP, t.FN, t.FP, t.Unmodelled)
	fmt.Fprintf(&b, "precision %.3f recall %.3f\n\n", t.Precision(), t.Recall())
	names := make([]string, 0, len(e.Packets))
	for n := range e.Packets {
		names = append(names, n)
	}
	slices.Sort(names)
	fmt.Fprintln(&b, "packet\tconfirmed\tfound\tmissed\textra")
	for _, n := range names {
		p := e.Packets[n]
		fmt.Fprintf(&b, "%s\t%d\t%d\t%d\t%d", n, p.Confirmed, p.Found, len(p.Missed), len(p.Extra))
		if p.Unmodelled {
			b.WriteString("\tno rules")
		}
		fmt.Fprintln(&b)
		for _, id := range p.Missed {
			fmt.Fprintf(&b, "  missed %s\n", SiteDeckURL(id))
		}
		for _, id := range p.Extra {
			fmt.Fprintf(&b, "  extra  %s\n", SiteDeckURL(id))
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// Score counts the found, missed and extra labels of the confirmed decks.
type Score struct {
	TP, FP, FN int
	// Unmodelled counts the labels of packets that the rules do not know.
	Unmodelled int
}

// Recall is TP / (TP + FN).
func (s Score) Recall() float64 { return ratio(s.TP, s.TP+s.FN) }

// Precision is TP / (TP + FP).
func (s Score) Precision() float64 { return ratio(s.TP, s.TP+s.FP) }

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}
