// Package icondraft drafts new icons in the style of the shared icons
// (assets/icons). Gemini draws 4 ideas for one icon on a 2×2 sheet, from a
// brief and a reference sheet of our icons. Cut traces each idea into one
// SVG path in currentColor. The user picks one idea, and the pick goes to
// assets/icons with a row in SOURCES.md.
package icondraft

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg" // Gemini can answer with a JPEG.
	_ "image/png"  // The reference and most sheets are PNG.
	"strconv"
	"strings"

	"github.com/dennwc/gotrace"

	"github.com/dmikalova/keyforge-data/cardartoverlay"
)

// Ideas is the number of ideas on one sheet.
const Ideas = 4

// prompt is the brief of a sheet. It keeps the style of the reference.
const prompt = `You make game icons for a KeyForge card website. The first image shows ` +
	`our current icons: they are flat, solid, pure black silhouettes on white, bold and ` +
	`chunky, with a few cut-out negative-space details, no outlines, no gradients, no ` +
	`shading, no text. They read clearly at 16 pixels.

Make a new icon in exactly the same style for this:
%s

Draw a 2 by 2 grid with four different design ideas for this one icon, one in each ` +
	`quarter, each centered in its quarter with wide white margins. Pure black on pure ` +
	`white only. No letters, no words, no labels, no frames, no borders between quarters. ` +
	`Keep each shape simple: it must still read at 16 pixels.`

// redraw is the part of the prompt for a redraw of a current icon.
const redraw = `

The second image is the current icon for this term. Keep its idea and its ` +
	`main shape unless the brief asks for a change. Make each of the four ideas a ` +
	`refined version of it: simpler, bolder, and clearer at 16 pixels.`

// Prompt returns the Gemini prompt of a sheet for a brief: what the icon
// means and some ideas for its shape.
func Prompt(brief string) string { return fmt.Sprintf(prompt, strings.TrimSpace(brief)) }

// Sheet asks Gemini for one sheet of 4 ideas. ref is the style reference
// (sources/icons/style-ref.png). current is a PNG of the current icon for a
// redraw, or nil for a new icon.
func Sheet(
	ctx context.Context,
	g *cardartoverlay.Gemini,
	name, brief string,
	ref, current []byte,
) ([]byte, error) {
	req := cardartoverlay.Request{Key: name, Prompt: Prompt(brief), Images: [][]byte{ref}}
	if current != nil {
		req.Prompt += redraw
		req.Images = append(req.Images, current)
	}
	res, err := g.Generate(ctx, req)
	if err != nil {
		return nil, err
	}
	if res.Err != "" {
		return nil, errors.New(res.Err)
	}
	if len(res.Images) == 0 {
		return nil, errors.New("icondraft: no image in the reply")
	}
	return res.Images[0], nil
}

// turdSize drops specks of up to this many pixels from the trace.
const turdSize = 20

// Cut traces the 4 quarters of a sheet into 4 SVG icons. Each is one
// even-odd path in currentColor, in a square view box around the shape.
func Cut(sheet []byte) ([]string, error) {
	src, _, err := image.Decode(bytes.NewReader(sheet))
	if err != nil {
		return nil, err
	}
	r := src.Bounds()
	w, h := r.Dx()/2, r.Dy()/2
	out := make([]string, 0, Ideas)
	for q := range Ideas {
		sub := image.NewGray(image.Rect(0, 0, w, h))
		draw.Draw(sub, sub.Bounds(), src, image.Pt(r.Min.X+(q%2)*w, r.Min.Y+(q/2)*h), draw.Src)
		svg, err := Trace(sub)
		if err != nil {
			return nil, fmt.Errorf("idea %d: %w", q+1, err)
		}
		out = append(out, svg)
	}
	return out, nil
}

