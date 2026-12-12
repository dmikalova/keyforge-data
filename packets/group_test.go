package packets

import (
	"slices"
	"testing"
)

func TestResolveGroups(t *testing.T) {
	leader := func(card string) *RulePacket {
		return &RulePacket{Name: "Leader: " + card, Rows: []RuleRow{{Card: card, Role: RoleAnchor}}}
	}
	r := &Rules{Packets: []*RulePacket{
		leader("Lord Invidius"), leader("Eldest Bear"), leader("Saurus Rex"),
		{Name: "Bot Team", Rows: []RuleRow{{Card: "Bot Bookton", Role: RoleAnchor}}},
	}}
	deck := func(id string, cards ...string) Deck {
		d := Deck{ID: id}
		for _, c := range cards {
			d.Cards = append(d.Cards, Copy{Title: c})
		}
		return d
	}
	decks := []Deck{
		deck("one", "Lord Invidius", "Bot Bookton"),
		deck("two", "Eldest Bear", "Saurus Rex"),
		deck("named", "Eldest Bear", "Saurus Rex"),
		deck("many", "Eldest Bear", "Saurus Rex"),
		deck("none", "Bot Bookton"),
	}
	seeds := []Seed{
		{Packet: "Leader", Deck: "one"},
		{Packet: "Bot Team", Deck: "one"},
		{Packet: "Leader", Deck: "two"},
		{Packet: "Leader", Deck: "two"},
		{Packet: "Leader: Saurus Rex", Deck: "named"},
		{Packet: "Leader", Deck: "named"},
		{Packet: "Leader", Deck: "many"},
		{Packet: "Leader", Deck: "none"},
	}
	out, unresolved := ResolveGroups(seeds, decks, r)

	got := make([]string, 0, len(out))
	for _, s := range out {
		got = append(got, s.Deck+"/"+s.Packet)
	}
	want := []string{
		"one/Leader: Lord Invidius",
		"one/Bot Team",
		"two/Leader: Eldest Bear",
		"two/Leader: Saurus Rex",
		"named/Leader: Saurus Rex",
		"named/Leader: Eldest Bear",
		"many/Leader",
		"none/Leader",
	}
	if !slices.Equal(got, want) {
		t.Errorf("seeds:\n got %q\nwant %q", got, want)
	}
	if len(unresolved) != 2 || unresolved[0].Deck != "many" || unresolved[1].Deck != "none" {
		t.Errorf("unresolved %+v", unresolved)
	}
	if Group("Leader: Eldest Bear") != "Leader" || Group("Bot Team") != "" {
		t.Error("Group")
	}
}
