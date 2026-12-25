package cardartoverlay

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/gen2brain/webp"
)

// AcceptedDir is the default folder of the accepted Gemini outputs, which a
// publish reads: layers/ holds the cut sprite layers, plates/ the grey plate
// cuts with cut.json and pick.json, and plates/recolor/cut the house plates.
// Only an accept stage writes there, after the user approves a run.
const AcceptedDir = "sources/cardart-overlay/gemini"

// imageExts are the file types of the layers, in the order a load tries
// them.
var imageExts = []string{".webp", ".png"}

// globImages returns the images in dir by name, without the file type.
func globImages(dir string) (map[string]string, error) {
	out := map[string]string{}
	for _, ext := range slicesReverse(imageExts) {
		files, err := filepath.Glob(filepath.Join(dir, "*"+ext))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			out[strings.TrimSuffix(filepath.Base(f), ext)] = f
		}
	}
	return out, nil
}

func slicesReverse(s []string) []string {
	out := make([]string, len(s))
	for i, v := range s {
		out[len(s)-1-i] = v
	}
	return out
}

// loadNamed loads dir/name with the first file type that exists.
func loadNamed(dir, name string) (*image.NRGBA, error) {
	for _, ext := range imageExts {
		p := filepath.Join(dir, name+ext)
		if _, err := os.Stat(p); err == nil {
			return loadImage(p)
		}
	}
	return nil, fmt.Errorf("%s: %w", filepath.Join(dir, name), fs.ErrNotExist)
}

// writeLossless writes m as a lossless WebP file.
func writeLossless(path string, m *image.NRGBA) error {
	var buf bytes.Buffer
	if err := webp.Encode(
		&buf,
		m,
		webp.Options{Lossless: true, Method: 6, Exact: true},
	); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// Accept writes the layers of the run, with those of the run it reuses, to
// dst/layers as lossless WebP files. It keeps accepted layers that the run
// does not have.
func (r *Run) Accept(dst string) error {
	l, err := r.LoadLayers()
	if err != nil {
		return err
	}
	if len(l) == 0 {
		return errors.New("accept: the run has no layers")
	}
	for name, m := range l {
		if err := writeLossless(filepath.Join(dst, "layers", name+".webp"), m); err != nil {
			return err
		}
	}
	return nil
}

// AcceptPlates writes the plates of a plate run to dst: cut.json, pick.json
// and the picked grey plate of each variant, and the house plates.
func AcceptPlates(src, dst string) error {
	keys, err := plateKeys(src)
	if err != nil {
		return err
	}
	for _, f := range []string{"cut.json", "pick.json"} {
		b, err := os.ReadFile(filepath.Join(src, f))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, f), b, 0o644); err != nil {
			return err
		}
	}
	for _, key := range keys {
		m, err := loadNamed(filepath.Join(src, "cut"), key)
		if err != nil {
			return err
		}
		if err := writeLossless(filepath.Join(dst, "cut", key+".webp"), m); err != nil {
			return err
		}
	}
	recolors, err := globImages(filepath.Join(src, "recolor", "cut"))
	if err != nil {
		return err
	}
	for name, f := range recolors {
		m, err := loadImage(f)
		if err != nil {
			return err
		}
		if err := writeLossless(filepath.Join(dst, "recolor", "cut", name+".webp"), m); err != nil {
			return err
		}
	}
	return nil
}
