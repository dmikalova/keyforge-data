package scan

import (
	"math"
	"slices"
)

// Box is a card on a bed: a rotated rectangle in bed pixels. W is the long
// side. Angle is the angle in degrees from the bed x axis to the long side,
// from -45 to 45 for a card that lies sideways.
type Box struct {
	CX     float64 `json:"cx"`
	CY     float64 `json:"cy"`
	W      float64 `json:"w"`
	H      float64 `json:"h"`
	Angle  float64 `json:"angle"`
	Slot   int     `json:"slot"`
	pixels int
}

// detectStep is the downscale factor of the detection mask.
const detectStep = 4

// background reports whether a color is the white paper behind the cards:
// bright and without much color.
func background(r, g, b float32) bool {
	hi := max(r, g, b)
	lo := min(r, g, b)
	return lo > 0.80 && hi-lo < 0.10
}

// Detect finds the cards on a bed. It returns them in reading order (left
// to right, then down) with the slot numbers from 1.
func Detect(bed *Bed) []Box {
	mask := cardMask(bed)
	fillHoles(mask)
	labels, sizes := components(mask)
	largest := 0
	for _, s := range sizes {
		largest = max(largest, s)
	}
	var boxes []Box
	for id, s := range sizes {
		if s < largest/3 {
			continue
		}
		boxes = append(boxes, fitBox(labels, mask.W, int32(id+1), s))
	}
	return orderSlots(boxes)
}

// mask is a bitmap at the detection scale.
type mask struct {
	W, H int
	On   []bool
}

func cardMask(bed *Bed) *mask {
	m := &mask{W: bed.W / detectStep, H: bed.H / detectStep}
	m.On = make([]bool, m.W*m.H)
	for y := range m.H {
		for x := range m.W {
			var r, g, b float32
			for dy := range detectStep {
				for dx := range detectStep {
					pr, pg, pb := bed.rgb(x*detectStep+dx, y*detectStep+dy)
					r, g, b = r+pr, g+pg, b+pb
				}
			}
			n := float32(detectStep * detectStep)
			m.On[y*m.W+x] = !background(r/n, g/n, b/n)
		}
	}
	return m
}

// fillHoles turns on each off area that does not touch the border, for
// example a pale text box inside a card frame.
func fillHoles(m *mask) {
	outside := make([]bool, len(m.On))
	var stack []int
	push := func(i int) {
		if !m.On[i] && !outside[i] {
			outside[i] = true
			stack = append(stack, i)
		}
	}
	for x := range m.W {
		push(x)
		push((m.H-1)*m.W + x)
	}
	for y := range m.H {
		push(y * m.W)
		push(y*m.W + m.W - 1)
	}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, j := range neighbours(i, m.W, m.H) {
			push(j)
		}
	}
	for i := range m.On {
		if !outside[i] {
			m.On[i] = true
		}
	}
}

func neighbours(i, w, h int) []int {
	x, y := i%w, i/w
	out := make([]int, 0, 4)
	if x > 0 {
		out = append(out, i-1)
	}
	if x < w-1 {
		out = append(out, i+1)
	}
	if y > 0 {
		out = append(out, i-w)
	}
	if y < h-1 {
		out = append(out, i+w)
	}
	return out
}

// components labels the 4-connected on areas from 1. It returns the labels
// and the size of each label.
func components(m *mask) ([]int32, []int) {
	labels := make([]int32, len(m.On))
	var sizes []int
	var stack []int
	for start, on := range m.On {
		if !on || labels[start] != 0 {
			continue
		}
		id := int32(len(sizes) + 1)
		n := 0
		labels[start] = id
		stack = append(stack[:0], start)
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			n++
			for _, j := range neighbours(i, m.W, m.H) {
				if m.On[j] && labels[j] == 0 {
					labels[j] = id
					stack = append(stack, j)
				}
			}
		}
		sizes = append(sizes, n)
	}
	return labels, sizes
}

