package deckindex

import (
	"cmp"
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-data/cardquery"
	"github.com/dmikalova/keyforge-data/derive"
	"github.com/dmikalova/keyforge-data/query"
)

// The deck fields that are not keyed or numbers.
const (
	FieldName     = "name"
	FieldSet      = "set"
	FieldHouse    = "house"
	FieldAccolade = "accolade"
	FieldCard     = "card"
	FieldType     = "type"
	FieldRarity   = "rarity"
	FieldBonus    = "bonus"
	FieldKeyword  = "keyword"
	FieldTrait    = "trait"
	// FieldRegistered compares the registration time of a deck, a UTC date:
	// registered>=2019-06 (query.KindDate).
	FieldRegistered = "registered"
	// FieldCounter counts the cards that name a counter type:
	// counter:doom, or counter: for any counter (cardquery.FieldCounter).
	FieldCounter = cardquery.FieldCounter
	// FieldPod is the pod group (pod.go): pod(power>=40) is a deck with a
	// pod of 40 or more power. A pod is the copies in one house.
	FieldPod = "pod"
	// FieldHas is a card flag of a copy in the deck: has:anomaly is
	// card(is:anomaly).
	FieldHas = "has"
	// FieldPodBonus is the old field of the largest number of bonus icons
	// of a kind in one pod: podbonus:damage>=5 is pod(bonus:damage>=5).
	FieldPodBonus = "podbonus"
)

// The deck flags (is:).
const (
	FlagMaverick = "maverick"
	FlagLegacy   = "legacy"
	// FlagUnique is a copy that no other copy matches (markUnique).
	FlagUnique    = "unique"
	FlagAnomaly   = "anomaly"
	FlagEnhanced  = "enhanced"
	FlagAccoladed = "accoladed"
	FlagToken     = "token"
	// FlagTwin is a deck of a twin pair: a Dark Tidings evil twin or a
	// Winds of Exchange "Twin of" deck, and its base deck.
	FlagTwin = "twin"
	// FlagMVError is a deck with a copy that has a Master Vault data error
	// (cardquery.FlagMVError), or a copy outside the deck's houses.
	FlagMVError = "mverror"
)

// The directives.
const (
	DirSort = "sort"
	// DirOrder and DirSeed are old directives: the canonical form writes
	// sort:-key and sort:random(N).
	DirOrder = "order"
	DirSeed  = "seed"
	DirLimit = "limit"
)

// numberFields are the deck number fields and their stat keys.
// A hidden field is an old name that the canonical form rewrites (canon):
// it still parses and sorts.
var numberFields = []struct {
	name, alias, stat string
	hidden            bool
}{
	{"mavericks", "mav", statMavericks, true},
	{"legacies", "leg", statLegacies, true},
	{"uniques", "", statUniques, true},
	{"anomalies", "", statAnomalies, true},
	{"enhanced", "enh", statEnhanced, true},
	{"accolades", "", statAccolades, true},
	{FieldAmber, "a", statAember, false},
	{"aember", "", statAember, true},
	{"power", "p", statPower, false},
	{"armor", "ar", statArmor, false},
	{"icons", "", statBonus, true},
}

// SortKeys are the sort keys of the sort panel: the deck columns, each
// count by type and rarity, each count of cards with a keyword, each bonus
// icon total of the deck, and each bonus icon total of the best pod
// (pod().bonus:<icon>).
func (x *Index) SortKeys() []string {
	keys := x.sortValues()
	out := keys[:0]
	for _, k := range keys {
		if icon, ok := strings.CutPrefix(k, FieldPodBonus+":"); ok {
			k = podSortKey(nil, FieldBonus+":"+icon)
		}
		if k != sortPod {
			out = append(out, k)
		}
	}
	return out
}

// sortValues are the values of the sort directive. pod takes a group and
// a key (sort:pod(q).power), and the old podbonus:<icon> is an alias of
// sort:pod().bonus:<icon>.
func (x *Index) sortValues() []string {
	keys := []string{sortRegistered, "name", "set", "random"}
	for _, f := range numberFields {
		keys = append(keys, f.name)
	}
	var stats []string
	for k := range x.s.stats {
		if strings.HasPrefix(k, statType) || strings.HasPrefix(k, statRarity) {
			stats = append(stats, k)
		}
	}
	slices.Sort(stats)
	keys = append(keys, stats...)
	for _, kw := range x.keywords() {
		keys = append(keys, FieldKeyword+":"+kw)
	}
	for _, icon := range x.iconKeys() {
		keys = append(keys, FieldBonus+":"+icon, FieldPodBonus+":"+icon)
	}
	return append(keys, amberPrinted, sortPod)
}

// keywords returns the keywords of the cards in the decks, in the order of
// the keyword list.
func (x *Index) keywords() []string {
	var out []string
	for _, kw := range derive.KeywordNames() {
		if slices.ContainsFunc(x.items, func(it *cardquery.Item) bool {
			_, ok := it.Card.Keywords[kw]
			return ok && !it.NonDeck
		}) {
			out = append(out, kw)
		}
	}
	return out
}

