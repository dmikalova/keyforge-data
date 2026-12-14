package enhance

import (
	"image"
	"image/color"
)

const (
	// upgradeEdge is the first Master Vault px right of the left plate strip
	// of an upgrade: the strip runs down the card edge to the text box.
	upgradeEdge = 41
	// upgradeRows is the Master Vault px of rows above the extrusion row
	// whose mean gives the strip face, so no scratch repeats down the strip.
	upgradeRows = 12
	// upgradeOutline is the layer px left of upgradeEdge that keep the
	// inner outline of the extrusion row.
	upgradeOutline = 3 * logoScale
)

// upgradeLayers are the upgrade plates of each house: the artifact plate,
// and the plain (creature) plate for the banner clip, each with the left
// strip of the creature plate run straight down the box.
func upgradeLayers(plates map[string]*image.NRGBA, houses []string) {
	for _, h := range houses {
		cre, ok := plates[PlateLayer("creature", h)]
		if !ok {
			continue
		}
		if art, ok := plates[PlateLayer("artifact", h)]; ok {
			plates[PlateLayer("upgrade", h)] = upgradePlate(art, cre)
		}
		plates[PlateLayer("upgradeplain", h)] = upgradePlate(cre, cre)
	}
}

// upgradePlate is the plate m with the left strip of the plain plate cre
// run down from the last row where m still reaches upgradeEdge: on an
// artifact plate that is under its title banner.
func upgradePlate(m, cre *image.NRGBA) *image.NRGBA {
	b := m.Bounds()
	out := image.NewNRGBA(b)
	copy(out.Pix, m.Pix)
	cx := upgradeEdge*logoScale - 1
	y0, yc := stripRow(m, cx), stripRow(cre, cx)
	if y0 < 0 || yc < 0 {
		return out
	}
	top := max(0, yc-upgradeRows*logoScale)
	face := make([]color.NRGBA, cx+1)
	for x := range cx + 1 {
		var s [4]int
		for y := top; y <= yc; y++ {
			c := cre.NRGBAAt(x, y)
			s[0] += int(c.R)
			s[1] += int(c.G)
			s[2] += int(c.B)
			s[3] += int(c.A)
		}
		n := yc - top + 1
		face[x] = color.NRGBA{
			R: uint8(s[0] / n), G: uint8(s[1] / n), B: uint8(s[2] / n), A: uint8(s[3] / n),
		}
		if x > cx-upgradeOutline {
			face[x] = cre.NRGBAAt(x, yc)
		}
	}
	for y := y0 + 1; y < b.Dy(); y++ {
		for x := range cx + 1 {
			out.SetNRGBA(x, y, face[x])
		}
	}
	return out
}

// stripRow is the last row of the run of opaque pixels of m in column x
// from its first opaque pixel down, or -1 if the column has none.
func stripRow(m *image.NRGBA, x int) int {
	last := -1
	for y := range m.Bounds().Dy() {
		if m.NRGBAAt(x, y).A >= 128 {
			last = y
		} else if last >= 0 {
			break
		}
	}
	return last
}
