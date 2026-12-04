package scan

import (
	"image"
	"math"
	"strings"
)

// The bonus icon column in reference pixels: the centre x of the icons, the
// centre y of the first icon, the step between icons, and the most icons.
const (
	ColumnX    = 40
	ColumnY0   = 80
	ColumnStep = 32.1
	MaxIcons   = 5
)

// The classes of a column slot.
const (
	SlotNone        = "none"
	SlotHouse       = "house"
	SlotPrinted     = "printed"
	SlotEnhancement = "enhancement"
	// KindOther is a changed slot that has none of the color signatures:
	// a house bonus icon, or an icon that the colors do not tell.
	KindOther = "other"
	// KindGold is a gold pip without a dark bar: printed Æmber or an Æmber
	// bonus icon.
	KindGold = "amber"
)

// changedDiff is the mean difference to the Master Vault image above which
// a slot shows something that the base card does not have. On the first 3
// beds the unchanged slots were below 0.08 and the changed slots above
// 0.11, except for one anomaly frame (Timequake, 0.197 on a printed pip).
const changedDiff = 0.10

// Slot is the reading of one place of the bonus icon column.
type Slot struct {
	// Want is what the deck data puts here: "none", "house:<house>",
	// "printed", or the bonus kind ("draw", "capture" …).
	Want string `json:"want"`
	// Diff is the mean absolute difference to the Master Vault image.
	Diff float64 `json:"diff"`
	// The shares of pixels of each color in the slot box, and of dark or
	// grey pixels in the core of the icon: the bar of the capture icon.
	Gold   float64 `json:"gold"`
	Orange float64 `json:"orange"`
	Red    float64 `json:"red"`
	Purple float64 `json:"purple"`
	// White is the share of white pixels in the core of the icon: the "+1"
	// of the power icon.
	White float64 `json:"white,omitempty"`
	Blue  float64 `json:"blue"`
	Dark  float64 `json:"dark"`
	// Lightning is the share of pale blue streak pixels in the plate strip
	// at the left of the icon: the enhancement plate has blue lightning.
	Lightning float64 `json:"lightning"`
	// Plate is the mean color of the plate strip, as hex.
	Plate string `json:"plate"`
	// Kind is what the colors give: "none" for an unchanged slot, else a
	// bonus kind, "amber" for any gold pip, or "other".
	Kind string `json:"kind"`
	OK   bool   `json:"ok"`
}

// ColumnResult is the reading of the bonus icon column of one card.
type ColumnResult struct {
	Slots []Slot `json:"slots"`
	// Order is false when the bonus kinds are in another order than the
	// Master Vault order.
	Order bool `json:"order"`
	OK    bool `json:"ok"`
}

// Expected returns the column that the deck data gives, top to bottom:
// the house bonus icons, the printed Æmber, then the other bonus icons in
// the Master Vault order. Unused places are "none".
func Expected(amber int, icons []string) []string {
	var col []string
	for _, ic := range icons {
		if IsHouseIcon(ic) {
			col = append(col, SlotHouse+":"+ic)
		}
	}
	for range amber {
		col = append(col, SlotPrinted)
	}
	for _, ic := range icons {
		if !IsHouseIcon(ic) {
			col = append(col, strings.ToLower(ic))
		}
	}
	for len(col) < MaxIcons {
		col = append(col, SlotNone)
	}
	return col
}

// bonusKinds are the bonus icons that are not houses.
var bonusKinds = map[string]bool{
	"amber": true, "capture": true, "damage": true, "draw": true, "discard": true, "power": true,
}

// IsHouseIcon reports whether a Master Vault bonus icon is a house.
func IsHouseIcon(s string) bool { return !bonusKinds[strings.ToLower(s)] }

// slotCentre returns the centre of slot k in reference pixels.
func slotCentre(k int) (x, y float64) {
	return ColumnX, ColumnY0 + ColumnStep*float64(k)
}

