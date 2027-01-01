package query

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Error is a parse error at a place in the query.
type Error struct {
	Pos Span
	Msg string
	// Suggest is a "did you mean" value. It can be empty.
	Suggest string
}

func (e *Error) Error() string {
	s := fmt.Sprintf("%s (at %d)", e.Msg, e.Pos.Start)
	if e.Suggest != "" {
		s += fmt.Sprintf("; did you mean %q?", e.Suggest)
	}
	return s
}

// NumberField is the field that "#" names.
const NumberField = "number"

// FlagField is the name of the flag field.
const FlagField = "is"

// Parse parses a query with the fields of the schema.
//
// Parse accepts some mistakes of a typed query, and the canonical form
// (Query.String) shows the fix:
//
//   - A space after the operator, or around it: "set: men" and
//     "power >= 3" are "set:men" and "power>=3". A phone adds the space
//     after the colon.
//   - A "(" without its ")": the end of the query closes it.
//   - A ")" without its "(": the parser drops it.
//   - An "and" without a term before it.
//   - An empty value in a comma list: "is:anomaly,maverick," is
//     "is:anomaly,maverick".
//
// The bare words right after a name term are part of the name:
// "name:scrivener favian set:men" is `name:"scrivener favian" set:men`
// (joinName).
func Parse(src string, schema Schema) (*Query, error) {
	p := &parser{toks: dropStrayClose(lex(src)), schema: schema, src: src}
	q := &Query{Source: src}
	for p.peek().kind == tokAnd {
		p.next() // a stray "and" (parser.and)
	}
	if p.peek().kind == tokEOF {
		return q, nil
	}
	root, err := p.or(0)
	if err != nil {
		return nil, err
	}
	if t := p.peek(); t.kind != tokEOF {
		return nil, &Error{Pos: t.pos, Msg: fmt.Sprintf("unexpected %q", t.text)}
	}
	q.Root = liftDirectives(root, &q.Directives)
	return q, nil
}

type parser struct {
	toks   []token
	i      int
	schema Schema
	src    string
}

func (p *parser) peek() token { return p.toks[p.i] }

func (p *parser) next() token {
	t := p.toks[p.i]
	if t.kind != tokEOF {
		p.i++
	}
	return t
}

func (p *parser) or(depth int) (Node, error) {
	first, err := p.and(depth)
	if err != nil {
		return nil, err
	}
	children := []Node{first}
	for p.peek().kind == tokOr {
		p.next()
		n, err := p.and(depth)
		if err != nil {
			return nil, err
		}
		children = append(children, n)
	}
	if len(children) == 1 {
		return first, nil
	}
	return &Or{Children: flattenOr(children), Pos: spanOf(children)}, nil
}

func (p *parser) and(depth int) (Node, error) {
	var children []Node
	for {
		t := p.peek()
		switch t.kind {
		case tokEOF, tokOr, tokRParen:
			if len(children) == 0 {
				return nil, &Error{Pos: t.pos, Msg: "expected a term"}
			}
			if len(children) == 1 {
				return children[0], nil
			}
			return &And{Children: flattenAnd(children), Pos: spanOf(children)}, nil
		case tokAnd:
			// An "and" without a term before it adds nothing: a site that
			// cuts the first term out of "a and b" leaves "and b".
			p.next()
			continue
		}
		n, err := p.unary(depth)
		if err != nil {
			return nil, err
		}
		children = append(children, n)
	}
}

func (p *parser) unary(depth int) (Node, error) {
	t := p.peek()
	if t.kind == tokNot {
		p.next()
		child, err := p.unary(depth)
		if err != nil {
			return nil, err
		}
		return &Not{Child: child, Pos: Span{t.pos.Start, child.Span().End}}, nil
	}
	return p.primary(depth)
}

// maxDepth limits nested parentheses.
const maxDepth = 64

