package distill

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/derive"
)

// LocalizeInput is everything that Localize reads.
type LocalizeInput struct {
	// Dataset is the English dataset. Its printings name the card objects
	// (Printing.MVIDs).
	Dataset card.Dataset
	// Locale is the Master Vault language code, such as "de".
	Locale string
	// Cards are the card objects in the language as Master Vault sent
	// them, one version for each object.
	Cards [][]byte
	// English are the English card objects, one version for each object.
	English [][]byte
	// Images are the object names under images/cards/ in the public
	// bucket, as in Input.Images.
	Images []string
	// Now is the generated time of the file.
	Now time.Time
}

// ImageFill is a printing image in a language that the bucket does not
// have yet. The image fill downloads URLs and uploads the image to Path
// under images/cards/. A gigantic creature has two URLs: the base half and
// the art half.
type ImageFill struct {
	Path string   `json:"path"`
	URLs []string `json:"urls"`
}

// localObject is the part of a card object that Localize reads.
type localObject struct {
	ID         string  `json:"id"`
	Title      string  `json:"card_title"`
	TitleEn    string  `json:"card_title_en"`
	Type       string  `json:"card_type"`
	Text       string  `json:"card_text"`
	Traits     *string `json:"traits"`
	Flavor     *string `json:"flavor_text"`
	FrontImage string  `json:"front_image"`
	IsEnhanced bool    `json:"is_enhanced"`
}

// Localize makes the file of one language from the English dataset and the
// card objects in that language. It is pure, like Run.
//
// Master Vault sends a card in English when it has no print of the card in
// the language. A set can have a language for only some of its cards, such
// as its reprints, so the rule is for each card object (Translated). Then
// each field of a translated object counts only when it differs from the
// English object: Master Vault has the German titles and images of Dark
// Tidings, but the English text.
//
// It returns the file, and the images in the language that the bucket
// does not have yet.
func Localize(in LocalizeInput) (card.Localized, []ImageFill) {
	objs := parseLocal(in.Cards)
	en := parseLocal(in.English)
	images := map[string]string{}
	for _, n := range in.Images {
		base, _, _ := strings.Cut(n, "?")
		images[base] = n
	}
	out := card.Localized{
		Locale:    in.Locale,
		Dataset:   in.Dataset.Version,
		Generated: in.Now.UTC(),
		Cards:     len(in.Dataset.Cards),
		Printings: map[string]map[string]card.Localization{},
	}
	var fills []ImageFill
	for _, c := range in.Dataset.Cards {
		for _, p := range c.Printings {
			l, fill, ok := localizePrinting(in.Locale, p, objs, en, images)
			if !ok {
				continue
			}
			if out.Printings[c.ID] == nil {
				out.Printings[c.ID] = map[string]card.Localization{}
			}
			out.Printings[c.ID][p.Key()] = l
			if fill.Path != "" {
				fills = append(fills, fill)
			}
		}
	}
	out.Translated = len(out.Printings)
	b, err := json.Marshal(
		struct {
			Dataset   string
			Printings map[string]map[string]card.Localization
		}{out.Dataset, out.Printings},
		json.Deterministic(true),
	)
	if err == nil {
		sum := sha256.Sum256(b)
		out.Version = hex.EncodeToString(sum[:6])
	}
	return out, fills
}

// localizePrinting returns the translation of one printing, and the image
// to fill. It reports false when the printing has no translated object.
func localizePrinting(
	locale string,
	p card.Printing,
	objs, en map[string]localObject,
	images map[string]string,
) (card.Localization, ImageFill, bool) {
	var picked []localObject
	for _, id := range p.MVIDs {
		if o, ok := objs[id]; ok && Translated(o.FrontImage, locale) {
			picked = append(picked, o)
		}
	}
	if len(picked) == 0 {
		return card.Localization{}, ImageFill{}, false
	}
	// The base half of a gigantic creature has the text, and an object
	// that is not enhanced has the plain text.
	o := slices.MinFunc(picked, func(a, b localObject) int {
		return rank(a) - rank(b)
	})
	e := en[o.ID]
	var l card.Localization
	if t := strings.TrimSpace(o.Title); t != "" && t != strings.TrimSpace(o.TitleEn) {
		l.Title = t
	}
	if o.Traits != nil && (e.Traits == nil || differs(*o.Traits, *e.Traits)) {
		l.Traits = printedTraits(*o.Traits)
	}
	if differs(o.Text, e.Text) {
		l.Text = derive.Display(o.Text)
	}
	if o.Flavor != nil && (e.Flavor == nil || differs(*o.Flavor, *e.Flavor)) {
		// derive.Flavor fixes English quote marks. German closes a quote
		// with “, so the text of a language is only cleaned.
		l.Flavor = derive.Clean(*o.Flavor)
	}
	fill := ImageFill{}
	if src := ownImage(p); src != "" {
		name := locale + "/" + src
		if n, ok := images[name]; ok {
			l.Image = n
		} else if urls := imageURLs(picked, src); len(urls) > 0 {
			fill = ImageFill{Path: name, URLs: urls}
		}
	}
	return l, fill, true
}

