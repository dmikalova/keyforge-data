package card

import "testing"

// TestPacketTrait checks a trait feature and the signature rule.
func TestPacketTrait(t *testing.T) {
	p := Packet{Prior: -3, Cards: []PacketCard{
		{Trait: "bräkken", Min: 3, Signature: true, In: 0.95, Out: 0.001},
		{Title: "Hallafest", In: 0.95, Out: 0.001},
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
	only := PacketDeck{Cards: map[string]bool{"Hallafest": true}}
	if _, ok := p.LogOdds(only); ok {
		t.Error("no signature feature: want not ok")
	}
}
