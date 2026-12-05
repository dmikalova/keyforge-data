package main

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/dmikalova/keyforge-data/scan"
)

// The aspect ratio of a Gemini result may differ from the mask by this
// share when -fit scales it.
const importAspectTolerance = 0.02

// rasterImport imports a painted part (a Gemini result) as a part master.
// It checks the size, keys out the magenta background, applies the
// outline mask of the pack and writes the master.
func rasterImport(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("raster-import", flag.ContinueOnError)
	part := fs.String("part", "", "part name, for example plate-0-3 or ribbon-1")
	in := fs.String("in", "", "the painted PNG")
	gemini := fs.String("gemini", "tmp/gemini", "directory of the Gemini packs")
	out := fs.String("out", "tmp/raster/painted", "directory for the imported masters")
	fit := fs.Bool("fit", false, "scale a result of another size with the same aspect ratio")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *part == "" || *in == "" {
		return errors.New("raster-import needs -part and -in")
	}
	maskImg, err := readImageFile(filepath.Join(*gemini, *part, "mask.png"))
	if err != nil {
		return err
	}
	mask := scan.FromImage(maskImg).Channel(0)
	src, err := readImageFile(*in)
	if err != nil {
		return err
	}
	img, err := fitSize(src, mask.W, mask.H, *fit)
	if err != nil {
		return err
	}
	master, cover := keyMagenta(img, boxBlur(mask, 1), strings.HasPrefix(*part, "ribbon"))
	if strings.HasPrefix(*part, "plate") {
		darkRim(master, mask)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	file := filepath.Join(*out, *part+".png")
	if err := writePNG(file, master); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "%s: %d x %d, %.1f%% of the mask is painted\n", file, mask.W,
		mask.H, 100*cover)
	return err
}

// fitSize checks that an image has the size of the mask. With fit, it
// scales an image of the same aspect ratio to that size.
func fitSize(img image.Image, w, h int, fit bool) (*image.NRGBA, error) {
	b := img.Bounds()
	if b.Dx() == w && b.Dy() == h {
		return scan.ToNRGBA(img), nil
	}
	aspect := float64(b.Dx()) / float64(b.Dy()) / (float64(w) / float64(h))
	if !fit {
		return nil, fmt.Errorf("size is %d x %d, the mask is %d x %d (use -fit for the same "+
			"aspect ratio)", b.Dx(), b.Dy(), w, h)
	}
	if math.Abs(aspect-1) > importAspectTolerance {
		return nil, fmt.Errorf(
			"size is %d x %d: the aspect ratio is not the one of the mask (%d x %d)",
			b.Dx(),
			b.Dy(),
			w,
			h,
		)
	}
	return scaleImage(img, w, h), nil
}

// The dark rim of a plate: the radius in pixels of the 4x master, the
// blurred mask values where the rim starts and ends, and the brightness at
// the outer edge.
const (
	rimRadius = 5
	rimOuter  = 0.5
	rimInner  = 0.92
	rimDark   = 0.12
)

// darkRim darkens the edge band of a plate, so that it has the dark outline
// of the printed plates. A Gemini result has the surface paint only.
func darkRim(img *image.NRGBA, mask *scan.Gray) {
	soft := boxBlur(mask, rimRadius)
	for i, v := range soft.Pix {
		f := rimDark + (1-rimDark)*smoothstep(rimOuter, rimInner, float64(v))
		for ch := range 3 {
			img.Pix[4*i+ch] = uint8(float64(img.Pix[4*i+ch])*f + 0.5)
		}
	}
}

// keyMagenta makes the alpha from the distance to magenta, removes the
// magenta from the edge colors and applies the mask. With gray, the colors
// become their luma. cover is the share of the mask with an alpha of 0.5
// or more.
func keyMagenta(img *image.NRGBA, mask *scan.Gray, gray bool) (*image.NRGBA, float64) {
	out := image.NewNRGBA(img.Rect)
	var in, painted int
	for i, m := range mask.Pix {
		px := img.Pix[4*i : 4*i+4]
		r, g, b := float64(px[0])/255, float64(px[1])/255, float64(px[2])/255
		// The magenta share: high red and blue, low green.
		k := min(r, b) - g
		a := (1 - smoothstep(0.35, 0.8, k)) * float64(px[3]) / 255 * float64(m)
		c := [3]float64{r, g, b}
		if a > 0 && a < 1 {
			// The observed color is a mix of the paint and magenta (1, 0, 1).
			for ch, mv := range [3]float64{1, 0, 1} {
				c[ch] = min(max((c[ch]-(1-a)*mv)/a, 0), 1)
			}
		}
		if gray {
			l := luma(c[0], c[1], c[2])
			c = [3]float64{l, l, l}
		}
		for ch := range 3 {
			out.Pix[4*i+ch] = uint8(c[ch]*255 + 0.5)
		}
		out.Pix[4*i+3] = uint8(a*255 + 0.5)
		if m >= 0.5 {
			in++
			if a >= 0.5 {
				painted++
			}
		}
	}
	return out, float64(painted) / float64(max(in, 1))
}
