package packets

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strings"
)

// Spread is a second way to find the packets of the decks, to check the
// rules and to find the pool cards of a packet (kfdata packets -spread).
// It does not change the packets of the rules.
//
// A pod is the cards of one house of a deck. A packet puts its cards in one
// house, and 2 packets seldom share a house, so most decks have 2 pods with
// a packet and 1 pod without. Spread assigns the packets to pods:
//
//  1. Seeds: the confirmed decks (with the packets that their houses
//     prove), and the pods where a rule model has a score of
//     SpreadOptions.Seed or more.
//  2. Learn: for each packet, the cards that its pods have far more often
//     than the other pods of the same house (z-score SpreadOptions.Z or
//     more). The weight of a card is the log of the count over the
//     expected count.
//  3. Spread: score each free pod of an open deck for each packet (the
//     learned weights and the rule score), and assign the most certain
//     pods first, a batch at a time. Then learn again.
//  4. When no pod has a score of SpreadOptions.Min or more, assign the best
//     pods anyway, until each deck has 2 packets.
//
// Then the enrichment of the final pods proposes pool cards for each
// packet.

// SpreadOptions are the options of Spread.
type SpreadOptions struct {
	// Seed is the least rule score in one pod of a seed pod.
	Seed float64
	// Z is the least z-score of a learned card.
	Z float64
	// Min is the least pod score of a normal assignment.
	Min float64
	// Batch is the share of the open decks in one batch.
	Batch float64
	// Skip reports whether a confirmed deck is not a seed: the decks of a
	// test fold.
	Skip func(id string) bool
}

// DefaultSpread are the options of kfdata packets -spread.
var DefaultSpread = SpreadOptions{Seed: 1.0, Z: 3, Min: 1, Batch: 0.1}

// The constants of the learned weights.
const (
	// spreadRuleWeight turns a rule score into log odds: a rule score of
	// Enough is about e² for the packet.
	spreadRuleWeight = 8.0
	// spreadMinCount is the least count of a learned card in the pods of a
	// packet.
	spreadMinCount = 3
	// spreadMinBatch is the least number of pods in a batch.
	spreadMinBatch = 25
)

// SpreadResult is the result of Spread.
type SpreadResult struct {
	// Pods[d] maps a house of deck d to the packet of its pod.
	Pods []map[string]int
	// Seeded and Forced are the numbers of seed pods and of pods that the
	// last step assigned without a score of Min.
	Seeded, Forced, Rounds int
	// weights[p] are the learned card weights of packet p.
	weights []map[string]float64
}

// Names returns the packet names of deck d, sorted.
func (s *SpreadResult) Names(x *Detection, d int) []string {
	out := make([]string, 0, len(s.Pods[d]))
	for _, p := range s.Pods[d] {
		out = append(out, x.Rules.Packets[p].Name)
	}
	slices.Sort(out)
	return out
}

// spreader is the state of one Spread run.
type spreader struct {
	x      *Detection
	o      SpreadOptions
	titles []map[string]map[string]bool // deck, house, title
	rule   [][]map[string]float64       // deck, packet, house: rule score
	pods   []map[string]int
	// count[h][t] is the number of pods of house h with t, and houses[h]
	// the number of pods of house h.
	count  map[string]map[string]int
	houses map[string]int
}

// Spread assigns the packets to the pods of the decks (see above).
func (x *Detection) Spread(seeds []Seed, o SpreadOptions) *SpreadResult {
	s := &spreader{x: x, o: o, count: map[string]map[string]int{}, houses: map[string]int{}}
	s.prepare()
	res := &SpreadResult{}
	res.Seeded = s.seed(seeds)
	for {
		w := s.learn()
		res.weights = w
		res.Rounds++
		n, forced := s.step(w)
		res.Forced += forced
		if n == 0 {
			break
		}
	}
	res.Pods = s.pods
	return res
}

