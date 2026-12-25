package cardartoverlay

import (
	"bufio"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// IconKinds are the kinds of the icons that sit on the lightning plate.
// Æmber is the gem of the place.
var IconKinds = []string{"capture", "damage", "draw", "discard", "power"}

// RimKinds are the icon kinds with their own lightning plate, with a rim
// around the icon. The others use the plain plate: their own plates came out
// worse; SocketKinds build theirs from a layout.
var RimKinds = []string{"capture", "damage", "draw", "discard"}

// SocketKinds get their lightning plate from a layout with the rim drawn in,
// which needs the plain plates and the icons of an earlier run.
var SocketKinds = []string{Amber, "power"}

// What a place of a reference card holds: printed (a printed Æmber on the
// house ribbon), amber or an icon kind (on the lightning plate),
// house:<slug> (a bonus house icon), or none.
const (
	Printed = "printed"
	Amber   = "amber"
	None    = "none"
)

// RoleMisprint marks a reference card whose scan prints a wrong ribbon.
const RoleMisprint = "misprint"

// House is one house that has a ribbon.
type House struct {
	Slug, Name string
	Color      color.NRGBA
}

// Ref is one page-aligned card scan and what it holds at each place.
type Ref struct {
	Page  string // the file in the reference dir
	Card  string
	House string // a slug of a house that has a ribbon
	At    []string
	Roles []string // gem: the gem source; shape: the ribbon shape source; RoleMisprint
}

// Source is the input of the pipeline: the committed tables and cuts, and
// the dirs of the reference images.
type Source struct {
	Houses                  []House
	Refs                    []Ref
	MV                      map[string]string // card name to Master Vault image file
	Gem                     [Places + 1]Poly
	Plate                   [Places + 1]Poly
	RefDir, MVDir, BadgeDir string
	// LogoDir holds the house icons, <slug>.png: the folder house next to
	// BadgeDir, or "".
	LogoDir string
	// LogoOverDir holds the overlay logos that replace a house icon,
	// <slug>.png (logos next to the tables), or "".
	LogoOverDir string
	// Mavericks are the maverick marker images by plate variant: maverick.png
	// for the creature plate, maverick-<variant>.png for the others. Each
	// covers its box in MaverickBoxes.
	Mavericks map[string]string
	// Plates are the inputs of the plate variants, from plates.tsv.
	Plates []PlateSource
	// PlateRefs are the reference cards of each variant and house, from
	// plate-refs.tsv.
	PlateRefs map[string]map[string][]string
	// Banners are the banner clips of the logo houses, from
	// cuts/banner-<house>.txt.
	Banners map[string]Poly
	// Cuts are the logo swap cuts of each card type, from cuts/art-<type>.txt
	// (the art window), cuts/plate-<type>.txt (the plate area) and
	// cuts/logo-<house>.txt (the old logo area to delete), keyed by file name.
	Cuts map[string]Poly
}

// ribbonOf maps the houses whose cards use the ribbon of another house.
var ribbonOf = map[string]string{"elders": "mars"}

// HouseSlug is the ribbon house of a house name: "Star Alliance" is
// staralliance, and Elders uses the Mars ribbon.
func HouseSlug(name string) string {
	s := strings.ToLower(strings.ReplaceAll(name, " ", ""))
	if r, ok := ribbonOf[s]; ok {
		return r
	}
	return s
}

// maverickFiles are the maverick marker images in dir, by plate variant.
func maverickFiles(dir string) map[string]string {
	out := map[string]string{}
	for v := range MaverickBoxes {
		p := filepath.Join(dir, MaverickLayer(v)+".png")
		if _, err := os.Stat(p); err == nil {
			out[v] = p
		}
	}
	return out
}

// LoadSource reads the tables and cuts in dir (sources/cardart-overlay).
func LoadSource(dir, refDir, mvDir, badgeDir string) (*Source, error) {
	s := &Source{MV: map[string]string{}, RefDir: refDir, MVDir: mvDir, BadgeDir: badgeDir}
	s.LogoDir = logoDirOf(badgeDir)
	if _, err := os.Stat(filepath.Join(dir, "logos")); err == nil {
		s.LogoOverDir = filepath.Join(dir, "logos")
	}
	s.Mavericks = maverickFiles(dir)
	houses, err := readTSV(filepath.Join(dir, "houses.tsv"), 3)
	if err != nil {
		return nil, err
	}
	for _, f := range houses {
		c, err := parseColor(f[2])
		if err != nil {
			return nil, fmt.Errorf("houses.tsv %s: %w", f[0], err)
		}
		s.Houses = append(s.Houses, House{Slug: f[0], Name: f[1], Color: c})
	}
	refs, err := readTSV(filepath.Join(dir, "refs.tsv"), 4)
	if err != nil {
		return nil, err
	}
	for _, f := range refs {
		r := Ref{Page: f[0], Card: f[1], House: HouseSlug(f[2]), At: strings.Split(f[3], ",")}
		if len(r.At) != Places {
			return nil, fmt.Errorf("refs.tsv %s: %d places", r.Page, len(r.At))
		}
		if len(f) > 4 && f[4] != "" {
			r.Roles = strings.Split(f[4], ",")
		}
		s.Refs = append(s.Refs, r)
	}
	mv, err := readTSV(filepath.Join(dir, "mv.tsv"), 2)
	if err != nil {
		return nil, err
	}
	for _, f := range mv {
		s.MV[f[0]] = f[1]
	}
	for k := 1; k <= Places; k++ {
		if s.Gem[k], err = ReadPoly(
			filepath.Join(dir, "cuts", fmt.Sprintf("gem%d.txt", k)),
		); err != nil {
			return nil, err
		}
		if s.Plate[k], err = ReadPoly(
			filepath.Join(dir, "cuts", fmt.Sprintf("plate%d.txt", k)),
		); err != nil {
			return nil, err
		}
	}
	plates, err := readTSV(filepath.Join(dir, "plates.tsv"), 3)
	if err != nil {
		return nil, err
	}
	for _, f := range plates {
		ps := PlateSource{Variant: f[0], Grey: f[1], Details: strings.Split(f[2], ",")}
		if len(f) > 3 {
			ps.Look = f[3]
		}
		s.Plates = append(s.Plates, ps)
	}
	plateRefs, err := readTSV(filepath.Join(dir, "plate-refs.tsv"), 3)
	if err != nil {
		return nil, err
	}
	if s.Banners, err = readPolys(filepath.Join(dir, "cuts"), "banner-"); err != nil {
		return nil, err
	}
	if s.Cuts, err = readPolys(filepath.Join(dir, "cuts"), "art-", "plate-", "logo-"); err != nil {
		return nil, err
	}
	s.PlateRefs = map[string]map[string][]string{}
	for _, f := range plateRefs {
		if s.PlateRefs[f[0]] == nil {
			s.PlateRefs[f[0]] = map[string][]string{}
		}
		s.PlateRefs[f[0]][f[1]] = strings.Split(f[2], ",")
	}
	return s, nil
}

// House returns the house with the slug.
func (s *Source) House(slug string) (House, bool) {
	i := slices.IndexFunc(s.Houses, func(h House) bool { return h.Slug == slug })
	if i < 0 {
		return House{}, false
	}
	return s.Houses[i], true
}

// RefsAt returns the references that hold what at place k, in table order.
func (s *Source) RefsAt(k int, what string) []Ref {
	var out []Ref
	for _, r := range s.Refs {
		if r.At[k-1] == what {
			out = append(out, r)
		}
	}
	return out
}

// RefWithRole returns the first reference with the role.
func (s *Source) RefWithRole(role string) (Ref, bool) {
	for _, r := range s.Refs {
		if slices.Contains(r.Roles, role) {
			return r, true
		}
	}
	return Ref{}, false
}

func readTSV(path string, minCols int) ([][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var out [][]string
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		l := sc.Text()
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		fs := strings.Split(l, "\t")
		if len(fs) < minCols {
			return nil, fmt.Errorf("%s:%d: %d columns, want %d", path, n, len(fs), minCols)
		}
		out = append(out, fs)
	}
	return out, sc.Err()
}

func parseColor(s string) (color.NRGBA, error) {
	f := strings.Fields(s)
	if len(f) != 3 {
		return color.NRGBA{}, fmt.Errorf("color %q: want r g b", s)
	}
	var c [3]uint8
	for i, v := range f {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 255 {
			return color.NRGBA{}, fmt.Errorf("color %q", s)
		}
		c[i] = uint8(n)
	}
	return color.NRGBA{c[0], c[1], c[2], 255}, nil
}

// readPolys reads the polygons of dir whose file names start with one of
// the prefixes. A single prefix is dropped from the keys; with more than
// one, the key keeps it.
func readPolys(dir string, prefixes ...string) (map[string]Poly, error) {
	out := map[string]Poly{}
	for _, pre := range prefixes {
		files, err := filepath.Glob(filepath.Join(dir, pre+"*.txt"))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			p, err := ReadPoly(f)
			if err != nil {
				return nil, err
			}
			key := strings.TrimSuffix(filepath.Base(f), ".txt")
			if len(prefixes) == 1 {
				key = strings.TrimPrefix(key, pre)
			}
			out[key] = p
		}
	}
	return out, nil
}
