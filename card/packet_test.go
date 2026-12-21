package card

import (
	"encoding/json/v2"
	"math"
	"slices"
	"testing"
)

// TestPacketTrait checks a trait feature: it needs Min titles with the
// trait.
func TestPacketTrait(t *testing.T) {
	p := Packet{MinScore: 1, Cards: []PacketCard{
		{Trait: "bräkken", Min: 3, Weight: 0.5},
		{Title: "Hallafest", Weight: 0.5},
	}}
	var d PacketDeck
	d.Add("Vulka", []string{"giant", "bräkken"})
	d.Add("Vulka", []string{"giant", "bräkken"})
	d.Add("Ged Hammer", []string{"giant", "bräkken"})
	d.Add("Hallafest", nil)
	if p.Has(d) {
		t.Error("2 Bräkken titles: want no packet")
	}
	d.Add("Harmal Atoon", []string{"giant", "bräkken"})
	if !p.Has(d) {
		t.Error("3 Bräkken titles and Hallafest: want the packet")
	}
}

// TestPacketNoModel checks that a packet without MinScore matches no deck.
func TestPacketNoModel(t *testing.T) {
	p := Packet{Cards: []PacketCard{{Title: "Hallafest", Weight: 1}}}
	if p.Has(PacketDeck{Cards: map[string]bool{"Hallafest": true}}) {
		t.Error("no MinScore: want no packet")
	}
}

// TestPacketAnyOf checks a list feature: the deck needs Min of the titles,
// or 1 if Min is 0.
func TestPacketAnyOf(t *testing.T) {
	list := []string{"Saury About That", "Epic Poem", "City Gates"}
	one := PacketCard{AnyOf: list}
	two := PacketCard{AnyOf: list, Min: 2}
	d := PacketDeck{Cards: map[string]bool{"Exile": true, "Epic Poem": true}}
	if !d.Has(one) || d.Has(two) {
		t.Errorf("1 list card: Has(1+) = %v, Has(2+) = %v", d.Has(one), d.Has(two))
	}
	d.Cards["City Gates"] = true
	if !d.Has(two) {
		t.Error("2 list cards: want Has(2+)")
	}
	if (PacketDeck{Cards: map[string]bool{"Exile": true}}).Has(one) {
		t.Error("no list card: want not Has(1+)")
	}
	p := Packet{MinScore: 1, Cards: []PacketCard{
		{Title: "Exile", Weight: 0.5},
		{AnyOf: list, Min: 1, Weight: 0.5},
	}}
	if !p.Has(d) {
		t.Error("Exile and the list: want the packet")
	}
	if p.Has(PacketDeck{Cards: map[string]bool{"Exile": true}}) {
		t.Error("only Exile: want no packet")
	}
}

// TestPacketJSON checks that a model without list features still reads,
// and that a list feature keeps its titles and minimum.
func TestPacketJSON(t *testing.T) {
	var old Packet
	if err := json.Unmarshal([]byte(`{"name":"Clocks","confidence":"high",`+
		`"cards":[{"trait":"clock","min":3,"signature":true,"in":0.9,"out":0.01}],`+
		`"prior":-3,"decks":238}`), &old); err != nil {
		t.Fatal(err)
	}
	if c := old.Cards[0]; c.Trait != "clock" || c.Min != 3 || c.AnyOf != nil {
		t.Errorf("old model: %+v", c)
	}
	p := Packet{Name: "Dino Piñata", Cards: []PacketCard{
		{AnyOf: []string{"City Gates", "Epic Poem"}, Min: 2, Weight: 0.5},
	}}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var back Packet
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if c := back.Cards[0]; len(c.AnyOf) != 2 || c.Min != 2 || c.Title != "" {
		t.Errorf("round trip of %s: %+v", b, c)
	}
}

