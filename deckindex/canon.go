package deckindex

import (
	"errors"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-data/cardquery"
	"github.com/dmikalova/keyforge-data/query"
)

// The canonical deck fields of ADR 0015 that replace old fields.
const (
	// FieldAmber is the æmber total of the deck, printed and bonus (icons.go).
	// "aember" is its old name.
	FieldAmber = "amber"
	// FieldMyTag and FieldMyNote are the tags and the notes of the reader.
	FieldMyTag  = "my.tag"
	FieldMyNote = "my.note"
	// fieldMyTags and fieldMyNotes are the plural spellings of my.tag and
	// my.note. A custom field cannot take these names.
	fieldMyTags  = "my.tags"
	fieldMyNotes = "my.notes"
	// userMe is the value of user: for the reader: user:me.
	userMe = "me"
)

// countFlags are the deck flags that also take a count, with their stats:
// card(is:maverick)>=2.
var countFlags = map[string]string{
	FlagMaverick: statMavericks,
	FlagLegacy:   statLegacies,
	FlagUnique:   statUniques,
	FlagAnomaly:  statAnomalies,
	FlagEnhanced: statEnhanced,
}

// flagCounts are the old count fields of the deck flags: mavericks>=2 is
// card(is:maverick)>=2.
var flagCounts = map[string]string{
	"mavericks": FlagMaverick,
	"legacies":  FlagLegacy,
	"uniques":   FlagUnique,
	"anomalies": FlagAnomaly,
	"enhanced":  FlagEnhanced,
}

// fieldCards is the old long alias of card(): cards(...).
const fieldCards = "cards"

// renamed are the old field names that the canonical form renames.
var renamed = map[string]string{
	"aember": FieldAmber,
	"tag":    FieldMyTag,
	"note":   FieldMyNote,

	fieldMyTags:  FieldMyTag,
	fieldMyNotes: FieldMyNote,
}

// liftFields are the card fields that a lone card() term lifts to: the deck
// field of the same name counts the copies that have the value.
var liftFields = map[string]bool{
	FieldType:    true,
	FieldRarity:  true,
	FieldKeyword: true,
	FieldTrait:   true,
	FieldCounter: true,
}

// canonizer rewrites a deck query to its canonical form (ADR 0015) and
// notes the old spellings that it rewrote.
type canonizer struct {
	schema  *deckSchema
	aliases []string
	// src is the query string, for the old forms that parse again.
	src string
}

// canon rewrites q to its canonical form. It sets q.Aliases to the old
// spellings that the rewrite replaced.
func (s *deckSchema) canon(q *query.Query) error {
	c := &canonizer{schema: s, src: q.Source}
	if q.Root != nil {
		root, err := c.node(q.Root)
		if err != nil {
			return err
		}
		q.Root = root
	}
	if err := c.directives(q); err != nil {
		return err
	}
	q.Aliases = c.aliases
	return nil
}

func (c *canonizer) note(alias string) { c.aliases = append(c.aliases, alias) }

func (c *canonizer) node(n query.Node) (query.Node, error) {
	var err error
	switch n := n.(type) {
	case *query.And:
		err = c.children(n.Children)
	case *query.Or:
		err = c.children(n.Children)
	case *query.Not:
		n.Child, err = c.node(n.Child)
	case *query.Term:
		return c.term(n)
	case *query.Sub:
		return c.sub(n)
	}
	return n, err
}

func (c *canonizer) children(nodes []query.Node) error {
	for i, ch := range nodes {
		n, err := c.node(ch)
		if err != nil {
			return err
		}
		nodes[i] = n
	}
	return nil
}

