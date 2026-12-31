package deckindex

import (
	"context"
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/query"
)

// rawMatch returns the decks of a query without the canonical rewrite: the
// old code path of each old form.
func rawMatch(t *testing.T, x *Index, src string) []uint32 {
	t.Helper()
	q, err := query.Parse(src, x.schema)
	if err != nil {
		t.Fatalf("query.Parse(%q): %v", src, err)
	}
	return x.match(newStop(context.Background()), q.Root).ToArray()
}

// canonMatch returns the decks of a query with the canonical rewrite.
func canonMatch(t *testing.T, x *Index, src string) []uint32 {
	t.Helper()
	q, err := x.Parse(src)
	if err != nil {
		t.Fatalf("Parse(%q): %v", src, err)
	}
	return x.match(newStop(context.Background()), q.Root).ToArray()
}

// TestCanonRewrites checks ADR 0015: each old form gives its canonical
// form, notes its alias, and matches the same decks as before.
func TestCanonRewrites(t *testing.T) {
	x := fixture(t)
	cases := []struct {
		in, want string
		aliases  []string
	}{
		{"has:anomaly", "is:anomaly", []string{"has"}},
		{"has:maverick", "is:maverick", []string{"has"}},
		{"card(is:anomaly)", "is:anomaly", nil},
		{"card(is:maverick)>=2", "card(is:maverick)>=2", nil},
		{"card(is:maverick)>=1", "is:maverick", nil},
		{"anomalies>0", "is:anomaly", []string{"anomalies"}},
		{"mavericks>=2", "card(is:maverick)>=2", []string{"mavericks"}},
		{"mav=0", "-is:maverick", []string{"mavericks"}},
		{"legacies<3", "card(is:legacy)<3", []string{"legacies"}},
		{"is:accoladed", "accolade:", []string{"is:accoladed"}},
		{"accolades>0", "accolade:", []string{"accolades"}},
		{"accolades>=2", "accolade>=2", []string{"accolades"}},
		{"card(type:creature)>=12", "type:creature>=12", nil},
		{"card(counter:doom)>=2", "counter:doom>=2", nil},
		{"card(counter:)", "counter:", nil},
		{"counter:", "counter:", nil},
		{"card(type:creature)", "type:creature", nil},
		{"card(t:action)<5", "type:action<5", nil},
		{"aember>=10", "amber>=10", []string{"aember"}},
		{"card(aember=2)", "card(amber=2)", []string{"aember"}},
		{"bonus:aember>=2", "bonus:amber>=2", nil},
		{"card(enhance:aember)", "card(enhance:amber)", nil},
		{"a>=10", "amber>=10", nil},
		{"icons>=3", "bonus>=3", []string{"icons"}},
		{"card(is:maverick name:troll)", "card(is:maverick and name:troll)", nil},
		{"card(power>=5)", "card(power>=5)", nil},
		{"c(power>=5)", "card(power>=5)", nil},
		{"c(is:maverick)>=2", "card(is:maverick)>=2", nil},
		{"is:maverick>=2", "card(is:maverick)>=2", nil},
		{"is:maverick:2..4", "card(is:maverick)>=2 and card(is:maverick)<=4", nil},
		{"is:maverick:1..4", "is:maverick and card(is:maverick)<=4", nil},
		{"cards(power>=5)", "card(power>=5)", []string{"cards"}},
	}
	for _, c := range cases {
		q, err := x.Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.in, err)
			continue
		}
		if got := q.String(); got != c.want {
			t.Errorf("Parse(%q).String() = %q, want %q", c.in, got, c.want)
		}
		if !slices.Equal(q.Aliases, c.aliases) {
			t.Errorf("Parse(%q).Aliases = %q, want %q", c.in, q.Aliases, c.aliases)
		}
		if old, now := rawMatch(t, x, c.in), canonMatch(t, x, c.in); !slices.Equal(old, now) {
			t.Errorf("%q matches %v before the rewrite and %v after", c.in, old, now)
		}
		if again := canonMatch(t, x, c.want); !slices.Equal(again, canonMatch(t, x, c.in)) {
			t.Errorf("%q and its canonical form %q match other decks", c.in, c.want)
		}
	}
}