func (p *parser) primary(depth int) (Node, error) {
	t := p.next()
	switch t.kind {
	case tokLParen:
		if depth >= maxDepth {
			return nil, &Error{Pos: t.pos, Msg: "too many nested parentheses"}
		}
		n, err := p.or(depth + 1)
		if err != nil {
			return nil, err
		}
		if _, ok := p.closeParen(); !ok {
			return nil, &Error{Pos: t.pos, Msg: `"(" has no matching ")"`}
		}
		return n, nil
	case tokWord:
		if f, ok := p.subStart(t); ok {
			return p.sub(t, f, depth)
		}
		n, err := p.word(p.joinSpaced(t))
		if err != nil {
			return nil, err
		}
		return p.joinName(n), nil
	case tokError:
		return nil, &Error{Pos: t.pos, Msg: "a quote has no closing quote"}
	case tokRParen:
		return nil, &Error{Pos: t.pos, Msg: `")" has no matching "("`}
	default:
		return nil, &Error{Pos: t.pos, Msg: "expected a term"}
	}
}

// word parses a word token into a term or a bare word.
func (p *parser) word(t token) (Node, error) {
	if strings.HasPrefix(t.text, "#") && (len(t.quoted) == 0 || !t.quoted[0]) {
		return p.term(t, NumberField, 1)
	}
	end := 0
	for end < len(t.text) && !t.quoted[end] &&
		(isNameByte(t.text[end]) || end > 0 && t.text[end] == '.') {
		end++
	}
	if end >= len(MyPrefix) && strings.EqualFold(t.text[:len(MyPrefix)], MyPrefix) {
		end = myNameEnd(t, len(MyPrefix))
	}
	if end == 0 || end == len(t.text) || t.quoted[end] || !isOpByte(t.text[end]) {
		return &Word{Text: t.text, Quoted: t.anyQuoted, Pos: t.pos}, nil
	}
	return p.term(t, t.text[:end], end)
}

// term parses `field op value`, where the op starts at byte at of the token.
func (p *parser) term(t token, name string, at int) (Node, error) {
	f, ok := p.lookup(name)
	if cands := p.prefixFields(strings.ToLower(name)); !ok && len(cands) > 1 {
		names := make([]string, 0, len(cands))
		for _, c := range cands {
			names = append(names, c.Name)
		}
		return nil, &Error{
			Pos: Span{t.pos.Start, t.pos.Start + len(name)},
			Msg: fmt.Sprintf("%q can be more than one field: %s", name, strings.Join(names, ", ")),
		}
	}
	if !ok {
		return nil, &Error{
			Pos:     Span{t.pos.Start, t.pos.Start + len(name)},
			Msg:     fmt.Sprintf("unknown field %q", name),
			Suggest: closest(name, p.fieldNames()),
		}
	}
	op, n := readOp(t.text[at:])
	if f.Kind == KindNumber && f.Name == NumberField && at == 1 && n == 0 {
		op = OpHas // "#001"
	} else if n == 0 {
		return nil, &Error{Pos: t.pos, Msg: "expected an operator after " + name}
	}
	// "power:>=3" is "power>=3": people type the colon out of habit.
	if op == OpHas && colonOp(f) {
		if op2, n2 := readOp(t.text[at+n:]); n2 > 0 && op2 != OpHas {
			op, n = op2, n+n2
		}
	}
	valStart := at + n
	if keys, ok := orderedList(t, f, op, valStart); ok {
		return ordered(t, f, keys)
	}
	if listable(f, op) {
		if parts := splitList(t, valStart); len(parts) > 1 {
			return list(t, f, op, parts)
		}
	}
	text := t.text[valStart:]
	quoted := slices.Contains(t.quoted[valStart:], true) || (t.anyQuoted && text == "")
	sign := ""
	if f.Kind == KindDirective && f.Signed && !quoted && strings.HasPrefix(text, "-") {
		sign, text = "-", text[1:]
	}
	term, err := value(t, f, op, text, quoted)
	if err != nil {
		return nil, err
	}
	if f.Kind == KindDirective {
		return p.directive(t, f, sign+term.Value.Text)
	}
	return term, nil
}

