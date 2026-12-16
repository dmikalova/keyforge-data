package deckindex

import (
	"crypto/rand"
	"math/big"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-data/query"
)

// sortRandom is the sort key of a shuffled order. Its argument is the seed.
const sortRandom = "random"

// randomSeeds is the number of seeds that a plain sort:random picks from.
const randomSeeds = 100

// Order is the order of a deck query.
type Order struct {
	// Key is the sort key. Empty is the default order, newest first.
	Key string
	// Desc is true for the largest value first.
	Desc bool
	// Seed is the seed of a random order.
	Seed string
}

// OrderOf returns the order of a canonical query. sort:-key reverses the
// default direction of the key.
func OrderOf(q *query.Query) Order {
	d, _ := q.LastDirective(DirSort)
	key, rev := strings.CutPrefix(d.Value, "-")
	return Order{Key: key, Desc: defaultDesc(key) != rev, Seed: d.Arg}
}

// LimitOf returns the most results of a canonical query, or 0 for no limit.
func LimitOf(q *query.Query) int {
	v, _ := q.Directive(DirLimit)
	n, _ := strconv.Atoi(v)
	return n
}

// defaultDesc reports whether a sort key puts the largest value first when
// it has no minus: the default order and every number sort.
func defaultDesc(key string) bool {
	return key == "" || key == "seen" || isStatSort(key)
}

// directives rewrites the order directives to the canonical sort: order:
// becomes a minus on the key, seed: becomes the argument of
// sort:random(N), and a plain sort:random gets a new seed so the URL keeps
// the order.
func (c *canonizer) directives(q *query.Query) error {
	var (
		out         []query.Directive
		sort, limit *query.Directive
		order, seed string
		hasOrder    bool
		hasSeed     bool
	)
	for _, d := range q.Directives {
		switch d.Name {
		case DirOrder:
			c.note(DirOrder)
			order, hasOrder = d.Value, true
		case DirSeed:
			c.note(DirSeed)
			seed, hasSeed = d.Value, true
		case DirSort:
			sort = &d
		case DirLimit:
			if n, err := strconv.Atoi(d.Value); err != nil || n < 1 {
				return &query.Error{Pos: d.Pos, Msg: "limit: takes a number of results, 1 or more"}
			}
			limit = &d
		default:
			out = append(out, d)
		}
	}
	if hasOrder {
		sort = withOrder(sort, order)
	}
	if sort != nil {
		if strings.TrimPrefix(sort.Value, "-") == sortRandom && sort.Arg == "" {
			sort.Arg = newSeed(seed, hasSeed)
		}
		out = append(out, *sort)
	}
	if limit != nil {
		out = append(out, *limit)
	}
	q.Directives = out
	return nil
}

// withOrder applies an old order:asc or order:desc to a sort directive.
// Without a sort, order:asc is the oldest deck first.
func withOrder(sort *query.Directive, order string) *query.Directive {
	if sort == nil {
		if order != "asc" {
			return nil
		}
		return &query.Directive{Name: DirSort, Value: "-seen"}
	}
	key := strings.TrimPrefix(sort.Value, "-")
	sort.Value = key
	if (order == "desc") != defaultDesc(key) {
		sort.Value = "-" + key
	}
	return sort
}

// newSeed returns the seed of a sort:random: the old seed: value when
// there is one, else a new number.
func newSeed(seed string, ok bool) string {
	seed = strings.ToLower(seed)
	if ok && query.IsArg(seed) {
		return seed
	}
	if ok {
		return strconv.FormatUint(mix(0, seed)%randomSeeds, 10)
	}
	n, err := rand.Int(rand.Reader, big.NewInt(randomSeeds))
	if err != nil {
		return "0"
	}
	return n.String()
}
