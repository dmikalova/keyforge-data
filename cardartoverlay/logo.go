package cardartoverlay

import (
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A maverick card shows the house logo of its own house at the top left,
// and a card with no house shows none. The deck site draws the logo of the
// deck house there. The logos are the official house icons (LogoDir), at
// the size and place of the logos on the Master Vault images. A logo in
// LogoOverDir wins: the site icon of Ironyx Rebels is a round badge, so the
// overlay logo is a drawn head in the shape of the Mars logo.

// LogoBox is the box of the logo layers on a Master Vault image, in Master
// Vault px. Every house logo and the tips of every corner plate fit in it.
var LogoBox = image.Rect(0, 0, 96, 96)

// logoScale is the logo layer px a Master Vault px.
const logoScale = 4

// LogoLayer is the layer of the house logo of house h.
func LogoLayer(h string) string { return "logo-" + h }

// logoFit is where the house icon sits on a Master Vault image: the left,
// the top and the width, in Master Vault px.
type logoFit struct{ X, Y, W float64 }

const (
	// The ranges and steps of the coarse logo search, in Master Vault px.
	logoMinW, logoMaxW = 36.0, 66.0
	logoMinXY          = 2.0
	logoMaxXY          = 24.0
	logoStep           = 1.0
	// minLogoCorr is the least correlation of a logo and a print that counts.
	minLogoCorr = 0.8
)

// LogoHouses lists the houses with an icon in LogoDir or LogoOverDir.
func (s *Source) LogoHouses() []string {
	var out []string
	for _, d := range []string{s.LogoDir, s.LogoOverDir} {
		if d == "" {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(d, "*.png"))
		for _, f := range files {
			out = append(out, strings.TrimSuffix(filepath.Base(f), ".png"))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// LogoFile is the icon file of house h: the one in LogoOverDir if there is
// one, else the one in LogoDir.
func (s *Source) LogoFile(h string) string {
	if s.LogoOverDir != "" {
		p := filepath.Join(s.LogoOverDir, h+".png")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return filepath.Join(s.LogoDir, h+".png")
}

// logoFitFrom maps a house whose logo fits no Master Vault image to the
// house whose fit it takes. The only Ironyx Rebels reference is an upgrade
// with its logo cut by the card corner, and its overlay logo has the shape
// of the Mars logo.
var logoFitFrom = map[string]string{"ironyxrebels": "mars"}

// houseLogo is the icon of a house and its fit, with the tone of its
// Master Vault images.
type houseLogo struct {
	icon *image.NRGBA
	fit  logoFit
	fits int
	tone channelSums
}

// logoLayers fits the icon of each house to the Master Vault images of the
// reference cards of the house and draws it in a layer of LogoBox.
func (r *Run) logoLayers() (map[string]*image.NRGBA, error) {
	logos := map[string]*houseLogo{}
	for _, h := range r.Src.LogoHouses() {
		l, err := r.fitHouseLogo(h)
		if err != nil {
			return nil, err
		}
		logos[h] = l
	}
	out := map[string]*image.NRGBA{}
	for _, h := range r.Src.LogoHouses() {
		l := logos[h]
		if l.fits == 0 {
			from, ok := logos[logoFitFrom[h]]
			if !ok || from.fits == 0 {
				r.Log.Warn("logo", "house", h, "err", "no Master Vault image fits")
				continue
			}
			l.fit = from.fit
			r.Log.Info("logo", "house", h, "fit", l.fit, "from", logoFitFrom[h])
		} else {
			r.Log.Info("logo", "house", h, "fit", l.fit, "cards", l.fits)
		}
		layer := drawLogo(l.icon, l.fit)
		if l.tone[0].n >= minSamples {
			l.tone.fit().apply(layer)
		}
		out[LogoLayer(h)] = layer
	}
	return out, nil
}

// fitHouseLogo fits the icon of house h to the Master Vault images of its
// reference cards.
func (r *Run) fitHouseLogo(h string) (*houseLogo, error) {
	icon, err := loadImage(r.Src.LogoFile(h))
	if err != nil {
		return nil, err
	}
	l := &houseLogo{icon: icon}
	var fits []logoFit
	seen := map[string]bool{}
	for _, ref := range r.Src.Refs {
		f, ok := r.Src.MV[ref.Card]
		if !ok || ref.House != h || seen[f] {
			continue
		}
		seen[f] = true
		mv, err := loadImage(filepath.Join(r.Src.MVDir, f))
		if err != nil {
			return nil, err
		}
		fit, c := bestLogo(mv, icon)
		r.Log.Debug("logo card", "house", h, "card", ref.Card, "fit", fit, "corr", c)
		if c < minLogoCorr {
			continue
		}
		fits = append(fits, fit)
		logoTone(&l.tone, mv, icon, fit)
	}
	l.fits = len(fits)
	if l.fits > 0 {
		l.fit = medianLogo(fits)
	}
	return l, nil
}

// logoPx is one opaque icon pixel: its place in the icon and its luma.
type logoPx struct{ u, v, luma float64 }

// iconPixels samples the opaque pixels of the icon on a grid of n x n.
func iconPixels(icon *image.NRGBA, n int) []logoPx {
	b := icon.Bounds()
	var out []logoPx
	for j := range n {
		for i := range n {
			u := (float64(i) + 0.5) * float64(b.Dx()) / float64(n)
			v := (float64(j) + 0.5) * float64(b.Dy()) / float64(n)
			c := icon.NRGBAAt(b.Min.X+int(u), b.Min.Y+int(v))
			if c.A < 250 {
				continue
			}
			out = append(out, logoPx{u / float64(b.Dx()), v / float64(b.Dy()), luma(
				float64(c.R), float64(c.G), float64(c.B),
			)})
		}
	}
	return out
}

// bestLogo finds the box of the icon on a Master Vault image with the best
// luma correlation: a coarse search, then a fine one around the best box.
func bestLogo(mv, icon *image.NRGBA) (logoFit, float64) {
	pts := iconPixels(icon, 48)
	aspect := float64(icon.Bounds().Dy()) / float64(icon.Bounds().Dx())
	corrAt := func(f logoFit) float64 {
		var n, sx, sy, sxx, syy, sxy float64
		for _, p := range pts {
			m := bilinear(mv, f.X+p.u*f.W, f.Y+p.v*f.W*aspect)
			y := luma(m[0], m[1], m[2])
			n++
			sx += p.luma
			sy += y
			sxx += p.luma * p.luma
			syy += y * y
			sxy += p.luma * y
		}
		d := math.Sqrt((n*sxx - sx*sx) * (n*syy - sy*sy))
		if d == 0 {
			return -2
		}
		return (n*sxy - sx*sy) / d
	}
	best, bestC := logoFit{}, -2.0
	try := func(f logoFit) {
		if c := corrAt(f); c > bestC {
			best, bestC = f, c
		}
	}
	for w := logoMinW; w <= logoMaxW; w += logoStep {
		for y := logoMinXY; y <= logoMaxXY; y += logoStep {
			for x := logoMinXY; x <= logoMaxXY; x += logoStep {
				try(logoFit{x, y, w})
			}
		}
	}
	for range 2 {
		at := best
		for dw := -1.0; dw <= 1; dw += 0.25 {
			for dy := -1.0; dy <= 1; dy += 0.25 {
				for dx := -1.0; dx <= 1; dx += 0.25 {
					try(logoFit{at.X + dx, at.Y + dy, at.W + dw})
				}
			}
		}
	}
	return best, bestC
}

// logoTone adds the icon colors and the print colors under the fitted icon
// to the sums of a tone fit. It leaves out the edge of the icon.
func logoTone(t *channelSums, mv, icon *image.NRGBA, f logoFit) {
	b := icon.Bounds()
	k := float64(b.Dx()) / f.W
	for my := int(f.Y); float64(my) < f.Y+f.W*float64(b.Dy())/float64(b.Dx()); my++ {
		for mx := int(f.X); float64(mx) < f.X+f.W; mx++ {
			u := (float64(mx) + 0.5 - f.X) * k
			v := (float64(my) + 0.5 - f.Y) * k
			whole := true
			var sum [3]float64
			n := 0
			for dy := -k / 2; dy < k/2 && whole; dy++ {
				for dx := -k / 2; dx < k/2; dx++ {
					c := icon.NRGBAAt(b.Min.X+int(u+dx), b.Min.Y+int(v+dy))
					if c.A < 250 {
						whole = false
						break
					}
					sum[0] += float64(c.R)
					sum[1] += float64(c.G)
					sum[2] += float64(c.B)
					n++
				}
			}
			if !whole || n == 0 {
				continue
			}
			p := mv.NRGBAAt(mx, my)
			mvc := [3]float64{float64(p.R), float64(p.G), float64(p.B)}
			for i := range 3 {
				t[i].add(sum[i]/float64(n), mvc[i])
			}
		}
	}
}

// medianLogo is the median of each part of the fits.
func medianLogo(fits []logoFit) logoFit {
	med := func(f func(logoFit) float64) float64 {
		v := make([]float64, len(fits))
		for i, x := range fits {
			v[i] = f(x)
		}
		slices.Sort(v)
		return v[len(v)/2]
	}
	return logoFit{
		med(func(f logoFit) float64 { return f.X }),
		med(func(f logoFit) float64 { return f.Y }),
		med(func(f logoFit) float64 { return f.W }),
	}
}

// drawLogo draws the icon at its fit in a layer of LogoBox at logoScale.
func drawLogo(icon *image.NRGBA, f logoFit) *image.NRGBA {
	b := icon.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, LogoBox.Dx()*logoScale, LogoBox.Dy()*logoScale))
	w := f.W * logoScale
	h := w * float64(b.Dy()) / float64(b.Dx())
	x := (f.X - float64(LogoBox.Min.X)) * logoScale
	y := (f.Y - float64(LogoBox.Min.Y)) * logoScale
	// Resize to whole px at a whole-px origin; a quarter Master Vault px is
	// below what the eye sees at 2 x.
	m := resize(icon, int(math.Round(w)), int(math.Round(h)))
	at := image.Pt(int(math.Round(x)), int(math.Round(y)))
	draw.Draw(out, m.Bounds().Add(at), m, image.Point{}, draw.Over)
	return out
}

// logoDirOf is the icon folder next to the badge folder.
func logoDirOf(badgeDir string) string {
	d := filepath.Join(filepath.Dir(badgeDir), "house")
	if _, err := os.Stat(d); err != nil {
		return ""
	}
	return d
}
