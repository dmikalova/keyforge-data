package variants

import (
	"cmp"
	"math"
	"slices"
)

// Options controls a report.
type Options struct {
	// Sample is the deck count of the rarefied variant count of each set. A
	// set with fewer decks has no rarefied count.
	Sample int
	// Top is the length of the ranked lists.
	Top int
	// SetOrder is the order of the sets, for example the release order. The
	// sets that it does not name come last, by slug.
	SetOrder []string
}

// Report is the summary of a tally.
type Report struct {
	All  SetReport   `json:"all"`
	Sets []SetReport `json:"sets"`
	// Sample is Options.Sample.
	Sample int `json:"sample"`
	// Cards are the cards with the most variants.
	Cards []CardReport `json:"cards"`
	// Common are the variants in the most decks.
	Common []VariantReport `json:"common"`
	// MostIcons are the variants with the most bonus icons.
	MostIcons []VariantReport `json:"mostIcons"`
	// IconOrders are the icon orders with the most variants.
	IconOrders []IconReport `json:"iconOrders"`
	// IconCopies are the copies by their number of bonus icons: IconCopies[n]
	// is the number of copies with n icons.
	IconCopies []int `json:"iconCopies"`
}

// SetReport is the variant counts of the decks of one set, or of all decks.
type SetReport struct {
	Set    string `json:"set"`
	Decks  int    `json:"decks"`
	Copies int    `json:"copies"`
	// Cards is the number of cards (card IDs).
	Cards int `json:"cards"`
	// Base is the number of variants without the bonus icons.
	Base     int `json:"base"`
	Variants int `json:"variants"`
	// Singletons are the variants in exactly one deck. Doubletons are the
	// variants in exactly two decks.
	Singletons int `json:"singletons"`
	Doubletons int `json:"doubletons"`
	// The variants with each property. A variant can have more than one.
	Maverick int `json:"maverick"`
	Legacy   int `json:"legacy"`
	Bonus    int `json:"bonus"`
	// VariantsPerDeck is Variants / Decks. It falls as a set gets more
	// decks, so compare Rarefied across sets.
	VariantsPerDeck float64 `json:"variantsPerDeck"`
	// NewPerDeck is Singletons / Decks: the mean number of copies in a deck
	// that no other deck has. It is also about the number of new variants
	// that the next deck of the set adds.
	NewPerDeck float64 `json:"newPerDeck"`
	// Rarefied is the expected number of variants in Options.Sample decks
	// of the set, picked at random. It is 0 for a set with fewer decks.
	Rarefied float64 `json:"rarefied,omitzero"`
	// OneOfAKindCopies are the copies whose variant is in exactly one deck.
	OneOfAKindCopies int `json:"oneOfAKindCopies"`
	// DecksWithOneOfAKind are the decks with one or more such copies. Report
	// does not set it: it needs a pass over the decks (Tally.OneOfAKind).
	DecksWithOneOfAKind int `json:"decksWithOneOfAKind,omitzero"`
	// Estimated is the Chao2 estimate of the number of variants that exist
	// in all decks of the set, opened or not.
	Estimated float64 `json:"estimated"`
}

// CardReport is the variant counts of one card.
type CardReport struct {
	Card     string `json:"card"`
	Variants int    `json:"variants"`
	// Sets are the distinct set and deck set pairs, Houses the printed
	// houses, and Icons the icon orders, with "" for no icons.
	Sets   int `json:"sets"`
	Houses int `json:"houses"`
	Icons  int `json:"icons"`
	Decks  int `json:"decks"`
}

// VariantReport is one variant and its counts.
type VariantReport struct {
	Key   Key   `json:"key"`
	Count Count `json:"count"`
}

// IconReport is one icon order.
type IconReport struct {
	Icons    string `json:"icons"`
	Variants int    `json:"variants"`
	Copies   int    `json:"copies"`
}

// acc collects the counts of one set.
type acc struct {
	r     SetReport
	cards map[string]struct{}
	base  map[Key]struct{}
	// freq counts the variants by the number of their decks.
	freq map[int32]int
}

