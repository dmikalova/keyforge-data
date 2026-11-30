package card

import (
	"bytes"
	"encoding/json/v2"
	"testing"
)

func TestPowerRoundTrips(t *testing.T) {
	for _, p := range []Power{{N: 0}, {N: 7}, {X: true}} {
		b, err := json.Marshal(Card{Power: &p})
		if err != nil {
			t.Fatal(err)
		}
		var c Card
		if err := json.Unmarshal(b, &c); err != nil {
			t.Fatal(err)
		}
		if c.Power == nil || *c.Power != p {
			t.Errorf("power %v round-trips to %v (%s)", p, c.Power, b)
		}
	}
	var c Card
	if err := json.Unmarshal([]byte(`{"power":"4"}`), &c); err != nil || c.Power.N != 4 {
		t.Errorf("power 4: %v %v", c.Power, err)
	}
}

// TestZeroFieldsAreLeftOut checks that the dataset does not write false and
// zero values: a printing that is not a maverick has no "maverick" field.
func TestZeroFieldsAreLeftOut(t *testing.T) {
	b, err := json.Marshal(Card{Printings: []Printing{{Set: "a", Number: "001"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"maverick", "anomaly", "armor", "aember"} {
		if bytes.Contains(b, []byte(`"`+f+`"`)) {
			t.Errorf("%s has %q", b, f)
		}
	}
}

// TestCreatureStatsAreWritten checks that a creature always has power and
// armor in the dataset, also when they are 0, and that a card of another
// type has neither.
func TestCreatureStatsAreWritten(t *testing.T) {
	zero := Power{}
	cases := []struct {
		c    Card
		want []string
		not  []string
	}{
		{Card{Type: "creature", Power: &zero}, []string{`"power":"0"`, `"armor":0`}, nil},
		{
			Card{Type: "creature", Power: &Power{N: 3}, Armor: 2},
			[]string{`"power":"3"`, `"armor":2`},
			nil,
		},
		{Card{Type: "action"}, nil, []string{`"power"`, `"armor"`}},
	}
	for _, tc := range cases {
		b, err := json.Marshal(tc.c, json.Deterministic(true))
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range tc.want {
			if !bytes.Contains(b, []byte(w)) {
				t.Errorf("%s has no %s", b, w)
			}
		}
		for _, n := range tc.not {
			if bytes.Contains(b, []byte(n)) {
				t.Errorf("%s has %s", b, n)
			}
		}
		var back Card
		if err := json.Unmarshal(b, &back); err != nil || back.Armor != tc.c.Armor {
			t.Errorf("round trip of %s: %+v %v", b, back, err)
		}
	}
}
