package deckindex

import (
	"bytes"
	"context"
	"encoding/gob"
	"encoding/json/jsontext"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/sets"
)

// The Master Vault card object IDs of the fixture.
const (
	mvAccess   = "11111111-0000-0000-0000-000000000001" // Library Access, Logos
	mvAccessE  = "11111111-0000-0000-0000-000000000002" // Library Access, enhanced
	mvTroll    = "11111111-0000-0000-0000-000000000003" // Troll, Brobnar
	mvTrollMav = "11111111-0000-0000-0000-000000000004" // Troll, a maverick in Dis
	mvPit      = "11111111-0000-0000-0000-000000000005" // Pitlord, Dis
	mvNew      = "11111111-0000-0000-0000-000000000006" // a card of a new set
)

// The deck IDs of the fixture.
const (
	deckA = "aaaaaaaa-0000-0000-0000-000000000001"
	deckB = "aaaaaaaa-0000-0000-0000-000000000002"
	deckC = "aaaaaaaa-0000-0000-0000-000000000003"
)

func power(n int) *card.Power { return &card.Power{N: n} }

func fixtureDataset() *card.Dataset {
	aoa, _ := sets.BySlug("ageofascension")
	return &card.Dataset{
		Version: "test",
		Sets:    []sets.Set{aoa},
		Labels: map[string]map[string]string{
			"houses": {"logos": "Logos", "brobnar": "Brobnar", "dis": "Dis"},
		},
		Cards: []card.Card{
			{
				ID: "library-access", Title: "Library Access", House: "logos", Type: "action",
				Aember: 1, Printings: []card.Printing{{
					Set: "ageofascension", Number: "113", Rarity: "Uncommon",
					MVIDs: []string{mvAccess, mvAccessE},
				}},
			},
			{
				ID: "troll", Title: "Troll", House: "brobnar", Type: "creature",
				Power: power(8), Traits: []string{"giant"}, Keywords: map[string]int{"assault": 3},
				Printings: []card.Printing{{
					Set: "ageofascension", Number: "50", Rarity: "Rare",
					MVIDs: []string{mvTroll, mvTrollMav},
				}},
			},
			{
				ID: "pitlord", Title: "Pitlord", House: "dis", Type: "creature",
				Power: power(9), Armor: 1, Keywords: map[string]int{"taunt": 0},
				Traits: []string{"demon"}, Counters: []string{"doom"},
				Printings: []card.Printing{{
					Set: "ageofascension", Number: "80", Rarity: "Rare",
					MVIDs: []string{mvPit},
				}},
			},
		},
	}
}

func fixtureMVCards() map[string]MVCard {
	return map[string]MVCard{
		mvAccess:   {ID: mvAccess, House: "Logos"},
		mvAccessE:  {ID: mvAccessE, House: "Logos", IsEnhanced: true},
		mvTroll:    {ID: mvTroll, House: "Brobnar"},
		mvTrollMav: {ID: mvTrollMav, House: "Dis", IsMaverick: true},
		mvPit:      {ID: mvPit, House: "Dis"},
	}
}