// fitBox fits a rotated rectangle to one label with image moments, and
// gives the size from the extents along the axes.
func fitBox(labels []int32, w int, id int32, n int) Box {
	var sx, sy float64
	for i, l := range labels {
		if l == id {
			sx += float64(i % w)
			sy += float64(i / w)
		}
	}
	cx, cy := sx/float64(n), sy/float64(n)
	var mxx, myy, mxy float64
	for i, l := range labels {
		if l == id {
			dx, dy := float64(i%w)-cx, float64(i/w)-cy
			mxx += dx * dx
			myy += dy * dy
			mxy += dx * dy
		}
	}
	theta := 0.5 * math.Atan2(2*mxy, mxx-myy)
	ux, uy := math.Cos(theta), math.Sin(theta)
	lo1, hi1, lo2, hi2 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for i, l := range labels {
		if l != id {
			continue
		}
		dx, dy := float64(i%w)-cx, float64(i/w)-cy
		a := dx*ux + dy*uy
		b := -dx*uy + dy*ux
		lo1, hi1 = min(lo1, a), max(hi1, a)
		lo2, hi2 = min(lo2, b), max(hi2, b)
	}
	s := float64(detectStep)
	// The centre of the extents, not the centroid: the rounded corners and
	// the shadows move the centroid a little.
	ca, cb := (lo1+hi1)/2, (lo2+hi2)/2
	box := Box{
		CX:     (cx+ca*ux-cb*uy+0.5)*s - 0.5,
		CY:     (cy+ca*uy+cb*ux+0.5)*s - 0.5,
		W:      (hi1 - lo1 + 1) * s,
		H:      (hi2 - lo2 + 1) * s,
		Angle:  theta * 180 / math.Pi,
		pixels: n,
	}
	if box.H > box.W {
		box.W, box.H = box.H, box.W
		box.Angle += 90
	}
	for box.Angle > 90 {
		box.Angle -= 180
	}
	for box.Angle <= -90 {
		box.Angle += 180
	}
	return box
}

// orderSlots sorts the boxes in reading order and numbers the slots. A box
// starts a new row when its centre is below the first box of the row by
// more than half a card.
func orderSlots(boxes []Box) []Box {
	slices.SortFunc(boxes, func(a, b Box) int { return cmpFloat(a.CY, b.CY) })
	var out []Box
	for i := 0; i < len(boxes); {
		j := i + 1
		for j < len(boxes) && boxes[j].CY-boxes[i].CY < boxes[i].H/2 {
			j++
		}
		row := boxes[i:j]
		slices.SortFunc(row, func(a, b Box) int { return cmpFloat(a.CX, b.CX) })
		out = append(out, row...)
		i = j
	}
	for i := range out {
		out[i].Slot = i + 1
	}
	return out
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// Frame maps the upright card to the bed. A point (u, v) of the upright
// card, in bed pixels from the centre of the box (u to the right, v down),
// is at C + u*U + v*V on the bed.
type Frame struct {
	CX, CY float64
	UX, UY float64
	VX, VY float64
}

// Upright returns the frame of a box for a turn. Rotation is the clockwise
// turn in degrees, 90 or 270, that makes the sideways card upright: 90 for
// a card with its top at the left of the bed.
func (b Box) Upright(rotation int) Frame {
	t := b.Angle * math.Pi / 180
	ax, ay := math.Cos(t), math.Sin(t)
	// The long side points along a; the short side along b = (-ay, ax).
	f := Frame{CX: b.CX, CY: b.CY, UX: ay, UY: -ax, VX: ax, VY: ay}
	if rotation == 270 {
		f.UX, f.UY, f.VX, f.VY = -f.UX, -f.UY, -f.VX, -f.VY
	}
	return f
}

// Point returns the bed point of an upright point.
func (f Frame) Point(u, v float64) (x, y float64) {
	return f.CX + u*f.UX + v*f.VX, f.CY + u*f.UY + v*f.VY
}

// Gray samples the upright card as gray, with box averages over step x step
// bed pixels for each output pixel. The output centre is the frame centre.
func (f Frame) Gray(bed *Bed, w, h int, step float64) *Gray {
	out := NewGray(w, h)
	const sub = 3
	for j := range h {
		for i := range w {
			var acc float32
			for sj := range sub {
				for si := range sub {
					u := (float64(i) - float64(w-1)/2 + (float64(si)+0.5)/sub - 0.5) * step
					v := (float64(j) - float64(h-1)/2 + (float64(sj)+0.5)/sub - 0.5) * step
					c := bed.sample(f.Point(u, v))
					acc += 0.299*c[0] + 0.587*c[1] + 0.114*c[2]
				}
			}
			out.Pix[j*w+i] = acc / (sub * sub)
		}
	}
	return out
}