// directive makes the node of a directive term, with the argument in the
// parentheses right after the token when the value takes one.
func (p *parser) directive(t token, f FieldInfo, v string) (Node, error) {
	d := Directive{Name: f.Name, Value: v, Pos: t.pos}
	next := p.peek()
	if next.kind != tokLParen || next.pos.Start != t.pos.End {
		return &directiveNode{d}, nil
	}
	if g, ok := f.Groups[strings.TrimPrefix(v, "-")]; ok {
		return p.groupDirective(d, g)
	}
	if !slices.Contains(f.Args, strings.TrimPrefix(v, "-")) {
		return nil, &Error{Pos: next.pos, Msg: f.Name + ":" + v + " takes no argument"}
	}
	p.next()
	arg := p.next()
	if arg.kind != tokWord || arg.anyQuoted || !IsArg(arg.text) {
		return nil, &Error{
			Pos: arg.pos,
			Msg: "expected a number or a word in " + f.Name + ":" + v + "()",
		}
	}
	end, ok := p.closeParen()
	if !ok {
		return nil, &Error{Pos: next.pos, Msg: `"(" has no matching ")"`}
	}
	d.Arg = strings.ToLower(arg.text)
	d.Pos.End = end.pos.End
	return &directiveNode{d}, nil
}

// groupDirective parses the rest of a directive whose value takes a group
// and a key after a dot, such as sort:pod(card(trait:giant)).power. The
// group can be empty: sort:pod().power.
func (p *parser) groupDirective(d Directive, g Schema) (Node, error) {
	open := p.next()
	if p.peek().kind != tokRParen {
		outer := p.schema
		p.schema = g
		child, err := p.or(1)
		p.schema = outer
		if err != nil {
			return nil, err
		}
		var dirs []Directive
		d.Group = liftDirectives(child, &dirs)
		if len(dirs) > 0 {
			return nil, &Error{
				Pos: dirs[0].Pos,
				Msg: "a directive cannot be in " + d.Name + ":" + d.Value + "()",
			}
		}
	}
	closing, ok := p.closeParen()
	if !ok {
		return nil, &Error{Pos: open.pos, Msg: `"(" has no matching ")"`}
	}
	key := p.peek()
	text, dot := strings.CutPrefix(key.text, ".")
	if key.kind != tokWord || key.pos.Start != closing.pos.End || !dot || text == "" ||
		key.anyQuoted {
		return nil, &Error{
			Pos: Span{d.Pos.Start, closing.pos.End},
			Msg: d.Name + ":" + d.Value + "() takes a key after a dot, like " + d.Name + ":" + d.Value + "().power",
		}
	}
	p.next()
	d.Key = strings.ToLower(text)
	d.Pos.End = key.pos.End
	return &directiveNode{d}, nil
}

// maxArg is the most characters of a directive argument.
const maxArg = 32

// IsArg reports whether s is a directive argument: a short word of name
// characters and hyphens.
func IsArg(s string) bool {
	if s == "" || utf8.RuneCountInString(s) > maxArg {
		return false
	}
	for _, r := range s {
		if !NameRune(r) && r != '-' {
			return false
		}
	}
	return true
}

// value parses one value of a term.
func value(t token, f FieldInfo, op Op, text string, quoted bool) (*Term, error) {
	term := &Term{Field: f.Name, Op: op, Pos: t.pos}
	if f.AnyValue && op == OpHas && text == "" && !quoted {
		return term, nil
	}
	if f.Counted {
		if ok, err := countValue(t, f, op, text, term); ok || err != nil {
			return term, err
		}
	}
	switch f.Kind {
	case KindText, KindName:
		if op != OpHas && op != OpEq && op != OpNe {
			return nil, opError(t, f, op)
		}
		term.Value = Value{Text: text, Quoted: quoted}
	case KindEnum, KindFlag, KindDirective:
		if op != OpHas && op != OpEq && op != OpNe {
			return nil, opError(t, f, op)
		}
		v, err := enumValue(t, f, text)
		if err != nil {
			return nil, err
		}
		// Quotes do not change the match of an enum value, so the term
		// does not keep them: h:"star alliance" and h:star-alliance are one
		// term, and String quotes a value with a space.
		term.Value = Value{Text: v}
	case KindNumber:
		if ok, err := partValue(t, f, op, text, term); ok || err != nil {
			return term, err
		}
		v, err := numberValue(t, f, op, text)
		if err != nil {
			return nil, err
		}
		term.Value = v
		if f.AtLeast {
			term.Op = atLeast(op, v)
		}
	case KindDate:
		v, err := dateValue(t, f, op, text)
		if err != nil {
			return nil, err
		}
		term.Value = v
	case KindKeyed:
		if err := keyedValue(t, f, op, text, term); err != nil {
			return nil, err
		}
	}
	return term, nil
}