func fixture(t *testing.T) *Index {
	t.Helper()
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	b := NewBuilder(fixtureDataset(), fixtureMVCards(), map[string]Accolade{
		"worlds": {ID: "worlds", Name: "World Champion 2025", Image: "w.png"},
	})
	b.Add(Deck{
		ID: deckA, Name: "Alpha the Bold", Expansion: 341,
		Houses:  []string{"Brobnar", "Dis", "Logos"},
		Cards:   []string{mvTroll, mvTroll, mvPit, mvAccess, mvAccessE},
		Bonus:   []Bonus{{CardID: mvAccessE, Icons: []string{"capture", "capture"}}},
		Fetched: day,
	})
	b.Add(Deck{
		ID: deckB, Name: "Beta of the “Vault”", Expansion: 341,
		Houses:    []string{"Brobnar", "Dis", "Logos"},
		Cards:     []string{mvTrollMav, mvPit, mvPit, mvAccess},
		Legacy:    []string{mvPit},
		Accolades: []string{"worlds"},
		Fetched:   day.Add(time.Hour),
	})
	// An older fetch of deck A: it sets the first-seen time only.
	b.Add(Deck{ID: deckA, Name: "Old name", Expansion: 341, Fetched: day.Add(-time.Hour)})
	x, err := b.Build(7)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func ids(t *testing.T, x *Index, q string) []string {
	t.Helper()
	r, err := x.Search(context.Background(), q, 0, 100)
	if err != nil {
		t.Fatalf("Search(%q): %v", q, err)
	}
	var out []string
	for _, d := range r.Decks {
		out = append(out, d.ID)
	}
	if r.Total != len(out) {
		t.Fatalf("Search(%q): total %d, but %d decks", q, r.Total, len(out))
	}
	return out
}

func TestSearch(t *testing.T) {
	x := fixture(t)
	cases := []struct {
		q    string
		want []string
	}{
		// The default order is the newest deck first.
		{``, []string{deckB, deckA}},
		{`sort:seen order:asc`, []string{deckA, deckB}},
		{`alpha`, []string{deckA}},
		{`name:vault`, []string{deckB}},
		{`name:"of the vault"`, []string{deckB}},
		{`name="beta of the vault"`, []string{deckB}},
		{`name:"alpha  the"`, []string{deckA}},
		{`name:"beta of the vault!"`, []string{deckB}},
		{`-name:"the vault"`, []string{deckA}},
		{`"the vault"`, []string{deckB}},
		{`card("library access")`, []string{deckB, deckA}},
		{`card(n:troll)>=2`, []string{deckA}},
		{`-card(n:troll is:maverick)`, []string{deckA}},
		// The same copy: the maverick Troll is in Dis.
		{`card(n:troll deckhouse:dis)`, []string{deckB}},
		{`card(n:troll house:dis)`, nil},
		{`card(is:enhanced bonus:capture>=2)`, []string{deckA}},
		{`card(is:enhanced n:troll)`, nil},
		{`card(is:legacy n:pitlord)`, []string{deckB}},
		{`card(is:legacy n:troll)`, nil},
		{`card(t:creature p>=8)>=3`, []string{deckB, deckA}},
		{`card(t:creature p>=9)>=2`, []string{deckB}},
		{`type:creature>=3`, []string{deckB, deckA}},
		{`rarity:rare=3`, []string{deckB, deckA}},
		{`power>=26`, []string{deckB}},
		{`bonus:capture=2`, []string{deckA}},
		{`icons>=1`, []string{deckA}},
		{`keyword:taunt>=2`, []string{deckB}},
		{`trait:giant>=2`, []string{deckA}},
		{`counter:doom>=2`, []string{deckB}},
		{`counter:`, []string{deckB, deckA}},
		{`counter:>=2`, []string{deckB}},
		{`card(counter:doom)>=2`, []string{deckB}},
		{`card(counter:)`, []string{deckB, deckA}},
		{`is:maverick`, []string{deckB}},
		{`is:legacy`, []string{deckB}},
		{`is:enhanced`, []string{deckA}},
		{`is:accoladed`, []string{deckB}},
		// A flag count is card(is:flag) with the count, read from the stat.
		{`card(is:maverick)>=1`, []string{deckB}},
		{`card(is:maverick)<=0`, []string{deckA}},
		{`card(is:maverick)>=50`, nil},
		{`is:maverick>=50`, nil},
		{`card(is:enhanced)>=1`, []string{deckA}},
		{`card(is:enhanced)>1`, nil},
		// has:flag is card(is:flag).
		{`has:maverick`, []string{deckB}},
		{`has:legacy`, []string{deckB}},
		{`has:enhanced`, []string{deckA}},
		{`-has:maverick`, []string{deckA}},
		{`has:maverick,enhanced`, []string{deckB, deckA}},
		{`has: enhanced`, []string{deckA}},
		// The fixes of a typed query.
		{`card(n:troll`, []string{deckB, deckA}},
		{`card(n:troll is:maverick,enhanced,)`, []string{deckB}},
		{`set: cota and h:dis)`, []string{deckB, deckA}},
		{`accolade:world`, []string{deckB}},
		{`set:cota h:dis`, []string{deckB, deckA}},
		{`h:brobnar -h:logos`, nil},
		{`sort:name`, []string{deckA, deckB}},
		{`sort:power order:asc`, []string{deckA, deckB}},
		{`sort:-power`, []string{deckA, deckB}},
		{`sort:-seen`, []string{deckA, deckB}},
		{`sort:-name`, []string{deckB, deckA}},
		{`limit:1`, []string{deckB}},
		{`sort:-seen limit:1`, []string{deckA}},
		{`limit:5`, []string{deckB, deckA}},
	}
	for _, c := range cases {
		if got := ids(t, x, c.q); !slices.Equal(got, c.want) {
			t.Errorf("Search(%q) = %v, want %v", c.q, got, c.want)
		}
	}
}

func TestSearchError(t *testing.T) {
	x := fixture(t)
	for _, q := range []string{`card(set:nope)`, `card(h:diss)`, `unknown:1`, `has:nope`} {
		if _, err := x.Search(context.Background(), q, 0, 10); err == nil {
			t.Errorf("Search(%q) has no error", q)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	x := fixture(t)
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	y, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := y.Header(), x.Header(); got != want {
		t.Fatalf("header %+v, want %+v", got, want)
	}
	for _, q := range []string{`card(n:troll deckhouse:dis)`, `card(is:enhanced bonus:capture>=2)`} {
		if got, want := ids(t, y, q), ids(t, x, q); !slices.Equal(got, want) {
			t.Errorf("loaded Search(%q) = %v, want %v", q, got, want)
		}
	}
}

func TestDeck(t *testing.T) {
	x := fixture(t)
	v, ok := x.Deck(deckA)
	if !ok {
		t.Fatal("no deck A")
	}
	if v.Name != "Alpha the Bold" || len(v.Cards) != 5 {
		t.Fatalf("deck A = %q with %d cards", v.Name, len(v.Cards))
	}
	if v.Registered.After(v.Fetched) || v.Registered.Equal(v.Fetched) {
		t.Errorf("seen %v must be before fetched %v", v.Registered, v.Fetched)
	}
	// The cards are in the order of the deck's houses: Brobnar, Dis, Logos.
	var titles []string
	for _, c := range v.Cards {
		titles = append(titles, c.Card.Title)
	}
	want := []string{"Troll", "Troll", "Pitlord", "Library Access", "Library Access"}
	if !slices.Equal(titles, want) {
		t.Errorf("cards %v, want %v", titles, want)
	}
	enhanced := v.Cards[4]
	if !slices.Equal(enhanced.Bonus, []string{"capture", "capture"}) {
		t.Errorf("bonus %v", enhanced.Bonus)
	}
	b, _ := x.Deck(deckB)
	if len(b.Accolades) != 1 || b.Accolades[0].Name != "World Champion 2025" {
		t.Errorf("accolades %v", b.Accolades)
	}
	if _, ok := x.Deck(deckC); ok {
		t.Error("deck C is not in the index")
	}
}

func TestApply(t *testing.T) {
	x := fixture(t)
	later := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	n := x.Apply([]DeltaRow{
		// A row that the snapshot has.
		{Seq: 7, Deck: Deck{ID: deckC, Name: "Old", Expansion: 341, Fetched: later}},
		{Seq: 8, Deck: Deck{
			ID: deckC, Name: "Gamma", Expansion: 341, Houses: []string{"Dis", "Logos", "Brobnar"},
			Cards: []string{mvPit, mvNew}, Fetched: later,
		}},
		{Seq: 9, Deck: Deck{
			ID:        deckA,
			Name:      "Alpha Renamed",
			Expansion: 341,
			Houses:    []string{"Brobnar", "Dis", "Logos"},
			Cards:     []string{mvAccess},
			Accolades: []string{"vt"},
			Fetched:   later,
		}, Accolades: []Accolade{{ID: "vt", Name: "Vault Tour Winner"}}},
	})
	if n != 2 || x.DeltaSeq() != 9 {
		t.Fatalf("applied %d, cursor %d", n, x.DeltaSeq())
	}
	if got := ids(t, x, ``); !slices.Equal(got, []string{deckC, deckB, deckA}) {
		t.Errorf("all = %v", got)
	}
	if got := ids(t, x, `card(n:troll)`); !slices.Equal(got, []string{deckB}) {
		t.Errorf("troll = %v", got)
	}
	if got := ids(t, x, `accolade:"vault tour"`); !slices.Equal(got, []string{deckA}) {
		t.Errorf("accolade = %v", got)
	}
	if got := ids(t, x, `card(n:unknown)`); !slices.Equal(got, []string{deckC}) {
		t.Errorf("new card = %v", got)
	}
	if f, ok := x.Fetched(deckA); !ok || !f.Equal(later) {
		t.Errorf("fetched %v", f)
	}
	if v, _ := x.Deck(deckA); v.Name != "Alpha Renamed" || len(v.Cards) != 1 {
		t.Errorf("deck A = %q with %d cards", v.Name, len(v.Cards))
	}
}

// TestApplyReadsTheCardObjects checks that a row with the object of a card
// that the snapshot does not have shows the card, not an unknown card.
func TestApplyReadsTheCardObjects(t *testing.T) {
	x := fixture(t)
	obj := jsontext.Value(`{"id":"` + mvNew + `","card_title":"Titanarpon","house":"Brobnar",` +
		`"card_type":"Creature","power":"10","expansion":999}`)
	n := x.Apply([]DeltaRow{{
		Seq: 8,
		Deck: Deck{
			ID: deckC, Name: "Gamma", Expansion: 341, Houses: []string{"Dis", "Logos", "Brobnar"},
			Cards: []string{mvPit, mvNew}, Fetched: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC),
		},
		Cards: []jsontext.Value{obj},
	}})
	if n != 1 {
		t.Fatalf("applied %d", n)
	}
	if got := ids(t, x, `card(n:titanarpon power:10)`); !slices.Equal(got, []string{deckC}) {
		t.Errorf("new card = %v", got)
	}
	if got := ids(t, x, `card(n:unknown)`); len(got) != 0 {
		t.Errorf("unknown = %v", got)
	}
}

func TestParseID(t *testing.T) {
	id, ok := ParseID("AAAAAAAA000000000000000000000001")
	if !ok || FormatID(id) != deckA {
		t.Fatalf("ParseID = %v %v", FormatID(id), ok)
	}
	if _, ok := ParseID("nope"); ok {
		t.Error("ParseID(nope) is ok")
	}
}

func TestParseDeck(t *testing.T) {
	raw := []byte(`{"id":"` + deckA + `","name":"N","expansion":341,
		"set_era_cards":{"Legacy":["x"]},"bonus_icons":[{"card_id":"y","bonus_icons":[]},
		{"card_id":"z","bonus_icons":["draw","power"]}],
		"_links":{"houses":["Dis"],"cards":["x","y","z"],"accolades":["a"]}}`)
	d, err := ParseDeck(raw, time.Unix(10, 0))
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "N" || len(d.Cards) != 3 || len(d.Bonus) != 1 || d.Legacy[0] != "x" ||
		d.Accolades[0] != "a" {
		t.Errorf("deck %+v", d)
	}
	// The +1 power icon of Draconian Measures is a bonus icon like the others.
	if !slices.Equal(d.Bonus[0].Icons, []string{"draw", "power"}) {
		t.Errorf("bonus %v", d.Bonus)
	}
	c, err := ParseMVCard([]byte(`{"id":"c","power":"5","armor":null,"card_type":"Creature"}`))
	if err != nil || c.Power == nil || *c.Power != 5 || c.Armor != nil {
		t.Errorf("card %+v %v", c, err)
	}
}

func TestAccoladeNames(t *testing.T) {
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	b := NewBuilder(fixtureDataset(), fixtureMVCards(), map[string]Accolade{
		"World Champion 2025": {
			ID:    "World Champion 2025",
			Name:  "World Champion 2025",
			Image: "w.png",
		},
	})
	b.Add(Deck{
		ID: deckA, Name: "A", Expansion: 341, Cards: []string{mvTroll},
		Accolades: []string{"uuid-1"}, AccoladeNames: []string{"World Champion 2025"}, Fetched: day,
	})
	// A newer fetch from a feed page does not show the names.
	b.Add(Deck{
		ID: deckA, Name: "A", Expansion: 341, Cards: []string{mvTroll},
		Accolades: []string{"uuid-1"}, Fetched: day.Add(time.Hour),
	})
	b.Add(Deck{
		ID: deckB, Name: "B", Expansion: 341, Cards: []string{mvTroll},
		Accolades: []string{"uuid-2"}, Fetched: day,
	})
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := x.Deck(deckA)
	if len(a.Accolades) != 1 || a.Accolades[0].Image != "w.png" {
		t.Errorf("deck A accolades %+v", a.Accolades)
	}
	bv, _ := x.Deck(deckB)
	if len(bv.Accolades) != 1 || bv.Accolades[0].Name != UnknownAccolade {
		t.Errorf("deck B accolades %+v", bv.Accolades)
	}
}

func TestLoadFormat1(t *testing.T) {
	x := fixture(t)
	for i := range x.s.NameCol.Len() {
		x.s.Names = append(x.s.Names, x.s.NameCol.Get(i))
	}
	x.s.NameCol = Strings{}
	x.s.Header.Format = 1
	buf := writeGob(t, flatSnapshot(x))
	y, err := Load(buf)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(t, y, `alpha`); !slices.Equal(got, []string{deckA}) {
		t.Errorf("alpha = %v", got)
	}
	if v, _ := y.Deck(deckB); v.Name != "Beta of the “Vault”" {
		t.Errorf("deck B name %q", v.Name)
	}
	if y.Header().Format != format {
		t.Errorf("format %d", y.Header().Format)
	}
}

// writeGob writes a snapshot as format 1 and 2 did: one gob value,
// compressed with zstd, without streamMagic.
func writeGob(t *testing.T, s *snapshot) *bytes.Buffer {
	t.Helper()
	old := *s
	old.Stats = map[string][]uint16{}
	for k, col := range s.stats {
		old.Stats[k] = col.values()
	}
	var buf bytes.Buffer
	zw, err := zstd.NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if err := gob.NewEncoder(zw).Encode(&old); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf
}

// TestLoadFormat2 checks that Load reads a snapshot of format 2, one gob
// value, and that a snapshot from Write is format 4.
func TestLoadFormat2(t *testing.T) {
	x := fixture(t)
	x.s.Header.Format = 2
	y, err := Load(writeGob(t, flatSnapshot(x)))
	if err != nil {
		t.Fatal(err)
	}
	if len(y.s.stats) == 0 || len(y.s.stats) != len(x.s.stats) {
		t.Errorf("format 2 stats: %d of %d", len(y.s.stats), len(x.s.stats))
	}
	if got := ids(t, y, `alpha`); !slices.Equal(got, []string{deckA}) {
		t.Errorf("alpha = %v", got)
	}
	var buf bytes.Buffer
	if err := y.Write(&buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(buf.Bytes(), sectionMagic) {
		t.Errorf("Write did not write format 4")
	}
}

// TestStreamRoundTrip checks that every column survives format 3,
// including columns longer than one chunk.
func TestStreamRoundTrip(t *testing.T) {
	x := fixture(t)
	big := make([]uint16, 3*chunkColumn+5)
	for i := range big {
		big[i] = uint16(i)
	}
	x.s.stats["big"] = columnOf(big)
	x.s.stats["small"] = columnOf([]uint16{1, 255, 0})
	var buf bytes.Buffer
	if err := writeStream(&buf, flatSnapshot(x)); err != nil {
		t.Fatal(err)
	}
	s, _, err := readSnapshot(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.stats["big"].values(), big) || s.stats["small"].narrow == nil ||
		!slices.Equal(
			s.stats["small"].values(),
			[]uint16{1, 255, 0},
		) || !slices.Equal(s.SlotPrint, x.slotPrints()) ||
		!slices.Equal(s.DeckIDs, x.s.DeckIDs) || s.NameCol.Get(1) != x.s.NameCol.Get(1) ||
		len(s.PrintSlots) != x.printCount() || !s.Legacy.Equals(x.s.Legacy) ||
		len(s.Bonus) != len(x.s.Bonus) || len(s.AccoladeDecks) != len(x.s.AccoladeDecks) ||
		len(s.Cards) != len(x.s.Cards) || s.Header.Version != x.s.Header.Version {
		t.Errorf("the snapshot changed in format 3")
	}
	for i, bm := range x.printBitmaps() {
		if !s.PrintSlots[i].Equals(bm) {
			t.Errorf("print %d slots changed", i)
		}
	}
}

func TestStrings(t *testing.T) {
	var c Strings
	c.Append("one")
	c.Append("")
	c.Append("three")
	c.Set(0, "uno")
	if c.Len() != 3 || c.Get(0) != "uno" || c.Get(1) != "" || c.Get(2) != "three" {
		t.Errorf("strings %q %q %q", c.Get(0), c.Get(1), c.Get(2))
	}
	if c.Compare(0, 2) <= 0 {
		t.Error("uno must sort after three")
	}
}

// TestMatchUnlistedMaverick checks that a Master Vault card object that the
// dataset does not list, such as a maverick, gets the card with its set,
// number, and title.
func TestMatchUnlistedMaverick(t *testing.T) {
	aoa, _ := sets.BySlug("ageofascension")
	const mvMav = "11111111-0000-0000-0000-000000000009"
	cards := fixtureMVCards()
	cards[mvMav] = MVCard{
		ID: mvMav, Title: "Troll", House: "Logos", Number: "050", Expansion: aoa.Expansion,
		IsMaverick: true,
	}
	cards[mvNew] = MVCard{ID: mvNew, Title: "Pitlord", House: "Logos", Expansion: 999}
	b := NewBuilder(fixtureDataset(), cards, nil)
	b.Add(Deck{
		ID: deckA, Name: "A", Expansion: 341, Houses: []string{"Logos"},
		Cards: []string{mvMav, mvNew}, Fetched: time.Unix(100, 0),
	})
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	v, _ := x.Deck(deckA)
	if v.Cards[0].Card.ID != "pitlord" || v.Cards[1].Card.ID != "troll" {
		t.Fatalf("cards %s %s", v.Cards[0].Card.ID, v.Cards[1].Card.ID)
	}
	if got := ids(t, x, `card(n:troll is:maverick deckhouse:logos house:brobnar)`); len(got) != 1 {
		t.Errorf("the maverick troll keeps the card house: %v", got)
	}
}

func TestPodsAndIconSorts(t *testing.T) {
	x := fixture(t)
	cases := []struct {
		q    string
		want []string
	}{
		// Deck A: 2 Trolls in Brobnar. Deck B: the maverick Troll and 2
		// Pitlords in Dis.
		{`pod(t:creature)>=2`, []string{deckB, deckA}},
		{`pod(t:creature)>=3`, []string{deckB}},
		// Deck A has one Logos copy with 2 capture icons: 2 icons, 1 copy.
		{`podbonus:capture=2`, []string{deckA}},
		{`pod(bonus:capture)>=2`, nil},
		{`podbonus>=1`, []string{deckA}},
		{`sort:bonus:capture`, []string{deckA, deckB}},
		{`sort:podbonus:capture order:asc`, []string{deckB, deckA}},
		{`sort:type:action order:asc`, []string{deckB, deckA}},
	}
	for _, c := range cases {
		if got := ids(t, x, c.q); !slices.Equal(got, c.want) {
			t.Errorf("Search(%q) = %v, want %v", c.q, got, c.want)
		}
	}
}

// TestReferenceCards checks that a prophecy outside the 36 cards is not a
// token, and that it counts only in its type.
func TestReferenceCards(t *testing.T) {
	const mvProphecy = "11111111-0000-0000-0000-00000000000a"
	ds := fixtureDataset()
	ds.Cards = append(ds.Cards, card.Card{
		ID: "stars-aligned", Title: "Stars Aligned", Type: "reference",
		Flags: []string{"reference"}, Group: "prophecy",
		Printings: []card.Printing{{
			Set: "ageofascension", Number: "P13", Rarity: "Special",
			MVIDs: []string{mvProphecy},
		}},
	})
	cards := fixtureMVCards()
	cards[mvProphecy] = MVCard{ID: mvProphecy, House: "Prophecy", IsNonDeck: true}
	b := NewBuilder(ds, cards, nil)
	b.Add(Deck{
		ID: deckA, Name: "A", Expansion: 341, Houses: []string{"Brobnar"},
		Cards: []string{mvTroll, mvProphecy}, Fetched: time.Unix(100, 0),
	})
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		q    string
		want int
	}{
		{`is:token`, 0},
		{`rarity:rare=1`, 1},
		{`type:reference=1`, 1},
		{`card(is:prophecy)`, 1},
	} {
		if got := len(ids(t, x, c.q)); got != c.want {
			t.Errorf("Search(%q) = %d decks, want %d", c.q, got, c.want)
		}
	}
	v, _ := x.Deck(deckA)
	if len(v.Cards) != 2 || v.Cards[1].Print.DeckHouse != "prophecy" {
		t.Errorf("cards %+v", v.Cards)
	}
}

// TestKeywordCounts checks that a keyword count is a number of cards: a
// card with assault 3 counts once.
func TestKeywordCounts(t *testing.T) {
	x := fixture(t)
	cases := []struct {
		q    string
		want []string
	}{
		// Deck A has 2 Trolls. Deck B has the maverick Troll.
		{`keyword:assault=2`, []string{deckA}},
		{`keyword:assault=1`, []string{deckB}},
		{`sort:keyword:assault`, []string{deckA, deckB}},
		{`sort:keyword:taunt`, []string{deckB, deckA}},
	}
	for _, c := range cases {
		if got := ids(t, x, c.q); !slices.Equal(got, c.want) {
			t.Errorf("Search(%q) = %v, want %v", c.q, got, c.want)
		}
	}
	keys := x.SortKeys()
	for _, k := range []string{"keyword:assault", "keyword:taunt"} {
		if !slices.Contains(keys, k) {
			t.Errorf("SortKeys() has no %q", k)
		}
	}
	if slices.Contains(keys, "keyword:elusive") {
		t.Errorf("SortKeys() has keyword:elusive, which no card has")
	}
}

// TestRebuiltDecks checks that a Master Vault fetch always replaces a
// rebuilt deck from a dump, and that a rebuilt deck never replaces a fetch.
// The older dump still sets the first-seen time.
func TestRebuiltDecks(t *testing.T) {
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	b := NewBuilder(fixtureDataset(), fixtureMVCards(), nil)
	// Deck A: a fetch, then a newer rebuilt record.
	b.Add(Deck{ID: deckA, Name: "Fetched A", Expansion: 435, Fetched: day})
	b.Add(Deck{ID: deckA, Name: "Dump A", Expansion: 435, Fetched: day.Add(time.Hour),
		Rebuilt: true})
	// Deck B: a rebuilt record, then an older fetch.
	b.Add(Deck{ID: deckB, Name: "Dump B", Expansion: 435, Fetched: day.Add(time.Hour),
		Rebuilt: true})
	b.Add(Deck{ID: deckB, Name: "Fetched B", Expansion: 435, Fetched: day.Add(-time.Hour)})
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{deckA: "Fetched A", deckB: "Fetched B"} {
		v, ok := x.Deck(id)
		if !ok || v.Name != want {
			t.Errorf("deck %s name = %q, want %q", id, v.Name, want)
		}
	}
	if v, _ := x.Deck(deckA); !v.Registered.Equal(day) {
		t.Errorf("deck A seen = %s, want %s", v.Registered, day)
	}
}

// TestInferLegacy checks the legacy cards of a rebuilt deck without
// set_era_cards: a card object from another expansion, without a printing
// in the deck's set, is legacy. A reprint in the deck's set is not, and a
// deck with set_era_cards keeps them.
func TestInferLegacy(t *testing.T) {
	ds := fixtureDataset()
	// Library Access has a printing in Call of the Archons too: a reprint.
	ds.Cards[0].Printings = append(ds.Cards[0].Printings, card.Printing{
		Set: "callofthearchons", Number: "113", Rarity: "Uncommon",
	})
	cards := fixtureMVCards()
	for id, exp := range map[string]int{mvPit: 435, mvTroll: 341, mvAccess: 435} {
		c := cards[id]
		c.Expansion = exp
		cards[id] = c
	}
	b := NewBuilder(ds, cards, nil)
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	deck := Deck{
		ID: deckA, Name: "Rebuilt", Expansion: 341, Rebuilt: true,
		Houses:  []string{"Brobnar", "Dis", "Logos"},
		Cards:   []string{mvPit, mvPit, mvTroll, mvAccess},
		Fetched: day,
	}
	b.Add(deck)
	stated := deck
	stated.ID, stated.Legacy = deckB, []string{mvPit}
	b.Add(stated)
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]int{deckA: 2, deckB: 1} {
		v, _ := x.Deck(id)
		n := 0
		for _, c := range v.Cards {
			if c.Legacy {
				n++
				if c.Print.MVID != mvPit {
					t.Errorf("deck %s: %s is legacy, want only Pitlord", id, c.Card.Title)
				}
			}
		}
		if n != want {
			t.Errorf("deck %s: %d legacy copies, want %d", id, n, want)
		}
	}
}

// TestOddities checks the Master Vault data errors: a maverick without a
// house, a maverick in its own house, and a copy outside the deck's houses.
// A normal maverick is not an error.
func TestOddities(t *testing.T) {
	const (
		mvBeast    = "11111111-0000-0000-0000-00000000000b" // houseless, maverick
		mvTrollOwn = "11111111-0000-0000-0000-00000000000c" // maverick in Brobnar
	)
	ds := fixtureDataset()
	ds.Cards = append(ds.Cards, card.Card{
		ID:    "skybeast",
		Title: "Skybeast",
		Type:  "creature",
		Flags: []string{"houseless"},
		Printings: []card.Printing{
			{Set: "ageofascension", Number: "S01", MVIDs: []string{mvBeast}},
		},
	})
	ds.Cards[1].Printings[0].MVIDs = append(ds.Cards[1].Printings[0].MVIDs, mvTrollOwn)
	cards := fixtureMVCards()
	cards[mvBeast] = MVCard{ID: mvBeast, House: "Logos", IsMaverick: true}
	cards[mvTrollOwn] = MVCard{ID: mvTrollOwn, House: "Brobnar", IsMaverick: true}
	b := NewBuilder(ds, cards, nil)
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	b.Add(Deck{ID: deckA, Name: "A", Expansion: 435, Fetched: day,
		Houses: []string{"Dis", "Logos", "Untamed"},
		Cards:  []string{mvBeast, mvTroll, mvTrollMav, mvPit}})
	b.Add(Deck{ID: deckB, Name: "B", Expansion: 435, Fetched: day,
		Houses: []string{"Brobnar", "Dis", "Logos"},
		Cards:  []string{mvTrollOwn, mvTrollMav}})
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, o := range x.Oddities(3) {
		got[o.Kind] = o.Title + " " + o.MVID + " " + strings.Join(o.Sample, ",")
	}
	want := map[string]string{
		OddMaverickOwnHouse: "Troll " + mvTrollOwn + " " + deckB,
		OddOutsideHouses:    "Troll " + mvTroll + " " + deckA,
	}
	if !maps.Equal(got, want) {
		t.Errorf("oddities\n got %v\nwant %v", got, want)
	}
	for q, want := range map[string][]string{
		`is:mverror`:               {deckB, deckA},
		`card(is:mverror)`:         {deckB},
		`-is:mverror`:              nil,
		`card(n:troll is:mverror)`: {deckB},
		// Master Vault marks the Skybeast as a maverick, and so does the
		// print, although the card has no house.
		`card(n:skybeast is:maverick)`: {deckA},
		`card(n:skybeast is:mverror)`:  nil,
	} {
		if got := ids(t, x, q); !slices.Equal(got, want) {
			t.Errorf("Search(%q) = %v, want %v", q, got, want)
		}
	}
	v, ok := x.Deck(deckA)
	if !ok {
		t.Fatal("no deck A")
	}
	if n := v.Stats[statMavericks]; n != 2 {
		t.Errorf("deck A has %d mavericks, want 2", n)
	}
	for _, c := range v.Cards {
		if c.Print.MVID == mvBeast && !c.Print.Maverick {
			t.Error("the Skybeast copy lost its maverick mark")
		}
	}
}

// TestHouseAndIconTerms checks bonus:house, which matches a house icon of
// any house, and amber:, which counts the printed Æmber with the bonus
// Æmber. amber:printed counts only the printed Æmber.
func TestHouseAndIconTerms(t *testing.T) {
	b := NewBuilder(fixtureDataset(), fixtureMVCards(), nil)
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	// Deck A: Library Access (1 printed Æmber) with 1 bonus Æmber, and a
	// Troll with a Logos icon. Deck B: Library Access without icons.
	b.Add(Deck{ID: deckA, Name: "A", Expansion: 435, Fetched: day,
		Houses: []string{"Brobnar", "Dis", "Logos"},
		Cards:  []string{mvAccess, mvTroll, mvPit},
		Bonus: []Bonus{
			{CardID: mvAccess, Icons: []string{"amber"}},
			{CardID: mvTroll, Icons: []string{"logos"}},
		}})
	b.Add(Deck{ID: deckB, Name: "B", Expansion: 435, Fetched: day,
		Houses: []string{"Brobnar", "Dis", "Logos"},
		Cards:  []string{mvAccess, mvTroll}})
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		q    string
		want []string
	}{
		{`card(n:troll bonus:house)`, []string{deckA}},
		{`card(bonus:house)`, []string{deckA}},
		{`bonus:house>=1`, []string{deckA}},
		{`podbonus:house>=1`, []string{deckA}},
		{`card(n:"library access" bonus:amber>=2)`, nil},
		{`card(n:"library access" amber>=2)`, []string{deckA}},
		{`card(n:"library access" amber=1)`, []string{deckB}},
		{`card(n:"library access" amber:printed>=2)`, nil},
		{`card(amber:printed)`, []string{deckB, deckA}},
		{`card(n:troll amber>=1)`, nil},
		{`card(icons:amber>=2)`, []string{deckA}},
		{`amber>=2`, []string{deckA}},
		{`amber:1`, []string{deckB}},
		{`amber:printed>=2`, nil},
		{`amber:printed=1`, []string{deckB, deckA}},
		{`amber:printed`, []string{deckB, deckA}},
		{`bonus:amber>=1`, []string{deckA}},
		{`pod(amber>=2)`, []string{deckA}},
		{`pod(amber:printed>=2)`, nil},
		{`pod(amber:printed)`, []string{deckB, deckA}},
		{`sort:amber`, []string{deckA, deckB}},
		{`sort:amber:printed`, []string{deckB, deckA}},
		{`sort:-pod().amber`, []string{deckB, deckA}},
		{`sort:pod().amber:printed`, []string{deckB, deckA}},
	}
	for _, c := range cases {
		if got := ids(t, x, c.q); !slices.Equal(got, c.want) {
			t.Errorf("Search(%q) = %v, want %v", c.q, got, c.want)
		}
	}
	if !slices.Contains(x.SortKeys(), "bonus:house") {
		t.Error("no sort bonus:house")
	}
	for field, want := range map[string][]int{"amber": {0, 1, 1}, "amber:printed": {0, 2}} {
		if got, ok := x.Distribution(field); !ok || !slices.Equal(got, want) {
			t.Errorf("Distribution(%q) = %v %v, want %v", field, got, ok, want)
		}
	}
}

