package query

import "testing"

// partsSchema has a number field with a part and a keyed field with an
// ordered list.
type partsSchema struct{}

func (partsSchema) Fields() []FieldInfo {
	return []FieldInfo{
		{Name: "name", Kind: KindName, Bare: true},
		{Name: "amber", Kind: KindNumber, Parts: []string{"printed"}},
		{Name: "bonus", Kind: KindKeyed, Values: []string{"draw", "capture"}, Ordered: "order"},
	}
}

func (s partsSchema) Field(name string) (FieldInfo, bool) {
	for _, f := range s.Fields() {
		if f.Name == name {
			return f, true
		}
	}
	return FieldInfo{}, false
}

// TestPartsAndOrder checks the canonical form of a part of a number field
// and of an ordered list, and that a plain number keeps its meaning.
func TestPartsAndOrder(t *testing.T) {
	for in, want := range map[string]string{
		"amber:12":                       "amber:12",
		"amber:10..14":                   "amber:10..14",
		"amber:>=3":                      "amber>=3",
		"amber:printed":                  "amber:printed",
		"amber:Printed=3":                "amber:printed=3",
		"amber:printed: 3":               "amber:printed>=3",
		"amber:printed > 3":              "amber:printed>3",
		"bonus:order:draw,capture":       "bonus:order:draw,capture",
		`bonus:ORDER:"draw, cap"`:        "bonus:order:draw,capture",
		"bonus:order: draw":              "bonus:order:draw",
		"bonus:draw,capture":             "bonus:draw,capture",
		"-bonus:order:draw,draw amber:2": "-bonus:order:draw,draw and amber:2",
	} {
		q, err := Parse(in, partsSchema{})
		if err != nil {
			t.Errorf("Parse(%q): %v", in, err)
			continue
		}
		if got := q.String(); got != want {
			t.Errorf("Parse(%q) = %q, want %q", in, got, want)
		}
	}
	for _, in := range []string{
		"amber:nope", "amber:printed>=x1", "amber:", "bonus:order:", "bonus:order:nope", "bonus:order",
	} {
		if _, err := Parse(in, partsSchema{}); err == nil {
			t.Errorf("Parse(%q) has no error", in)
		}
	}
}
