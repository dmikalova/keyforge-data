package cardartoverlay

import (
	"fmt"
	"image"
	"maps"
	"slices"
	"strings"
)

// A logo swap draws the empty plate of the old house over the corner, and
// fills the pixels of the old logo that the plate leaves open from the card
// itself. Only that fill needs the card: the plate and the class of each
// pixel depend on the old house, the new house and the plate variant alone.
// So the publish step draws them once, as two layers of LogoBox:
//
//   - swap-<key>: the empty plate, cut as the swap needs it;
//   - swapmask-<key>: the class bits of each pixel (see the Mask constants).
//
// The key is <variant>-<old house>, and -<new house> on an artifact or an
// upgrade, whose plate depends on the new logo.

// The swap mask keeps one class in each channel, so that a resampled or
// re-encoded pixel still reads right: R and G are 0 or 255, B holds three
// bits at 128, 64 and 32.
const (
	// MaskDel marks a pixel of the old logo to delete (R).
	MaskDel = 1 << iota
	// MaskBorder marks a pixel of the card border (G).
	MaskBorder
	// MaskArt marks a pixel inside the art window of the variant (B 128).
	MaskArt
	// MaskArtSource marks a pixel that may give art to the smudge: not the
	// printed title banner (B 64).
	MaskArtSource
	// MaskTouched marks a pixel that the old logo touches at all: the border
	// tone skips it (B 32).
	MaskTouched
)

// Houseless is the old house of a card printed with no house: its corner
// plate is grey and has no logo to delete.
const Houseless = "none"

// SwapKey is the key of the swap layers of a plate variant, old house was
// and new house logo.
func SwapKey(variant, was, logo string) string {
	if variant == "creature" {
		return variant + "-" + was
	}
	return variant + "-" + was + "-" + logo
}

// swapLayers are the swap and swapmask layers of every pair of houses with
// a logo layer and a plate layer, from the logo, plate and border layers.
// The old house can also be Houseless, with the grey plate of greys.
func (r *Run) swapLayers(
	layers map[string]*image.NRGBA,
	greys map[string]*image.NRGBA,
) map[string]*image.NRGBA {
	var houses []string
	for name := range layers {
		if h, ok := strings.CutPrefix(name, "logo-"); ok {
			houses = append(houses, h)
		}
	}
	layers = maps.Clone(layers)
	for v, g := range greys {
		layers[PlateLayer(v, Houseless)] = nudgePlate(v, g)
	}
	out := map[string]*image.NRGBA{}
	c := &swapCache{gone: map[string][]uint8{}, cuts: map[string][]bool{}}
	for _, v := range []string{"creature", "artifact", "upgrade"} {
		for _, was := range append(slices.Clone(houses), Houseless) {
			if layers[PlateLayer(v, was)] == nil {
				continue
			}
			for _, logo := range houses {
				if logo == was {
					continue
				}
				key := SwapKey(v, was, logo)
				if out["swap-"+key] != nil {
					continue
				}
				s := r.swap(layers, c, v, was, logo)
				out["swap-"+key] = s.plate
				out["swapmask-"+key] = s.maskImage()
			}
		}
	}
	return out
}

// swapCache keeps the old logo areas and the cut masks of the swaps: the
// pairs of houses share them.
type swapCache struct {
	gone map[string][]uint8
	cuts map[string][]bool
}

// swapPx is the px of a swap layer in a Master Vault px.
const swapPx = logoScale

// swapSet is the plate and the mask bits of one swap.
type swapSet struct {
	w, h  int
	plate *image.NRGBA
	bits  []uint8
}

func (s swapSet) maskImage() *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, s.w, s.h))
	for i, b := range s.bits {
		p := m.Pix[4*i : 4*i+4]
		if b&MaskDel != 0 {
			p[0] = 255
		}
		if b&MaskBorder != 0 {
			p[1] = 255
		}
		if b&MaskArt != 0 {
			p[2] += 128
		}
		if b&MaskArtSource != 0 {
			p[2] += 64
		}
		if b&MaskTouched != 0 {
			p[2] += 32
		}
		p[3] = 255
	}
	return m
}

