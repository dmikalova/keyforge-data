package packets

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
)

// Published returns the known packets for the dataset
// (overrides/_packets.json). Decks counts the decks with a confident
// packet in the final classification. A packet without a model has only its name
// and description. The unknown packets stay out until a person names them.
func (r *Result) Published() []card.Packet {
	var out []card.Packet
	for i, p := range r.Packets {
		if !p.Known {
			continue
		}
		cp := card.Packet{
			Name: p.Name, Description: p.Description, Confidence: p.Confidence,
			Decks:   r.count(i),
			Titular: r.opts.Titular[p.Name],
		}
		if cp.Confidence == "" {
			cp.Confidence = "none"
		}
		md := p.model
		if len(md.cards) > 0 {
			cp.Prior = digits(md.prior)
			for i, c := range md.cards {
				pc := card.PacketCard{
					Signature: slices.Contains(p.sig, c),
					In:        digits(md.q[i]), Out: digits(md.p[i]),
				}
				if l, n, ok := ParseListFeature(r.m.names[c]); ok {
					pc.AnyOf, pc.Min = l, n
				} else if t, n, ok := ParseTraitFeature(r.m.names[c]); ok {
					pc.Trait, pc.Min = t, n
				} else {
					pc.Title, pc.Token = strings.CutSuffix(r.m.names[c], tokenSuffix)
				}
				cp.Cards = append(cp.Cards, pc)
			}
		}
		out = append(out, cp)
	}
	return out
}

// tokenSuffix is the end of the feature name of a token creature
// (Copy.Feature).
const tokenSuffix = " (token)"

// digits rounds a value to 6 significant digits, so that the file stays
// short and the model keeps its small rates.
func digits(v float64) float64 {
	if v == 0 || math.IsInf(v, 0) || math.IsNaN(v) {
		return v
	}
	f, err := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 6, 64), 64)
	if err != nil {
		return v
	}
	return f
}

// count returns the number of decks where packet i has a posterior of
// Options.Confident or more.
func (r *Result) count(i int) int {
	n := 0
	for _, post := range r.Post {
		if post[i] >= logit(r.opts.Confident) {
			n++
		}
	}
	return n
}