// TestDeckPackets checks that a deck with 2 packets that are not titular
// does not get a titular packet, and that a deck with 1 such packet does.
func TestDeckPackets(t *testing.T) {
	model := func(name, title string, titular bool) Packet {
		return Packet{Name: name, Confidence: "high", Titular: titular, MinScore: 1,
			Cards: []PacketCard{{Title: title, Weight: 1}}}
	}
	ps := []Packet{
		model("Keyraken", "Keyraken", false),
		model("Antiquities Dealer", "Antiquities Dealer", true),
		model("Shadows Weapons", "Miasma Bomb", false),
		{Name: "Capture Chaos", Confidence: "none"},
	}
	deck := func(titles ...string) PacketDeck {
		d := PacketDeck{Cards: map[string]bool{}}
		for _, c := range titles {
			d.Cards[c] = true
		}
		return d
	}
	all := deck("Keyraken", "Antiquities Dealer", "Miasma Bomb")
	if got := DeckPackets(ps, all); len(got) != 2 || got[0] != 0 || got[1] != 2 {
		t.Errorf("2 other packets: got %v, want [0 2]", got)
	}
	one := deck("Keyraken", "Antiquities Dealer")
	if got := DeckPackets(ps, one); len(got) != 2 || got[0] != 0 || got[1] != 1 {
		t.Errorf("1 other packet: got %v, want [0 1]", got)
	}

	// Confirmed packets win over the rules. An unknown name is skipped,
	// and a deck without a known confirmed name gets the rules.
	if got := PacketsOf(
		ps,
		[]string{"Shadows Weapons", "Capture Chaos", "Nope"},
		one,
	); !slices.Equal(
		got,
		[]int{2, 3},
	) {
		t.Errorf("confirmed: got %v, want [2 3]", got)
	}
	if got := PacketsOf(ps, []string{"Nope"}, one); !slices.Equal(got, []int{0, 1}) {
		t.Errorf("unknown confirmed name: got %v, want the rules [0 1]", got)
	}
}

// TestPacketScore checks a rule model: the weights of the features that the
// deck has add up, and the deck has the packet at MinScore.
func TestPacketScore(t *testing.T) {
	p := Packet{Name: "Total Exhaustion", Confidence: "medium", MinScore: 1, Cards: []PacketCard{
		{Title: "Nightmare Inducer", Weight: 0.75, PacketOnly: true},
		{Title: "Echo Pearl", Weight: 0.75, PacketOnly: true},
		{AnyOf: []string{"Sparkfist", "Sleep with the Fishes"}, Min: 2, Weight: 0.5},
	}}
	cases := []struct {
		cards []string
		score float64
		has   bool
	}{
		{[]string{"Nightmare Inducer"}, 0.75, false},
		{[]string{"Nightmare Inducer", "Sparkfist"}, 0.75, false},
		{[]string{"Nightmare Inducer", "Sparkfist", "Sleep with the Fishes"}, 1.25, true},
		{[]string{"Nightmare Inducer", "Echo Pearl"}, 1.5, true},
	}
	for _, c := range cases {
		var d PacketDeck
		for _, t := range c.cards {
			d.Add(t, nil)
		}
		if got := p.Score(d); math.Abs(got-c.score) > 1e-9 || p.Has(d) != c.has {
			t.Errorf("%v: score %v has %v, want %v %v", c.cards, got, p.Has(d), c.score, c.has)
		}
	}
}

// TestDeckPacketsFill checks that the titular packets only fill a deck up
// to 2 packets, the strongest first.
func TestDeckPacketsFill(t *testing.T) {
	rule := func(name string, titular bool, cards ...PacketCard) Packet {
		return Packet{Name: name, Confidence: "high", Titular: titular, MinScore: 1, Cards: cards}
	}
	ps := []Packet{
		rule("Leader", true, PacketCard{AnyOf: []string{"Eldest Bear"}, Weight: 1}),
		rule("Deusillus", true, PacketCard{Title: "Deusillus", Weight: 1},
			PacketCard{Title: "It’s Coming...", Weight: 0.5}),
		rule("Antiquities Dealer", true, PacketCard{Title: "Antiquities Dealer", Weight: 1}),
		rule("Keyraken", false, PacketCard{Title: "Legendary Keyraken", Weight: 1}),
	}
	var d PacketDeck
	for _, c := range []string{
		"Eldest Bear", "Deusillus", "It’s Coming...", "Antiquities Dealer", "Legendary Keyraken",
	} {
		d.Add(c, nil)
	}
	if got := DeckPackets(ps, d); len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Errorf("got %v, want [1 3]", got)
	}
}