// swap draws the plate and the mask of one swap. It follows the steps of
// coverLogo in cardart-overlay.js that do not read the card.
func (r *Run) swap(layers map[string]*image.NRGBA, c *swapCache, v, was, logo string) swapSet {
	w, h := LogoBox.Dx()*swapPx, LogoBox.Dy()*swapPx
	n := w * h
	gone, ok := c.gone[was]
	if !ok {
		gone = r.logoArea(layers, was, w, h)
		c.gone[was] = gone
	}
	plate := clone(layers[PlateLayer(v, was)])
	var cut, banner []bool
	if v != "creature" {
		cut, banner = r.cutPlate(layers, c, plate, v, was, logo, gone)
	}
	area := c.mask(r.Src.Cuts, "plate-"+v, w, h)
	win := c.mask(r.Src.Cuts, "art-"+v, w, h)
	pa := func(j int) *uint8 { return &plate.Pix[4*j+3] }
	for j := range n {
		// The plate area ends the upgrade strip above the Æmber holder.
		// Where the old logo reaches below it, the plate stays.
		if area != nil && !area[j] && gone[j] <= 64 {
			*pa(j) = 0
		}
		// The upgrade plate stops at the text box, except where the old
		// logo was: the text box polygon reaches into the printed strip.
		if win != nil && v == "upgrade" && win[j] && gone[j] <= 64 {
			*pa(j) = 0
		}
	}
	border := layers["border-"+v]
	bits := make([]uint8, n)
	for j := range n {
		var b uint8
		if gone[j] > 64 || (cut != nil && cut[j]) {
			b |= MaskDel
		}
		if border != nil && border.Pix[4*j+3] > 0 {
			b |= MaskBorder
		}
		if win == nil || win[j] {
			b |= MaskArt
		}
		if banner == nil || !banner[j] {
			b |= MaskArtSource
		}
		if gone[j] > 0 {
			b |= MaskTouched
		}
		bits[j] = b
	}
	return swapSet{w: w, h: h, plate: plate, bits: bits}
}

// logoArea is the coverage of the old logo area of house h: the polygon
// cuts/logo-<h>.txt, else the logo grown by 2 Master Vault px, as its print
// can sit 1 px off and has a soft shadow.
func (r *Run) logoArea(layers map[string]*image.NRGBA, h string, w, ht int) []uint8 {
	out := make([]uint8, w*ht)
	if p, ok := r.Src.Cuts["logo-"+h]; ok {
		for j := range ht {
			for i := range w {
				if p.Inside(layerPt(i, j)) {
					out[j*w+i] = 255
				}
			}
		}
		return out
	}
	l := layers["logo-"+h]
	if l == nil {
		return out
	}
	// Grow as the union of the logo moved by up to 2 px each way, with the
	// alpha of draws stacked one over another.
	open := make([]float64, w*ht)
	for i := range open {
		open[i] = 1
	}
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			for j := range ht {
				for i := range w {
					x, y := i-dx*swapPx, j-dy*swapPx
					if x < 0 || y < 0 || x >= w || y >= ht {
						continue
					}
					open[j*w+i] *= 1 - float64(l.Pix[l.PixOffset(x, y)+3])/255
				}
			}
		}
	}
	for i, c := range open {
		out[i] = uint8(255*(1-c) + 0.5)
	}
	return out
}

// layerPt is the center of px (i, j) of a swap layer, in Master Vault px of
// LogoBox.
func layerPt(i, j int) Pt {
	return Pt{(float64(i) + 0.5) / swapPx, (float64(j) + 0.5) / swapPx}
}

