package deckindex

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/query"
)

func TestUserTerms(t *testing.T) {
	x := fixture(t)
	q, err := x.Parse(
		`is:mine tag:combo -note:"keep it" card(is:maverick) tag:combo is:maverick user:Ada`,
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []UserTerm{
		{Field: query.FlagField, Value: FlagMine},
		{Field: FieldTag, Value: "combo"},
		{Field: FieldNote, Value: "keep it"},
		{Field: FieldUser, Value: "Ada"},
	}
	if got := UserTerms(q); !slices.Equal(got, want) {
		t.Errorf("UserTerms = %v, want %v", got, want)
	}
	if got := UserTerms(nil); got != nil {
		t.Errorf("UserTerms(nil) = %v", got)
	}
}

// userIDs runs SearchFor with the decks of one person and returns the IDs.
func userIDs(t *testing.T, x *Index, q string, data map[UserTerm][]string) []string {
	t.Helper()
	r, err := x.SearchFor(context.Background(), q, 0, 100,
		func(_ context.Context, ut UserTerm) ([]string, error) { return data[ut], nil })
	if err != nil {
		t.Fatalf("SearchFor(%q): %v", q, err)
	}
	var out []string
	for _, d := range r.Decks {
		out = append(out, d.ID)
	}
	return out
}

func TestSearchFor(t *testing.T) {
	x := fixture(t)
	mine := UserTerm{Field: query.FlagField, Value: FlagMine}
	data := map[UserTerm][]string{
		mine:                                 {deckA, "not-a-deck", deckC},
		{Field: FieldTag, Value: "combo"}:    {deckB},
		{Field: FieldNote, Value: "trade"}:   {deckA, deckB},
		{Field: FieldTag, Value: "unused"}:   nil,
		{Field: FieldNote, Value: "keep it"}: {deckB},
		{Field: FieldUser, Value: "ada"}:     {deckA},
	}
	cases := []struct {
		q    string
		want []string
	}{
		{`is:mine`, []string{deckA}},
		{`-is:mine`, []string{deckB}},
		{`is!=mine`, []string{deckB}},
		{`tag:combo`, []string{deckB}},
		{`tag:unused`, nil},
		{`is:mine or tag:combo`, []string{deckB, deckA}},
		{`note:trade -tag:combo`, []string{deckA}},
		{`note:"keep it"`, []string{deckB}},
		{`user:ada`, []string{deckA}},
		{`user:ada or tag:combo`, []string{deckB, deckA}},
		{`is:mine,maverick`, []string{deckB, deckA}},
		{`note:trade sort:name order:desc`, []string{deckB, deckA}},
		{`note:trade sort:power`, []string{deckB, deckA}},
	}
	for _, c := range cases {
		if got := userIDs(t, x, c.q, data); !slices.Equal(got, c.want) {
			t.Errorf("SearchFor(%q) = %v, want %v", c.q, got, c.want)
		}
	}
}

// TestSearchForKeepsPeopleApart runs one query for two people. The second
// search must not read the results of the first from a cache.
func TestSearchForKeepsPeopleApart(t *testing.T) {
	x := fixture(t)
	mine := UserTerm{Field: query.FlagField, Value: FlagMine}
	for _, q := range []string{`is:mine`, `is:mine sort:power`, `is:mine sort:name`, `h:dis is:mine`} {
		a := userIDs(t, x, q, map[UserTerm][]string{mine: {deckA}})
		b := userIDs(t, x, q, map[UserTerm][]string{mine: {deckB}})
		if !slices.Equal(a, []string{deckA}) || !slices.Equal(b, []string{deckB}) {
			t.Errorf("%q: the first person has %v, the second %v", q, a, b)
		}
	}
}

func TestSearchWithoutUser(t *testing.T) {
	x := fixture(t)
	if got := ids(t, x, `is:mine`); got != nil {
		t.Errorf("Search(is:mine) = %v, want no decks", got)
	}
	if got := ids(t, x, `-tag:combo`); !slices.Equal(got, []string{deckB, deckA}) {
		t.Errorf("Search(-tag:combo) = %v, want every deck", got)
	}
}

func TestSearchForError(t *testing.T) {
	x := fixture(t)
	boom := errors.New("boom")
	_, err := x.SearchFor(context.Background(), `tag:combo`, 0, 10,
		func(context.Context, UserTerm) ([]string, error) { return nil, boom })
	if !errors.Is(err, boom) {
		t.Errorf("SearchFor error = %v, want %v", err, boom)
	}
	called := false
	_, err = x.SearchFor(context.Background(), `h:dis`, 0, 10,
		func(context.Context, UserTerm) ([]string, error) { called = true; return nil, nil })
	if err != nil || called {
		t.Errorf("a query without user terms: error %v, lookup called %v", err, called)
	}
}
