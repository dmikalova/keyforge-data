package icondraft

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

// TestCut checks that a sheet with 4 shapes gives 4 SVG icons in
// currentColor, each boxed around its shape.
func TestCut(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 200, 200))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	// A square in each quarter, of another size each.
	for q, side := range []int{20, 30, 40, 50} {
		x0, y0 := (q%2)*100+25, (q/2)*100+25
		for y := y0; y < y0+side; y++ {
			for x := x0; x < x0+side; x++ {
				img.SetGray(x, y, color.Gray{})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	svgs, err := Cut(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(svgs) != Ideas {
		t.Fatalf("%d icons, want %d", len(svgs), Ideas)
	}
	for i, s := range svgs {
		if !strings.Contains(s, `fill="currentColor"`) ||
			!strings.Contains(s, `fill-rule="evenodd"`) {
			t.Errorf("icon %d: %s", i+1, s)
		}
	}
	// The first square is 20 px, so its view box is 20.8 px.
	if !strings.Contains(svgs[0], " 20.8 20.8") {
		t.Errorf("icon 1 view box: %s", svgs[0])
	}
}

// TestCutEmpty checks that an empty quarter is an error.
func TestCutEmpty(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 100, 100))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if _, err := Cut(buf.Bytes()); err == nil {
		t.Error("no error for an empty sheet")
	}
}

// TestReview checks that the review page numbers the ideas and shows the
// current icons.
func TestReview(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><path d="M0 0"/></svg>`
	page := Review(
		[]Draft{{Name: "entrench", SVGs: []string{svg, svg, svg, svg}}},
		[]Draft{{Name: "taunt", SVGs: []string{svg}}},
	)
	for _, want := range []string{"<h2>entrench</h2>", "<figcaption>4</figcaption>", "<figcaption>taunt</figcaption>", `width="16"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %s", want)
		}
	}
	if !strings.Contains(Prompt("Entrench: a creature digs in."), "Entrench: a creature digs in.") {
		t.Error("the prompt has no brief")
	}
}