func (c *canonizer) term(t *query.Term) (query.Node, error) {
	if to, ok := renamed[t.Field]; ok {
		c.note(t.Field)
		t.Field = to
	}
	if flag, ok := flagCounts[t.Field]; ok {
		c.note(t.Field)
		return flagCount(flag, t.Op, t.Value, t.Pos), nil
	}
	switch t.Field {
	case FieldHas:
		c.note(FieldHas)
		sub := hasSub(t.Value.Text)
		sub.Pos = t.Pos
		return negated(t.Op, c.lift(sub), t.Pos), nil
	case "accolades":
		c.note(t.Field)
		return accoladeCount(t.Op, t.Value, t.Pos), nil
	case fieldIcons:
		c.note(t.Field)
		t.Field = FieldBonus
	case FieldBonus:
		if t.Key == KeyOrder {
			// An order is of the icons of one card.
			return &query.Sub{Field: FieldCard, Child: t, Pos: t.Pos}, nil
		}
	case FieldPodBonus:
		c.note(t.Field)
		t.Field = FieldBonus
		return &query.Sub{Field: FieldPod, Child: t, Pos: t.Pos}, nil
	case FieldUser:
		if query.Normalize(t.Value.Text) == userMe {
			t.Value = query.Value{Text: userMe}
		}
	case query.FlagField:
		return c.flag(t)
	}
	return t, nil
}

// flag rewrites a term of is:.
func (c *canonizer) flag(t *query.Term) (query.Node, error) {
	if t.Key != "" {
		if _, ok := countFlags[t.Key]; !ok {
			return nil, &query.Error{Pos: t.Pos, Msg: "is:" + t.Key + " takes no count"}
		}
		if t.Value.X {
			return nil, &query.Error{Pos: t.Pos, Msg: "is:" + t.Key + " takes a number"}
		}
		return flagCount(t.Key, t.Op, t.Value, t.Pos), nil
	}
	switch query.Normalize(t.Value.Text) {
	case FlagAccoladed:
		c.note("is:" + FlagAccoladed)
		has := &query.Term{Field: FieldAccolade, Op: query.OpHas, Pos: t.Pos}
		return negated(t.Op, has, t.Pos), nil
	case FlagMine:
		c.note("is:" + FlagMine)
		me := &query.Term{
			Field: FieldUser,
			Op:    query.OpHas,
			Value: query.Value{Text: userMe},
			Pos:   t.Pos,
		}
		return negated(t.Op, me, t.Pos), nil
	}
	return t, nil
}

// sub rewrites the child of a subquery, then lifts a lone card condition
// out of card().
func (c *canonizer) sub(n *query.Sub) (query.Node, error) {
	if n.Field == fieldCards {
		c.note(fieldCards)
		n.Field = FieldCard
	}
	if p := findSub(n.Child, FieldProphecy); p != nil {
		return nil, &query.Error{
			Pos: p.Pos,
			Msg: "prophecy() is a deck group: put it outside " + n.Field + "()",
		}
	}
	if n.Field == FieldPod && n.Op != "" {
		return c.oldPod(n)
	}
	var err error
	if n.Child, err = c.cardNames(n.Child); err != nil {
		return nil, err
	}
	if n.Field != FieldCard {
		return n, nil
	}
	if p, ok := pairProphecy(n); ok {
		c.note(FieldPair)
		return p, nil
	}
	return c.lift(n), nil
}

// oldPodAlias is the alias that the counts note for the old pod(q)>=n.
const oldPodAlias = "pod()>="

// oldPod rewrites the old pod(q)>=n, a pod with n copies that meet the card
// query q, to pod(card(q)>=n). The child parses again as a card query: in
// pod(), type:creature is a count of the pod, and in card() a card field.
func (c *canonizer) oldPod(n *query.Sub) (query.Node, error) {
	sp := n.Child.Span()
	if sp.Start < 0 || sp.End > len(c.src) || sp.Start >= sp.End {
		return n, nil
	}
	cq, err := query.Parse(c.src[sp.Start:sp.End], c.schema.sub)
	if err != nil {
		if qe, ok := errors.AsType[*query.Error](err); ok {
			qe.Pos.Start += sp.Start
			qe.Pos.End += sp.Start
		}
		return nil, err
	}
	if cq.Root == nil {
		return n, nil
	}
	c.note(oldPodAlias)
	child, err := c.cardNames(cq.Root)
	if err != nil {
		return nil, err
	}
	card := &query.Sub{Field: FieldCard, Child: child, Op: n.Op, Count: n.Count, Pos: n.Pos}
	return &query.Sub{Field: FieldPod, Child: card, Pos: n.Pos}, nil
}