// TestLoadIDs checks that LoadIDs reads the deck IDs of a snapshot of format
// 4, 3, and 2.
func TestLoadIDs(t *testing.T) {
	x := fixture(t)
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	h, ids, err := LoadIDs(&buf)
	if err != nil || h.Decks != 2 || !slices.Equal(ids, x.s.DeckIDs) {
		t.Errorf("format 4: %+v %v %v", h, ids, err)
	}
	buf.Reset()
	if err := writeStream(&buf, flatSnapshot(x)); err != nil {
		t.Fatal(err)
	}
	h, ids, err = LoadIDs(&buf)
	if err != nil || h.Decks != 2 || !slices.Equal(ids, x.s.DeckIDs) {
		t.Errorf("format 3: %+v %v %v", h, ids, err)
	}
	x.s.Header.Format = 2
	h, ids, err = LoadIDs(writeGob(t, flatSnapshot(x)))
	if err != nil || h.Decks != 2 || !slices.Equal(ids, x.s.DeckIDs) {
		t.Errorf("format 2: %+v %v %v", h, ids, err)
	}
}

// TestPrintingErrorFlag checks that a printing with a Master Vault data
// error (card.Printing.Errors) makes its copies and decks is:mverror.
func TestPrintingErrorFlag(t *testing.T) {
	ds := fixtureDataset()
	ds.Cards[2].Printings[0].Errors = []string{card.ErrBlankArt} // Pitlord
	b := NewBuilder(ds, fixtureMVCards(), nil)
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	b.Add(Deck{ID: deckA, Name: "A", Expansion: 435, Fetched: day,
		Houses: []string{"Brobnar", "Dis", "Logos"}, Cards: []string{mvTroll, mvPit}})
	b.Add(Deck{ID: deckB, Name: "B", Expansion: 435, Fetched: day,
		Houses: []string{"Brobnar", "Dis", "Logos"}, Cards: []string{mvTroll, mvAccess}})
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string][]string{
		`is:mverror`:                 {deckA},
		`card(n:pitlord is:mverror)`: {deckA},
		`card(n:troll is:mverror)`:   nil,
	} {
		if got := ids(t, x, q); !slices.Equal(got, want) {
			t.Errorf("Search(%q) = %v, want %v", q, got, want)
		}
	}
}

