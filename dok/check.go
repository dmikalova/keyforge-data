package dok

import (
	"cmp"
	"slices"
)

// The gate of ADR 0017: the DoK order counts for the decks without a date
// only if a Master Vault slice agrees with it.
const (
	// GateShare is the least share of the decks that are in order.
	GateShare = 0.99
	// GateReverse is the shortest run of neighbours in the reverse order
	// that counts as a reversed block. In a random order, a run this long is
	// about one in 3.6 million.
	GateReverse = 10
)

// Order compares a Master Vault order with the DoK order.
type Order struct {
	// Decks is the number of decks that both orders have.
	Decks int
	// InOrder is the size of the largest group of decks that has the same
	// order in both.
	InOrder int
	// Reverse is the longest run of neighbours in the reverse order.
	Reverse int
	// Shift99 and ShiftMax are the 99th percentile and the maximum of the
	// distance between the two places of a deck, in decks of the slice.
	Shift99, ShiftMax int
}

// Compare compares the DoK numbers of decks that are in the Master Vault
// order.
func Compare(seqs []int64) Order {
	o := Order{Decks: len(seqs)}
	if len(seqs) == 0 {
		return o
	}
	var tails []int64
	run := 1
	o.Reverse = 1
	for i, s := range seqs {
		at, _ := slices.BinarySearch(tails, s)
		if at == len(tails) {
			tails = append(tails, s)
		} else {
			tails[at] = s
		}
		if i > 0 && s < seqs[i-1] {
			run++
		} else {
			run = 1
		}
		o.Reverse = max(o.Reverse, run)
	}
	o.InOrder = len(tails)
	shifts := shifts(seqs)
	o.Shift99, o.ShiftMax = shifts[(len(shifts)-1)*99/100], shifts[len(shifts)-1]
	return o
}

// shifts returns the distance between the two places of each deck, sorted.
func shifts(seqs []int64) []int {
	at := make([]int, len(seqs))
	for i := range at {
		at[i] = i
	}
	slices.SortFunc(at, func(a, b int) int { return cmp.Compare(seqs[a], seqs[b]) })
	out := make([]int, len(at))
	for i, j := range at {
		out[i] = max(i-j, j-i)
	}
	slices.Sort(out)
	return out
}

// Share is the share of the decks that are in order.
func (o Order) Share() float64 {
	if o.Decks == 0 {
		return 0
	}
	return float64(o.InOrder) / float64(o.Decks)
}

// Pass reports whether the order passes the gate.
func (o Order) Pass() bool { return o.Share() >= GateShare && o.Reverse < GateReverse }
