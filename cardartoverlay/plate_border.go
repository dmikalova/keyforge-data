package cardartoverlay

import (
	"image"
	"path/filepath"
)

// borderLayers are the card border of the houseless corner of each
// variant: the part of the corner outside its plate that touches the top
// left. Every card prints the same border, so a swap fills the old logo
// there from it, with no guess.
func (r *Run) borderLayers(greys map[string]*image.NRGBA) (map[string]*image.NRGBA, error) {
	out := map[string]*image.NRGBA{}
	cards := map[string]string{}
	for _, s := range r.Src.Plates {
		cards[s.Variant] = s.Grey
	}
	for _, s := range r.Src.Plates {
		g, ok := greys[s.Variant]
		if !ok {
			continue
		}
		w, h := LogoBox.Dx(), LogoBox.Dy()
		in := borderMask(atMV(g), w, h, borderReach)
		card := s.Grey
		if from, ok := borderFrom[s.Variant]; ok {
			fg, ok := greys[from]
			if !ok {
				continue
			}
			card = cards[from]
			other := borderMask(atMV(fg), w, h, borderReach)
			for i := range in {
				in[i] = in[i] && other[i]
			}
		}
		mv, err := loadImage(filepath.Join(r.Src.MVDir, card))
		if err != nil {
			return nil, err
		}
		m := image.NewNRGBA(image.Rect(0, 0, w*logoScale, h*logoScale))
		for j := range h * logoScale {
			for i := range w * logoScale {
				x, y := i/logoScale, j/logoScale
				if !in[y*w+x] {
					continue
				}
				c := mv.NRGBAAt(LogoBox.Min.X+x, LogoBox.Min.Y+y)
				c.A = 255
				m.SetNRGBA(i, j, c)
			}
		}
		out["border-"+s.Variant] = m
	}
	return out, nil
}

// borderFrom is the variant whose houseless card prints the border of a
// variant. The houseless upgrade, Ghostform, is an anomaly: it prints
// lightning over its border.
var borderFrom = map[string]string{"upgrade": "artifact"}

// borderReach is the part of LogoBox, from the top left, that holds the
// border. Past the plate tips the border joins the art, so the fill stops
// short of them.
const borderReach = 80

// borderMask is the part of the box with no plate (alpha under 64) that
// joins the top left pixel, within reach px of it.
func borderMask(plate *image.NRGBA, w, h, reach int) []bool {
	in := make([]bool, w*h)
	open := func(x, y int) bool {
		return x >= 0 && y >= 0 && x < min(w, reach) && y < min(h, reach) &&
			!in[y*w+x] && plate.NRGBAAt(x, y).A < 64
	}
	stack := [][2]int{{0, 0}}
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !open(p[0], p[1]) {
			continue
		}
		in[p[1]*w+p[0]] = true
		stack = append(stack, [2]int{p[0] + 1, p[1]}, [2]int{p[0] - 1, p[1]},
			[2]int{p[0], p[1] + 1}, [2]int{p[0], p[1] - 1})
	}
	return in
}
