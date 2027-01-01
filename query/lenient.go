package query

import "strings"

// This file holds the fixes of a typed query that Parse makes. Each fix
// changes only a query that is an error or that people type by mistake,
// and the canonical form shows the fix.

// dropStrayClose removes each ")" that has no "(" before it.
func dropStrayClose(toks []token) []token {
	out := make([]token, 0, len(toks))
	depth := 0
	for _, t := range toks {
		switch t.kind {
		case tokLParen:
			depth++
		case tokRParen:
			if depth == 0 {
				continue
			}
			depth--
		default:
		}
		out = append(out, t)
	}
	return out
}

// closeParen reads the ")" of a group. At the end of the query, the missing
// ")" counts as there: the autoclose of the search bar adds it, and people
// delete it by mistake.
func (p *parser) closeParen() (token, bool) {
	t := p.peek()
	switch t.kind {
	case tokRParen:
		return p.next(), true
	case tokEOF:
		return token{kind: tokRParen, pos: Span{len(p.src), len(p.src)}}, true
	default:
		return t, false
	}
}

// termHead returns the field of a word that starts with a known field
// name, and the text after the name.
func (p *parser) termHead(t token) (FieldInfo, string, bool) {
	if t.kind != tokWord || t.anyQuoted {
		return FieldInfo{}, "", false
	}
	end := 0
	for end < len(t.text) && isNameByte(t.text[end]) {
		end++
	}
	if end == 0 {
		return FieldInfo{}, "", false
	}
	f, ok := p.lookup(t.text[:end])
	if !ok || f.Kind == KindSub {
		return FieldInfo{}, "", false
	}
	return f, t.text[end:], true
}

// opFirst reports whether the word starts with an operator.
func opFirst(t token) bool {
	return t.kind == tokWord && t.text != "" && !t.quoted[0] && isOpByte(t.text[0])
}

// needsOp reports whether the word is a term without its operator: a field
// name ("power"), or a key of a keyed field ("keyword:assault").
func (p *parser) needsOp(t token) bool {
	f, rest, ok := p.termHead(t)
	if !ok {
		return false
	}
	if rest == "" {
		return true
	}
	key, ok := strings.CutPrefix(rest, ":")
	if f.Kind != KindKeyed && isDigits(key) {
		return false
	}
	return ok && hasKeys(f) && key != "" && !strings.ContainsAny(key, ":=!<>")
}

// needsValue reports whether the word is a term without its value: "set:",
// "power>=", or "keyword:assault>=".
func (p *parser) needsValue(t token) bool {
	f, rest, ok := p.termHead(t)
	if !ok || rest == "" {
		return false
	}
	if _, n := readOp(rest); n > 0 && n == len(rest) {
		return true
	}
	return hasKeys(f) && isOpByte(rest[len(rest)-1])
}

// hasKeys reports whether a term of the field can have a key: a keyed
// field, or a number field with parts.
func hasKeys(f FieldInfo) bool {
	return f.Kind == KindKeyed || len(f.Parts) > 0
}

// startsTerm reports whether the token at i starts a term or a subquery,
// and not a value or a bare word.
func (p *parser) startsTerm(i int) bool {
	t := p.toks[i]
	if t.kind != tokWord {
		return true
	}
	if t.anyQuoted {
		return false
	}
	if strings.HasPrefix(t.text, "#") || opFirst(t) {
		return true
	}
	end := 0
	for end < len(t.text) && isNameByte(t.text[end]) {
		end++
	}
	if end > 0 && end < len(t.text) && isOpByte(t.text[end]) {
		return true // a term, also one with an unknown field
	}
	if next := p.toks[i+1]; next.kind == tokLParen && next.pos.Start == t.pos.End {
		return true // a subquery, or a word that the parser reads as one
	}
	return p.needsOp(t) && opFirst(p.toks[i+1])
}

// joinSpaced joins a term with a space around its operator into one word:
// "set: men" is "set:men", and "power >= 3" is "power>=3". Phone keyboards
// add the space after the colon.
func (p *parser) joinSpaced(t token) token {
	if p.needsOp(t) && opFirst(p.peek()) {
		t = joinTokens(t, p.next())
	}
	if p.needsValue(t) && !p.startsTerm(p.i) {
		t = joinTokens(t, p.next())
	}
	return t
}

func joinTokens(a, b token) token {
	return token{
		kind:      tokWord,
		text:      a.text + b.text,
		quoted:    append(append([]bool{}, a.quoted...), b.quoted...),
		anyQuoted: a.anyQuoted || b.anyQuoted,
		pos:       Span{a.pos.Start, b.pos.End},
	}
}

// joinName adds the bare words right after a name term to its value:
// "name:scrivener favian" is `name:"scrivener favian"`. A name has spaces,
// and a bare word after a name is almost always the rest of it. The join
// stops at a term, an operator, a parenthesis, or a quoted word. A name
// value in quotes takes no words.
func (p *parser) joinName(n Node) Node {
	t, ok := n.(*Term)
	if !ok || t.Value.Quoted || t.Value.Text == "" {
		return n
	}
	if f, ok := p.lookup(t.Field); !ok || f.Kind != KindName {
		return n
	}
	words := []string{t.Value.Text}
	for !p.startsTerm(p.i) && !p.peek().anyQuoted {
		w := p.next()
		words = append(words, w.text)
		t.Pos.End = w.pos.End
	}
	if len(words) > 1 {
		t.Value = Value{Text: strings.Join(words, " "), Quoted: true}
	}
	return t
}
