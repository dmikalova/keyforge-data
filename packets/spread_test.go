package packets

import (
	"slices"
	"testing"
)

// TestSpread checks that the spread learns a card from the seed pods: the
// rules know only the anchor A of P, and the seeds show that P brings X.
// A deck with X and no A gets P in the pod of X.
func TestSpread(t *testing.T) {
	list := "packet\tdescription\tpool_min\ttitular\n" +
		"P\t\t\t\n" +
		"Q\t\t\t\n"
	cards := "packet\tcard\trole\tlegacy\n" +
		"P\tA\tanchor\t\n" +
		"Q\tB\tanchor\t\n"
	r, err := testRules(t, list, cards, "card\tsource\nA\tpacket\nB\tpacket\n")
	if err != nil {
		t.Fatal(err)
	}
	var decks []Deck
	add := func(id string, pods map[string][]string) {
		d := Deck{ID: id, Houses: []string{"g", "h", "k"}}
		for h, ts := range pods {
			for _, c := range ts {
				d.Cards = append(d.Cards, Copy{Title: c, House: h})
			}
		}
		decks = append(decks, d)
	}
	for i := range 8 {
		add(string(rune('a'+i)), map[string][]string{"h": {"A", "X"}, "g": {"B"}, "k": {"N"}})
	}
	for i := range 30 {
		add("n"+string(rune('a'+i)), map[string][]string{"h": {"N"}, "g": {"B"}, "k": {"N"}})
	}
	add("open", map[string][]string{"h": {"X", "N"}, "g": {"B"}, "k": {"N"}})
	x := Detect(decks, r)
	res := x.Spread(nil, SpreadOptions{Seed: 1, Z: 2, Min: 1, Batch: 1})
	last := len(decks) - 1
	if got := res.Names(x, last); !slices.Equal(got, []string{"P", "Q"}) {
		t.Errorf("open deck: got %v, want [P Q]", got)
	}
	if res.Pods[last]["h"] != 0 {
		t.Errorf("open deck: P is not in pod h: %v", res.Pods[last])
	}
	for d := range decks {
		if len(res.Pods[d]) != 2 {
			t.Errorf("%s: %d pods, want 2", decks[d].ID, len(res.Pods[d]))
		}
	}
	// Each deck gets 2 packets, so the forced step gives P to every deck.
	rep := x.CompareSpread([]Seed{{Packet: "P", Deck: "a"}}, SpreadOptions{
		Seed: 1, Z: 2, Min: 1, Batch: 1,
	}, 1)
	if rep.Test.TP != 1 || rep.Counts["P"] != [2]int{39, 8} {
		t.Errorf("report: %+v", rep)
	}
}
