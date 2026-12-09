package packets

import (
	"math"
	"strings"
	"testing"
)

// TestEnrich checks the 3 groups of the enrichment table, the shares, the
// lift, the shared-card check and the copies option.
func TestEnrich(t *testing.T) {
	list := "packet\tdescription\tpool_min\ttitular\n" +
		"P\t\t\t\n" +
		"Q\t\t\t\n"
	cards := "packet\tcard\trole\tlegacy\n" +
		"P\tA\tanchor\t\n" +
		"P\tA2\tanchor\t\n" +
		"Q\tB\tanchor\t\n" +
		"Q\tB2\tanchor\t\n" +
		"Q\tS\tpool\t\n"
	r, err := testRules(t, list, cards, "card\tsource\nA\tpacket\nB\tpacket\n")
	if err != nil {
		t.Fatal(err)
	}
	deck := func(id string, titles ...string) Deck {
		d := Deck{ID: id, Houses: []string{"h", "g"}}
		for _, c := range titles {
			d.Cards = append(d.Cards, Copy{Title: c, House: "h"})
		}
		return d
	}
	x := Detect([]Deck{
		deck("p1", "A", "X", "X", "S"),
		deck("p2", "A", "X"),
		deck("p3", "A2", "S"),
		deck("q1", "B", "B2", "S"),
		deck("q2", "B", "B2", "S"),
		deck("o1", "X"),
		deck("o2", "Y"),
	}, r)
	e, err := x.Enrich("P", nil, EnrichOptions{Min: 1})
	if err != nil {
		t.Fatal(err)
	}
	if e.House != "h" || e.Decks != 3 || e.Base != 4 || e.Open != 2 || e.Dilution > 1 {
		t.Fatalf("groups: %+v", e)
	}
	row := func(title string) EnrichRow {
		for _, r := range e.Rows {
			if r.Card == title {
				return r
			}
		}
		t.Fatalf("no row %q", title)
		return EnrichRow{}
	}
	xr := row("X")
	if xr.In != (Share{2, 3}) || xr.Base != (Share{1, 4}) || math.Abs(xr.Lift-8.0/3) > 1e-9 ||
		xr.Z <= 0 {
		t.Errorf("X: %+v", xr)
	}
	sr := row("S")
	if len(sr.Shared) != 1 || sr.Shared[0].Without != (Share{2, 3}) ||
		sr.Shared[0].Other != (Share{2, 2}) {
		t.Errorf("S shared: %+v", sr.Shared)
	}
	e, err = x.Enrich("P", nil, EnrichOptions{Min: 1, Copies: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Rows) != 1 || e.Rows[0].Card != "X" || e.Rows[0].In != (Share{1, 3}) {
		t.Errorf("2 copies: %+v", e.Rows)
	}
	var b strings.Builder
	if err := e.Write(&b, 0); err != nil || !strings.Contains(b.String(), "X ") {
		t.Errorf("Write: %v\n%s", err, b.String())
	}
	if _, err := x.Enrich("none", nil, EnrichOptions{}); err == nil {
		t.Error("want an error for an unknown packet")
	}
}

// TestZScore checks the 2-proportion z-score.
func TestZScore(t *testing.T) {
	if z := zScore(Share{50, 100}, Share{50, 100}); z != 0 {
		t.Errorf("equal shares: %v", z)
	}
	// p = 0.3, se = sqrt(0.3*0.7*(2/100)) = 0.0648; z = 0.2/0.0648.
	if z := zScore(Share{40, 100}, Share{20, 100}); math.Abs(z-3.086) > 0.001 {
		t.Errorf("z = %v", z)
	}
	if z := zScore(Share{0, 0}, Share{1, 2}); z != 0 {
		t.Errorf("empty group: %v", z)
	}
}
