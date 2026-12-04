package scan

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"testing"
)

// fakeCard draws a reference card image: a dark frame and blocks of
// random colors from a seed.
func fakeCard(seed uint64) *image.NRGBA {
	rng := rand.New(rand.NewPCG(seed, 7))
	img := image.NewNRGBA(image.Rect(0, 0, RefW, RefH))
	const block = 15
	cols := make([]color.NRGBA, (RefW/block)*(RefH/block))
	for i := range cols {
		cols[i] = color.NRGBA{R: uint8(rng.IntN(256)), G: uint8(rng.IntN(256)),
			B: uint8(rng.IntN(256)), A: 255}
	}
	for y := range RefH {
		for x := range RefW {
			c := cols[(y/block)*(RefW/block)+x/block]
			if x < 6 || y < 6 || x >= RefW-6 || y >= RefH-6 {
				c = color.NRGBA{R: 30, G: 30, B: 30, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// placed is a card on a fake bed.
type placed struct {
	ref      *image.NRGBA
	cx, cy   float64
	angle    float64 // degrees of the long side to the bed x axis
	rotation int     // 90: the top of the card is at the left
	ox, oy   float64 // the print offset from the cut, in upright bed pixels
}

// fakeBed draws cards sideways on white paper at a scale of s bed pixels
// for each reference pixel. The cut of each card has the size of the print
// and shows a grey border where the print is off.
func fakeBed(w, h int, s float64, cards []placed) *Bed {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 250
	}
	for _, c := range cards {
		box := Box{CX: c.cx, CY: c.cy, W: RefH * s, H: RefW * s, Angle: c.angle}
		f := box.Upright(c.rotation)
		ref := FromImage(c.ref)
		for y := int(c.cy - box.W); y < int(c.cy+box.W); y++ {
			for x := int(c.cx - box.W); x < int(c.cx+box.W); x++ {
				// The inverse of the frame: the axes are unit and
				// orthogonal.
				dx, dy := float64(x)-f.CX, float64(y)-f.CY
				u := dx*f.UX + dy*f.UY
				v := dx*f.VX + dy*f.VY
				if math.Abs(u) > box.H/2 || math.Abs(v) > box.W/2 {
					continue
				}
				r := (u-c.ox)/s + RefW/2
				q := (v-c.oy)/s + RefH/2
				col := [3]float32{0.35, 0.35, 0.35}
				if r >= 0 && q >= 0 && r < RefW && q < RefH {
					p := 3 * (int(q)*RefW + int(r))
					copy(col[:], ref.Pix[p:p+3])
				}
				i := img.PixOffset(x, y)
				for k := range 3 {
					img.Pix[i+k] = to8(col[k])
				}
			}
		}
	}
	return NewBed(img)
}

const testScale = 2.0

func testBed() (*Bed, []placed) {
	cards := []placed{
		{ref: fakeCard(1), cx: 600, cy: 450, angle: 0.4, rotation: 90, ox: 10, oy: -6},
		{ref: fakeCard(2), cx: 1600, cy: 460, angle: -0.6, rotation: 270, ox: -8, oy: 4},
		{ref: fakeCard(3), cx: 610, cy: 1250, angle: 0.2, rotation: 270, ox: 0, oy: 12},
	}
	return fakeBed(2200, 1700, testScale, cards), cards
}

func TestDetect(t *testing.T) {
	bed, cards := testBed()
	boxes := Detect(bed)
	if len(boxes) != len(cards) {
		t.Fatalf("found %d cards, want %d", len(boxes), len(cards))
	}
	for i, b := range boxes {
		c := cards[i]
		if b.Slot != i+1 {
			t.Errorf("box %d: slot %d", i, b.Slot)
		}
		if math.Hypot(b.CX-c.cx, b.CY-c.cy) > 4 {
			t.Errorf(
				"slot %d: centre (%.1f, %.1f), want (%.0f, %.0f)",
				b.Slot,
				b.CX,
				b.CY,
				c.cx,
				c.cy,
			)
		}
		if math.Abs(b.Angle-c.angle) > 0.2 {
			t.Errorf("slot %d: angle %.2f, want %.2f", b.Slot, b.Angle, c.angle)
		}
		if math.Abs(b.W-RefH*testScale) > 8 || math.Abs(b.H-RefW*testScale) > 8 {
			t.Errorf("slot %d: size %.0f x %.0f", b.Slot, b.W, b.H)
		}
	}
}

func TestIdentifyAndAlign(t *testing.T) {
	bed, cards := testBed()
	var cands []*Candidate
	refs := map[string]*Ref{}
	for i, seed := range []uint64{1, 2, 3, 4} {
		ref := NewRef(fakeCard(seed))
		key := string(rune('a' + i))
		refs[key] = ref
		cands = append(cands, NewCandidate(key, key, ref))
	}
	for i, box := range Detect(bed) {
		c := cards[i]
		m := Identify(bed, box, cands)
		if want := string(rune('a' + i)); m.Candidate.Key != want || m.Rotation != c.rotation {
			t.Errorf("slot %d: %s turned %d, want %s turned %d", box.Slot,
				m.Candidate.Key, m.Rotation, want, c.rotation)
			continue
		}
		if m.Score-m.Second < 0.2 {
			t.Errorf("slot %d: score %.2f, second %.2f", box.Slot, m.Score, m.Second)
		}
		fit := Align(m.Candidate.Ref, bed, box.Upright(m.Rotation), box, ScaleOf(box))
		// The fit is relative to the detected box centre; the test knows
		// the true centre.
		u, v := fit.Map(RefW/2, RefH/2)
		f := box.Upright(m.Rotation)
		x, y := f.Point(u, v)
		g := Box{CX: c.cx, CY: c.cy, Angle: c.angle}.Upright(c.rotation)
		wx, wy := g.Point(c.ox, c.oy)
		if d := math.Hypot(x-wx, y-wy); d > 1 {
			t.Errorf("slot %d: print centre off by %.2f px (fit %+v)", box.Slot, d, fit)
		}
		if math.Abs(fit.Scale-testScale) > 0.01 {
			t.Errorf("slot %d: scale %.3f, want %.1f", box.Slot, fit.Scale, testScale)
		}
		crop := Crop(bed, f, fit)
		small := Shrink(crop, CropScale)
		if d := MeanAbsDiff(small, FromImage(c.ref), image.Rect(20, 20, 280, 400)); d > 0.03 {
			t.Errorf("slot %d: crop differs from the reference by %.3f", box.Slot, d)
		}
	}
}

func TestFFTRoundTrip(t *testing.T) {
	re := []float64{1, 2, 3, 4, 0, -1, 5, 2}
	im := make([]float64, len(re))
	orig := make([]float64, len(re))
	copy(orig, re)
	fft(re, im, false)
	if math.Abs(re[0]-16) > 1e-9 {
		t.Errorf("DC %v, want 16", re[0])
	}
	fft(re, im, true)
	for i := range re {
		if math.Abs(re[i]-orig[i]) > 1e-9 || math.Abs(im[i]) > 1e-9 {
			t.Fatalf("round trip %v, want %v", re, orig)
		}
	}
}

func TestDescreen(t *testing.T) {
	// A smooth ramp with a fine dot pattern on top.
	const w, h = 400, 300
	img := NewRGB(w, h)
	clean := NewGray(w, h)
	for y := range h {
		for x := range w {
			base := 0.3 + 0.4*float64(x)/w
			dots := 0.15 * math.Cos(2*math.Pi*(float64(x)*0.28+float64(y)*0.11))
			clean.Pix[y*w+x] = float32(base)
			for c := range 3 {
				img.Pix[3*(y*w+x)+c] = float32(base + dots)
			}
		}
	}
	out, info := Descreen(img)
	if info.Bins == 0 {
		t.Fatal("no peak found")
	}
	var before, after float64
	g := out.Gray()
	in := img.Gray()
	for y := 20; y < h-20; y++ {
		for x := 20; x < w-20; x++ {
			i := y*w + x
			before += math.Abs(float64(in.Pix[i] - clean.Pix[i]))
			after += math.Abs(float64(g.Pix[i] - clean.Pix[i]))
		}
	}
	if after > before/5 {
		t.Errorf("error %.1f after the descreen, %.1f before", after, before)
	}
}

func TestFitColor(t *testing.T) {
	ref := NewRGB(RefW, RefH)
	rng := rand.New(rand.NewPCG(3, 3))
	for i := range ref.Pix {
		ref.Pix[i] = 0.1 + 0.8*rng.Float32()
	}
	// The card is darker and has a blue cast.
	card := NewRGB(RefW, RefH)
	for i := 0; i < len(ref.Pix); i += 3 {
		card.Pix[i] = 0.8*ref.Pix[i] + 0.02
		card.Pix[i+1] = 0.85 * ref.Pix[i+1]
		card.Pix[i+2] = 0.7*ref.Pix[i+2] + 0.2
	}
	alpha := NewGray(RefW, RefH)
	for i := range alpha.Pix {
		alpha.Pix[i] = 1
	}
	m := FitColor(card, ref, alpha, ArtBox)
	if d := MeanAbsDiff(m.Apply(card), ref, ArtBox); d > 0.005 {
		t.Errorf("difference %.4f after the color map", d)
	}
}

// TestSpecialBorder prints a card with another frame and text box: only the
// house badge and the art are the same as the reference. The fit must flag
// the card and still find the print from the anchors.
func TestSpecialBorder(t *testing.T) {
	ref := fakeCard(5)
	printed := fakeCard(6)
	for _, a := range Anchors {
		for y := a.Min.Y; y < a.Max.Y; y++ {
			for x := a.Min.X; x < a.Max.X; x++ {
				printed.SetNRGBA(x, y, ref.NRGBAAt(x, y))
			}
		}
	}
	c := placed{ref: printed, cx: 600, cy: 450, angle: 0.3, rotation: 90, ox: 6, oy: 8}
	bed := fakeBed(1200, 900, testScale, []placed{c})
	boxes := Detect(bed)
	if len(boxes) != 1 {
		t.Fatalf("found %d cards", len(boxes))
	}
	box := boxes[0]
	fit, special := AlignCard(NewRef(ref), bed, box.Upright(90), box)
	if !special {
		t.Errorf("fit score %.3f: want a special border", fit.Score)
	}
	u, v := fit.Map(RefW/2, RefH/2)
	x, y := box.Upright(90).Point(u, v)
	wx, wy := Box{CX: c.cx, CY: c.cy, Angle: c.angle}.Upright(90).Point(c.ox, c.oy)
	if d := math.Hypot(x-wx, y-wy); d > 1.5 {
		t.Errorf("print centre off by %.2f px (fit %+v)", d, fit)
	}
}
