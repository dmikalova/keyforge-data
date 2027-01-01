package deckindex

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/RoaringBitmap/roaring/v2"

	"github.com/dmikalova/keyforge-data/cardquery"
	"github.com/dmikalova/keyforge-data/query"
)

// podStats are the deck fields that read a pod total inside pod() (ADR
// 0015): pod(power>=40) is a pod with 40 or more power in all.
var podStats = map[string]bool{
	FieldAmber:   true,
	"aember":     true,
	"power":      true,
	"armor":      true,
	FieldBonus:   true,
	FieldType:    true,
	FieldRarity:  true,
	FieldKeyword: true,
	FieldTrait:   true,
	FieldCounter: true,
}

// podStat returns the canonical key of a pod stat of sort:pod(q).stat, or
// an error: power, armor, amber, bonus, bonus:<icon>, type:<type>,
// rarity:<rarity>, keyword:<keyword>, trait:<trait>, or counter:<counter>.
func (s *deckSchema) podStat(key string) (string, error) {
	name, value, keyed := strings.Cut(key, ":")
	f, ok := s.Field(name)
	if !ok || !podStats[f.Name] {
		return "", fmt.Errorf("%q is not a pod stat: use power, armor, amber, bonus:<icon>, "+
			"type:<type>, rarity:<rarity>, keyword:<keyword>, trait:<trait> or counter:<counter>", key)
	}
	field := f.Name
	if field == "aember" {
		field = FieldAmber
	}
	if f.Kind == query.KindNumber {
		if keyed && !slices.Contains(f.Parts, query.Normalize(value)) {
			return "", fmt.Errorf("%q is not a part of the pod stat %s", value, field)
		}
		return podKey(field, query.Normalize(value)), nil
	}
	if !keyed || value == "" {
		if field == FieldBonus {
			return field, nil
		}
		return "", fmt.Errorf("the pod stat %s takes a key, like %s:<value>", field, field)
	}
	v := query.Normalize(value)
	if c, ok := f.Canon[v]; ok {
		v = c
	}
	if len(f.Values) > 0 &&
		!slices.ContainsFunc(f.Values, func(w string) bool { return query.Normalize(w) == v }) {
		return "", fmt.Errorf("%q is not a value of %s", value, field)
	}
	return field + ":" + v, nil
}

// podSchema is the language inside pod(). A stat is the pod total, card()
// counts the copies in the pod, and any other card field means "a card in
// this pod has it".
type podSchema struct {
	stats []query.FieldInfo
	card  query.FieldInfo
	sub   *subSchema
}

func newPodSchema(deck []query.FieldInfo, sub *subSchema) *podSchema {
	s := &podSchema{sub: sub}
	for _, f := range deck {
		switch {
		case podStats[f.Name]:
			s.stats = append(s.stats, f)
		case f.Name == FieldCard:
			s.card = f
		}
	}
	return s
}

func (s *podSchema) Field(name string) (query.FieldInfo, bool) {
	for _, f := range s.stats {
		if f.Name == name || f.Alias != "" && f.Alias == name {
			return f, true
		}
	}
	if name == s.card.Name || name == s.card.Alias {
		return s.card, true
	}
	return s.sub.Field(name)
}

func (s *podSchema) Fields() []query.FieldInfo {
	out := append([]query.FieldInfo{s.card}, s.stats...)
	for _, f := range s.sub.Fields() {
		if _, ok := s.Field(f.Name); ok && !podStats[f.Name] {
			out = append(out, f)
		}
	}
	return out
}

// pod matches a pod() group: a deck with one or more pods that meet the
// child. A pod is the copies of one of the three houses of a deck. The id
// of a pod is 3 times the deck plus the index of its house.
func (x *Index) pod(st *stop, n *query.Sub) *roaring.Bitmap {
	pods := x.pods(st, n.Child)
	out := newDense(len(x.s.DeckIDs))
	it := pods.ManyIterator()
	buf := make([]uint32, 4096)
	for k := it.NextMany(buf); k > 0; k = it.NextMany(buf) {
		st.tick(k)
		for _, p := range buf[:k] {
			out.set(p / 3)
		}
	}
	return out.bitmap()
}