// hsv returns the hue in degrees, the saturation and the value.
func hsv(r, g, b float32) (h, s, v float64) {
	hi := float64(max(r, g, b))
	lo := float64(min(r, g, b))
	v = hi
	d := hi - lo
	if hi <= 0 || d <= 0 {
		return 0, 0, v
	}
	s = d / hi
	switch {
	case r >= g && r >= b:
		h = math.Mod((float64(g)-float64(b))/d, 6)
	case g >= b:
		h = (float64(b)-float64(r))/d + 2
	default:
		h = (float64(r)-float64(g))/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return h, s, v
}

// colorClass names the color of a pixel for the slot features.
func colorClass(r, g, b float32) string {
	h, s, v := hsv(r, g, b)
	switch {
	case s > 0.45 && v > 0.55 && h >= 38 && h < 62:
		return "gold"
	case s > 0.5 && v > 0.45 && h >= 8 && h < 38:
		return "orange"
	case s > 0.55 && v > 0.4 && (h < 8 || h >= 340):
		return "red"
	case s > 0.35 && v > 0.3 && h >= 260 && h < 330:
		return "purple"
	case s > 0.3 && v > 0.6 && h >= 180 && h < 215:
		return "blue"
	}
	return ""
}

func ratio(n, d float64) float64 {
	if d == 0 {
		return 0
	}
	return math.Round(n/d*1000) / 1000
}

// slotFeatures measures one slot of a card at the reference size.
func slotFeatures(card, ref *RGB, k int) Slot {
	cx, cy := slotCentre(k)
	const r = 15
	var s Slot
	var n, core, diff float64
	counts := map[string]float64{}
	for y := int(cy) - r; y <= int(cy)+r; y++ {
		for x := int(cx) - r; x <= int(cx)+r; x++ {
			i := 3 * (y*card.W + x)
			p := card.Pix[i : i+3]
			for c := range 3 {
				diff += math.Abs(float64(p[c] - ref.Pix[i+c]))
			}
			n++
			counts[colorClass(p[0], p[1], p[2])]++
			if math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) < 9 {
				core++
				if _, sat, v := hsv(p[0], p[1], p[2]); v < 0.3 || (sat < 0.25 && v < 0.75) {
					s.Dark++
				} else if sat < 0.15 && v > 0.85 {
					s.White++
				}
			}
		}
	}
	s.Diff = ratio(diff, 3*n)
	s.Gold, s.Orange, s.Red = ratio(
		counts["gold"],
		n,
	), ratio(
		counts["orange"],
		n,
	), ratio(
		counts["red"],
		n,
	)
	s.Purple, s.Blue = ratio(counts["purple"], n), ratio(counts["blue"], n)
	s.Dark = ratio(s.Dark, core)
	s.White = ratio(s.White, core)
	s.Lightning, s.Plate = plateStrip(card, int(cy))
	return s
}

// plateStrip measures the plate at the left of an icon: the share of pale
// blue streak pixels, and the mean color.
func plateStrip(card *RGB, cy int) (float64, string) {
	var n, streak float64
	var sum [3]float64
	for y := cy - 12; y <= cy+12; y++ {
		for x := 10; x < 21; x++ {
			i := 3 * (y*card.W + x)
			r, g, b := card.Pix[i], card.Pix[i+1], card.Pix[i+2]
			_, s, _ := hsv(r, g, b)
			if b > 0.7 && b-r > 0.08 && s < 0.6 {
				streak++
			}
			sum[0], sum[1], sum[2] = sum[0]+float64(r), sum[1]+float64(g), sum[2]+float64(b)
			n++
		}
	}
	return ratio(streak, n), hex(sum[0]/n, sum[1]/n, sum[2]/n)
}

// PlateColor returns the mean color of the plate strip at the left of slot
// k of an image at the reference size. For a card with printed Æmber, slot
// 0 is the plate of the first printed Æmber.
func PlateColor(img *RGB, k int) string {
	_, cy := slotCentre(k)
	_, c := plateStrip(img, int(cy))
	return c
}

func hex(r, g, b float64) string {
	const digits = "0123456789abcdef"
	out := []byte{'#'}
	for _, v := range []float64{r, g, b} {
		x := int(min(max(v*255+0.5, 0), 255))
		out = append(out, digits[x>>4], digits[x&15])
	}
	return string(out)
}

