package packets

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

// Options are the thresholds of the analysis.
type Options struct {
	// MinSupport is the least number of decks of a card pair for a link.
	MinSupport int
	// MinLift is the least lift of a link and of a core card.
	MinLift float64
	// CoreQ is the greatest BH q-value of a core card.
	CoreQ float64
	// CoreRate is the least rate of a core card in the packet decks.
	CoreRate float64
	// AnchorRate is the least rate of an anchor card in the packet decks.
	AnchorRate float64
	// Confident is the least posterior probability of a confident packet.
	Confident float64
	// MaxIter is the most iterations of the classification.
	MaxIter int
	// BlockLift is the least lift of a strong link between two cards.
	BlockLift float64
	// Exclude are the cards that the thematic check takes out of a packet,
	// by packet name: the ignore rows of the rules (Rules.Ignored).
	Exclude map[string][]string
	// Holdout makes the held-out run leave out 1 in Holdout of the confirmed
	// decks (heldOut). 0 turns the held-out run off.
	Holdout int
	// ListMins are the numbers of list cards that make a list feature
	// (listFeature), smallest first: a deck with 2 list cards has the
	// features "1+" and "2+". Empty turns the list features off.
	ListMins []int
	// Titular are the names of the titular packets (card.Packet.Titular,
	// Rules.Titular). A deck with 2 other packets does not get one.
	Titular map[string]bool
}

// DefaultOptions returns the options of the research run.
func DefaultOptions() Options {
	return Options{
		MinSupport: 5,
		MinLift:    5,
		CoreQ:      1e-3,
		CoreRate:   0.03,
		AnchorRate: 0.9,
		Confident:  0.99,
		MaxIter:    12,
		BlockLift:  10,
		Holdout:    5,
		ListMins:   []int{1, 2},
	}
}

// matrix is the card presence data of the decks.
type matrix struct {
	decks []Deck
	names []string
	idx   map[string]int
	// sets are the sorted card indexes of each deck.
	sets [][]int
	has  []map[int]bool
	cnt  []int
	co   []int32
	// rules[a][b] is true if a deck rule puts b in every deck with a.
	rules map[int]map[int]bool
	// legacy marks the card features of the cards outside the Menagerie
	// pool: the cards that the decks have as legacy copies.
	legacy map[int]bool
	// stride is the number of features of the deck cards. The list
	// features (listFeature) come after them and have no pair counts.
	stride int
}

func newMatrix(decks []Deck, rules map[string][]string) *matrix {
	m := &matrix{decks: decks, idx: map[string]int{}, legacy: map[int]bool{}}
	for _, d := range decks {
		seen := map[int]bool{}
		for _, f := range d.Features() {
			i := m.id(f)
			seen[i] = true
		}
		m.markLegacy(d)
		s := make([]int, 0, len(seen))
		for i := range seen {
			s = append(s, i)
		}
		slices.Sort(s)
		m.sets = append(m.sets, s)
		m.has = append(m.has, seen)
	}
	n := len(m.names)
	m.stride = n
	m.cnt = make([]int, n)
	m.co = make([]int32, n*n)
	for _, s := range m.sets {
		for _, a := range s {
			m.cnt[a]++
			for _, b := range s {
				if a != b {
					m.co[a*n+b]++
				}
			}
		}
	}
	m.rules = map[int]map[int]bool{}
	for a, bs := range rules {
		ia, ok := m.idx[a]
		if !ok {
			continue
		}
		for _, b := range bs {
			if ib, ok := m.idx[b]; ok {
				if m.rules[ia] == nil {
					m.rules[ia] = map[int]bool{}
				}
				m.rules[ia][ib] = true
			}
		}
	}
	return m
}

// markLegacy marks the card features of the legacy copies of a deck.
func (m *matrix) markLegacy(d Deck) {
	for _, c := range d.Cards {
		if c.Legacy && !c.Token {
			m.legacy[m.idx[c.Feature()]] = true
		}
	}
}

func (m *matrix) id(name string) int {
	if i, ok := m.idx[name]; ok {
		return i
	}
	m.idx[name] = len(m.names)
	m.names = append(m.names, name)
	return len(m.names) - 1
}

// pair returns the number of decks with both features. A list feature has
// no pair counts: pair returns 0.
func (m *matrix) pair(a, b int) int {
	if a >= m.stride || b >= m.stride {
		return 0
	}
	return int(m.co[a*m.stride+b])
}