func newAcc(set string) *acc {
	return &acc{
		r:     SetReport{Set: set},
		cards: map[string]struct{}{},
		base:  map[Key]struct{}{},
		freq:  map[int32]int{},
	}
}

func (a *acc) add(k Key, c Count) {
	a.r.Variants++
	a.cards[k.Card] = struct{}{}
	a.base[k.base()] = struct{}{}
	a.freq[c.Decks]++
	if c.Decks == 1 {
		a.r.OneOfAKindCopies += int(c.Copies)
	}
	if k.Maverick {
		a.r.Maverick++
	}
	if k.Legacy {
		a.r.Legacy++
	}
	if k.Icons != "" {
		a.r.Bonus++
	}
}

func (a *acc) finish(decks, copies, sample int) SetReport {
	r := a.r
	r.Decks, r.Copies = decks, copies
	r.Cards, r.Base = len(a.cards), len(a.base)
	r.Singletons, r.Doubletons = a.freq[1], a.freq[2]
	if decks > 0 {
		r.VariantsPerDeck = float64(r.Variants) / float64(decks)
		r.NewPerDeck = float64(r.Singletons) / float64(decks)
	}
	r.Rarefied = rarefy(a.freq, decks, sample)
	r.Estimated = chao2(r.Variants, r.Singletons, r.Doubletons, decks)
	return r
}

// cardAcc collects the counts of one card.
type cardAcc struct {
	variants, decks int
	sets            map[[2]string]struct{}
	houses, icons   map[string]struct{}
}

// Report summarizes the tally.
func (t *Tally) Report(o Options) Report {
	all := newAcc("")
	bySet := map[string]*acc{}
	cards := map[string]*cardAcc{}
	icons := map[string]*IconReport{}
	var iconCopies []int
	for k, c := range t.variants {
		all.add(k, *c)
		a := bySet[k.DeckSet]
		if a == nil {
			a = newAcc(k.DeckSet)
			bySet[k.DeckSet] = a
		}
		a.add(k, *c)
		ca := cards[k.Card]
		if ca == nil {
			ca = &cardAcc{
				sets:   map[[2]string]struct{}{},
				houses: map[string]struct{}{},
				icons:  map[string]struct{}{},
			}
			cards[k.Card] = ca
		}
		n := k.IconCount()
		if n >= len(iconCopies) {
			iconCopies = append(iconCopies, make([]int, n+1-len(iconCopies))...)
		}
		iconCopies[n] += int(c.Copies)
		ca.variants++
		ca.decks += int(c.Decks)
		ca.sets[[2]string{k.Set, k.DeckSet}] = struct{}{}
		ca.houses[k.House] = struct{}{}
		ca.icons[k.Icons] = struct{}{}
		if k.Icons != "" {
			ir := icons[k.Icons]
			if ir == nil {
				ir = &IconReport{Icons: k.Icons}
				icons[k.Icons] = ir
			}
			ir.Variants++
			ir.Copies += int(c.Copies)
		}
	}
	rep := Report{Sample: o.Sample, IconCopies: iconCopies}
	var decks, copies int
	for set, st := range t.sets {
		decks += st.decks
		copies += st.copies
		a := bySet[set]
		if a == nil {
			a = newAcc(set)
		}
		rep.Sets = append(rep.Sets, a.finish(st.decks, st.copies, o.Sample))
	}
	rep.All = all.finish(decks, copies, o.Sample)
	rep.All.Rarefied = 0
	sortSets(rep.Sets, o.SetOrder)
	rep.Cards = topCards(cards, o.Top)
	rep.Common = t.topVariants(o.Top, func(a, b VariantReport) int {
		return cmp.Compare(b.Count.Decks, a.Count.Decks)
	})
	rep.MostIcons = t.topVariants(o.Top, func(a, b VariantReport) int {
		return cmp.Or(cmp.Compare(b.Key.IconCount(), a.Key.IconCount()),
			cmp.Compare(b.Count.Decks, a.Count.Decks))
	})
	rep.IconOrders = topIcons(icons, o.Top)
	return rep
}