// countValue parses the count of a Counted field: "accolade>=2", or
// "is:maverick>=2" with the flag in Key. It returns false for a term that
// is not a count.
func countValue(t token, f FieldInfo, op Op, text string, term *Term) (bool, error) {
	switch f.Kind {
	case KindText, KindName:
		if op != OpLt && op != OpLe && op != OpGt && op != OpGe {
			return false, nil
		}
		v, err := numberValue(t, f, op, text)
		term.Value = v
		return true, err
	case KindFlag:
		end := strings.IndexFunc(text, func(r rune) bool { return r < 0x80 && isOpByte(byte(r)) })
		if op != OpHas || end <= 0 {
			return false, nil
		}
		flag, err := enumValue(t, f, text[:end])
		if err != nil {
			return true, err
		}
		op2, n := readOp(text[end:])
		if n == 0 {
			return true, &Error{Pos: t.pos, Msg: "expected an operator after " + flag}
		}
		v, err := numberValue(t, f, op2, text[end+n:])
		term.Key, term.Op, term.Value = flag, atLeast(op2, v), v
		return true, err
	}
	return false, nil
}

// listable reports whether a term of the field can have a comma list of
// values: an enum or a flag with ":" or "=", or the keys of a keyed field
// with ":".
func listable(f FieldInfo, op Op) bool {
	switch f.Kind {
	case KindEnum, KindFlag:
		return op == OpHas || op == OpEq
	case KindKeyed:
		return op == OpHas
	default:
		return false
	}
}

// listPart is one value of a comma list.
type listPart struct {
	text   string
	quoted bool
}

// splitList splits the value of a term, from byte start of the token, at the
// commas outside quotes.
func splitList(t token, start int) []listPart {
	var out []listPart
	var cur listPart
	for i := start; i < len(t.text); i++ {
		if t.text[i] == ',' && !t.quoted[i] {
			out = append(out, cur)
			cur = listPart{}
			continue
		}
		cur.text += string(t.text[i])
		cur.quoted = cur.quoted || t.quoted[i]
	}
	return append(out, cur)
}

// list parses a comma list into an OR of terms: "set:aoa,wc" matches a card
// in AoA or in WC. A keyed field takes only keys in a list.
func list(t token, f FieldInfo, op Op, parts []listPart) (Node, error) {
	or := &Or{Pos: t.pos, List: true}
	for _, part := range parts {
		if part.text == "" && !part.quoted {
			// A doubled or a trailing comma adds nothing.
			continue
		}
		term, err := value(t, f, op, part.text, part.quoted)
		if err != nil {
			return nil, err
		}
		if f.Kind == KindKeyed && (term.Op != op || term.Value.Text != "") {
			return nil, &Error{Pos: t.pos, Msg: "a list of " + f.Name + " values takes only keys"}
		}
		if f.Kind == KindFlag && term.Key != "" {
			return nil, &Error{Pos: t.pos, Msg: "a list of " + f.Name + " values takes no count"}
		}
		or.Children = append(or.Children, term)
	}
	switch len(or.Children) {
	case 0:
		return nil, &Error{Pos: t.pos, Msg: "expected a value for " + f.Name}
	case 1:
		return or.Children[0], nil
	}
	return or, nil
}