// kindOf gives the kind of a slot from its features.
func kindOf(s Slot, unchanged bool) string {
	switch {
	case unchanged:
		return SlotNone
	case s.Blue > 0.25:
		return "draw"
	case s.Purple > 0.15:
		return "discard"
	case s.Red > 0.2 && s.White > 0.06:
		return "power"
	case s.Red > 0.3:
		return "damage"
	case s.Gold+s.Orange > 0.25 && s.Dark > 0.08:
		return "capture"
	case s.Gold > 0.06:
		return KindGold
	}
	return KindOther
}

// slotOK checks a slot against what the deck data wants there. A printed
// Æmber must be a gold pip, or unchanged where the base card has a printed
// Æmber pip (basePip). A house bonus icon must be changed; the colors of the house
// circles differ, so the check takes any kind.
func slotOK(want, kind string, basePip bool) bool {
	switch {
	case want == SlotNone:
		return kind == SlotNone
	case want == SlotPrinted:
		return kind == KindGold || (basePip && kind == SlotNone)
	case strings.HasPrefix(want, SlotHouse+":"):
		return kind != SlotNone
	case want == "power":
		return kind == "power" || kind == KindOther
	}
	return kind == want
}

// ReadColumn measures the bonus icon column of an aligned card at the
// reference size, and compares it with the column that the deck data
// gives. ref is the Master Vault image at the reference size. A slot that
// looks like the Master Vault image is unchanged.
func ReadColumn(card, ref *RGB, amber int, icons []string) ColumnResult {
	want := Expected(amber, icons)
	res := ColumnResult{OK: true, Order: true}
	var wantKinds, gotKinds []string
	for k := range MaxIcons {
		s := slotFeatures(card, ref, k)
		s.Want = want[k]
		s.Kind = kindOf(s, s.Diff < changedDiff)
		s.OK = slotOK(s.Want, s.Kind, k < amber)
		res.OK = res.OK && s.OK
		if bonusKinds[s.Want] {
			wantKinds = append(wantKinds, s.Want)
			gotKinds = append(gotKinds, s.Kind)
		}
		res.Slots = append(res.Slots, s)
	}
	res.Order = sameOrder(wantKinds, gotKinds)
	return res
}

// sameOrder reports whether the read kinds are the wanted kinds in the same
// order. It is false only when the read kinds are the wanted kinds in
// another order, so a misread kind does not count as an order mismatch.
func sameOrder(want, got []string) bool {
	if len(want) != len(got) {
		return true
	}
	counts := map[string]int{}
	for _, w := range want {
		counts[w]++
	}
	for _, g := range got {
		counts[g]--
	}
	for _, c := range counts {
		if c != 0 {
			return true
		}
	}
	for i := range want {
		if want[i] != got[i] {
			return false
		}
	}
	return true
}

// Score is the number of slots that match the deck data. The caller uses
// it to pick the copy of a card when a deck has copies with other icons.
func (c ColumnResult) Score() int {
	n := 0
	for _, s := range c.Slots {
		if s.OK {
			n++
		}
	}
	return n
}

// BadgeBox is the house badge at the top left of a reference image.
var BadgeBox = image.Rect(10, 8, 62, 60)

// Badge returns the house badge of an image at the reference size.
func Badge(m *RGB) *RGB {
	out := NewRGB(BadgeBox.Dx(), BadgeBox.Dy())
	for y := range out.H {
		src := 3 * ((y+BadgeBox.Min.Y)*m.W + BadgeBox.Min.X)
		copy(out.Pix[3*y*out.W:3*(y+1)*out.W], m.Pix[src:src+3*out.W])
	}
	return out
}

// BadgeScore is the normalized cross-correlation of two badges over the
// three channels.
func BadgeScore(a, b *RGB) float64 {
	var n, sa, sb, saa, sbb, sab float64
	for i := range a.Pix {
		p, q := float64(a.Pix[i]), float64(b.Pix[i])
		n++
		sa, sb = sa+p, sb+q
		saa, sbb, sab = saa+p*p, sbb+q*q, sab+p*q
	}
	return ncc(n, sa, sb, saa, sbb, sab)
}
