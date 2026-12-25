package cardartoverlay

import (
	"fmt"
	"image"
	"slices"
)

// Real ribbons are scarce past place 2: few cards print 3 or more Æmber.
// The ribbon structure of a place (its socket and inset line) is the same
// in every house, so a place without a ribbon of the house borrows the
// ribbon of another house at that place, recolored. The color truth of a
// house is its print and Master Vault ribbons: scans print darker and duller.

// ribbonRef is the reference ribbon of house slug at place k, or nil: the
// house's own ribbon at k, else another house's ribbon at k recolored to
// the house. A scan or a borrowed ribbon is recolored to truth, if any.
func (p *planner) ribbonRef(slug string, k int, truth *stats) (*image.NRGBA, string, error) {
	var other, otherScan *image.NRGBA
	var otherNote, otherScanNote string
	for _, r := range p.src.RefsAt(k, Printed) {
		if r.House != slug && other != nil {
			continue
		}
		m, src, err := p.lookPage(r, k)
		if err != nil {
			return nil, "", err
		}
		// The scan of a misprint shows a wrong ribbon: Sandwyrm prints its
		// Æmber on a dark plate.
		if src == "scan" && slices.Contains(r.Roles, RoleMisprint) {
			continue
		}
		c := CropCell(m, k)
		note := fmt.Sprintf("%s at %d (%s)", r.Card, k, src)
		if r.House == slug {
			if src == "scan" && truth != nil {
				p.recolor(c, k, *truth)
				note += ", recolored to the print"
			}
			return c, note, nil
		}
		switch {
		case src != "scan":
			other, otherNote = c, note
		case otherScan == nil:
			otherScan, otherScanNote = c, note
		}
	}
	// A scan gives the shape where no print shows the place, as Primordial
	// Vault does for place 5.
	if other == nil {
		other, otherNote = otherScan, otherScanNote
	}
	if other == nil {
		return nil, "", nil
	}
	if truth == nil {
		return nil, "", nil
	}
	p.recolor(other, k, *truth)
	return other, otherNote + ", borrowed and recolored", nil
}

// houseLook is the color of the printed ribbons of a house: the stats of the
// flat plate face over its print and Master Vault ribbons, or nil.
func (p *planner) houseLook(slug string) (*stats, error) {
	var sum stats
	n := 0
	for k := 1; k <= Places; k++ {
		for _, r := range p.src.RefsAt(k, Printed) {
			if r.House != slug {
				continue
			}
			m, src, err := p.lookPage(r, k)
			if err != nil {
				return nil, err
			}
			if src == "scan" {
				continue
			}
			s := plateStats(CropCell(m, k), flatPart(p.src, k))
			if s.n == 0 {
				continue
			}
			for c := range 3 {
				sum.mean[c] += s.mean[c]
				sum.sd[c] += s.sd[c]
			}
			n++
		}
	}
	if n == 0 {
		return nil, nil
	}
	for c := range 3 {
		sum.mean[c] /= float64(n)
		sum.sd[c] /= float64(n)
	}
	sum.n = n
	return &sum, nil
}

// recolor maps the plate of a ribbon crop at place k, per channel, to the
// mean and spread of to. The gem is left as it is.
func (p *planner) recolor(c *image.NRGBA, k int, to stats) {
	from := plateStats(c, flatPart(p.src, k))
	if from.n == 0 {
		return
	}
	// Never raise the contrast: it would brighten the inset line and socket.
	var spread [3]float64
	for ch := range 3 {
		spread[ch] = min(to.sd[ch]/max(from.sd[ch], 1), 1)
	}
	region := minus(p.src.Plate[k].Mask(k), p.src.Gem[k].Mask(k))
	for i, a := range region.Pix {
		if a < 128 {
			continue
		}
		for ch := range 3 {
			v := float64(c.Pix[4*i+ch])
			c.Pix[4*i+ch] = clamp8((v-from.mean[ch])*spread[ch] + to.mean[ch])
		}
	}
}
