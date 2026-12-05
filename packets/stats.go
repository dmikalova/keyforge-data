package packets

import (
	"math"
	"slices"
)

// logChoose returns ln C(n, k).
func logChoose(n, k int) float64 {
	if k < 0 || k > n {
		return math.Inf(-1)
	}
	a, _ := math.Lgamma(float64(n + 1))
	b, _ := math.Lgamma(float64(k + 1))
	c, _ := math.Lgamma(float64(n - k + 1))
	return a - b - c
}

// HyperUpper returns P(X >= k) for X hypergeometric: a draw of n from a
// population of size total with good successes. It is the one-sided p-value
// of the Fisher exact test for enrichment.
func HyperUpper(k, n, good, total int) float64 {
	if k <= 0 {
		return 1
	}
	hi := min(n, good)
	if k > hi {
		return 0
	}
	den := logChoose(total, n)
	p := 0.0
	for i := k; i <= hi; i++ {
		p += math.Exp(logChoose(good, i) + logChoose(total-good, n-i) - den)
	}
	return min(p, 1)
}

// BH returns the Benjamini-Hochberg adjusted p-values (q-values) of ps, in
// the order of ps. m is the number of tests; if it is less than len(ps),
// BH uses len(ps).
func BH(ps []float64, m int) []float64 {
	m = max(m, len(ps))
	idx := make([]int, len(ps))
	for i := range idx {
		idx[i] = i
	}
	slices.SortFunc(idx, func(a, b int) int {
		switch {
		case ps[a] < ps[b]:
			return -1
		case ps[a] > ps[b]:
			return 1
		}
		return a - b
	})
	q := make([]float64, len(ps))
	run := 1.0
	for r, i := range slices.Backward(idx) {
		v := ps[i] * float64(m) / float64(r+1)
		run = min(run, v)
		q[i] = run
	}
	return q
}

// Lift returns the ratio of the rate k/n to the base rate good/total.
func Lift(k, n, good, total int) float64 {
	if n == 0 || good == 0 {
		return 0
	}
	return (float64(k) / float64(n)) / (float64(good) / float64(total))
}

// LogRatio returns the log likelihood ratio of a present or absent feature,
// for a feature with rate q in the class and rate p in the baseline.
func LogRatio(present bool, q, p float64) float64 {
	if present {
		return math.Log(q / p)
	}
	return math.Log((1 - q) / (1 - p))
}
