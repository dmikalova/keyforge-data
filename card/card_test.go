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