// prepare reads the pods of each deck and the rule score of each packet in
// each pod.
func (s *spreader) prepare() {
	x := s.x
	s.titles = make([]map[string]map[string]bool, len(x.Decks))
	s.rule = make([][]map[string]float64, len(x.Decks))
	s.pods = make([]map[string]int, len(x.Decks))
	for d, dk := range x.Decks {
		s.titles[d] = houseTitles(dk)
		s.pods[d] = map[string]int{}
		s.rule[d] = make([]map[string]float64, len(x.Models))
		for p := range x.Models {
			s.rule[d][p] = map[string]float64{}
		}
		for _, h := range dk.Houses {
			s.houses[h]++
			if s.count[h] == nil {
				s.count[h] = map[string]int{}
			}
			for t := range s.titles[d][h] {
				s.count[h][t]++
			}
			pod := Deck{ID: dk.ID, Houses: []string{h}}
			for _, c := range dk.Cards {
				if c.House == h || c.Token {
					pod.Cards = append(pod.Cards, c)
				}
			}
			pd := pod.PacketDeck()
			for p, m := range x.Models {
				if sc := m.Score(pd); sc > 0 {
					s.rule[d][p][h] = sc
				}
			}
		}
	}
}

// seed assigns the seed pods and returns their number.
func (s *spreader) seed(seeds []Seed) int {
	x := s.x
	n := 0
	byID := map[string]int{}
	for d, dk := range x.Decks {
		byID[dk.ID] = d
	}
	confirmed := map[int][]int{}
	for _, sd := range impliedSeeds(seeds, x.Decks) {
		d, ok := byID[sd.Deck]
		p := slices.IndexFunc(
			x.Rules.Packets,
			func(r *RulePacket) bool { return r.Name == sd.Packet },
		)
		if !ok || p < 0 || (s.o.Skip != nil && s.o.Skip(sd.Deck)) {
			continue
		}
		confirmed[d] = append(confirmed[d], p)
	}
	for _, d := range slices.Sorted(maps.Keys(confirmed)) {
		for _, p := range confirmed[d] {
			if h := s.bestPod(d, p, nil); h != "" {
				s.pods[d][h] = p
				n++
			}
		}
	}
	type cand struct {
		d, p int
		h    string
		sc   float64
	}
	var cs []cand
	for d := range x.Decks {
		if confirmed[d] != nil {
			continue
		}
		for p := range x.Models {
			for h, sc := range s.rule[d][p] {
				if sc >= s.o.Seed {
					cs = append(cs, cand{d, p, h, sc})
				}
			}
		}
	}
	slices.SortStableFunc(cs, func(a, b cand) int {
		return cmp.Or(cmp.Compare(b.sc, a.sc), cmp.Compare(a.d, b.d), cmp.Compare(a.p, b.p),
			strings.Compare(a.h, b.h))
	})
	for _, c := range cs {
		if s.allowed(c.d, c.p, c.h) {
			s.pods[c.d][c.h] = c.p
			n++
		}
	}
	return n
}

// bestPod returns the free house of deck d with the best score of packet
// p: the rule score, then the learned weights w (nil: none). It returns ""
// if no house is free.
func (s *spreader) bestPod(d, p int, w []map[string]float64) string {
	best, score := "", math.Inf(-1)
	for _, h := range s.x.Decks[d].Houses {
		if _, taken := s.pods[d][h]; taken {
			continue
		}
		sc := s.score(d, p, h, w)
		if sc > score {
			best, score = h, sc
		}
	}
	return best
}

// allowed reports whether packet p can go in pod h of deck d: the deck has
// fewer than 2 packets, the pod is free, and the deck does not have the
// packet yet (Max 2: in fewer than Max pods).
func (s *spreader) allowed(d, p int, h string) bool {
	pods := s.pods[d]
	if len(pods) >= 2 {
		return false
	}
	if _, taken := pods[h]; taken {
		return false
	}
	n := 0
	for _, q := range pods {
		if q == p {
			n++
		}
	}
	return n < max(1, s.x.Models[p].Max)
}

// score returns the score of packet p in pod h of deck d: the learned
// weights of its cards and the rule score.
func (s *spreader) score(d, p int, h string, w []map[string]float64) float64 {
	sc := spreadRuleWeight * s.rule[d][p][h]
	if w != nil {
		for t := range s.titles[d][h] {
			sc += w[p][t]
		}
	}
	return sc
}

// podRef is one pod: a deck and a house.
type podRef struct {
	d int
	h string
}

// learn returns the learned card weights of each packet from the pods
// that have it.
func (s *spreader) learn() []map[string]float64 {
	x := s.x
	pods := make([][]podRef, len(x.Models))
	for d, m := range s.pods {
		for h, p := range m {
			pods[p] = append(pods[p], podRef{d, h})
		}
	}
	out := make([]map[string]float64, len(x.Models))
	for p := range x.Models {
		out[p] = learnPacket(s, pods[p], s.o.Z)
	}
	return out
}

