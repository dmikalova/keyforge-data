package deckindex

import (
	"bytes"
	"slices"
	"testing"
	"time"
)

// bonusOrderFixture is two decks whose enhanced copies have icons of two
// kinds, in two different Master Vault orders.
func bonusOrderFixture(t *testing.T) *Index {
	t.Helper()
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	b := NewBuilder(fixtureDataset(), fixtureMVCards(), nil)
	b.Add(Deck{ID: deckA, Name: "A", Expansion: 341, Fetched: day,
		Houses: []string{"Brobnar", "Dis", "Logos"},
		Cards:  []string{mvAccessE, mvTroll},
		Bonus: []Bonus{
			{CardID: mvAccessE, Icons: []string{"power", "capture", "power"}},
			{CardID: mvTroll, Icons: []string{"draw", "draw"}},
		}})
	b.Add(Deck{ID: deckB, Name: "B", Expansion: 341, Fetched: day,
		Houses: []string{"Brobnar", "Dis", "Logos"},
		Cards:  []string{mvAccessE},
		Bonus:  []Bonus{{CardID: mvAccessE, Icons: []string{"Dis", "amber"}}},
	})
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

// deckBonus returns the bonus icons of each copy of a deck.
func deckBonus(t *testing.T, x *Index, id string) [][]string {
	t.Helper()
	v, ok := x.Deck(id)
	if !ok {
		t.Fatalf("no deck %s", id)
	}
	var out [][]string
	for _, c := range v.Cards {
		out = append(out, c.Bonus)
	}
	return out
}

// TestDeckKeepsTheBonusOrder checks that a copy shows its bonus icons in
// the Master Vault order, and not sorted.
func TestDeckKeepsTheBonusOrder(t *testing.T) {
	x := bonusOrderFixture(t)
	want := map[string][][]string{
		// The deck order is Troll (Brobnar), then Library Access (Logos).
		deckA: {{"draw", "draw"}, {"power", "capture", "power"}},
		deckB: {{"dis", "amber"}},
	}
	check := func(name string, x *Index) {
		for id, w := range want {
			got := deckBonus(t, x, id)
			if !slices.EqualFunc(got, w, slices.Equal) {
				t.Errorf("%s: deck %s bonus = %v, want %v", name, id, got, w)
			}
		}
	}
	check("build", x)

	// The order survives a snapshot.
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	y, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	check("load", y)

	// The searches still count the icons by kind.
	if got := ids(t, y, `card(bonus:power>=2 bonus:capture)`); !slices.Equal(got, []string{deckA}) {
		t.Errorf("bonus search = %v", got)
	}
}

// TestDeltaClearsTheBonusOrder checks that a new fetch of a deck replaces
// the order of its icons.
func TestDeltaClearsTheBonusOrder(t *testing.T) {
	x := bonusOrderFixture(t)
	d, ok := x.byID.find(x.s.DeckIDs, mustID(t, deckB))
	if !ok {
		t.Fatal("no deck B")
	}
	x.clearDeck(d)
	for i := range uint32(Stride) {
		if _, ok := x.s.BonusOrder[d*Stride+i]; ok {
			t.Fatalf("slot %d keeps its bonus order", i)
		}
	}
}

// TestStreamWithoutBonusOrder checks that a snapshot from before the bonus
// orders loads: the copies show their icons sorted.
func TestStreamWithoutBonusOrder(t *testing.T) {
	x := bonusOrderFixture(t)
	var buf bytes.Buffer
	if err := writeStreamParts(&buf, flatSnapshot(x), false); err != nil {
		t.Fatal(err)
	}
	y, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got := deckBonus(t, y, deckB); !slices.EqualFunc(
		got, [][]string{{"amber", "dis"}}, slices.Equal,
	) {
		t.Errorf("bonus = %v", got)
	}
}

func mustID(t *testing.T, id string) [16]byte {
	t.Helper()
	k, ok := ParseID(id)
	if !ok {
		t.Fatalf("bad id %s", id)
	}
	return k
}

// TestBonusOrderSearch checks bonus:order: on the copies of the fixture:
// the icons in order with others around them, any house icon for house, and
// one kind repeated. The old bonusorder: reads as bonus:order:.
func TestBonusOrderSearch(t *testing.T) {
	x := bonusOrderFixture(t)
	for q, want := range map[string][]string{
		`card(bonus:order:power,capture,power)`:    {deckA},
		`card(bonus:order:"power, capture,power")`: {deckA},
		`card(bonus:order:power,capture)`:          {deckA},
		`card(bonus:order:power,power)`:            {deckA},
		`card(bonus:order:capture,power,power)`:    nil,
		`card(bonus:order:power,power,power)`:      nil,
		`card(bonus:order:draw)`:                   {deckA},
		`card(bonus:order:draw,draw)`:              {deckA},
		`card(bonus:order:draw,draw,draw)`:         nil,
		`card(bonus:order:draw,capture)`:           nil,
		`card(bonus:order:dis,amber)`:              {deckB},
		`card(bonus:order:house,aember)`:           {deckB},
		`card(bonus:order:amber,dis)`:              nil,
		`card(bonus:order:dis,amber troll)`:        nil,
		`-card(bonus:order:dis,amber)`:             {deckA},
		`bonus:order:dis,amber`:                    {deckB},
		`pod(bonus:order:power,capture)`:           {deckA},
		`card(bonusorder:"power,capture,power")`:   {deckA},
		`card(bonusorder:"dis, aember")`:           {deckB},
		`card(bonusorder:"amber,dis")`:             nil,
	} {
		if got := ids(t, x, q); !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", q, got, want)
		}
	}
	for _, q := range []string{
		`card(bonus:order:)`, `card(bonus:order:,)`, `card(bonus:order:draw,nope)`, `card(bonusorder:"")`,
	} {
		if _, err := x.Parse(q); err == nil {
			t.Errorf("Parse(%q) has no error", q)
		}
	}
}