// findSub returns the first subquery of the field in n, or nil.
func findSub(n query.Node, field string) *query.Sub {
	switch n := n.(type) {
	case *query.And:
		for _, ch := range n.Children {
			if s := findSub(ch, field); s != nil {
				return s
			}
		}
	case *query.Or:
		for _, ch := range n.Children {
			if s := findSub(ch, field); s != nil {
				return s
			}
		}
	case *query.Not:
		return findSub(n.Child, field)
	case *query.Sub:
		if n.Field == field {
			return n
		}
		return findSub(n.Child, field)
	}
	return nil
}

// cardNames rewrites the old card fields in the child of a subquery:
// card(aember=2) is card(amber=2), and card(icons:draw) is card(bonus:draw).
func (c *canonizer) cardNames(n query.Node) (query.Node, error) {
	var err error
	switch n := n.(type) {
	case *query.And:
		err = c.allCardNames(n.Children)
	case *query.Or:
		err = c.allCardNames(n.Children)
		n.List = n.List && oneField(n.Children)
	case *query.Not:
		n.Child, err = c.cardNames(n.Child)
	case *query.Sub:
		n.Child, err = c.cardNames(n.Child)
	case *query.Term:
		switch n.Field {
		case cardquery.OldAmber:
			c.note(n.Field)
			n.Field = FieldAmber
		case fieldIcons:
			c.note(n.Field)
			iconsTerm(n)
		case fieldBonusOrder:
			c.note(n.Field)
			return c.bonusOrder(n)
		}
	}
	return n, err
}

func (c *canonizer) allCardNames(nodes []query.Node) error {
	for i, ch := range nodes {
		n, err := c.cardNames(ch)
		if err != nil {
			return err
		}
		nodes[i] = n
	}
	return nil
}

// oneField reports whether the nodes are terms of one field, so a comma
// list can write them.
func oneField(nodes []query.Node) bool {
	field := ""
	for _, n := range nodes {
		t, ok := n.(*query.Term)
		if !ok || field != "" && t.Field != field {
			return false
		}
		field = t.Field
	}
	return true
}

// iconsTerm rewrites a term of the old icons: field. It counted the printed
// and the bonus icons, and only Æmber is a printed icon.
func iconsTerm(t *query.Term) {
	if t.Key != iconAmber {
		t.Field = FieldBonus
		return
	}
	t.Field, t.Key = FieldAmber, ""
	if t.Value.Text == "" {
		t.Op, t.Value = query.OpGe, query.Value{Text: "1", Num: 1}
	}
}

// bonusOrder rewrites the old bonusorder:"a,b" to bonus:order:a,b. The old
// field matched only these icons. The new key allows other icons too.
func (c *canonizer) bonusOrder(t *query.Term) (query.Node, error) {
	var keys []string
	for k := range strings.SplitSeq(t.Value.Text, ",") {
		if k = query.Normalize(k); k != "" {
			keys = append(keys, amberIcon(k))
		}
	}
	if len(keys) == 0 {
		return nil, &query.Error{
			Pos: t.Pos,
			Msg: "expected icons after " + FieldBonus + ":" + KeyOrder + ":",
		}
	}
	return negated(t.Op, &query.Term{
		Field: FieldBonus, Key: KeyOrder, Op: query.OpHas, Pos: t.Pos,
		Value: query.Value{Text: strings.Join(keys, ","), List: true},
	}, t.Pos), nil
}