// TestCanonUserTerms checks the renamed user fields: the old fields and the
// my. fields ask the same user terms, and is:mine is user:me.
func TestCanonUserTerms(t *testing.T) {
	x := fixture(t)
	cases := []struct {
		in, want string
		term     UserTerm
	}{
		{"tag:box", "my.tag:box", UserTerm{Field: FieldTag, Value: "box"}},
		{"my.tag:box", "my.tag:box", UserTerm{Field: FieldTag, Value: "box"}},
		{"note:fun", "my.note:fun", UserTerm{Field: FieldNote, Value: "fun"}},
		{"is:mine", "user:me", UserTerm{Field: query.FlagField, Value: FlagMine}},
		{"user:Me", "user:me", UserTerm{Field: query.FlagField, Value: FlagMine}},
		{"user:alice", "user:alice", UserTerm{Field: FieldUser, Value: "alice"}},
		{"my.tags:box", "my.tag:box", UserTerm{Field: FieldTag, Value: "box"}},
		{"my.notes:fun", "my.note:fun", UserTerm{Field: FieldNote, Value: "fun"}},
		{
			`my.location:"box 3"`, `my.location:"box 3"`,
			UserTerm{Field: "my.location", Op: query.OpHas, Value: "box 3"},
		},
		{"My.Location:", "my.location:", UserTerm{Field: "my.location", Op: query.OpHas}},
		{
			"my.wins>=3", "my.wins>=3",
			UserTerm{Field: "my.wins", Op: query.OpGe, Value: "3", Num: 3, Count: true},
		},
		{
			"my.wins=0", "my.wins=0",
			UserTerm{Field: "my.wins", Op: query.OpEq, Value: "0"},
		},
		{
			"my.ort_für_kästen:x",
			"my.ort_für_kästen:x",
			UserTerm{Field: "my.ort_für_kästen", Op: query.OpHas, Value: "x"},
		},
		{"my.Ящик:2", "my.ящик:2", UserTerm{Field: "my.ящик", Op: query.OpHas, Value: "2"}},
		{
			"my.🏠box>=1",
			"my.🏠box>=1",
			UserTerm{Field: "my.🏠box", Op: query.OpGe, Value: "1", Num: 1, Count: true},
		},
		{"my.wins2:", "my.wins2:", UserTerm{Field: "my.wins2", Op: query.OpHas}},
		{
			"my.location.status=claimed", "my.location.status=claimed",
			UserTerm{Field: "my.location.status", Op: query.OpEq, Value: "claimed"},
		},
		{
			"My.Location.Status!=owned", "my.location.status!=owned",
			UserTerm{Field: "my.location.status", Op: query.OpNe, Value: "owned"},
		},
		{
			"my.location.status:", "my.location.status:",
			UserTerm{Field: "my.location.status", Op: query.OpHas},
		},
		{
			`my.location.status="clone"`, `my.location.status="clone"`,
			UserTerm{Field: "my.location.status", Op: query.OpEq, Value: "clone"},
		},
		{
			"my.location=B215",
			"my.location=B215",
			UserTerm{Field: "my.location", Op: query.OpEq, Value: "B215"},
		},
	}
	for _, c := range cases {
		q, err := x.Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.in, err)
			continue
		}
		if got := q.String(); got != c.want {
			t.Errorf("Parse(%q).String() = %q, want %q", c.in, got, c.want)
		}
		if got := UserTerms(q); !slices.Equal(got, []UserTerm{c.term}) {
			t.Errorf("UserTerms(%q) = %v, want %v", c.in, got, c.term)
		}
	}
}

// TestCanonErrors checks the counts that a flag does not take.
func TestCanonErrors(t *testing.T) {
	x := fixture(t)
	for _, src := range []string{
		"is:mine>=2", "is:token>1", "is:maverick=x", "my.:x", "my.wins>=x",
		"my.a_very_long_field_name_that_runs_on:x",
	} {
		if _, err := x.Parse(src); err == nil {
			t.Errorf("Parse(%q): no error", src)
		}
	}
}

