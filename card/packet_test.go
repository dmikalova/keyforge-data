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

// TestPacketLikely checks the rule for a model that is not sure.
func TestPacketLikely(t *testing.T) {
	one := Packet{Confidence: "high", Cards: []PacketCard{
		{Title: "Niffle Kong", Signature: true, In: 1},
		{Title: "Niffle Ape", In: 0.4},
	}}
	trait := Packet{Confidence: "high", Cards: []PacketCard{
		{Trait: "niffle", Min: 3, Signature: true, In: 1},
	}}
	token := Packet{Confidence: "high", Cards: []PacketCard{
		{Title: "Grumpus", Token: true, Signature: true, In: 1},
	}}
	pulled := Packet{Confidence: "high", Cards: []PacketCard{
		{Title: "Niffle Kong", Signature: true, In: 1},
		{Title: "Niffle Queen", In: 0.6},
	}}
	two := Packet{Confidence: "high", Cards: []PacketCard{
		{Title: "Clock", Signature: true, In: 0.6},
		{Title: "Chronometer", Signature: true, In: 0.6},
	}}
	low := Packet{Confidence: PacketLow, Cards: pulled.Cards}
	for name, c := range map[string]struct {
		p    Packet
		want bool
	}{
		"one card":       {one, true},
		"low confidence": {low, true},
		"a trait":        {trait, false},
		"a token":        {token, false},
		"a common card":  {pulled, false},
		"two signatures": {two, false},
		"no features":    {Packet{Confidence: "high"}, false},
	} {
		if got := c.p.Likely(); got != c.want {
			t.Errorf("%s: Likely = %v, want %v", name, got, c.want)
		}
	}
}