// iconKeys returns the icon keys of a query: the icons with the Æmber icon
// spelled amber. Amber is always a key, also in an index with no icons.
func (x *Index) iconKeys() []string {
	out := []string{iconAmber}
	for _, k := range x.icons() {
		if k != oldIconAmber && k != iconAmber && k != IconHouse {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return append(out, IconHouse)
}

// icons returns the icon keys: the bonus icon kinds, sorted, then IconHouse
// for any house icon.
func (x *Index) icons() []string {
	var icons []string
	for k := range x.s.Bonus {
		icons = append(icons, k)
	}
	slices.Sort(icons)
	return append(icons, IconHouse)
}

// counters returns the counter types of the cards, sorted.
func (x *Index) counters() []string {
	var out []string
	for _, it := range x.items {
		for _, c := range it.Card.Counters {
			if !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	slices.Sort(out)
	return out
}

// deckSchema is the deck query language.
type deckSchema struct {
	fields []query.FieldInfo
	// sub is the schema inside card().
	sub *subSchema
}

func newDeckSchema(x *Index) *deckSchema {
	var houses []string
	for _, h := range x.s.Houses {
		houses = append(houses, h)
		if n := x.s.Labels["houses"][h]; n != "" {
			houses = append(houses, n)
		}
	}
	var types, rarities []string
	for k := range x.s.stats {
		if t, ok := strings.CutPrefix(k, statType); ok {
			types = append(types, t)
		}
		if r, ok := strings.CutPrefix(k, statRarity); ok {
			rarities = append(rarities, r)
		}
	}
	slices.Sort(types)
	slices.Sort(rarities)
	// The old spelling aember of the Æmber icon still parses, and the
	// canonical form writes amber.
	icons := append(x.iconKeys(), oldIconAmber)
	sub := newSubSchema(x, icons)
	fields := []query.FieldInfo{
		{Name: FieldName, Alias: "n", Kind: query.KindName, Bare: true},
		{
			Name: FieldSet, Alias: "s", Kind: query.KindEnum, Values: x.setValues(),
			Canon: cardquery.SetCanon(x.setValues(), x.setNames),
		},
		{Name: FieldHouse, Alias: "h", Kind: query.KindEnum, Values: houses},
		{Name: FieldRegistered, Kind: query.KindDate},
		{Name: FieldPacket, Kind: query.KindEnum, Values: x.packetNames()},
		{Name: FieldAccolade, Alias: "acc", Kind: query.KindText, Counted: true},
		{Name: FieldCard, Alias: "c", Kind: query.KindSub, Sub: sub},
		{Name: fieldCards, Kind: query.KindSub, Sub: sub, Hidden: true},
		{Name: FieldPod, Kind: query.KindSub, Sub: sub},
		{Name: FieldProphecy, Kind: query.KindSub, Sub: prophecySchema{}},
		{
			Name: FieldPodBonus, Alias: "pb", Kind: query.KindKeyed, Values: icons,
			Canon: iconCanon, Hidden: true,
		},
		{Name: FieldType, Alias: "t", Kind: query.KindKeyed, Values: types},
		{Name: FieldRarity, Alias: "r", Kind: query.KindKeyed, Values: rarities},
		{
			Name: FieldBonus, Alias: "b", Kind: query.KindKeyed, Values: icons,
			Canon: iconCanon, Ordered: KeyOrder,
		},
		{Name: FieldKeyword, Alias: "k", Kind: query.KindKeyed, Values: derive.KeywordNames()},
		{Name: FieldTrait, Alias: "tr", Kind: query.KindKeyed},
		{Name: FieldCounter, Kind: query.KindKeyed, Values: x.counters(), AnyValue: true},
		{
			Name: query.FlagField, Kind: query.KindFlag, Counted: true,
			Values: []string{
				FlagMaverick, FlagLegacy, FlagUnique, FlagAnomaly, FlagEnhanced, FlagAccoladed,
				FlagToken, FlagTwin, FlagMVError, FlagMine,
			},
		},
		{Name: FieldHas, Kind: query.KindFlag, Values: sub.is.Values, Hidden: true},
		{Name: FieldMyTag, Kind: query.KindText},
		{Name: FieldMyNote, Kind: query.KindText},
		{Name: FieldTag, Kind: query.KindText, Hidden: true},
		{Name: FieldNote, Kind: query.KindText, Hidden: true},
		{Name: fieldMyTags, Kind: query.KindText, Hidden: true},
		{Name: fieldMyNotes, Kind: query.KindText, Hidden: true},
		{Name: FieldUser, Kind: query.KindText},
		{
			Name: DirSort, Kind: query.KindDirective,
			Values: append(x.sortValues(), sortSeen),
			Canon:  query.CanonOf([]string{sortRegistered, sortSeen}),
			Signed: true, Args: []string{sortRandom},
		},
		{Name: DirOrder, Kind: query.KindDirective, Values: []string{"asc", "desc"}, Hidden: true},
		{Name: DirSeed, Kind: query.KindDirective, Hidden: true},
		{Name: DirLimit, Kind: query.KindDirective},
	}
	for _, f := range numberFields {
		info := query.FieldInfo{
			Name:   f.name,
			Alias:  f.alias,
			Kind:   query.KindNumber,
			Hidden: f.hidden,
		}
		if f.name == FieldAmber {
			info.Parts = []string{PartPrinted}
		}
		fields = append(fields, info)
	}
	pod := newPodSchema(fields, sub)
	for i := range fields {
		switch fields[i].Name {
		case FieldPod:
			fields[i].Sub = pod
		case DirSort:
			fields[i].Groups = map[string]query.Schema{sortPod: pod}
		}
	}
	return &deckSchema{fields: fields, sub: sub}
}

func (s *deckSchema) Field(name string) (query.FieldInfo, bool) {
	for _, f := range s.fields {
		if f.Name == name || f.Alias != "" && f.Alias == name {
			return f, true
		}
	}
	return customField(name)
}

func (s *deckSchema) Fields() []query.FieldInfo { return slices.Clone(s.fields) }

// subSchema is the language inside a card subquery: the card fields of
// one Master Vault card object, and the fields of one copy in one deck
// (is:legacy, amber:, bonus:, pair:).
type subSchema struct {
	cards query.Schema
	// own are the fields of the copy. They replace the card fields of the
	// same name.
	own []query.FieldInfo
	is  query.FieldInfo
}

func newSubSchema(x *Index, icons []string) *subSchema {
	is, _ := x.cards.Field(query.FlagField)
	is.Values = append(slices.Clone(is.Values), FlagLegacy, FlagUnique)
	amber, _ := x.cards.Field(FieldAmber)
	amber.Parts = []string{PartPrinted}
	return &subSchema{
		cards: x.cards,
		is:    is,
		own: []query.FieldInfo{
			is,
			amber,
			{
				Name:    FieldBonus,
				Alias:   "b",
				Kind:    query.KindKeyed,
				Values:  icons,
				Canon:   iconCanon,
				Ordered: KeyOrder,
			},
			{
				Name: fieldIcons, Kind: query.KindKeyed, Values: icons, Canon: iconCanon,
				Hidden: true,
			},
			{Name: fieldBonusOrder, Kind: query.KindText, Hidden: true},
			{Name: FieldPair, Kind: query.KindName},
		},
	}
}

func (s *subSchema) Field(name string) (query.FieldInfo, bool) {
	for _, f := range s.own {
		if f.Name == name || f.Alias != "" && f.Alias == name {
			return f, true
		}
	}
	if name == FieldProphecy {
		// prophecy() parses here only so that the canonical rewrite can
		// say that it is a deck group (canonizer.sub).
		return query.FieldInfo{
			Name: FieldProphecy,
			Kind: query.KindSub,
			Sub:  prophecySchema{},
		}, true
	}
	return s.cards.Field(name)
}

func (s *subSchema) Fields() []query.FieldInfo {
	var out []query.FieldInfo
	for _, f := range s.cards.Fields() {
		own := func(o query.FieldInfo) bool { return o.Name == f.Name }
		if !slices.ContainsFunc(s.own, own) {
			out = append(out, f)
		}
	}
	return append(out, s.own...)
}

// slotTerm reports whether a term of a card subquery tests the copy in the
// deck and not the card object: is:legacy, is:unique, amber:, bonus:, and
// pair:.
func slotTerm(t *query.Term) bool {
	if t.Field == query.FlagField {
		v := query.Normalize(t.Value.Text)
		return v == FlagLegacy || v == FlagUnique
	}
	return t.Field == FieldAmber || t.Field == FieldBonus || t.Field == FieldPair
}

// Parse parses a deck query and rewrites it to the canonical form (ADR
// 0015). Query.Aliases names the old spellings that it rewrote.
func (x *Index) Parse(src string) (*query.Query, error) {
	x.mu.RLock()
	defer x.mu.RUnlock()
	q, err := query.Parse(src, x.schema)
	if err != nil {
		return nil, err
	}
	if err := x.schema.canon(q); err != nil {
		return nil, err
	}
	return q, nil
}

// Schema returns the deck query language, for completions.
func (x *Index) Schema() query.Schema {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return x.schema
}

// CardNames returns the titles of the cards that the decks have, once each,
// sorted by their folded form. A card that is only outside the 36 cards of
// a deck (NonDeck), such as a token, is not in the list. The decks site
// completes these names in card("...").
func (x *Index) CardNames() []string {
	x.mu.RLock()
	defer x.mu.RUnlock()
	inDeck := make([]bool, len(x.s.Cards))
	for _, p := range x.s.Prints {
		if !p.NonDeck && int(p.Card) < len(inDeck) {
			inDeck[p.Card] = true
		}
	}
	seen := map[string]bool{}
	var out []string
	for i, c := range x.s.Cards {
		if !inDeck[i] || c.Title == "" || seen[c.Title] {
			continue
		}
		seen[c.Title] = true
		out = append(out, c.Title)
	}
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(strings.Compare(query.Fold(a), query.Fold(b)), strings.Compare(a, b))
	})
	return out
}