// CardStat is the enrichment of one card in the decks of one packet.
type CardStat struct {
	Card string `json:"card"`
	// In is the number of packet decks with the card, of Decks.
	In int `json:"in"`
	// Rate is In / the packet decks.
	Rate float64 `json:"rate"`
	// Base is the rate of the card in all Menagerie decks.
	Base float64 `json:"base"`
	Lift float64 `json:"lift"`
	// Q is the Benjamini-Hochberg q-value of the Fisher exact test.
	Q float64 `json:"q"`
	// Purity is the share of the decks with the card that have the packet.
	Purity float64 `json:"purity"`
	// Maverick, Legacy, and OutOfHouse are the shares of the copies in the
	// packet decks that are mavericks, legacies, or in a house that is not
	// the card's own house.
	Maverick   float64 `json:"maverick"`
	Legacy     float64 `json:"legacy"`
	OutOfHouse float64 `json:"outOfHouse"`
	idx        int
}

// enrich returns the cards that the decks in set have more often than all
// decks, by q-value.
func (m *matrix) enrich(set []int) []CardStat {
	n := len(set)
	if n == 0 {
		return nil
	}
	k := make([]int, len(m.names))
	for _, d := range set {
		for _, c := range m.sets[d] {
			k[c]++
		}
	}
	var stats []CardStat
	var ps []float64
	for c, kc := range k {
		if kc == 0 {
			continue
		}
		ps = append(ps, HyperUpper(kc, n, m.cnt[c], len(m.decks)))
		stats = append(stats, CardStat{
			Card: m.names[c], In: kc, idx: c,
			Rate:   float64(kc) / float64(n),
			Base:   float64(m.cnt[c]) / float64(len(m.decks)),
			Lift:   Lift(kc, n, m.cnt[c], len(m.decks)),
			Purity: float64(kc) / float64(m.cnt[c]),
		})
	}
	q := BH(ps, m.stride)
	for i := range stats {
		stats[i].Q = q[i]
	}
	slices.SortFunc(stats, func(a, b CardStat) int {
		if c := cmp.Compare(a.Q, b.Q); c != 0 {
			return c
		}
		return cmp.Compare(b.Lift, a.Lift)
	})
	m.copyShares(set, stats)
	return stats
}

func (m *matrix) copyShares(set []int, stats []CardStat) {
	pos := map[int]int{}
	for i, s := range stats {
		pos[s.idx] = i
	}
	tot := make([]int, len(stats))
	mav := make([]int, len(stats))
	leg := make([]int, len(stats))
	out := make([]int, len(stats))
	for _, d := range set {
		for _, c := range m.decks[d].Cards {
			i, ok := pos[m.idx[c.Feature()]]
			if !ok {
				continue
			}
			tot[i]++
			if c.Maverick {
				mav[i]++
			}
			if c.Legacy {
				leg[i]++
			}
			if c.CardHouse != "" && c.House != "" && c.CardHouse != c.House {
				out[i]++
			}
		}
	}
	for i := range stats {
		if tot[i] == 0 {
			continue
		}
		t := float64(tot[i])
		stats[i].Maverick = float64(mav[i]) / t
		stats[i].Legacy = float64(leg[i]) / t
		stats[i].OutOfHouse = float64(out[i]) / t
	}
}

// model is the naive Bayes model of one packet.
type model struct {
	cards []int
	q, p  []float64
	prior float64
}

// newModel fits the model of a packet on its decks, with the core cards as
// the features.
func (m *matrix) newModel(set []int, core []int) model {
	in := map[int]bool{}
	for _, d := range set {
		in[d] = true
	}
	n := len(set)
	rest := len(m.decks) - n
	md := model{cards: core}
	for _, c := range core {
		k := 0
		for _, d := range set {
			if m.has[d][c] {
				k++
			}
		}
		// Laplace smoothing keeps the rates away from 0 and 1.
		md.q = append(md.q, (float64(k)+0.5)/(float64(n)+1))
		md.p = append(md.p, (float64(m.cnt[c]-k)+0.5)/(float64(rest)+1))
	}
	md.prior = math.Log((float64(n) + 0.5) / (float64(rest) + 0.5))
	return md
}

// logOdds returns the log odds that deck d has the packet.
func (md model) logOdds(m *matrix, d int) float64 {
	s := md.prior
	for i, c := range md.cards {
		s += LogRatio(m.has[d][c], md.q[i], md.p[i])
	}
	return s
}