// pods returns the pods that a node of a pod() group matches. The caller
// must not change the result.
func (x *Index) pods(st *stop, n query.Node) *roaring.Bitmap {
	st.check()
	key := "p:" + (&query.Query{Root: n}).String()
	if v, ok := x.cache.get(key); ok {
		return v.(*roaring.Bitmap)
	}
	var bm *roaring.Bitmap
	switch n := n.(type) {
	case *query.And:
		bm = x.and(st, n.Children, x.allPods(), x.pods)
	case *query.Or:
		bm = roaring.New()
		for _, c := range n.Children {
			bm.Or(x.pods(st, c))
		}
	case *query.Not:
		bm = roaring.AndNot(x.allPods(), x.pods(st, n.Child))
	case *query.Sub:
		slots := x.slots(st, n.Child)
		if n.Op == "" {
			bm = x.slotPods(st, slots)
		} else {
			bm = counted(st, x.podCounts(st, []*roaring.Bitmap{slots}), n.Matches)
		}
	case *query.Term:
		bm = x.podTerm(st, n)
	default:
		bm = x.slotPods(st, x.slots(st, n))
	}
	x.cache.put(key, bm)
	return bm
}

// podTerm matches a term inside pod(): a pod total, or a card condition.
func (x *Index) podTerm(st *stop, t *query.Term) *roaring.Bitmap {
	switch {
	case t.Field == FieldAmber || t.Field == "power" || t.Field == "armor":
		return x.podValues(st, podKey(t.Field, t.Key)).match(st, keyedOrNumber(t))
	case t.Field == FieldBonus && t.Key != KeyOrder:
		return x.podValues(st, podKey(t.Field, t.Key)).match(st, keyedPred(t))
	case liftFields[t.Field] && t.Key != "":
		return x.podValues(st, podKey(t.Field, t.Key)).match(st, keyedPred(t))
	}
	return x.slotPods(st, x.slots(st, t))
}

// podKey writes the key of a pod stat: power, bonus, or bonus:capture.
func podKey(field, key string) string {
	if key == "" {
		return field
	}
	return field + ":" + key
}

// podValues returns the value of a pod stat for each pod. The stat
// registry of pod(): the totals of amber, power and armor, the bonus icons
// (bonus or bonus:<icon>), and the counts of cards of a type, a rarity, a
// keyword, or a trait (type:creature).
func (x *Index) podValues(st *stop, stat string) *column {
	field, key, _ := strings.Cut(stat, ":")
	switch field {
	case FieldAmber:
		if key == PartPrinted {
			return x.podSums(st, statAember)
		}
		return x.podAmber(st)
	case "power", "armor":
		return x.podSums(st, field)
	case FieldBonus:
		return columnOf(x.podCounts(st, x.bonusLevels(key)))
	}
	t := &query.Term{Field: field, Key: key, Op: query.OpHas}
	return columnOf(x.podCounts(st, []*roaring.Bitmap{x.slots(st, cardCond(t))}))
}

// podAmber returns the Æmber of each pod, printed and bonus.
func (x *Index) podAmber(st *stop) *column {
	key := "ps:" + FieldAmber + ":" + strconv.FormatInt(x.delta, 10)
	if v, ok := x.cache.get(key); ok {
		return v.(*column)
	}
	sums := x.podCounts(st, x.bonusLevels(iconAmber))
	printed := x.podSums(st, statAember)
	for p := range sums {
		sums[p] += printed.at(uint32(p))
	}
	col := columnOf(sums)
	x.cache.put(key, col)
	return col
}

// podSortCol returns, for each deck, the value of a pod stat of its best
// pod among the pods that meet the group: sort:pod(group).stat. A nil
// group is every pod. A deck without such a pod has 0.
func (x *Index) podSortCol(st *stop, group query.Node, stat string) *column {
	vals := x.podValues(st, stat)
	out := make([]uint16, len(x.s.DeckIDs))
	if group == nil {
		for d := range out {
			st.tick(1)
			p := uint32(d) * 3
			out[d] = max(vals.at(p), vals.at(p+1), vals.at(p+2))
		}
		return &column{wide: out}
	}
	it := x.pods(st, group).ManyIterator()
	buf := make([]uint32, 4096)
	for k := it.NextMany(buf); k > 0; k = it.NextMany(buf) {
		st.tick(k)
		for _, p := range buf[:k] {
			out[p/3] = max(out[p/3], vals.at(p))
		}
	}
	return &column{wide: out}
}