func TestCardNames(t *testing.T) {
	x := fixture(t)
	got := x.CardNames()
	want := []string{"Library Access", "Pitlord", "Troll"}
	if !slices.Equal(got, want) {
		t.Errorf("CardNames = %q, want %q", got, want)
	}
}

// TestInferLegacyUnknownSet checks a rebuilt deck of a set that the dataset
// has no printing of, such as Unchained 2022: its decks reuse the card
// objects of other sets, so no copy is legacy.
func TestInferLegacyUnknownSet(t *testing.T) {
	cards := fixtureMVCards()
	for id, exp := range map[string]int{mvPit: 435, mvTroll: 341, mvAccess: 435} {
		c := cards[id]
		c.Expansion = exp
		cards[id] = c
	}
	b := NewBuilder(fixtureDataset(), cards, nil)
	b.Add(Deck{
		ID: deckA, Name: "Unchained", Expansion: 601, Rebuilt: true,
		Houses:  []string{"Brobnar", "Dis", "Logos"},
		Cards:   []string{mvPit, mvTroll, mvAccess},
		Fetched: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
	})
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	v, _ := x.Deck(deckA)
	for _, c := range v.Cards {
		if c.Legacy {
			t.Errorf("%s is legacy", c.Card.Title)
		}
	}
}