// learnPacket returns the card weights of one packet from its pods.
func learnPacket(s *spreader, pods []podRef, z float64) map[string]float64 {
	w := map[string]float64{}
	if len(pods) < spreadMinCount {
		return w
	}
	inHouse := map[string]int{}
	inCount := map[string]map[string]int{}
	k := map[string]int{}
	for _, pod := range pods {
		d, h := pod.d, pod.h
		inHouse[h]++
		if inCount[h] == nil {
			inCount[h] = map[string]int{}
		}
		for t := range s.titles[d][h] {
			inCount[h][t]++
			k[t]++
		}
	}
	for t, kt := range k {
		if kt < spreadMinCount {
			continue
		}
		e := 0.0
		for h, n := range inHouse {
			if base := s.houses[h] - n; base > 0 {
				e += float64(n) * float64(s.count[h][t]-inCount[h][t]) / float64(base)
			}
		}
		if (float64(kt)-e)/math.Sqrt(e+0.5) >= z {
			w[t] = math.Log((float64(kt) + 0.5) / (e + 0.5))
		}
	}
	return w
}

// step assigns one batch of pods and returns the number of assigned pods
// and how many of them were forced.
func (s *spreader) step(w []map[string]float64) (n, forced int) {
	type cand struct {
		d, p int
		h    string
		sc   float64
	}
	var cs []cand
	open := 0
	for d := range s.x.Decks {
		if len(s.pods[d]) >= 2 {
			continue
		}
		open++
		for _, h := range s.x.Decks[d].Houses {
			for p := range s.x.Models {
				if s.allowed(d, p, h) {
					cs = append(cs, cand{d, p, h, s.score(d, p, h, w)})
				}
			}
		}
	}
	if open == 0 {
		return 0, 0
	}
	slices.SortStableFunc(cs, func(a, b cand) int {
		return cmp.Or(cmp.Compare(b.sc, a.sc), cmp.Compare(a.d, b.d), cmp.Compare(a.p, b.p),
			strings.Compare(a.h, b.h))
	})
	force := len(cs) == 0 || cs[0].sc < s.o.Min
	batch := max(spreadMinBatch, int(s.o.Batch*float64(open)))
	if force {
		batch = open
	}
	done := map[int]bool{}
	for _, c := range cs {
		if n >= batch || (!force && c.sc < s.o.Min) {
			break
		}
		// One pod for each deck in a batch: the second pod of the deck waits
		// for the weights of the next round.
		if done[c.d] || !s.allowed(c.d, c.p, c.h) {
			continue
		}
		s.pods[c.d][c.h] = c.p
		done[c.d] = true
		n++
		if force {
			forced++
		}
	}
	return n, forced
}

// SpreadReport is the comparison of Spread with the rules.
type SpreadReport struct {
	Result *SpreadResult
	// Same is the number of decks with the same packets as the rules.
	Same int
	// Test is the test of the spread packets against the confirmed decks
	// that were not seeds (Folds folds), and Rules the test of the rules
	// against the same decks.
	Test, Rules Score
	Folds       int
	// Proposed are the pool cards of each packet that its pods have far
	// more often than the other pods of the house, and that its rows and the
	// rows of the titular packets do not name: "card (lift x)".
	Proposed map[string][]string
	// Counts are the deck counts of each packet: spread and rules.
	Counts map[string][2]int
}

// spreadTop is the most proposed cards for a packet.
const spreadTop = 10

// CompareSpread runs Spread with all the confirmed decks as seeds, and
// once for each of folds test folds without the confirmed decks of the
// fold, and compares the packets with the rules.
func (x *Detection) CompareSpread(seeds []Seed, o SpreadOptions, folds int) *SpreadReport {
	r := &SpreadReport{Folds: folds, Proposed: map[string][]string{}, Counts: map[string][2]int{}}
	r.Result = x.Spread(seeds, o)
	r.count(x)
	r.test(x, seeds, o)
	r.propose(x)
	return r
}

// count sets Same and Counts.
func (r *SpreadReport) count(x *Detection) {
	for d := range x.Decks {
		a, b := r.Result.Names(x, d), x.Names(d)
		slices.Sort(b)
		if slices.Equal(a, b) {
			r.Same++
		}
		for k, names := range [][]string{a, b} {
			for _, n := range names {
				c := r.Counts[n]
				c[k]++
				r.Counts[n] = c
			}
		}
	}
}

