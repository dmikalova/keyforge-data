package variants

import (
	"math"
	"testing"
)

func key(c, set string, icons string) Key {
	return Key{Card: c, House: "logos", Set: set, DeckSet: set, Icons: icons}
}

func TestTally(t *testing.T) {
	tl := New()
	a := key("a", "cota", "")
	b := key("b", "cota", "")
	bIcons := key("b", "cota", "capture,draw")
	tl.Add("cota", []Key{a, a, b})
	tl.Add("cota", []Key{a, bIcons})
	tl.Add("aoa", []Key{key("c", "aoa", "")})
	if got, _ := tl.Get(a); got != (Count{Decks: 2, Copies: 3}) {
		t.Errorf("a: %+v", got)
	}
	if tl.Len() != 4 {
		t.Errorf("%d variants, want 4", tl.Len())
	}
	if n := tl.OneOfAKind([]Key{a, b, bIcons}); n != 2 {
		t.Errorf("OneOfAKind = %d, want 2", n)
	}
	rep := tl.Report(Options{Sample: 1, Top: 10, SetOrder: []string{"cota", "aoa"}})
	if len(rep.Sets) != 2 || rep.Sets[0].Set != "cota" {
		t.Fatalf("sets %+v", rep.Sets)
	}
	cota := rep.Sets[0]
	if cota.Decks != 2 || cota.Copies != 5 || cota.Variants != 3 || cota.Base != 2 ||
		cota.Cards != 2 || cota.Bonus != 1 || cota.Singletons != 2 || cota.Doubletons != 1 ||
		cota.OneOfAKindCopies != 2 {
		t.Errorf("cota %+v", cota)
	}
	// One random deck of two has a (2 decks) and on average 1 of b, b+icons.
	if math.Abs(cota.Rarefied-2) > 1e-9 {
		t.Errorf("rarefied %v, want 2", cota.Rarefied)
	}
	if rep.All.Decks != 3 || rep.All.Variants != 4 {
		t.Errorf("all %+v", rep.All)
	}
	if rep.Cards[0].Card != "b" || rep.Cards[0].Variants != 2 || rep.Cards[0].Icons != 2 {
		t.Errorf("top card %+v", rep.Cards[0])
	}
	if rep.Common[0].Key != a {
		t.Errorf("common %+v", rep.Common[0])
	}
	if rep.MostIcons[0].Key != bIcons {
		t.Errorf("most icons %+v", rep.MostIcons[0])
	}
	if len(rep.IconCopies) != 3 || rep.IconCopies[0] != 5 || rep.IconCopies[2] != 1 {
		t.Errorf("icon copies %v", rep.IconCopies)
	}
}

func TestRarefy(t *testing.T) {
	// 10 decks: one variant in every deck, one in 1 deck. In 5 decks the
	// second variant shows with chance 1/2.
	freq := map[int32]int{10: 1, 1: 1}
	if got := rarefy(freq, 10, 5); math.Abs(got-1.5) > 1e-9 {
		t.Errorf("rarefy = %v, want 1.5", got)
	}
	if got := rarefy(freq, 10, 11); got != 0 {
		t.Errorf("a sample over the deck count = %v, want 0", got)
	}
}

func TestChao2(t *testing.T) {
	if got := chao2(10, 4, 2, 2); math.Abs(got-12) > 1e-9 {
		t.Errorf("chao2 = %v, want 12", got)
	}
	if got := chao2(10, 3, 0, 4); math.Abs(got-12.25) > 1e-9 {
		t.Errorf("chao2 without doubletons = %v, want 12.25", got)
	}
}

func TestTallyUnique(t *testing.T) {
	tl := New()
	a := Key{Card: "a", House: "dis"}
	b := Key{Card: "b", House: "dis"}
	c := Key{Card: "c", House: "dis"}
	tl.Add("cota", []Key{a, b, b})
	tl.Add("cota", []Key{c, a})
	if n := tl.Unique(); n != 1 {
		t.Errorf("Unique() = %d, want 1 (only c)", n)
	}
}