// TestDeckPacketsHouses checks a packet with a House, a packet twice with
// Max 2, and a fill-in packet that does not count the cards of another
// packet.
func TestDeckPacketsHouses(t *testing.T) {
	rule := func(name string, titular bool, cards ...PacketCard) Packet {
		return Packet{
			Name: name, Confidence: "high", Titular: titular, MinScore: 1, Fill: 0.75,
			Cards: cards,
		}
	}
	leader := rule("Leader", true,
		PacketCard{Title: "Eldest Bear", Weight: 0.75},
		PacketCard{Title: "Lord Invidius", Weight: 0.75},
		PacketCard{Title: "Mad Prophet Gizelhart", Weight: 0.75})
	leader.Max = 2
	damage := rule("Dis Damage", false,
		PacketCard{Title: "Maleficorn", Weight: 0.5}, PacketCard{Title: "Hystricog", Weight: 0.5})
	damage.House = "dis"
	giz := rule("Gizelhart's Legacy", false,
		PacketCard{Title: "Fangs of Gizelhart", Weight: 1},
		PacketCard{AnyOf: []string{"Mad Prophet Gizelhart"}, Weight: 0.5})
	ps := []Packet{damage, giz, leader}
	deck := func(cards ...[2]string) PacketDeck {
		var d PacketDeck
		for _, c := range cards {
			d.AddIn(c[0], c[1], nil)
		}
		return d
	}
	cases := []struct {
		name string
		deck PacketDeck
		want []int
	}{
		{"2 leaders in 2 houses", deck([2]string{"Eldest Bear", "untamed"},
			[2]string{"Lord Invidius", "dis"}), []int{2, 2}},
		{"2 leaders in 1 house", deck([2]string{"Eldest Bear", "untamed"},
			[2]string{"Lord Invidius", "untamed"}), []int{2}},
		{"Dis Damage outside dis", deck([2]string{"Maleficorn", "untamed"},
			[2]string{"Hystricog", "untamed"}), nil},
		{"Dis Damage in dis", deck([2]string{"Maleficorn", "dis"},
			[2]string{"Hystricog", "dis"}), []int{0}},
		{"Gizelhart claims Mad Prophet", deck([2]string{"Fangs of Gizelhart", "sanctum"},
			[2]string{"Mad Prophet Gizelhart", "sanctum"}), []int{1}},
		{"Gizelhart and another leader", deck([2]string{"Fangs of Gizelhart", "sanctum"},
			[2]string{"Mad Prophet Gizelhart", "sanctum"}, [2]string{"Eldest Bear", "untamed"}),
			[]int{1, 2}},
	}
	for _, c := range cases {
		if got := DeckPackets(ps, c.deck); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// TestDeckPacketsMemberNotClaimed checks that a feature without weight (a
// member card) of a packet does not take its card from a fill-in packet.
func TestDeckPacketsMemberNotClaimed(t *testing.T) {
	ps := []Packet{
		{Name: "Cursed Relic", Confidence: "high", MinScore: 1, Fill: 0.75, Cards: []PacketCard{
			{Title: "Cursed Relic", Weight: 1}, {Title: "Shopping Spree"},
		}},
		{Name: "Spree", Confidence: "high", MinScore: 1, Fill: 0.75, Cards: []PacketCard{
			{Title: "Shopping Spree", Weight: 0.75},
		}},
	}
	var d PacketDeck
	d.Add("Cursed Relic", nil)
	d.Add("Shopping Spree", nil)
	if got := DeckPackets(ps, d); !slices.Equal(got, []int{0, 1}) {
		t.Errorf("got %v, want [0 1]", got)
	}
}

// TestDeckPacketsCopies checks step 3 of DeckPackets: a second copy counts
// only for a deck that has 1 packet without copies, and only if the copies
// give it 2 packets.
func TestDeckPacketsCopies(t *testing.T) {
	rule := func(name string, cards ...PacketCard) Packet {
		return Packet{Name: name, Confidence: "high", MinScore: 1, Fill: 0.75, Cards: cards}
	}
	ps := []Packet{
		rule("Keyraken", PacketCard{Title: "Legendary Keyraken", Weight: 1}),
		rule("Star Alliance Laws", PacketCard{Title: "Ceaseforge", Weight: 0.5}),
		rule("Pennys", PacketCard{AnyOf: []string{"Bad Penny", "Rad Penny"}, Min: 2, Weight: 1}),
	}
	deck := func(titles ...string) PacketDeck {
		var d PacketDeck
		for _, c := range titles {
			d.Add(c, nil)
		}
		return d
	}
	for _, tc := range []struct {
		name string
		deck PacketDeck
		want []int
	}{
		// Step 3 does not count 1 copy; step 6 fills the deck with it.
		{"one copy", deck("Legendary Keyraken", "Ceaseforge"), []int{0, 1}},
		{"two copies", deck("Legendary Keyraken", "Ceaseforge", "Ceaseforge"), []int{0, 1}},
		{"two copies of a list card", deck("Legendary Keyraken", "Bad Penny", "Bad Penny"), []int{0, 2}},
		{"no packet", deck("Ceaseforge", "Ceaseforge"), nil},
	} {
		if got := DeckPackets(ps, tc.deck); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	// Score does not count copies.
	if s := ps[1].Score(deck("Ceaseforge", "Ceaseforge")); s != 0.5 {
		t.Errorf("score: got %v, want 0.5", s)
	}
}

// TestDeckPacketsLast checks step 4 of DeckPackets: a last-resort packet
// fills only a deck that the other steps leave with 1 packet, and it never
// takes the slot of another fill-in packet.
func TestDeckPacketsLast(t *testing.T) {
	rule := func(name string, last bool, title string, w float64) Packet {
		return Packet{
			Name: name, Confidence: "high", MinScore: 1, Fill: 0.75, Last: last,
			Cards: []PacketCard{{Title: title, Weight: w}},
		}
	}
	ps := []Packet{
		rule("Capture Chaos", true, "Scrivener Favian", 0.75),
		rule("Dark Æmber Vault", false, "Dark Æmber Vault", 0.75),
		rule("Keyraken", false, "Legendary Keyraken", 1),
	}
	deck := func(titles ...string) PacketDeck {
		var d PacketDeck
		for _, c := range titles {
			d.Add(c, nil)
		}
		return d
	}
	for _, tc := range []struct {
		name string
		deck PacketDeck
		want []int
	}{
		{"last resort", deck("Legendary Keyraken", "Scrivener Favian"), []int{0, 2}},
		{"another fill-in first", deck("Legendary Keyraken", "Scrivener Favian", "Dark Æmber Vault"), []int{1, 2}},
		{"no packet", deck("Scrivener Favian"), nil},
	} {
		if got := DeckPackets(ps, tc.deck); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestDeckPacketsDouble checks step 4 of DeckPackets: a Double packet
// comes twice if it is alone or if the other packet is weak for its Typical
// score and not Sure, before a last-resort packet fills the deck.
func TestDeckPacketsDouble(t *testing.T) {
	ps := []Packet{
		{
			Name: "Capture Chaos", Confidence: "low", MinScore: 1, Fill: 0.75, Last: true,
			Cards: []PacketCard{{Title: "Scrivener Favian", Weight: 0.75}},
		},
		{
			Name: "Keyraken", Confidence: "high", MinScore: 1, Fill: 0.75,
			Cards: []PacketCard{{Title: "Legendary Keyraken", Weight: 1}},
		},
		{
			Name:       "Shard",
			Confidence: "medium",
			MinScore:   1,
			Fill:       0.75,
			Double:     true,
			Cards: []PacketCard{
				{AnyOf: []string{"Shard of Hope", "Shard of Pain"}, Min: 2, Weight: 1},
			},
		},
		{
			Name:       "Mars Abduction",
			Confidence: "high",
			MinScore:   1,
			Fill:       0.75,
			Typical:    1.5,
			Cards: []PacketCard{
				{Title: "Memrox the Red", Weight: 0.75},
				{Title: "Krrrzzzaaap", Weight: 0.75},
			},
		},
		{
			Name: "Rocket Tezzy", Confidence: "high", MinScore: 1, Fill: 0.75, Typical: 2,
			Cards: []PacketCard{{Title: "Rocket Boots", Weight: 1, Sure: true}},
		},
	}
	deck := func(titles ...string) PacketDeck {
		var d PacketDeck
		for _, c := range titles {
			d.Add(c, nil)
		}
		return d
	}
	for _, tc := range []struct {
		name string
		deck PacketDeck
		want []int
	}{
		{"alone", deck("Shard of Hope", "Shard of Pain"), []int{2, 2}},
		{"before last resort", deck("Shard of Hope", "Shard of Pain", "Scrivener Favian"), []int{2, 2}},
		{"with another packet", deck("Shard of Hope", "Shard of Pain", "Legendary Keyraken"), []int{1, 2}},
		{"not double", deck("Legendary Keyraken", "Scrivener Favian"), []int{0, 1}},
		{"weak other packet", deck("Shard of Hope", "Shard of Pain", "Memrox the Red"), []int{2, 2}},
		{
			"typical other packet",
			deck("Shard of Hope", "Shard of Pain", "Memrox the Red", "Krrrzzzaaap"),
			[]int{2, 3},
		},
		{"weak sure packet", deck("Shard of Hope", "Shard of Pain", "Rocket Boots"), []int{2, 4}},
	} {
		if got := DeckPackets(ps, tc.deck); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestDeckPacketsWeakest checks step 6 of DeckPackets: a deck with 1 packet
// gets the best other packet, a tie goes to more evidence cards, and the
// cards of the packet of the deck do not count.
func TestDeckPacketsWeakest(t *testing.T) {
	rule := func(name string, cards ...PacketCard) Packet {
		return Packet{Name: name, Confidence: "high", MinScore: 1, Fill: 0.75, Cards: cards}
	}
	ps := []Packet{
		rule("Bot Team", PacketCard{
			AnyOf: []string{"Doc Bookton", "Helper Bot"}, Min: 2, Weight: 0.25, FillOnly: true,
		}),
		rule("Dis Damage", PacketCard{Title: "Maleficorn", Weight: 1.5}),
		rule("Vault", PacketCard{AnyOf: []string{"Maleficorn"}, Weight: 0.5}),
		rule("Weapons", PacketCard{Title: "The Big One", Weight: 0.5}),
	}
	deck := func(titles ...string) PacketDeck {
		var d PacketDeck
		for _, c := range titles {
			d.Add(c, nil)
		}
		return d
	}
	for _, tc := range []struct {
		name string
		deck PacketDeck
		want []int
	}{
		{"best score", deck("Maleficorn", "The Big One", "Doc Bookton"), []int{1, 3}},
		{"1 weak card", deck("Maleficorn", "Doc Bookton"), []int{0, 1}},
		{"no evidence", deck("Maleficorn"), []int{1}},
	} {
		if got := DeckPackets(ps, tc.deck); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestDeckPacketsPod checks that the cards of a pod model count only in the
// house where the model has its best score.
func TestDeckPacketsPod(t *testing.T) {
	vault := Packet{
		Name: "Dark Æmber Vault", Confidence: "high", MinScore: 1, Fill: 0.75, Pod: true,
		Cards: []PacketCard{
			{Title: "Dark Æmber Vault", Weight: 0.75},
			{AnyOf: []string{"Trimble", "Scrivener Favian"}, Min: 1, Weight: 0.5},
		},
	}
	deck := func(fav string) PacketDeck {
		var d PacketDeck
		d.AddIn("Dark Æmber Vault", "untamed", nil)
		d.AddIn("Scrivener Favian", fav, nil)
		return d
	}
	if got := vault.Score(deck("untamed")); math.Abs(got-1.25) > 1e-9 {
		t.Errorf("same house: got %v, want 1.25", got)
	}
	if got := vault.Score(deck("sanctum")); math.Abs(got-0.75) > 1e-9 {
		t.Errorf("other house: got %v, want 0.75", got)
	}
	vault.Pod = false
	if got := vault.Score(deck("sanctum")); math.Abs(got-1.25) > 1e-9 {
		t.Errorf("no pod: got %v, want 1.25", got)
	}
}

// TestDeckPacketsSure checks that a deck with 2 sure packets gets only
// those packets.
func TestDeckPacketsSure(t *testing.T) {
	rule := func(name, title string, sure bool) Packet {
		return Packet{
			Name: name, Confidence: "high", MinScore: 1, Fill: 0.75,
			Cards: []PacketCard{{Title: title, Weight: 1, Sure: sure}},
		}
	}
	ps := []Packet{
		rule("Hastatus Raptor", "Hastatus Raptor", true),
		rule("Norbyn's Cavern", "Uplink", false),
		rule("Rocket Tezzy", "Rocket Boots", true),
	}
	var d PacketDeck
	for _, c := range []string{"Hastatus Raptor", "Uplink", "Rocket Boots"} {
		d.Add(c, nil)
	}
	if got := DeckPackets(ps, d); !slices.Equal(got, []int{0, 2}) {
		t.Errorf("2 sure packets: got %v, want [0 2]", got)
	}
	// With 1 sure packet, the deck keeps it and the first of the 2 others
	// that tie (step 3 keeps the 2 strongest).
	ps[2].Cards[0].Sure = false
	if got := DeckPackets(ps, d); !slices.Equal(got, []int{0, 1}) {
		t.Errorf("1 sure packet: got %v, want [0 1]", got)
	}
}

// TestDeckPacketsStrongest checks that a deck with more than 2 packets keeps
// the 2 with the most Score over their Typical score.
func TestDeckPacketsStrongest(t *testing.T) {
	rule := func(name, title string, w, typical float64) Packet {
		return Packet{
			Name: name, Confidence: "high", MinScore: 1, Fill: 0.75, Typical: typical,
			Cards: []PacketCard{{Title: title, Weight: w}},
		}
	}
	ps := []Packet{
		rule("Logos Draw-ma", "Library Access", 2.75, 1.5),
		rule("Miss Chievous", "Miss Chievous", 1.5, 1.5),
		rule("Saurian Philosophers", "Philosophers", 1.5, 1.25),
	}
	var d PacketDeck
	for _, c := range []string{"Library Access", "Miss Chievous", "Philosophers"} {
		d.Add(c, nil)
	}
	if got := DeckPackets(ps, d); !slices.Equal(got, []int{0, 2}) {
		t.Errorf("got %v, want [0 2]", got)
	}
}

// TestDeckPacketsYields checks that a packet with a House gives way to a
// pod packet with its home in that house.
func TestDeckPacketsYields(t *testing.T) {
	vault := Packet{
		Name: "Dark Æmber Vault", Confidence: "high", MinScore: 1, Fill: 0.75, Pod: true,
		Cards: []PacketCard{
			{Title: "Dark Æmber Vault", Weight: 0.75},
			{AnyOf: []string{"Maleficorn"}, Min: 1, Weight: 0.5},
		},
	}
	damage := Packet{
		Name: "Dis Damage", Confidence: "high", MinScore: 1, Fill: 0.75, House: "dis",
		Cards: []PacketCard{{Title: "Maleficorn", Weight: 1}},
	}
	other := Packet{
		Name: "Keyraken", Confidence: "high", MinScore: 1, Fill: 0.75,
		Cards: []PacketCard{{Title: "Legendary Keyraken", Weight: 1}},
	}
	ps := []Packet{vault, damage, other}
	deck := func(house string) PacketDeck {
		var d PacketDeck
		d.AddIn("Dark Æmber Vault", house, nil)
		d.AddIn("Maleficorn", "dis", nil)
		d.AddIn("Legendary Keyraken", "untamed", nil)
		return d
	}
	if got := DeckPackets(ps, deck("dis")); !slices.Equal(got, []int{0, 2}) {
		t.Errorf("vault in Dis: got %v, want [0 2]", got)
	}
	if got := DeckPackets(ps, deck("logos")); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("vault in Logos: got %v, want [1 2]", got)
	}
}

// TestDeckPacketsFillOnly checks the weak evidence (FillOnly): it fills an
// open slot, but it gives no third packet and it does not win a slot from
// another fill-in packet.
func TestDeckPacketsFillOnly(t *testing.T) {
	rule := func(name string, cards ...PacketCard) Packet {
		return Packet{Name: name, Confidence: "high", MinScore: 1, Fill: 0.75, Cards: cards}
	}
	weak := PacketCard{AnyOf: []string{"Call of the Void", "Dirge of the Deep"}, Min: 2,
		Weight: 0.25, FillOnly: true}
	ps := []Packet{
		rule("Keyraken", PacketCard{Title: "Legendary Keyraken", Weight: 1}),
		rule("Leader", PacketCard{Title: "Eldest Bear", Weight: 0.75}),
		rule("Total Exhaustion", PacketCard{Title: "Echo Pearl", Weight: 0.75}, weak),
		rule("Varad", PacketCard{Title: "Varad", Weight: 1}),
	}
	deck := func(titles ...string) PacketDeck {
		var d PacketDeck
		for _, c := range titles {
			d.Add(c, nil)
		}
		return d
	}
	te := []string{"Echo Pearl", "Call of the Void", "Dirge of the Deep"}
	for _, c := range []struct {
		name string
		d    PacketDeck
		want []int
	}{
		{"open slot", deck(append(te, "Legendary Keyraken")...), []int{0, 2}},
		{"no third packet", deck(append(te, "Legendary Keyraken", "Varad")...), []int{0, 3}},
		{"no win over a tie", deck(append(te, "Legendary Keyraken", "Eldest Bear")...),
			[]int{0, 1}},
	} {
		if got := DeckPackets(ps, c.d); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	if s := ps[2].Score(deck(te...)); math.Abs(s-1) > 1e-9 {
		t.Errorf("Score = %v, want 1 with the weak cards", s)
	}
}