// Translated reports whether a card object is a real translation in the
// language: its front image is in the folder of the language, such as
// card_front/de/341_345_..._de.png. Master Vault gives a card that it has
// no print of in the language the English image (card_front/en/...).
//
// In the German data of 2026-12-04 (15,317 objects) the rule had no
// exception: each object with the English image had the English title and
// text, and each object with the German image had a German title, text or
// traits, or a title and text that are the same in both languages, such as
// Dark Tidings, where Master Vault has the English text.
func Translated(frontImage, locale string) bool {
	want := normLocale(locale)
	if want == "" || want == "en" {
		return false
	}
	dir := path.Dir(frontImage)
	if normLocale(path.Base(dir)) == want {
		return true
	}
	base := strings.TrimSuffix(path.Base(frontImage), path.Ext(frontImage))
	i := strings.LastIndex(base, "_")
	return i >= 0 && normLocale(base[i+1:]) == want
}

// normLocale returns a language code in lowercase without separators, so
// "zh-hans", "zh_hans" and "zhhans" are the same.
func normLocale(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			return r
		case r >= 'A' && r <= 'Z':
			return r + 'a' - 'A'
		default:
			return -1
		}
	}, s)
}

// rank orders the objects of a printing: the base half of a gigantic
// creature first, then an object that is not enhanced.
func rank(o localObject) int {
	r := 0
	if strings.Contains(strings.ToLower(o.Type), "art") {
		r += 2
	}
	if o.IsEnhanced {
		r++
	}
	return r
}

// differs reports whether two texts differ in more than white space and
// the Master Vault markup.
func differs(a, b string) bool {
	return strings.Join(strings.Fields(derive.Clean(a)), " ") !=
		strings.Join(strings.Fields(derive.Clean(b)), " ")
}

// printedTraits returns the traits as printed, such as ["Mensch", "Mönch"].
func printedTraits(s string) []string {
	var out []string
	for t := range strings.SplitSeq(s, "•") {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// ownImage returns the English image path of a printing without the version
// query, when the image is the printing's own. A maverick printing and a
// printing without an image of its own use the image of another printing,
// and get no image in the language.
func ownImage(p card.Printing) string {
	if p.Maverick || p.Image == "" {
		return ""
	}
	src, _, _ := strings.Cut(p.Image, "?")
	if !strings.HasPrefix(src, p.Set+"/"+p.Number+".") &&
		!strings.HasPrefix(src, p.Set+"/"+p.Number+"-") {
		return ""
	}
	return src
}

// imageURLs returns the Master Vault images of a printing in the
// language: the front image, or the two halves of a gigantic creature.
func imageURLs(objs []localObject, src string) []string {
	if !strings.HasSuffix(strings.TrimSuffix(src, ".webp"), "-gigantic") {
		o := slices.MinFunc(objs, func(a, b localObject) int { return rank(a) - rank(b) })
		return []string{o.FrontImage}
	}
	var base, art string
	for _, o := range objs {
		typ := strings.ToLower(o.Type)
		switch {
		case strings.Contains(typ, "art") && (art == "" || !o.IsEnhanced):
			art = o.FrontImage
		case !strings.Contains(typ, "art") && (base == "" || !o.IsEnhanced):
			base = o.FrontImage
		}
	}
	if base == "" || art == "" {
		return nil
	}
	return []string{base, art}
}

// parseLocal reads card objects by ID. An object that does not parse is
// left out: the English distillation reports it.
func parseLocal(raws [][]byte) map[string]localObject {
	out := make(map[string]localObject, len(raws))
	for _, b := range raws {
		var o localObject
		if err := json.Unmarshal(b, &o); err == nil && o.ID != "" {
			out[o.ID] = o
		}
	}
	return out
}

// RuleCheck counts the card objects of a language by the signals of the
// rule (Translated), to check the rule on new data. Fallback objects that
// differ from English, or translated objects that are the same as English,
// are the cases to look at.
type RuleCheck struct {
	// Objects is the number of objects in the language with an English
	// object.
	Objects int `json:"objects"`
	// Translated objects have the image of the language.
	Translated int `json:"translated"`
	// FallbackDiffers are the objects with the English image whose title
	// or text differs from English. The rule calls them fallbacks.
	FallbackDiffers []string `json:"fallbackDiffers,omitempty"`
	// TranslatedSame are the objects with the image of the language whose
	// title, traits, text and flavor are the same as in English.
	TranslatedSame int `json:"translatedSame"`
	// EnglishText are the translated objects with the English text, such
	// as Dark Tidings in German.
	EnglishText int `json:"englishText"`
}

// CheckRule counts the objects of a language by the signals of the rule.
func CheckRule(locale string, cards, english [][]byte) RuleCheck {
	objs, en := parseLocal(cards), parseLocal(english)
	var rc RuleCheck
	for _, id := range slices.Sorted(maps.Keys(objs)) {
		o := objs[id]
		e, ok := en[id]
		if !ok {
			continue
		}
		rc.Objects++
		title := strings.TrimSpace(o.Title) != strings.TrimSpace(o.TitleEn)
		text := differs(o.Text, e.Text)
		if !Translated(o.FrontImage, locale) {
			if title || text {
				rc.FallbackDiffers = append(rc.FallbackDiffers, id)
			}
			continue
		}
		rc.Translated++
		if text || title {
			if !text && strings.TrimSpace(o.Text) != "" {
				rc.EnglishText++
			}
			continue
		}
		if differs(ptr(o.Traits), ptr(e.Traits)) || differs(ptr(o.Flavor), ptr(e.Flavor)) {
			continue
		}
		rc.TranslatedSame++
	}
	return rc
}

func ptr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