func sortSets(s []SetReport, order []string) {
	rank := map[string]int{}
	for i, set := range order {
		rank[set] = i + 1
	}
	slices.SortFunc(s, func(a, b SetReport) int {
		ra, rb := rank[a.Set], rank[b.Set]
		if ra == 0 {
			ra = math.MaxInt
		}
		if rb == 0 {
			rb = math.MaxInt
		}
		return cmp.Or(cmp.Compare(ra, rb), cmp.Compare(a.Set, b.Set))
	})
}

func topCards(cards map[string]*cardAcc, top int) []CardReport {
	out := make([]CardReport, 0, len(cards))
	for id, ca := range cards {
		out = append(out, CardReport{
			Card: id, Variants: ca.variants, Decks: ca.decks,
			Sets: len(ca.sets), Houses: len(ca.houses), Icons: len(ca.icons),
		})
	}
	slices.SortFunc(out, func(a, b CardReport) int {
		return cmp.Or(cmp.Compare(b.Variants, a.Variants), cmp.Compare(a.Card, b.Card))
	})
	return out[:min(top, len(out))]
}

func topIcons(icons map[string]*IconReport, top int) []IconReport {
	out := make([]IconReport, 0, len(icons))
	for _, ir := range icons {
		out = append(out, *ir)
	}
	slices.SortFunc(out, func(a, b IconReport) int {
		return cmp.Or(cmp.Compare(b.Variants, a.Variants), cmp.Compare(a.Icons, b.Icons))
	})
	return out[:min(top, len(out))]
}

// topVariants returns the first top variants in the order of less, with
// the key fields as the tie break, so the result does not depend on the
// map order.
func (t *Tally) topVariants(top int, less func(a, b VariantReport) int) []VariantReport {
	out := make([]VariantReport, 0, len(t.variants))
	for k, c := range t.variants {
		out = append(out, VariantReport{Key: k, Count: *c})
	}
	slices.SortFunc(out, func(a, b VariantReport) int {
		return cmp.Or(less(a, b), compareKeys(a.Key, b.Key))
	})
	return out[:min(top, len(out))]
}

func compareKeys(a, b Key) int {
	return cmp.Or(cmp.Compare(a.Card, b.Card), cmp.Compare(a.Set, b.Set),
		cmp.Compare(a.DeckSet, b.DeckSet), cmp.Compare(a.House, b.House),
		cmp.Compare(a.Icons, b.Icons))
}

// rarefy returns the expected number of variants in n decks picked at
// random from the N decks of a set, from the counts of the variants by
// their deck count d: the sum of 1 - C(N-d, n) / C(N, n).
func rarefy(freq map[int32]int, decks, n int) float64 {
	if n <= 0 || decks < n {
		return 0
	}
	lnAll := lnChoose(decks, n)
	var sum float64
	for d, f := range freq {
		miss := 0.0
		if decks-int(d) >= n {
			miss = math.Exp(lnChoose(decks-int(d), n) - lnAll)
		}
		sum += float64(f) * (1 - miss)
	}
	return sum
}

func lnChoose(n, k int) float64 {
	a, _ := math.Lgamma(float64(n + 1))
	b, _ := math.Lgamma(float64(k + 1))
	c, _ := math.Lgamma(float64(n - k + 1))
	return a - b - c
}

// chao2 returns the bias-corrected Chao2 estimate of the number of variants
// from the incidence counts: s variants seen, q1 in one deck, q2 in two
// decks, out of m decks.
func chao2(s, q1, q2, m int) float64 {
	if m == 0 {
		return 0
	}
	f := float64(m-1) / float64(m)
	if q2 == 0 {
		return float64(s) + f*float64(q1)*float64(q1-1)/2
	}
	return float64(s) + f*float64(q1)*float64(q1)/(2*float64(q2))
}
