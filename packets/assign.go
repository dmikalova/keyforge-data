package packets

import (
	"cmp"
	"hash/fnv"
	"io"
	"math"
	"slices"
	"strings"
)

// Packet is the result for one packet.
type Packet struct {
	Name        string
	Description string
	// Known is false for a packet that the analysis found without a name.
	Known    bool
	Anchors  []CardStat
	Core     []CardStat
	Optional []CardStat
	// Decks are the decks with a confident packet.
	Decks []int
	// Seeds are the labelled decks that the data has.
	Seeds []int
	// SeedHits is the number of seeds that the classifier finds.
	SeedHits int
	// Missing are the seed deck IDs that the data does not have.
	Missing    []string
	Confidence string
	Guess      []string
	Iterations int
	// Start are the cards of the blocks that the packet claims in its seed
	// decks: the first core of the iteration.
	Start []int
	// Blocks is the number of seed decks where the packet claims a block.
	Blocks int
	// named are the start cards whose title is the packet name. If there
	// are any, they are the only signature cards.
	named []int
	model model
	// sig are the core cards with a purity of 0.5 or more. A deck needs one
	// of them to have the packet.
	sig []int
}

// Score counts the found and missed labels of the held-out decks.
type Score struct {
	TP, FP, FN int
	// Unmodelled counts the labels of packets that the held-out run does
	// not know.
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

// Result is the result of an analysis.
type Result struct {
	m       *matrix
	opts    Options
	Packets []*Packet
	// Post[d][p] is the log odds of packet p in deck d, or -Inf if the deck
	// has no signature card of the packet.
	Post    [][]float64
	Holdout Score
	// HoldoutRows are the per-deck lines of the held-out check.
	HoldoutRows []string
}

// Analyze runs the analysis: one run without the held-out decks to measure
// the accuracy, then the run with every seed.
func Analyze(decks []Deck, rules map[string][]string, seeds []Seed, o Options) *Result {
	m := newMatrix(decks, rules)
	var train, test []Seed
	for _, s := range seeds {
		if heldOut(s.Deck, o.Holdout) {
			test = append(test, s)
		} else {
			train = append(train, s)
		}
	}
	held := run(m, train, o)
	r := run(m, seeds, o)
	r.Holdout, r.HoldoutRows = held.score(test)
	return r
}

// heldOut reports if the held-out run leaves out a deck: 1 in n of the decks,
// by a hash of the deck ID, so that each run leaves out the same decks.
func heldOut(deck string, n int) bool {
	if n <= 0 {
		return false
	}
	h := fnv.New32a()
	_, _ = io.WriteString(h, deck)
	return h.Sum32()%uint32(n) == 0
}

func run(m *matrix, seeds []Seed, o Options) *Result {
	r := &Result{m: m, opts: o}
	byName := map[string]*Packet{}
	var names []string
	byID := m.byID()
	for _, s := range seeds {
		p := byName[s.Packet]
		if p == nil {
			p = &Packet{Name: s.Packet, Known: true}
			byName[s.Packet] = p
			names = append(names, s.Packet)
		}
		if p.Description == "" {
			p.Description = s.Description
		}
		if s.Guess != "" {
			p.Guess = append(p.Guess, s.Guess)
		}
		d, ok := byID[s.Deck]
		switch {
		case !ok:
			if !slices.Contains(p.Missing, s.Deck) {
				p.Missing = append(p.Missing, s.Deck)
			}
		case !slices.Contains(p.Seeds, d):
			p.Seeds = append(p.Seeds, d)
		}
	}
	slices.Sort(names)
	for _, n := range names {
		r.Packets = append(r.Packets, byName[n])
	}
	r.claim()
	for _, p := range r.Packets {
		r.iterate(p)
	}
	r.classify()
	r.discover()
	r.classify()
	return r
}

func (m *matrix) byID() map[string]int {
	out := make(map[string]int, len(m.decks))
	for d, dk := range m.decks {
		out[dk.ID] = d
	}
	return out
}

// strong reports whether cards a and b co-occur far above chance.
func (m *matrix) strong(a, b int, o Options) bool {
	n := m.pair(a, b)
	return a != b && n >= o.MinSupport && Lift(n, m.cnt[a], m.cnt[b], len(m.decks)) >= o.BlockLift
}

// blocks returns the groups of cards of deck d that strong links connect,
// with two cards or more.
func (m *matrix) blocks(d int, skip map[int]bool, o Options) [][]int {
	var cards []int
	for _, c := range m.sets[d] {
		// A trait feature links the cards of a common trait, so it does not
		// make a block. A packet with the name of the trait can still take
		// it (prepare).
		if !skip[c] && !strings.HasPrefix(m.names[c], traitPrefix) {
			cards = append(cards, c)
		}
	}
	uf := map[int]int{}
	var find func(int) int
	find = func(a int) int {
		if p, ok := uf[a]; ok && p != a {
			uf[a] = find(p)
			return uf[a]
		}
		return a
	}
	for i, a := range cards {
		for _, b := range cards[i+1:] {
			if m.strong(a, b, o) {
				ra, rb := find(a), find(b)
				if ra != rb {
					uf[max(ra, rb)] = min(ra, rb)
				}
			}
		}
	}
	groups := map[int][]int{}
	for _, c := range cards {
		groups[find(c)] = append(groups[find(c)], c)
	}
	var out [][]int
	for _, g := range groups {
		if len(g) >= 2 {
			out = append(out, g)
		}
	}
	slices.SortFunc(out, func(a, b []int) int { return cmp.Compare(a[0], b[0]) })
	return out
}

// ruleOnly reports whether a deck rule links every card of the block to
// another card of the block: the link is likely a rule of the deck build,
// not a packet.
func (m *matrix) ruleOnly(block []int) bool {
	for _, a := range block {
		ok := false
		for _, b := range block {
			if m.rules[a][b] || m.rules[b][a] {
				ok = true
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// nameMatch reports whether a feature and a packet name match: after Fold
// and without a plural ending, a card title and the name contain one the
// other ("Moor Wolf" for "Moor Wolves"), and a trait is the name
// ("bräkken" for "Bräkken", but not "weapon" for "Brobnar Weapons").
func nameMatch(feature, packet string) bool {
	t := singular(Fold(featureLabel(feature)))
	p := singular(Fold(packet))
	if len(t) < 4 || len(p) < 4 {
		return false
	}
	if strings.HasPrefix(feature, traitPrefix) {
		return t == p
	}
	return strings.Contains(t, p) || strings.Contains(p, t)
}

// singular removes the plural ending of the last word: "wolves" to "wolf",
// "witches" to "witch", "clocks" to "clock".
func singular(s string) string {
	switch {
	case strings.HasSuffix(s, "ves"):
		return strings.TrimSuffix(s, "ves") + "f"
	case strings.HasSuffix(s, "ches"), strings.HasSuffix(s, "shes"),
		strings.HasSuffix(s, "xes"):
		return strings.TrimSuffix(s, "es")
	case strings.HasSuffix(s, "s") && !strings.HasSuffix(s, "ss"):
		return strings.TrimSuffix(s, "s")
	}
	return s
}

type blockRef struct {
	deck  int
	cards []int
}

// claimer holds the state of claim.
type claimer struct {
	r      *Result
	blocks map[int][][]int
	taken  map[string]bool
	got    map[*Packet]map[int]bool
	// first is the number of blocks of each packet after the first pass.
	// Only a packet without any takes a block by elimination.
	first map[*Packet]int
}

type cand struct {
	p     *Packet
	b     blockRef
	key   string
	score float64
}

// claim gives each named packet one block in each of its seed decks. A
// block is a group of cards with strong links. The packet name, the guessed
// cards, and the cards that the other seed decks share decide which block
// is the packet's. Each block goes to one packet.
func (r *Result) claim() {
	c := &claimer{
		r: r, blocks: map[int][][]int{}, taken: map[string]bool{},
		got: map[*Packet]map[int]bool{}, first: map[*Packet]int{},
	}
	for _, p := range r.Packets {
		for _, d := range p.Seeds {
			if _, ok := c.blocks[d]; !ok {
				c.blocks[d] = r.m.blocks(d, nil, r.opts)
			}
		}
	}
	for pass := range 2 {
		if pass == 1 {
			for _, p := range r.Packets {
				c.first[p] = p.Blocks
			}
		}
		cands := c.candidates(pass)
		slices.SortStableFunc(cands, func(a, b cand) int { return cmp.Compare(b.score, a.score) })
		for _, k := range cands {
			if !c.taken[k.key] && !c.got[k.p][k.b.deck] {
				c.take(k)
			}
		}
	}
}

func (c *claimer) key(d int, b []int) string { return c.r.m.decks[d].ID + ":" + c.r.m.names[b[0]] }

func (c *claimer) take(k cand) {
	c.taken[k.key] = true
	if c.got[k.p] == nil {
		c.got[k.p] = map[int]bool{}
	}
	c.got[k.p][k.b.deck] = true
	k.p.Start = union(k.p.Start, k.b.cards)
	k.p.Blocks++
}

// candidates returns the blocks that the packets can claim in one pass. In
// the second pass, a packet without a block takes a block of a deck by
// elimination: the other packets of the deck have theirs.
func (c *claimer) candidates(pass int) []cand {
	var out []cand
	for _, p := range c.r.Packets {
		for _, d := range p.Seeds {
			if c.got[p][d] || (pass == 1 && (c.first[p] > 0 || !c.r.lastOpen(p, d, c.got))) {
				continue
			}
			out = append(out, c.blockCands(p, d, pass)...)
			if pass == 0 {
				for _, x := range c.r.singles(p, d, c.blocks[d]) {
					b := []int{x}
					out = append(out, cand{p, blockRef{d, b}, c.key(d, b), c.score(p, b, false)})
				}
			}
		}
	}
	return out
}

// blockCands returns the blocks of seed deck d that packet p can claim.
func (c *claimer) blockCands(p *Packet, d, pass int) []cand {
	var out []cand
	for _, b := range c.blocks[d] {
		k := c.key(d, b)
		if c.taken[k] || (pass == 1 && c.claimedElsewhere(p, b)) {
			continue
		}
		if t := c.r.traitLinks(p, d, b); len(t) > 0 {
			// The block is the cards of the trait of the packet name. The
			// packet takes the trait features with the block.
			b = union(b, t)
		}
		if s := c.score(p, b, pass == 1); s >= 1 {
			out = append(out, cand{p, blockRef{d, b}, k, s + float64(len(b))/1000})
		}
	}
	return out
}

// score rates a block for a packet: 2 for a card with the packet name, 0.5
// and the guessed share for guessed cards, the share of the other seed decks
// with a card of the block, -1 for a block that only deck rules link, and 1
// for a block by elimination.
func (c *claimer) score(p *Packet, b []int, elim bool) float64 {
	m := c.r.m
	s := 0.0
	name, g := false, 0
	for _, x := range b {
		if nameMatch(m.names[x], p.Name) {
			name = true
		}
		if inGuess(m.names[x], p.Guess) {
			g++
		}
	}
	if name {
		s += 2
	}
	if g > 0 {
		s += 0.5 + float64(g)/float64(len(b))
	}
	if len(p.Seeds) >= 2 {
		s += float64(m.share(p.Seeds, b)-1) / float64(len(p.Seeds)-1)
	}
	if m.ruleOnly(b) && !name && g == 0 {
		s--
	}
	if elim {
		s++
	}
	return s
}

// share returns the number of decks that have a card of the block.
func (m *matrix) share(decks, b []int) int {
	n := 0
	for _, d := range decks {
		if slices.ContainsFunc(b, func(x int) bool { return m.has[d][x] }) {
			n++
		}
	}
	return n
}

// lastOpen reports whether p is the only packet of deck d without a block.
func (r *Result) lastOpen(p *Packet, d int, got map[*Packet]map[int]bool) bool {
	for _, q := range r.Packets {
		if q != p && slices.Contains(q.Seeds, d) && !got[q][d] {
			return false
		}
	}
	return true
}

// singles returns the cards of deck d that are in no block and whose title
// is the packet name, for example "Exchange Officer", or a guessed card.
func (r *Result) singles(p *Packet, d int, blocks [][]int) []int {
	// A guessed single card counts only if no block has a guessed card.
	guessBlock := false
	for _, b := range blocks {
		for _, c := range b {
			if inGuess(r.m.names[c], p.Guess) {
				guessBlock = true
			}
		}
	}
	// A trait feature counts only if no block has the cards of the trait:
	// then the packet takes the block.
	traitBlock := slices.ContainsFunc(blocks, func(b []int) bool {
		return len(r.traitLinks(p, d, b)) > 0
	})
	var out []int
	for _, c := range r.m.sets[d] {
		if traitBlock && strings.HasPrefix(r.m.names[c], traitPrefix) {
			continue
		}
		in := false
		for _, b := range blocks {
			if slices.Contains(b, c) {
				in = true
			}
		}
		guessed := !guessBlock && inGuess(r.m.names[c], p.Guess)
		if !in && (nameMatch(r.m.names[c], p.Name) || guessed) {
			out = append(out, c)
		}
	}
	return out
}

// startDecks returns the seed decks and the decks with enough of the start
// cards: the first decks of the iteration.
func (r *Result) startDecks(p *Packet) []int {
	if len(p.named) > 0 {
		var out []int
		for d, h := range r.m.has {
			for _, c := range p.named {
				if h[c] {
					out = append(out, d)
					break
				}
			}
		}
		return union(out, p.Seeds)
	}
	need := max(1, (len(p.Start)+2)/3)
	if !r.linkedStart(p) {
		// A pool of single cards, for example the leaders: any one counts.
		need = 1
	}
	var out []int
	for d, h := range r.m.has {
		k := 0
		for _, c := range p.Start {
			if h[c] {
				k++
			}
		}
		if k >= need {
			out = append(out, d)
		}
	}
	return union(out, p.Seeds)
}

// iterate fits the packet: it finds the core cards of the packet decks,
// classifies every deck, adds the confident decks, and repeats until the
// decks do not change. A core card must be a start card or have a strong
// link to one, so the core does not drift to the cards of other packets.
func (r *Result) iterate(p *Packet) {
	if len(p.Start) == 0 {
		p.Decks = p.Seeds
		r.guessStats(p)
		return
	}
	allowed := r.prepare(p)
	set := r.startDecks(p)
	for it := 1; it <= r.opts.MaxIter; it++ {
		p.Iterations = it
		core := r.fitCore(p, set, allowed)
		if len(core) == 0 {
			break
		}
		p.model = r.m.newModel(set, core)
		next := r.step(p, set)
		same := slices.Equal(next, set)
		set = next
		if same {
			break
		}
	}
	p.Decks = set
}

// prepare applies the curation to the start cards, finds the named cards,
// and returns the test of a card that can be in the core.
func (r *Result) prepare(p *Packet) func(int) bool {
	m := r.m
	o := r.opts
	p.Start = slices.DeleteFunc(p.Start, func(c int) bool {
		return slices.Contains(o.Exclude[p.Name], m.names[c])
	})
	p.named = nil
	for _, c := range p.Start {
		if p.Known && nameMatch(m.names[c], p.Name) {
			p.named = append(p.named, c)
		}
	}
	linkTo := p.Start
	if len(p.named) > 0 {
		linkTo = p.named
	}
	return func(c int) bool {
		if slices.Contains(o.Exclude[p.Name], m.names[c]) {
			return false
		}
		if strings.HasPrefix(m.names[c], traitPrefix) &&
			(!p.Known || !nameMatch(m.names[c], p.Name)) {
			return false
		}
		return slices.ContainsFunc(
			linkTo,
			func(s int) bool { return c == s || m.strong(c, s, o) || m.implies(c, s, o) },
		)
	}
}

// fitCore finds the core cards of the packet decks in set: the enriched
// cards that can be in the core. It sorts them into anchors, core, and
// optional cards, and picks the signature cards.
func (r *Result) fitCore(p *Packet, set []int, allowed func(int) bool) []int {
	o := r.opts
	var core []int
	p.Anchors, p.Core, p.Optional, p.sig = nil, nil, nil, nil
	stats := r.m.enrich(set)
	for _, s := range stats {
		if s.Q > o.CoreQ || s.Lift < o.MinLift || s.Rate < o.CoreRate || !allowed(s.idx) {
			continue
		}
		core = append(core, s.idx)
		if (s.Purity >= 0.5 || s.Rate >= o.AnchorRate) &&
			(len(p.named) == 0 || slices.Contains(p.named, s.idx)) {
			p.sig = append(p.sig, s.idx)
		}
		switch {
		case s.Rate >= o.AnchorRate:
			p.Anchors = append(p.Anchors, s)
		case s.Rate >= 0.25:
			p.Core = append(p.Core, s)
		default:
			p.Optional = append(p.Optional, s)
		}
	}
	return r.listFeature(p, set, core, stats)
}

// step classifies every deck with the model of the packet and returns the
// next decks of the packet. A deck stays while its posterior is 0.5 or
// more, and a new deck needs a confident posterior. The gap keeps the set
// from shrinking step by step. A cap on the growth of one step guards
// against drift.
func (r *Result) step(p *Packet, set []int) []int {
	var next []int
	for d := range r.m.decks {
		_, in := slices.BinarySearch(set, d)
		if v := r.post(p, d); v >= logit(r.opts.Confident) || (in && v >= 0) {
			next = append(next, d)
		}
	}
	next = union(next, p.Seeds)
	if grow := max(20, len(set)); len(next)-len(set) > grow {
		next = r.top(p, set, next, len(set)+grow)
	}
	return next
}

// guessStats fills the optional cards of a packet without a block: the
// cards of its seed decks that the guesses name, for review.
func (r *Result) guessStats(p *Packet) {
	guess := Fold(strings.Join(p.Guess, " ; "))
	if guess == "" {
		return
	}
	for _, s := range r.m.enrich(p.Seeds) {
		t := Fold(strings.TrimSuffix(s.Card, " (token)"))
		if len(t) >= 4 && strings.Contains(guess, t) {
			p.Optional = append(p.Optional, s)
		}
	}
}

// post returns the log odds of packet p in deck d, or -Inf if the deck has
// no signature card of the packet.
func (r *Result) post(p *Packet, d int) float64 {
	if len(p.model.cards) > 0 {
		for _, c := range p.sig {
			if r.m.has[d][c] {
				return p.model.logOdds(r.m, d)
			}
		}
	}
	return math.Inf(-1)
}

// top keeps the decks of set and the best of the other decks of next.
func (r *Result) top(p *Packet, set, next []int, n int) []int {
	var extra []int
	for _, d := range next {
		if _, ok := slices.BinarySearch(set, d); !ok {
			extra = append(extra, d)
		}
	}
	post := map[int]float64{}
	for _, d := range extra {
		post[d] = r.post(p, d)
	}
	slices.SortStableFunc(extra, func(a, b int) int { return cmp.Compare(post[b], post[a]) })
	return union(set, extra[:max(0, min(len(extra), n-len(set)))])
}

func union(a, b []int) []int {
	out := slices.Concat(a, b)
	slices.Sort(out)
	return slices.Compact(out)
}

// features returns the anchor, core, and optional cards of a packet.
func (p *Packet) features() []int {
	var out []int
	for _, g := range [][]CardStat{p.Anchors, p.Core, p.Optional} {
		for _, s := range g {
			out = append(out, s.idx)
		}
	}
	return out
}

// Leftovers returns the blocks of deck d that no found packet explains and
// that no deck rule explains: the cards of a packet that is not known yet.
func (r *Result) Leftovers(d int) [][]int {
	skip := map[int]bool{}
	for _, i := range r.Found(d, 0.5) {
		for _, c := range r.Packets[i].features() {
			skip[c] = true
		}
	}
	var out [][]int
	for _, b := range r.m.blocks(d, skip, r.opts) {
		if !r.m.ruleOnly(b) {
			out = append(out, b)
		}
	}
	return out
}

// discover adds an unknown packet for each frequent leftover block of the
// decks with fewer than two packets. The most common card of the block
// names it.
func (r *Result) discover() {
	m := r.m
	type agg struct {
		decks []int
		cards map[int]int
	}
	// A card of a named packet does not start an unknown packet: the deck
	// likely has the named packet with too few of its cards to be sure.
	known := map[int]bool{}
	for _, p := range r.Packets {
		for _, c := range p.features() {
			known[c] = true
		}
	}
	byKey := map[int]*agg{}
	for d := range m.decks {
		if len(r.Assigned(d)) >= 2 {
			continue
		}
		for _, b := range r.Leftovers(d) {
			b = slices.DeleteFunc(b, func(c int) bool { return known[c] })
			if len(b) < 2 {
				continue
			}
			key := slices.MaxFunc(b, func(x, y int) int { return cmp.Compare(m.cnt[x], m.cnt[y]) })
			a := byKey[key]
			if a == nil {
				a = &agg{cards: map[int]int{}}
				byKey[key] = a
			}
			a.decks = append(a.decks, d)
			for _, c := range b {
				a.cards[c]++
			}
		}
	}
	keys := make([]int, 0, len(byKey))
	for k, a := range byKey {
		if len(a.decks) >= 2*r.opts.MinSupport {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(a, b int) int { return cmp.Compare(m.names[a], m.names[b]) })
	for _, k := range keys {
		a := byKey[k]
		p := &Packet{Name: "Unknown: " + m.names[k], Seeds: a.decks}
		for c, n := range a.cards {
			if float64(n) >= 0.3*float64(len(a.decks)) {
				p.Start = append(p.Start, c)
			}
		}
		slices.Sort(p.Start)
		r.iterate(p)
		r.Packets = append(r.Packets, p)
	}
}

// inGuess reports whether the guesses name a card.
func inGuess(title string, guesses []string) bool {
	t := Fold(featureLabel(title))
	g := Fold(strings.Join(guesses, " ; "))
	return len(t) >= 4 && strings.Contains(g, t)
}

// linkedStart reports whether two start cards of the packet have a strong
// link.
func (r *Result) linkedStart(p *Packet) bool {
	for i, a := range p.Start {
		for _, b := range p.Start[i+1:] {
			if r.m.strong(a, b, r.opts) {
				return true
			}
		}
	}
	return false
}

// DeckInfo is the result for one deck.
type DeckInfo struct {
	ID string
	// Known are the assigned packets with a name.
	Known []string
	// Unknown are the packets with a posterior of 0.5 or more that the
	// analysis found without a name.
	Unknown []string
	// Leftover are the cards of the blocks that no packet explains.
	Leftover []string
	// Token is the token creature of the deck, or "".
	Token string
}

// Deck returns the result for a deck ID.
func (r *Result) Deck(id string) (DeckInfo, bool) {
	d, ok := r.m.byID()[id]
	if !ok {
		return DeckInfo{}, false
	}
	info := DeckInfo{ID: id, Token: r.m.decks[d].TokenCreature()}
	for _, i := range r.Assigned(d) {
		if p := r.Packets[i]; p.Known {
			info.Known = append(info.Known, p.Name)
		}
	}
	for _, i := range r.Found(d, 0.5) {
		if p := r.Packets[i]; !p.Known {
			info.Unknown = append(info.Unknown, strings.TrimPrefix(p.Name, "Unknown: "))
		}
	}
	for _, b := range r.Leftovers(d) {
		for _, c := range b {
			info.Leftover = append(info.Leftover, r.m.names[c])
		}
	}
	return info, true
}

// claimedElsewhere reports whether a card of the block is a start card of
// another packet. Elimination does not take such a block: it belongs to
// the other packet.
func (c *claimer) claimedElsewhere(p *Packet, b []int) bool {
	for _, q := range c.r.Packets {
		if q != p &&
			slices.ContainsFunc(b, func(x int) bool { return slices.Contains(q.Start, x) }) {
			return true
		}
	}
	return false
}

// traitLinks returns the trait features of deck d whose trait is the name
// of packet p and that a card of block b links to strongly.
func (r *Result) traitLinks(p *Packet, d int, b []int) []int {
	if !p.Known {
		return nil
	}
	var out []int
	for _, x := range r.m.sets[d] {
		if !strings.HasPrefix(r.m.names[x], traitPrefix) || !nameMatch(r.m.names[x], p.Name) {
			continue
		}
		if slices.ContainsFunc(b, func(c int) bool { return r.m.strong(x, c, r.opts) }) {
			out = append(out, x)
		}
	}
	return out
}