// TestIconCanon checks the canonical form of the icon fields, and the
// rewrites of the old fields icons: and bonusorder:.
func TestIconCanon(t *testing.T) {
	x := bonusOrderFixture(t)
	for _, c := range []struct {
		in, want string
		aliases  []string
	}{
		{`bonus:order:capture,draw`, `card(bonus:order:capture,draw)`, nil},
		{`card(b:order:"Capture, ,aember")`, `card(bonus:order:capture,amber)`, nil},
		{`card(bonusorder:"capture,draw")`, `card(bonus:order:capture,draw)`, []string{"bonusorder"}},
		{`card(bonusorder!="capture,draw")`, `card(-bonus:order:capture,draw)`, []string{"bonusorder"}},
		{`card(icons:aember>=2)`, `card(amber>=2)`, []string{"icons"}},
		{`card(icons:amber)`, `card(amber>=1)`, []string{"icons"}},
		{`card(icons:draw>=2 troll)`, `card(bonus:draw>=2 and troll)`, []string{"icons"}},
		{`card(icons:draw,capture)`, `card(bonus:draw,capture)`, []string{"icons", "icons"}},
		{`card(icons:amber,draw)`, `card(amber>=1 or bonus:draw)`, []string{"icons", "icons"}},
		{`pod(icons:draw>=4)`, `pod(bonus:draw>=4)`, []string{"icons"}},
		{`amber:printed>=8`, `amber:printed>=8`, nil},
		{`a:printed:8`, `amber:printed>=8`, nil},
		{`amber:printed >= 8`, `amber:printed>=8`, nil},
		{`amber:printed`, `amber:printed`, nil},
		{`amber:printed:8..10`, `amber:printed:8..10`, nil},
		{`card(amber:printed=2)`, `card(amber:printed=2)`, nil},
		{`sort:-amber:printed`, `sort:-amber:printed`, nil},
		{`sort:pod().amber:printed`, `sort:pod().amber:printed`, nil},
	} {
		q, err := x.Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.in, err)
			continue
		}
		got := q.String()
		if got != c.want || !slices.Equal(q.Aliases, c.aliases) {
			t.Errorf("Parse(%q) = %q %v, want %q %v", c.in, got, q.Aliases, c.want, c.aliases)
		}
		if again, err := x.Parse(got); err != nil || again.String() != got {
			t.Errorf("Parse(%q) does not give the same query: %v %v", got, again, err)
		}
	}
	for _, in := range []string{`amber:added>=2`, `power:printed>=8`, `sort:pod().amber:added`} {
		if _, err := x.Parse(in); err == nil {
			t.Errorf("Parse(%q) has no error", in)
		}
	}
}