// test sets Test and Rules: one Spread for each fold, without the
// confirmed decks of the fold as seeds.
func (r *SpreadReport) test(x *Detection, seeds []Seed, o SpreadOptions) {
	byID := map[string]int{}
	for d, dk := range x.Decks {
		byID[dk.ID] = d
	}
	names := func(get func(int) []string) func(string) ([]string, bool) {
		return func(id string) ([]string, bool) {
			d, ok := byID[id]
			if !ok {
				return nil, false
			}
			return get(d), true
		}
	}
	known := func(name string) bool { return x.Rules.Packet(name) != nil }
	var ids []string
	for _, sd := range seeds {
		if !slices.Contains(ids, sd.Deck) {
			ids = append(ids, sd.Deck)
		}
	}
	for f := range r.Folds {
		test := map[string]bool{}
		for i, id := range ids {
			test[id] = i%r.Folds == f
		}
		fs := impliedSeeds(slices.DeleteFunc(slices.Clone(seeds), func(s Seed) bool {
			return !test[s.Deck]
		}), x.Decks)
		fo := o
		fo.Skip = func(id string) bool { return test[id] }
		res := x.Spread(seeds, fo)
		add(
			&r.Test,
			Evaluate(fs, names(func(d int) []string { return res.Names(x, d) }), known).Total,
		)
		add(&r.Rules, Evaluate(fs, names(x.Names), known).Total)
	}
}

// propose sets Proposed from the learned weights of the final spread.
func (r *SpreadReport) propose(x *Detection) {
	for p, w := range r.Result.weights {
		rp := x.Rules.Packets[p]
		type card struct {
			t string
			w float64
		}
		var cs []card
		for t, wt := range w {
			if !rp.Has(t) && !x.titularCard(t) && wt >= math.Log(2) {
				cs = append(cs, card{t, wt})
			}
		}
		slices.SortFunc(cs, func(a, b card) int {
			return cmp.Or(cmp.Compare(b.w, a.w), strings.Compare(a.t, b.t))
		})
		for i, c := range cs {
			if i >= spreadTop {
				break
			}
			r.Proposed[rp.Name] = append(
				r.Proposed[rp.Name],
				fmt.Sprintf("%s (lift %.1f)", c.t, math.Exp(c.w)),
			)
		}
	}
}

// titularCard reports whether a titular packet has a row for a card: the
// titular card (Antiquities Dealer, a leader) is in many decks without the
// packet, so it is no pool card of another packet.
func (x *Detection) titularCard(title string) bool {
	return slices.ContainsFunc(x.Rules.Packets, func(p *RulePacket) bool {
		return p.Titular && p.Has(title)
	})
}

func add(a *Score, b Score) {
	a.TP += b.TP
	a.FP += b.FP
	a.FN += b.FN
	a.Unconfirmed += b.Unconfirmed
	a.Unmodelled += b.Unmodelled
}

// Write writes the report.
func (r *SpreadReport) Write(w io.Writer, x *Detection) error {
	var b strings.Builder
	res := r.Result
	fmt.Fprintf(&b, "spread: %d seed pods, %d rounds, %d forced pods\n",
		res.Seeded, res.Rounds, res.Forced)
	fmt.Fprintf(&b, "same packets as the rules: %d of %d decks (%.1f%%)\n",
		r.Same, len(x.Decks), 100*float64(r.Same)/float64(max(1, len(x.Decks))))
	fmt.Fprintf(&b, "test (%d folds, confirmed decks of the fold are not seeds):\n", r.Folds)
	for _, s := range []struct {
		name string
		sc   Score
	}{{"spread", r.Test}, {"rules", r.Rules}} {
		fmt.Fprintf(&b, "  %-6s precision %.3f recall %.3f (found %d, missed %d, extra %d)\n",
			s.name, s.sc.Precision(), s.sc.Recall(), s.sc.TP, s.sc.FN, s.sc.FP)
	}
	b.WriteString("\npacket\tspread decks\trule decks\tproposed pool cards\n")
	for _, p := range x.Rules.Packets {
		c := r.Counts[p.Name]
		fmt.Fprintf(&b, "%s\t%d\t%d\t%s\n", p.Name, c[0], c[1],
			strings.Join(r.Proposed[p.Name], ", "))
	}
	_, err := io.WriteString(w, b.String())
	return err
}