// TestHiddenFields checks that the old fields are hidden from completions
// and that the canonical fields are not.
// TestCanonOrder checks the order directives of ADR 0015: order: and
// seed: fold into sort:, and limit: stays.
func TestCanonOrder(t *testing.T) {
	x := fixture(t)
	cases := []struct {
		in, want string
		aliases  []string
	}{
		{"sort:power order:asc", "sort:-power", []string{DirOrder}},
		{"sort:power order:desc", "sort:power", []string{DirOrder}},
		{"sort:name order:desc", "sort:-name", []string{DirOrder}},
		{"sort:-name order:asc", "sort:name", []string{DirOrder}},
		{"order:asc", "sort:-registered", []string{DirOrder}},
		{"order:desc", "", []string{DirOrder}},
		{"sort:random seed:42", "sort:random(42)", []string{DirSeed}},
		{"seed:42 sort:random", "sort:random(42)", []string{DirSeed}},
		{"sort:random(7) seed:42", "sort:random(7)", []string{DirSeed}},
		{"sort:power seed:42", "sort:power", []string{DirSeed}},
		{"sort:random(lucky)", "sort:random(lucky)", nil},
		{"limit:10 troll sort:name", "troll sort:name limit:10", nil},
		{"sort:name sort:power", "sort:power", nil},
	}
	for _, c := range cases {
		q, err := x.Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.in, err)
			continue
		}
		if got := q.String(); got != c.want {
			t.Errorf("Parse(%q) = %q, want %q", c.in, got, c.want)
		}
		if !slices.Equal(q.Aliases, c.aliases) {
			t.Errorf("Parse(%q) aliases = %v, want %v", c.in, q.Aliases, c.aliases)
		}
	}
	q, err := x.Parse("sort:random")
	if err != nil {
		t.Fatal(err)
	}
	if o := OrderOf(q); o.Key != sortRandom || o.Seed == "" {
		t.Errorf("sort:random = %+v, want a new seed", o)
	}
	for _, in := range []string{"limit:0", "limit:-3", "limit:ten", "sort:name(3)"} {
		if _, err := x.Parse(in); err == nil {
			t.Errorf("Parse(%q) has no error", in)
		}
	}
}

func TestHiddenFields(t *testing.T) {
	x := fixture(t)
	hidden := map[string]bool{}
	for _, f := range x.Schema().Fields() {
		hidden[f.Name] = f.Hidden
	}
	for _, name := range []string{"has", "tag", "note", "mavericks", "accolades", "aember", "icons"} {
		if !hidden[name] {
			t.Errorf("%s is not hidden", name)
		}
	}
	for _, name := range []string{"amber", FieldMyTag, FieldMyNote, FieldAccolade, query.FlagField} {
		if hidden[name] {
			t.Errorf("%s is hidden", name)
		}
	}
}

func TestFieldKey(t *testing.T) {
	for in, want := range map[string]string{
		"Wins":              "wins",
		"Box Spot":          "box_spot",
		"  Ort für Kästen ": "ort_für_kästen",
		"Ящик":              "ящик",
		"🏠 Home":            "🏠_home",
		"a--b__c":           "a_b_c",
		"!!!":               "",
	} {
		if got := FieldKey(in); got != want {
			t.Errorf("FieldKey(%q) = %q, want %q", in, got, want)
		}
		if want != "" && !CustomFieldName(want) {
			t.Errorf("CustomFieldName(%q) is false", want)
		}
	}
	for _, bad := range []string{"", "Wins", "a b", "tag", "a:b"} {
		if CustomFieldName(bad) {
			t.Errorf("CustomFieldName(%q) is true", bad)
		}
	}
}

// TestLocationStatusKey checks that only my.location has a status sub-field,
// and that no custom field can take a key with a dot.
func TestLocationStatusKey(t *testing.T) {
	x := fixture(t)
	for _, key := range []string{"location.status", "wins.status", "a.b", "."} {
		if CustomFieldName(key) {
			t.Errorf("CustomFieldName(%q) = true, want false", key)
		}
	}
	for _, in := range []string{"my.wins.status=1", "my.location.statusx=1", "my.location.stat=1"} {
		q, err := x.Parse(in)
		if err == nil && len(UserTerms(q)) > 0 && UserTerms(q)[0].Field == "my.location.status" {
			t.Errorf("Parse(%q) made a my.location.status term", in)
		}
	}
}
