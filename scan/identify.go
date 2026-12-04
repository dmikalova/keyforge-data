package scan

import (
	"math"
	"sync"
)

// Candidate is a card that a scan can show, with its reference image.
type Candidate struct {
	// Key names the candidate for the caller, for example a card ID.
	Key string
	// Group names the cards with the same image, for example the title.
	// The second best score leaves out the candidates of the same group.
	Group string
	Ref   *Ref
	thumb *Gray
	mask  []bool
}

// NewCandidate makes a candidate and its thumbnail.
func NewCandidate(key, group string, ref *Ref) *Candidate {
	t, m := RefThumb(ref)
	return &Candidate{Key: key, Group: group, Ref: ref, thumb: t, mask: m}
}

// Match is the result of the identification of one card.
type Match struct {
	Candidate *Candidate
	// Rotation is the clockwise turn in degrees that makes the card
	// upright: 90 or 270.
	Rotation int
	Score    float64
	// Second is the best score of a candidate of another group. A small
	// gap to Score means that the card is not sure.
	Second float64
	// Flipped is the score of the best candidate in the other rotation. A
	// small gap to Score means that the rotation is not sure.
	Flipped float64
}

type thumbResult struct {
	c     *Candidate
	rot   int
	score float64
}

// Identify finds the candidate and the rotation that match a card best.
func Identify(bed *Bed, box Box, cands []*Candidate) Match {
	scale := ScaleOf(box)
	thumbs := map[int]*Gray{90: CardThumb(bed, box.Upright(90), scale)}
	thumbs[270] = thumbs[90].Rotate180()
	results := make([]thumbResult, 0, 2*len(cands))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, c := range cands {
		wg.Go(func() {
			for _, rot := range []int{90, 270} {
				s := ThumbScore(c.thumb, c.mask, thumbs[rot])
				mu.Lock()
				results = append(results, thumbResult{c: c, rot: rot, score: s})
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return bestMatch(results)
}

func bestMatch(results []thumbResult) Match {
	best := Match{Score: math.Inf(-1)}
	for _, r := range results {
		if r.score > best.Score {
			best = Match{Candidate: r.c, Rotation: r.rot, Score: r.score}
		}
	}
	best.Second, best.Flipped = math.Inf(-1), math.Inf(-1)
	for _, r := range results {
		if best.Candidate != nil && r.c.Group != best.Candidate.Group {
			best.Second = max(best.Second, r.score)
		}
		if r.rot != best.Rotation {
			best.Flipped = max(best.Flipped, r.score)
		}
	}
	return best
}

// ScaleOf is the expected scale from reference pixels to bed pixels: the
// card box size over the reference size.
func ScaleOf(box Box) float64 {
	return (box.W/RefH + box.H/RefW) / 2
}