// orderedList returns the text after the Ordered key of a keyed field:
// "capture,draw" of bonus:order:capture,draw.
func orderedList(t token, f FieldInfo, op Op, start int) (string, bool) {
	if f.Ordered == "" || op != OpHas {
		return "", false
	}
	head := f.Ordered + string(OpHas)
	text := t.text[start:]
	if len(text) < len(head) || !strings.EqualFold(text[:len(head)], head) {
		return "", false
	}
	return text[len(head):], true
}

// ordered parses the keys of an ordered list. A space after a comma and a
// doubled comma change nothing.
func ordered(t token, f FieldInfo, text string) (Node, error) {
	var keys []string
	for k := range strings.SplitSeq(text, ",") {
		if k = strings.TrimSpace(k); k == "" {
			continue
		}
		key, err := enumValue(t, f, k)
		if err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return nil, &Error{
			Pos: t.pos,
			Msg: "expected values after " + f.Name + ":" + f.Ordered + ":",
		}
	}
	return &Term{
		Field: f.Name, Key: f.Ordered, Op: OpHas, Pos: t.pos,
		Value: Value{Text: strings.Join(keys, ","), List: true},
	}, nil
}

// lookup finds a field by its name, its alias, or a prefix of its name
// that no other field name has, such as "enh" for enhance.
func (p *parser) lookup(name string) (FieldInfo, bool) {
	name = strings.ToLower(name)
	if f, ok := p.schema.Field(name); ok {
		return f, true
	}
	cands := p.prefixFields(name)
	if len(cands) != 1 {
		return FieldInfo{}, false
	}
	return cands[0], true
}

// minPrefix is the shortest prefix of a field name that names the field.
const minPrefix = 2

// prefixFields returns the fields whose name starts with the prefix. A
// prefix needs minPrefix letters, so one letter is never a prefix.
func (p *parser) prefixFields(prefix string) []FieldInfo {
	if len(prefix) < minPrefix {
		return nil
	}
	var out []FieldInfo
	for _, f := range p.schema.Fields() {
		if len(f.Name) >= len(prefix) && strings.EqualFold(f.Name[:len(prefix)], prefix) {
			out = append(out, f)
		}
	}
	return out
}

func (p *parser) fieldNames() []string {
	var out []string
	for _, f := range p.schema.Fields() {
		out = append(out, f.Name)
		if f.Alias != "" {
			out = append(out, f.Alias)
		}
	}
	return out
}

func opError(t token, f FieldInfo, op Op) error {
	return &Error{Pos: t.pos, Msg: fmt.Sprintf("%s does not take %q", f.Name, op)}
}

// enumValue returns the value of an enum term in lowercase, so the canonical
// query keeps the case that people type: "rarity:rare", not "rarity:Rare".
func enumValue(t token, f FieldInfo, text string) (string, error) {
	if text == "" {
		return "", &Error{Pos: t.pos, Msg: "expected a value for " + f.Name}
	}
	if len(f.Values) == 0 {
		return text, nil
	}
	want := Normalize(text)
	var prefixed []string
	// Two spellings of one value, for example a set slug and a set name,
	// or a set code and a set slug (FieldInfo.Canon), are one match.
	seen := map[string]bool{}
	for _, v := range f.Values {
		n := Normalize(v)
		if n == want {
			return canonValue(f, v), nil
		}
		key := n
		if c, ok := f.Canon[n]; ok {
			key = c
		}
		if want != "" && strings.HasPrefix(n, want) && !seen[key] {
			seen[key] = true
			prefixed = append(prefixed, v)
		}
	}
	// A prefix of one value is enough: "h:ek" is house:ekwidon.
	switch len(prefixed) {
	case 1:
		return canonValue(f, prefixed[0]), nil
	case 0:
	default:
		return "", &Error{
			Pos: t.pos,
			Msg: fmt.Sprintf("%q can be more than one %s value: %s",
				text, f.Name, strings.Join(prefixed, ", ")),
		}
	}
	return "", &Error{
		Pos:     t.pos,
		Msg:     fmt.Sprintf("%q is not a %s value", text, f.Name),
		Suggest: closest(text, f.Values),
	}
}

