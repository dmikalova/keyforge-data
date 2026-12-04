package scan

import (
	"slices"
	"testing"
)

func TestExpected(t *testing.T) {
	got := Expected(2, []string{"capture", "brobnar"})
	want := []string{"house:brobnar", "printed", "printed", "capture", "none"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestSameOrder(t *testing.T) {
	cases := []struct {
		want, got []string
		same      bool
	}{
		{[]string{"draw", "discard"}, []string{"draw", "discard"}, true},
		{[]string{"draw", "discard"}, []string{"discard", "draw"}, false},
		// A misread kind is not an order mismatch.
		{[]string{"draw", "discard"}, []string{"amber", "draw"}, true},
	}
	for _, c := range cases {
		if got := sameOrder(c.want, c.got); got != c.same {
			t.Errorf("sameOrder(%v, %v) = %v", c.want, c.got, got)
		}
	}
}

func TestKindAndSlotOK(t *testing.T) {
	if k := kindOf(Slot{Red: 0.5, Gold: 0.16}, false); k != "damage" {
		t.Errorf("red slot: %s", k)
	}
	if k := kindOf(Slot{Gold: 0.1, Orange: 0.2, Dark: 0.2}, false); k != "capture" {
		t.Errorf("gold slot with a bar: %s", k)
	}
	if k := kindOf(Slot{Gold: 0.15, Orange: 0.3}, false); k != KindGold {
		t.Errorf("gold slot: %s", k)
	}
	if k := kindOf(Slot{Blue: 0.9}, true); k != SlotNone {
		t.Errorf("unchanged slot: %s", k)
	}
	if !slotOK(SlotPrinted, SlotNone, true) || slotOK(SlotPrinted, SlotNone, false) {
		t.Error("an unchanged printed pip is fine only where the base card has one")
	}
	if !slotOK("house:mars", KindOther, false) || slotOK("house:mars", SlotNone, false) {
		t.Error("a house icon must change the slot")
	}
}