// TestDistribution checks the decks of each value of a countable field
// against the search of the same value.
func TestDistribution(t *testing.T) {
	x := fixture(t)
	all, err := x.Search(t.Context(), "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{
		"keyword:assault", "trait:knight", "amber", "power", "armor", "type:creature",
		"rarity:rare", "bonus:amber", "bonus", "card(is:maverick)", "card(ability:fight)",
		"card(ability:play -type:action)", "accolade",
	} {
		d, ok := x.Distribution(field)
		if !ok {
			t.Errorf("no distribution of %s", field)
			continue
		}
		sum := 0
		for n, decks := range d {
			sum += decks
			// "=" is a text match for some fields, so the check uses >= twice.
			q := field + ">=" + strconv.Itoa(n) + " -" + field + ">=" + strconv.Itoa(n+1)
			r, err := x.Search(t.Context(), q, 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			if r.Total != decks {
				t.Errorf("%s: %d decks, search has %d", q, decks, r.Total)
			}
		}
		if sum != all.Total {
			t.Errorf("the distribution of %s has %d decks, the index %d", field, sum, all.Total)
		}
	}
	for _, field := range []string{"house", "name", "pod(power)", "nofield"} {
		if _, ok := x.Distribution(field); ok {
			t.Errorf("a distribution of %s", field)
		}
	}
}

func TestCanonicalQuery(t *testing.T) {
	x := fixture(t)
	cases := []struct{ in, want string }{
		{"set:cota h:dis", "set:callofthearchons and house:dis"},
		{"s: cota n:alpha of", `set:callofthearchons and name:"alpha of"`},
		{"has:anom", "is:anomaly"},
		{"cards(n:troll is:maverick,", "card(name:troll and is:maverick)"},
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
	}
}

func TestNameKey(t *testing.T) {
	cases := map[string]string{
		`wild "century" kjell`: "wild century kjell",
		"it's  coming...":      "its coming",
		"bomb-arang - x":       "bombarang x",
		" otto, the bold ":     "otto the bold",
		"plain name":           "plain name",
		"三国 · 志":               "三国 · 志",
	}
	for in, want := range cases {
		if got := string(nameKey(nil, []byte(in))); got != want {
			t.Errorf("nameKey(%q) = %q, want %q", in, got, want)
		}
		if isPunct([]byte(in)) != (in != want) {
			t.Errorf("isPunct(%q) = %v", in, in == want)
		}
	}
}

// TestNameKeysSnapshot checks that format 6 keeps the name keys, that an
// older format makes them at the load, and that a renamed deck is found by
// its new key only.
func TestNameKeysSnapshot(t *testing.T) {
	t.Parallel()

	q := `name:"beta of the vault"`
	for _, version := range []int{format, pairsFormat} {
		var buf bytes.Buffer
		if err := fixture(t).writeSections(&buf, version); err != nil {
			t.Fatal(err)
		}
		y, err := Load(&buf)
		if err != nil {
			t.Fatalf("format %d: %v", version, err)
		}
		if got, want := y.keys.Len(), len(y.s.DeckIDs); got != want {
			t.Errorf("format %d: %d keys, want %d", version, got, want)
		}
		if got := ids(t, y, q); !slices.Equal(got, []string{deckB}) {
			t.Errorf("format %d: %s = %v", version, q, got)
		}
		y.Apply([]DeltaRow{
			{
				Seq: 20,
				Deck: Deck{
					ID:        deckB,
					Name:      "Beta Prime",
					Expansion: 341,
					Fetched:   time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
				},
			},
			{
				Seq: 21,
				Deck: Deck{
					ID:        deckA,
					Name:      "Alpha, the “Second”",
					Expansion: 341,
					Fetched:   time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
				},
			},
		})
		for query, want := range map[string][]string{
			q:                         nil,
			`name="beta prime"`:       {deckB},
			`name:"alpha the second"`: {deckA},
		} {
			if got := ids(t, y, query); !slices.Equal(got, want) {
				t.Errorf("format %d after a rename: %s = %v, want %v", version, query, got, want)
			}
		}
	}
}

// TestAmberCopiesChange checks that a query on the Æmber of a copy sees a
// deck that Apply changed, and card data that RefreshCards changed, after
// an earlier query made the bitmaps of the copies with bonus Æmber.
func TestAmberCopiesChange(t *testing.T) {
	b := NewBuilder(fixtureDataset(), fixtureMVCards(), nil)
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	deck := func(id string, bonus ...Bonus) Deck {
		return Deck{ID: id, Name: id, Expansion: 435, Fetched: day,
			Houses: []string{"Brobnar", "Dis", "Logos"},
			Cards:  []string{mvAccess, mvTroll}, Bonus: bonus}
	}
	amber := func(id string) Bonus { return Bonus{CardID: id, Icons: []string{"amber"}} }
	// Library Access prints 1 Æmber, and Troll prints none.
	b.Add(deck(deckA, amber(mvTroll)))
	b.Add(deck(deckB))
	x, err := b.Build(0)
	if err != nil {
		t.Fatal(err)
	}
	const q = `card(amber>=2)`
	if got := ids(t, x, q); len(got) != 0 {
		t.Fatalf("Search(%q) = %v, want no deck", q, got)
	}
	if n := x.Apply([]DeltaRow{{Seq: 1, Deck: deck(deckB, amber(mvAccess))}}); n != 1 {
		t.Fatalf("Apply = %d, want 1", n)
	}
	if got := ids(t, x, q); !slices.Equal(got, []string{deckB}) {
		t.Errorf("Search(%q) after Apply = %v, want deck B", q, got)
	}
	// Troll now prints 1 Æmber, as Library Access does: the largest printed
	// Æmber stays the same.
	cards := slices.Clone(fixtureDataset().Cards)
	for i := range cards {
		if cards[i].ID == "troll" {
			cards[i].Aember = 1
		}
	}
	if n := x.RefreshCards(cards); n != 1 {
		t.Fatalf("RefreshCards = %d, want 1", n)
	}
	got := ids(t, x, q)
	slices.Sort(got)
	if want := slices.Sorted(slices.Values([]string{deckA, deckB})); !slices.Equal(got, want) {
		t.Errorf("Search(%q) after RefreshCards = %v, want %v", q, got, want)
	}
	// After many changed decks, the next query makes the bitmaps again.
	x.amberChanged(make([]uint32, amberChangedMax+1))
	if x.amber.printed != nil {
		t.Error("the bitmaps stay after more changed decks than amberChangedMax")
	}
	x.cache.clear()
	if got := ids(t, x, q); len(got) != 2 {
		t.Errorf("Search(%q) with new bitmaps = %v, want 2 decks", q, got)
	}
}