// canonValue returns the spelling of a value that the canonical form
// writes.
func canonValue(f FieldInfo, v string) string {
	if c, ok := f.Canon[Normalize(v)]; ok {
		return c
	}
	return strings.ToLower(v)
}

func numberValue(t token, f FieldInfo, op Op, text string) (Value, error) {
	if text == "" {
		return Value{}, &Error{Pos: t.pos, Msg: "expected a number for " + f.Name}
	}
	if strings.EqualFold(text, "x") {
		if op != OpHas && op != OpEq && op != OpNe {
			return Value{}, opError(t, f, op)
		}
		return Value{Text: text, X: true}, nil
	}
	if lo, hi, ok := strings.Cut(text, ".."); ok {
		a, errA := strconv.Atoi(lo)
		b, errB := strconv.Atoi(hi)
		if errA != nil || errB != nil || op != OpHas {
			return Value{}, &Error{
				Pos: t.pos,
				Msg: fmt.Sprintf("%q is not a range like 2..4", text),
			}
		}
		// The text of a range is in the form that String writes: "2..04"
		// is 2..4.
		return Value{
			Text:  strconv.Itoa(a) + ".." + strconv.Itoa(b),
			Num:   a,
			Hi:    b,
			Range: true,
		}, nil
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		if f.Name == NumberField && (op == OpHas || op == OpEq || op == OpNe) {
			return Value{Text: text}, nil // a lettered number, for example S01
		}
		return Value{}, &Error{Pos: t.pos, Msg: fmt.Sprintf("%q is not a number", text)}
	}
	return Value{Text: text, Num: n}, nil
}

// partValue parses a part of a number field (FieldInfo.Parts), such as
// "printed" or "printed>=8" of amber. It returns false for any other value.
func partValue(t token, f FieldInfo, op Op, text string, term *Term) (bool, error) {
	if len(f.Parts) == 0 || op != OpHas || text == "" || !isNameByte(text[0]) ||
		strings.EqualFold(text, "x") {
		return false, nil
	}
	parts := f
	parts.Values = f.Parts
	return true, keyedValue(t, parts, op, text, term)
}

func keyedValue(t token, f FieldInfo, op Op, text string, term *Term) error {
	if op != OpHas {
		// "enhance>=2": a total, with no key.
		v, err := numberValue(t, f, op, text)
		term.Value = v
		return err
	}
	if isDigits(text) {
		// A keyed field counts, so "enhance:2" is a total of 2 or more.
		v, err := numberValue(t, f, OpGe, text)
		term.Op, term.Value = OpGe, v
		return err
	}
	end := 0
	for end < len(text) && !isOpByte(text[end]) {
		end++
	}
	key := text[:end]
	if key == "" {
		return &Error{Pos: t.pos, Msg: "expected a value for " + f.Name}
	}
	if len(f.Values) > 0 {
		k, err := enumValue(t, f, key)
		if err != nil {
			return err
		}
		key = k
	}
	term.Key = key
	rest := text[end:]
	if rest == "" {
		// A key alone: the item has the key.
		return nil
	}
	op2, n := readOp(rest)
	if n == 0 {
		return &Error{Pos: t.pos, Msg: "expected an operator after " + key}
	}
	v, err := numberValue(t, f, op2, rest[n:])
	term.Op, term.Value = atLeast(op2, v), v
	return err
}

// atLeast returns the operator of a count: ":" before a single number means
// that number or more, so "assault:2" is "assault>=2". A range and X keep ":".
func atLeast(op Op, v Value) Op {
	if op == OpHas && !v.Range && !v.X && isDigits(v.Text) {
		return OpGe
	}
	return op
}

// colonOp reports whether a ":" before a comparison is a typo of the field:
// a number, a keyed total, or a count.
func colonOp(f FieldInfo) bool {
	return f.Kind == KindNumber || f.Kind == KindKeyed || f.Counted
}

// readOp reads an operator at the start of s and returns its length.
func readOp(s string) (Op, int) {
	for _, op := range []Op{OpNe, OpLe, OpGe, OpHas, OpEq, OpLt, OpGt} {
		if strings.HasPrefix(s, string(op)) {
			return op, len(op)
		}
	}
	return "", 0
}