// mask is the polygon polys[name] in a swap layer, or nil if there is none.
func (c *swapCache) mask(polys map[string]Poly, name string, w, h int) []bool {
	key := fmt.Sprintf("%p/%s", polys, name)
	if m, ok := c.cuts[key]; ok {
		return m
	}
	var out []bool
	if p, ok := polys[name]; ok && len(p) > 2 {
		out = make([]bool, w*h)
		for j := range h {
			for i := range w {
				out[j*w+i] = p.Inside(layerPt(i, j))
			}
		}
	}
	c.cuts[key] = out
	return out
}

// cutPlate cuts the artifact or upgrade plate of house was for the new logo,
// in place. Inside the banner clip of the new logo the plain (creature)
// plate shows; an upgrade keeps its strip there and has no plain plate. The
// printed banner inside the clip goes too: cut marks those pixels. Outside
// the clip, right of the new logo, the printed banner and frame show, except
// where the old logo was. banner marks the pixels of the plate title
// banner.
func (r *Run) cutPlate(
	layers map[string]*image.NRGBA,
	sc *swapCache,
	d *image.NRGBA,
	v, was, logo string,
	gone []uint8,
) (cut, banner []bool) {
	w, h := d.Rect.Dx(), d.Rect.Dy()
	n := w * h
	c := layers[PlateLayer("creature", was)]
	if c == nil {
		c = d
	}
	c = clone(c)
	ref := d
	if v == "upgrade" {
		if a := layers[PlateLayer("artifact", was)]; a != nil {
			ref = a
		}
	}
	ref = clone(ref)
	right, all, low := logoRight(layers["logo-"+logo], w, h)
	clip := sc.mask(r.Src.Banners, logo, w, h)
	inClip := make([]bool, n)
	banner = make([]bool, n)
	for j := range n {
		inClip[j] = clip != nil && clip[j]
		banner[j] = d.Pix[4*j+3] > 127 && ref.Pix[4*j+3] > 127 && c.Pix[4*j+3] < 128
	}
	cut = make([]bool, n)
	for j := range n {
		if !inClip[j] {
			continue
		}
		cut[j] = banner[j]
		if v == "upgrade" {
			if banner[j] {
				d.Pix[4*j+3] = 0
			}
		} else {
			copy(d.Pix[4*j:4*j+4], c.Pix[4*j:4*j+4])
		}
	}
	clearPast(d, right, all, low, inClip, banner, gone)
	return cut, banner
}

// logoRight is the rightmost px of the logo in each row (-1 for none),
// the rightmost of all rows, and the lowest row with a px.
func logoRight(l *image.NRGBA, w, h int) (right []int, all, low int) {
	right = make([]int, h)
	all, low = -1, -1
	for y := range h {
		right[y] = -1
		for x := range w {
			if l != nil && l.Pix[l.PixOffset(x, y)+3] > 64 {
				right[y] = x
			}
		}
		all = max(all, right[y])
		if right[y] >= 0 {
			low = y
		}
	}
	return right, all, low
}

// clearPast clears the plate d right of the new logo, outside the banner
// clip, except where the old logo was.
func clearPast(d *image.NRGBA, right []int, all, low int, inClip, banner []bool, gone []uint8) {
	w, h := d.Rect.Dx(), d.Rect.Dy()
	for y := range h {
		r := all
		switch {
		case right[y] >= 0:
			r = right[y]
		case low >= 0 && y > low:
			r = right[low]
		}
		// Below the logo the banner overhang goes right of its lowest px.
		for x := r + 1; x < w; x++ {
			j := y*w + x
			if !inClip[j] && banner[j] && gone[j] <= 64 {
				d.Pix[4*j+3] = 0
			}
		}
		// A tall logo (the Unfathomable tentacle) passes the plate top: keep
		// the plate edge until the logo ends.
		for x := all + 1; x < w; x++ {
			j := y*w + x
			if !inClip[j] && !banner[j] && gone[j] <= 64 {
				d.Pix[4*j+3] = 0
			}
		}
	}
}

func clone(m *image.NRGBA) *image.NRGBA {
	c := *m
	c.Pix = make([]uint8, len(m.Pix))
	copy(c.Pix, m.Pix)
	return &c
}
