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
	if err := writeStreamParts(&buf, &x.s, false); err != nil {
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

// TestBonusOrderSearch checks bonusorder: on the copies of the fixture:
// the icons in order and exactly, any house icon for house, and one kind
// repeated.
func TestBonusOrderSearch(t *testing.T) {
	x := bonusOrderFixture(t)
	for q, want := range map[string][]string{
		`card(bonusorder:"power,capture,power")`:   {deckA},
		`card(bonusorder:"power, capture, power")`: {deckA},
		`card(bonusorder:"capture,power,power")`:   nil,
		`card(bonusorder:"power,capture")`:         nil,
		`card(bonusorder:"draw,draw")`:             {deckA},
		`card(bonusorder:draw)`:                    nil,
		`card(bonusorder:"dis,amber")`:             {deckB},
		`card(bonusorder:"house,aember")`:          {deckB},
		`card(bonusorder:"amber,dis")`:             nil,
		`card(bonusorder:"dis,amber" troll)`:       nil,
		`-card(bonusorder:"dis,amber")`:            {deckA},
	} {
		if got := ids(t, x, q); !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", q, got, want)
		}
	}
}
