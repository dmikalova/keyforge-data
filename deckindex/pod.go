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
		bm = x.and(st, n.Children, x.allPods, x.pods)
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

// printPod returns the house index of the deck house of a print, or -1.
func (x *Index) printPod(pi uint16) int16 {
	if int(pi) < len(x.s.Prints) {
		if h, ok := x.houseIdx[x.s.Prints[pi].DeckHouse]; ok {
			return int16(h)
		}
	}
	return -1
}

// podLayout has the pod of each slot of each deck, without a read of the
// print of the slot.
//
// The copies of a deck are in the order of its three houses, and the
// copies outside the houses come last. So a deck has a layout: the slot
// after the last copy of each pod, and the slot after the last copy of the
// deck. The full catalog has few layouts, for example 12, 24, 36 and 37.
type podLayout struct {
	// code is the layout of each deck in ends, or podMixed.
	code []uint8
	ends [][4]uint8
	// house is the house index of the deck house of each print, or -1.
	house []int16
}

// podMixed marks a deck whose copies are not in the order of its houses:
// the pod of a slot comes from its print.
const podMixed = 0xff

// newPodLayout makes the pod layout of the decks from their slot prints.
func (x *Index) newPodLayout() *podLayout {
	n := len(x.s.DeckIDs)
	l := &podLayout{code: make([]uint8, n, n+n/16)}
	x.eachDeck(func(d uint32, prints []uint16) { l.set(x, d, prints) })
	return l
}

// set sets the layout of deck d from its slot prints: a print plus 1 for
// each slot, or 0.
func (l *podLayout) set(x *Index, d uint32, prints []uint16) {
	for len(l.house) < len(x.s.Prints) {
		l.house = append(l.house, x.printPod(uint16(len(l.house))))
	}
	for int(d) >= len(l.code) {
		l.code = append(l.code, podMixed)
	}
	l.code[d] = podMixed
	h := x.s.DeckHouses[d*3 : d*3+3]
	var n [4]uint8
	last, gap := 0, false
	for _, p := range prints {
		if p == 0 {
			gap = true
			continue
		}
		pod := 3
		if int(p) <= len(l.house) {
			switch hp := l.house[p-1]; {
			case hp < 0:
			case uint8(hp) == h[0]:
				pod = 0
			case uint8(hp) == h[1]:
				pod = 1
			case uint8(hp) == h[2]:
				pod = 2
			}
		}
		if gap || pod < last {
			return
		}
		last = pod
		n[pod]++
	}
	pods := n[0] + n[1] + n[2]
	ends := [4]uint8{n[0], n[0] + n[1], pods, pods + n[3]}
	// Most decks have the layout of the deck before them.
	if d > 0 {
		if c := l.code[d-1]; c != podMixed && l.ends[c] == ends {
			l.code[d] = c
			return
		}
	}
	i := slices.Index(l.ends, ends)
	if i < 0 && len(l.ends) < podMixed {
		i = len(l.ends)
		l.ends = append(l.ends, ends)
	}
	if i >= 0 {
		l.code[d] = uint8(i)
	}
}

// slotPod returns the pod of a slot. ok is false for a slot without a
// print and for a copy outside the three houses, such as a token.
func (x *Index) slotPod(slot uint32) (pod uint32, ok bool) {
	l := x.layout
	d := slot / Stride
	if l == nil || int(d) >= len(l.code) {
		return x.mixedPod(slot)
	}
	code := l.code[d]
	if code == podMixed {
		return x.mixedPod(slot)
	}
	e := &l.ends[code]
	switch i := uint8(slot - d*Stride); {
	case i < e[0]:
		return d * 3, true
	case i < e[1]:
		return d*3 + 1, true
	case i < e[2]:
		return d*3 + 2, true
	}
	return 0, false
}

// mixedPod returns the pod of a slot from its print.
func (x *Index) mixedPod(slot uint32) (pod uint32, ok bool) {
	p := x.slotPrint(slot)
	if p == 0 {
		return 0, false
	}
	h := x.printPod(p - 1)
	d := slot / Stride
	for i := range uint32(3) {
		if h >= 0 && x.s.DeckHouses[d*3+i] == uint8(h) {
			return d*3 + i, true
		}
	}
	return 0, false
}

// eachDeck calls f with the slot prints of each deck (a print plus 1), in
// the order of the decks. f must not keep the prints.
func (x *Index) eachDeck(f func(d uint32, prints []uint16)) {
	n := uint32(len(x.s.DeckIDs))
	if sp := x.s.SlotPrint; sp != nil {
		for d := range n {
			f(d, sp[d*Stride:(d+1)*Stride])
		}
		return
	}
	if x.chunks == nil {
		return
	}
	// A deck can start in one chunk and end in the next: buf keeps the
	// slots of the last chunk that no deck had yet.
	buf := make([]uint16, chunkSize+Stride)
	d, kept := uint32(0), 0
	for k := range x.chunks.chunks {
		x.chunks.decodeTo(k, buf[kept:kept+chunkSize])
		have, at := kept+chunkSize, 0
		for ; at+Stride <= have && d < n; at, d = at+Stride, d+1 {
			f(d, buf[at:at+Stride])
		}
		kept = copy(buf, buf[at:have])
	}
}

// eachPod calls f with the pod of each slot of slots. A copy outside the
// three houses, such as a token, is in no pod.
func (x *Index) eachPod(st *stop, slots *roaring.Bitmap, f func(slot, pod uint32)) {
	buf := make([]uint32, 4096)
	it := slots.ManyIterator()
	for k := it.NextMany(buf); k > 0; k = it.NextMany(buf) {
		st.tick(k)
		for _, s := range buf[:k] {
			if pod, ok := x.slotPod(s); ok {
				f(s, pod)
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
	// The entries of a print have the same weight, so the pass reads no
	// slot of a print without a weight.
	x.chunks.walk(func(p uint16, base uint32, vals []uint16) {
		if int(p) >= len(weight) || weight[p] == 0 {
			return
		}
		st.tick(len(vals))
		for _, v := range vals {
			if pod, ok := x.slotPod(base | uint32(v)); ok {
				pods.set(pod, uint16(min(int(pods.at(pod))+weight[p], 1<<16-1)))
			}
		}
	})
	x.cache.put(key, pods)
	return pods
}