// allPods returns every pod.
func (x *Index) allPods() *roaring.Bitmap {
	out := roaring.New()
	out.AddRange(0, uint64(3*len(x.s.DeckIDs)))
	return out
}

// printPods returns the house index of the deck house of each print, or -1
// for a print outside the houses.
func (x *Index) printPods() []int16 {
	out := make([]int16, len(x.s.Prints))
	for i, p := range x.s.Prints {
		out[i] = -1
		if h, ok := x.houseIdx[p.DeckHouse]; ok {
			out[i] = int16(h)
		}
	}
	return out
}

// eachPod calls f with the pod of each slot of slots. A copy outside the
// three houses, such as a token, is in no pod.
func (x *Index) eachPod(st *stop, slots *roaring.Bitmap, f func(slot, pod uint32)) {
	n := uint32(len(x.s.DeckIDs))
	house := x.printPods()
	buf := make([]uint32, 4096)
	it := slots.ManyIterator()
	for k := it.NextMany(buf); k > 0; k = it.NextMany(buf) {
		st.tick(k)
		for _, s := range buf[:k] {
			d := s / Stride
			p := x.s.SlotPrint[s]
			if d >= n || p == 0 || house[p-1] < 0 {
				continue
			}
			h := uint8(house[p-1])
			for i := range uint32(3) {
				if x.s.DeckHouses[d*3+i] == h {
					f(s, d*3+i)
					break
				}
			}
		}
	}
}

// slotPods returns the pods of the slots.
func (x *Index) slotPods(st *stop, slots *roaring.Bitmap) *roaring.Bitmap {
	out := newDense(3 * len(x.s.DeckIDs))
	x.eachPod(st, slots, func(_, pod uint32) { out.set(pod) })
	return out.bitmap()
}

// podCounts returns the count of each pod. Each bitmap adds 1 for each of
// its slots.
func (x *Index) podCounts(st *stop, slotSets []*roaring.Bitmap) []uint16 {
	pods := make([]uint16, 3*len(x.s.DeckIDs))
	for _, bm := range slotSets {
		x.eachPod(st, bm, func(_, pod uint32) {
			if pods[pod] < 1<<16-1 {
				pods[pod]++
			}
		})
	}
	return pods
}

// podSums returns the total of a stat (the printed æmber, the power or the
// armor) of each pod.
// It counts the copies that the deck stat counts (addCardStats). A pod
// total is almost always under 256, so the column takes 1 byte a pod.
func (x *Index) podSums(st *stop, field string) *column {
	key := "ps:" + field + ":" + strconv.FormatInt(x.delta, 10)
	if v, ok := x.cache.get(key); ok {
		return v.(*column)
	}
	weight := make([]int, len(x.s.Prints))
	for i, p := range x.s.Prints {
		if int(p.Card) >= len(x.s.Cards) || p.NonDeck {
			continue
		}
		c := &x.s.Cards[p.Card]
		if c.HasFlag(cardquery.FlagReference) {
			continue
		}
		switch field {
		case statAember:
			weight[i] = c.Aember
		case "power":
			if c.Power != nil && !c.Power.X {
				weight[i] = c.Power.N
			}
		case "armor":
			if c.Power != nil && !c.Power.X {
				weight[i] = c.Armor
			}
		}
	}
	pods := newColumn(3 * len(x.s.DeckIDs))
	x.eachPod(st, x.allSlots, func(slot, pod uint32) {
		if w := weight[x.s.SlotPrint[slot]-1]; w != 0 {
			pods.set(pod, uint16(min(int(pods.at(pod))+w, 1<<16-1)))
		}
	})
	x.cache.put(key, pods)
	return pods
}