// Prob converts log odds to a probability.
func Prob(x float64) float64 { return 1 / (1 + math.Exp(-x)) }

// logit converts a probability to log odds.
func logit(p float64) float64 { return math.Log(p / (1 - p)) }

// classify computes the posterior of every packet in every deck, and the
// confidence of each packet.
func (r *Result) classify() {
	m := r.m
	r.Post = make([][]float64, len(m.decks))
	for d := range m.decks {
		r.Post[d] = make([]float64, len(r.Packets))
		for i, p := range r.Packets {
			r.Post[d][i] = r.post(p, d)
		}
	}
	for i, p := range r.Packets {
		p.SeedHits = 0
		for _, d := range p.Seeds {
			if r.Post[d][i] >= 0 {
				p.SeedHits++
			}
		}
		if p.Confidence == "" {
			p.Confidence = r.confidence(p)
		}
	}
}

func (r *Result) confidence(p *Packet) string {
	hit := ratio(p.SeedHits, len(p.Seeds))
	switch {
	case len(p.model.cards) == 0:
		return "none"
	case len(p.named) == 0 && len(p.Start) > 1 && !r.linkedStart(p):
		// A pool of single cards without links, for example the leaders,
		// looks the same as cards that come without a packet.
		return "low"
	case len(p.Start) > 0 && len(p.Anchors) > 0 && len(p.Decks) >= 20 && hit >= 0.8:
		return "high"
	case len(p.Anchors)+len(p.Core) > 0 && len(p.Decks) >= 10 && hit >= 0.5:
		return "medium"
	}
	return "low"
}

// Assigned returns the packets of deck d: the best two with a posterior of
// 0.5 or more. A deck has two packets. If the deck has 2 confident packets
// that are not titular, it does not get a titular packet.
func (r *Result) Assigned(d int) []int {
	f := r.Found(d, 0.5)
	plain := 0
	for _, i := range r.Found(d, r.opts.Confident) {
		if !r.opts.Titular[r.Packets[i].Name] {
			plain++
		}
	}
	if plain >= 2 {
		f = slices.DeleteFunc(f, func(i int) bool { return r.opts.Titular[r.Packets[i].Name] })
	}
	return f[:min(2, len(f))]
}

// Found returns the packets of deck d with a posterior of at least min,
// best first.
func (r *Result) Found(d int, minPost float64) []int {
	var out []int
	for i, v := range r.Post[d] {
		if v >= logit(minPost) {
			out = append(out, i)
		}
	}
	slices.SortFunc(out, func(a, b int) int { return cmp.Compare(r.Post[d][b], r.Post[d][a]) })
	return out
}

// score checks the labels of the held-out seeds against the run.
func (r *Result) score(test []Seed) (Score, []string) {
	var s Score
	byID := map[string]int{}
	for d, dk := range r.m.decks {
		byID[dk.ID] = d
	}
	pi := map[string]int{}
	for i, p := range r.Packets {
		if p.Known && len(p.model.cards) > 0 {
			pi[p.Name] = i
		}
	}
	labels := map[int]map[string]bool{}
	for _, t := range test {
		d, ok := byID[t.Deck]
		if !ok {
			continue
		}
		if labels[d] == nil {
			labels[d] = map[string]bool{}
		}
		labels[d][t.Packet] = true
	}
	var rows []string
	ds := make([]int, 0, len(labels))
	for d := range labels {
		ds = append(ds, d)
	}
	slices.Sort(ds)
	for _, d := range ds {
		var found []string
		for _, i := range r.Assigned(d) {
			p := r.Packets[i]
			found = append(found, p.Name)
			if !p.Known {
				continue
			}
			if labels[d][p.Name] {
				s.TP++
			} else {
				s.FP++
			}
		}
		var want []string
		for name := range labels[d] {
			want = append(want, name)
			if _, ok := pi[name]; !ok {
				s.Unmodelled++
				continue
			}
			if !slices.Contains(found, name) {
				s.FN++
			}
		}
		slices.Sort(want)
		rows = append(rows, r.m.decks[d].ID+"\tlabel: "+strings.Join(want, ", ")+
			"\tfound: "+strings.Join(found, ", "))
	}
	return s, rows
}

// implies reports whether card c comes (almost) only with card s: 90% of
// the decks with c have s. A pool card of a packet implies the anchor.
func (m *matrix) implies(c, s int, o Options) bool {
	n := m.pair(c, s)
	return c != s && n >= o.MinSupport && float64(n) >= 0.9*float64(m.cnt[c])
}
