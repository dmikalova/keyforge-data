package query

import (
	"slices"
	"testing"
)

// listSchema is a schema with counted list fields and a dotted field name.
type listSchema []FieldInfo

func (s listSchema) Field(name string) (FieldInfo, bool) {
	i := slices.IndexFunc(s, func(f FieldInfo) bool { return f.Name == name || f.Alias == name })
	if i < 0 {
		return FieldInfo{}, false
	}
	return s[i], true
}

func (s listSchema) Fields() []FieldInfo { return slices.Clone(s) }

var countedFields = listSchema{
	{Name: "accolade", Kind: KindText, Counted: true},
	{Name: "is", Kind: KindFlag, Counted: true, Values: []string{"maverick", "legacy"}},
	{Name: "my.tag", Kind: KindText},
	{Name: "name", Kind: KindName, Bare: true},
}

// TestCountedFields checks the count forms of a Counted field, the dotted
// field names, and that the canonical form parses to the same AST.
func TestCountedFields(t *testing.T) {
	cases := []struct{ in, want string }{
		{"accolade>=2", "accolade>=2"},
		{"accolade:", "accolade:"},
		{"accolade:worlds", "accolade:worlds"},
		{"is:maverick>=2", "is:maverick>=2"},
		{"is:mav<1", "is:maverick<1"},
		{"is:maverick", "is:maverick"},
		{"is:maverick,legacy", "is:maverick,legacy"},
		{`my.tag:"box 3"`, `my.tag:"box 3"`},
		{"my.tag:", "my.tag:"},
		{"dr. escotera", "dr. escotera"},
	}
	for _, c := range cases {
		q, err := Parse(c.in, countedFields)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.in, err)
			continue
		}
		if got := q.String(); got != c.want {
			t.Errorf("Parse(%q).String() = %q, want %q", c.in, got, c.want)
		}
		again, err := Parse(q.String(), countedFields)
		if err != nil || shape(again) != shape(q) {
			t.Errorf("round trip of %q: %v, %s != %s", c.in, err, shape(again), shape(q))
		}
	}

	term := mustTerm(t, "is:maverick>=2")
	if term.Key != "maverick" || term.Op != OpGe || term.Value.Num != 2 {
		t.Errorf("is:maverick>=2 = %+v", term)
	}

	for _, bad := range []string{"is:maverick,legacy>=2", "is:maverick>=x2", "accolade>=many"} {
		if _, err := Parse(bad, countedFields); err == nil {
			t.Errorf("Parse(%q): no error", bad)
		}
	}
}

func mustTerm(t *testing.T, src string) *Term {
	t.Helper()
	q, err := Parse(src, countedFields)
	if err != nil {
		t.Fatal(err)
	}
	term, ok := q.Root.(*Term)
	if !ok {
		t.Fatalf("%q is a %T", src, q.Root)
	}
	return term
}