// Trace traces the dark pixels of an image into an SVG icon.
func Trace(img *image.Gray) (string, error) {
	bm := gotrace.NewBitmapFromImage(img, func(_, _ int, c color.Color) bool {
		return c.(color.Gray).Y < 128
	})
	params := gotrace.Defaults
	params.TurdSize = turdSize
	paths, err := gotrace.Trace(bm, &params)
	if err != nil {
		return "", err
	}
	var d strings.Builder
	var walk func(ps []gotrace.Path)
	walk = func(ps []gotrace.Path) {
		for _, p := range ps {
			d.WriteString(p.ToSvgPath())
			d.WriteString(" ")
			walk(p.Childs)
		}
	}
	walk(paths)
	box, ok := inkBox(img)
	if !ok {
		return "", errors.New("icondraft: an empty idea")
	}
	// The square view box has a margin of 2% on each side of the shape.
	side := float64(max(box.Dx(), box.Dy())) * 1.04
	cx, cy := float64(box.Min.X+box.Max.X)/2, float64(box.Min.Y+box.Max.Y)/2
	return fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="%.1f %.1f %.1f %.1f">`+
			`<path fill="currentColor" fill-rule="evenodd" d="%s"/></svg>`,
		cx-side/2, cy-side/2, side, side, strings.TrimSpace(d.String()),
	), nil
}

// inkBox returns the box of the dark pixels.
func inkBox(img *image.Gray) (image.Rectangle, bool) {
	b := img.Bounds()
	box, ok := image.Rectangle{}, false
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.GrayAt(x, y).Y >= 128 {
				continue
			}
			px := image.Rect(x, y, x+1, y+1)
			if ok {
				box = box.Union(px)
			} else {
				box, ok = px, true
			}
		}
	}
	return box, ok
}

// Draft is the ideas of one icon on the review page.
type Draft struct {
	Name string
	SVGs []string
	// Current is the SVG of the icon that the draft redraws, or "".
	Current string
}

// Review returns an HTML page that shows the ideas of each draft at 64, 32
// and 16 pixels, numbered 1 to 4, beside the current icons in refs (a name
// and an SVG each), so the user can compare and pick.
func Review(drafts []Draft, refs []Draft) string {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8">` +
		`<title>Icon drafts</title><style>` +
		`body{font:15px system-ui;margin:24px;background:#f6f3ec;color:#222}` +
		`section{margin:0 0 28px}h2{font-size:17px;margin:0 0 8px}` +
		`.row{display:flex;gap:28px;flex-wrap:wrap;align-items:flex-end}` +
		`figure{margin:0;text-align:center}figcaption{font-weight:600}` +
		`.sizes{display:flex;gap:10px;align-items:flex-end}` +
		`.sizes svg{display:block}.dark{background:#222;color:#eee;padding:6px;border-radius:6px}` +
		`</style></head><body><h1>Icon drafts</h1>`)
	for _, d := range drafts {
		fmt.Fprintf(&b, `<section><h2>%s</h2><div class="row">`, html.EscapeString(d.Name))
		if d.Current != "" {
			figure(&b, "now", d.Current)
		}
		for i, s := range d.SVGs {
			figure(&b, strconv.Itoa(i+1), s)
		}
		b.WriteString(`</div></section>`)
	}
	if len(refs) > 0 {
		b.WriteString(`<section><h2>Current icons</h2><div class="row">`)
		for _, r := range refs {
			figure(&b, r.Name, r.SVGs[0])
		}
		b.WriteString(`</div></section>`)
	}
	b.WriteString(`</body></html>`)
	return b.String()
}

func figure(b *strings.Builder, label, svg string) {
	fmt.Fprintf(b, `<figure><div class="sizes">`)
	for _, px := range []int{64, 32, 16} {
		fmt.Fprintf(b, `<span style="width:%dpx;height:%dpx">%s</span>`, px, px, sized(svg, px))
	}
	fmt.Fprintf(b, `<span class="dark" style="width:32px;height:32px">%s</span>`, sized(svg, 32))
	fmt.Fprintf(b, `</div><figcaption>%s</figcaption></figure>`, html.EscapeString(label))
}

// sized sets the size of an SVG icon.
func sized(svg string, px int) string {
	return strings.Replace(svg, "<svg ", fmt.Sprintf(`<svg width="%d" height="%d" `, px, px), 1)
}