// MyPrefix starts the name of a private field of the reader, such as
// "my.wins". Its name can have any letter, digit, mark or symbol, so a
// person names a field in their own language or with an emoji.
const MyPrefix = "my."

// NameRune reports whether r can be in the name of a my. field: a letter,
// a digit, a mark, a symbol such as an emoji, or _. A space, a punctuation
// mark and the operator characters end the name.
func NameRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) ||
		unicode.Is(unicode.So, r) || unicode.Is(unicode.Sk, r) || r == '\u200d' || r == '\ufe0f'
}

// myNameEnd returns the end of the name of a my. field that starts at byte
// at of the token.
func myNameEnd(t token, at int) int {
	end := at
	for end < len(t.text) && !t.quoted[end] {
		r, n := utf8.DecodeRuneInString(t.text[end:])
		if !NameRune(r) {
			break
		}
		end += n
	}
	return end
}

func isNameByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
}

func isOpByte(c byte) bool {
	return c == ':' || c == '=' || c == '!' || c == '<' || c == '>'
}

// directiveNode carries a directive from the parser to liftDirectives.
type directiveNode struct{ d Directive }

func (n *directiveNode) Span() Span { return n.d.Pos }
func (*directiveNode) node()        {}

// liftDirectives takes the directives out of n, in query order, and adds
// them to dirs. It returns n without them, or nil if nothing is left. A
// search has one list of results, so a directive such as sort applies to
// the whole query wherever it is: "a or b sort:set" is "(a or b) sort:set",
// and "-(troll sort:power)" is "-troll sort:power". The subquery parser
// lifts the directives of a subquery (parser.sub).
func liftDirectives(n Node, dirs *[]Directive) Node {
	switch n := n.(type) {
	case *directiveNode:
		*dirs = append(*dirs, n.d)
		return nil
	case *Not:
		c := liftDirectives(n.Child, dirs)
		if c == nil {
			return nil
		}
		return &Not{Child: c, Pos: n.Pos}
	case *And:
		kids := flattenAnd(liftEach(n.Children, dirs))
		switch len(kids) {
		case 0:
			return nil
		case 1:
			return kids[0]
		}
		return &And{Children: kids, Pos: spanOf(kids)}
	case *Or:
		if n.List {
			return n
		}
		kids := flattenOr(liftEach(n.Children, dirs))
		switch len(kids) {
		case 0:
			return nil
		case 1:
			return kids[0]
		}
		return &Or{Children: kids, Pos: spanOf(kids)}
	}
	return n
}

func liftEach(children []Node, dirs *[]Directive) []Node {
	var keep []Node
	for _, c := range children {
		if c = liftDirectives(c, dirs); c != nil {
			keep = append(keep, c)
		}
	}
	return keep
}

// flattenAnd merges nested ANDs: (a b) c becomes a b c.
func flattenAnd(children []Node) []Node {
	var out []Node
	for _, c := range children {
		if n, ok := c.(*And); ok {
			out = append(out, n.Children...)
			continue
		}
		out = append(out, c)
	}
	return out
}

// flattenOr merges nested ORs: (a or b) or c becomes a or b or c.
func flattenOr(children []Node) []Node {
	var out []Node
	for _, c := range children {
		if n, ok := c.(*Or); ok && !n.List {
			out = append(out, n.Children...)
			continue
		}
		out = append(out, c)
	}
	return out
}

func spanOf(nodes []Node) Span {
	return Span{nodes[0].Span().Start, nodes[len(nodes)-1].Span().End}
}

// closest returns the candidate nearest to s by edit distance, if it is near
// enough to be a likely typo.
func closest(s string, candidates []string) string {
	s = strings.ToLower(s)
	best, bestD := "", 1<<30
	for _, c := range candidates {
		d := distance(s, strings.ToLower(c))
		if d < bestD {
			best, bestD = c, d
		}
	}
	if bestD > max(2, len(s)/3) {
		return ""
	}
	return best
}

// distance is the Levenshtein edit distance.
func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}
