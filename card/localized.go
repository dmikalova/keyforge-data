package card

import "slices"

// LocaleTag returns the BCP 47 tag of a Master Vault language code, for a
// lang attribute and a language setting: "zhhans" becomes "zh-Hans". The
// other codes are the same.
func LocaleTag(code string) string {
	switch code {
	case "zhhans":
		return "zh-Hans"
	case "zhhant":
		return "zh-Hant"
	default:
		return code
	}
}

// find returns the first translation of the card's printings, newest
// first, that has the field.
func (l *Localized) find(c *Card, has func(Localization) bool) (Localization, bool) {
	if l == nil || c == nil {
		return Localization{}, false
	}

	m := l.Printings[c.ID]
	if m == nil {
		return Localization{}, false
	}

	for _, p := range slices.Backward(c.Printings) {
		if t, ok := m[p.Key()]; ok && has(t) {
			return t, true
		}
	}

	return Localization{}, false
}

// Title returns the title of a card in the language, or the English title.
// A nil Localized is English.
func (l *Localized) Title(c *Card) string {
	if t, ok := l.find(c, func(t Localization) bool { return t.Title != "" }); ok {
		return t.Title
	}

	return c.Title
}

// Printing returns the translation of a printing of a card. Each field that
// the printing has no translation of takes the translation of another
// printing of the card: the title, the traits and the text. A printing with
// its own English text (Printing.Text) keeps it, because the text of
// another printing is another text. The flavor text and the image belong to
// the printing. An empty field means the English value. A nil Localized or
// a nil printing gives the zero Localization.
func (l *Localized) Printing(c *Card, p *Printing) Localization {
	if l == nil || c == nil || p == nil {
		return Localization{}
	}

	out := l.Printings[c.ID][p.Key()]

	if out.Title == "" {
		if t, ok := l.find(c, func(t Localization) bool { return t.Title != "" }); ok {
			out.Title = t.Title
		}
	}

	if len(out.Traits) == 0 {
		if t, ok := l.find(c, func(t Localization) bool { return len(t.Traits) > 0 }); ok {
			out.Traits = t.Traits
		}
	}

	if out.Text == "" && p.Text == "" {
		if t, ok := l.find(c, func(t Localization) bool { return t.Text != "" }); ok {
			out.Text = t.Text
		}
	}

	return out
}