// lift returns the deck term of a card() with one condition, or n. Only a
// condition whose deck field counts the same copies lifts.
func (c *canonizer) lift(n *query.Sub) query.Node {
	t, ok := n.Child.(*query.Term)
	if !ok || t.Op != query.OpHas {
		return n
	}
	count := query.Value{Text: strconv.Itoa(n.Count), Num: n.Count}
	if n.Op == "" {
		count = query.Value{}
	}
	switch {
	case t.Field == query.FlagField && t.Key == "":
		flag := query.Normalize(t.Value.Text)
		if _, ok := countFlags[flag]; !ok {
			return n
		}
		if n.Op == "" {
			return &query.Term{
				Field: query.FlagField,
				Op:    query.OpHas,
				Value: query.Value{Text: flag},
				Pos:   n.Pos,
			}
		}
		return flagCount(flag, n.Op, count, n.Pos)
	case liftFields[t.Field]:
		key := t.Key
		if t.Key == "" {
			key = t.Value.Text
		} else if t.Value.Text != "" {
			// keyword:assault>=2 inside card() tests the card, not a count.
			return n
		}
		f, ok := c.schema.Field(t.Field)
		// A bare counter: has no key, and its field takes any value.
		anyValue := key == "" && f.AnyValue
		if !ok || len(f.Values) > 0 && !hasValue(f.Values, key) && !anyValue {
			return n
		}
		out := &query.Term{Field: t.Field, Key: key, Op: query.OpHas, Pos: n.Pos}
		if n.Op != "" && !atLeastOne(n.Op, n.Count) {
			out.Op, out.Value = n.Op, count
		}
		return out
	}
	return n
}

// flagCount returns the canonical form of a count of a flag: is:flag for 1
// or more, -is:flag for none, else card(is:flag) with the count. The count
// stays in card(), so a reader can add more card conditions to it.
func flagCount(flag string, op query.Op, v query.Value, pos query.Span) query.Node {
	plain := &query.Term{
		Field: query.FlagField,
		Op:    query.OpHas,
		Value: query.Value{Text: flag},
		Pos:   pos,
	}
	switch {
	case v.Range:
		bound := func(op query.Op, n int) query.Node {
			return flagCount(flag, op, query.Value{Text: strconv.Itoa(n), Num: n}, pos)
		}
		return &query.And{
			Children: []query.Node{bound(query.OpGe, v.Num), bound(query.OpLe, v.Hi)},
			Pos:      pos,
		}
	case atLeastOne(op, v.Num):
		return plain
	case none(op, v.Num):
		return &query.Not{Child: plain, Pos: pos}
	}
	return &query.Sub{Field: FieldCard, Child: plain, Op: op, Count: v.Num, Pos: pos}
}

// accoladeCount returns the canonical term of an old accolades count.
func accoladeCount(op query.Op, v query.Value, pos query.Span) query.Node {
	anyAcc := &query.Term{Field: FieldAccolade, Op: query.OpHas, Pos: pos}
	cmp := func(op query.Op, n int) *query.Term {
		return &query.Term{
			Field: FieldAccolade,
			Op:    op,
			Value: query.Value{Text: strconv.Itoa(n), Num: n},
			Pos:   pos,
		}
	}
	switch {
	case v.Range:
		return &query.And{
			Children: []query.Node{cmp(query.OpGe, v.Num), cmp(query.OpLe, v.Hi)},
			Pos:      pos,
		}
	case atLeastOne(op, v.Num):
		return anyAcc
	case none(op, v.Num):
		return &query.Not{Child: anyAcc, Pos: pos}
	case op == query.OpHas || op == query.OpEq:
		return &query.And{
			Children: []query.Node{cmp(query.OpGe, v.Num), cmp(query.OpLe, v.Num)},
			Pos:      pos,
		}
	case op == query.OpNe:
		return &query.Not{
			Child: &query.And{
				Children: []query.Node{cmp(query.OpGe, v.Num), cmp(query.OpLe, v.Num)},
				Pos:      pos,
			},
			Pos: pos,
		}
	}
	return cmp(op, v.Num)
}

// atLeastOne reports whether a count test means "1 or more".
func atLeastOne(op query.Op, n int) bool {
	return op == query.OpGe && n == 1 || op == query.OpGt && n == 0
}

// none reports whether a count test means "0".
func none(op query.Op, n int) bool {
	return (op == query.OpHas || op == query.OpEq) && n == 0 ||
		op == query.OpLt && n == 1 || op == query.OpLe && n == 0
}

// negated wraps n in a Not for a "!=" term.
func negated(op query.Op, n query.Node, pos query.Span) query.Node {
	if op == query.OpNe {
		return &query.Not{Child: n, Pos: pos}
	}
	return n
}

func hasValue(values []string, v string) bool {
	want := query.Normalize(v)
	for _, s := range values {
		if query.Normalize(s) == want {
			return true
		}
	}
	return false
}
