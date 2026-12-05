package card

import "testing"

func localSample() (*Card, *Localized) {
	c := &Card{
		ID:    "anger-brobnar",
		Title: "Anger",
		Printings: []Printing{
			{Set: "callofthearchons", Number: "001"},
			{Set: "menagerie", Number: "042"},
		},
	}

	l := &Localized{Locale: "de", Printings: map[string]map[string]Localization{
		"anger-brobnar": {"callofthearchons/001": {
			Title: "Zorn", Traits: []string{"Riese"}, Text: "Spielen: Kämpfe.",
			Flavor: "Deutsch", Image: "de/callofthearchons/001.webp",
		}},
	}}

	return c, l
}

func TestLocaleTag(t *testing.T) {
	for in, want := range map[string]string{"zhhans": "zh-Hans", "zhhant": "zh-Hant", "de": "de"} {
		if got := LocaleTag(in); got != want {
			t.Errorf("LocaleTag(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestLocalizedFallback checks that a printing without a translation takes
// the title, the traits and the text of another printing, but not its
// flavor text or image.
func TestLocalizedFallback(t *testing.T) {
	c, l := localSample()

	if got := l.Title(c); got != "Zorn" {
		t.Errorf("Title = %q", got)
	}

	own := l.Printing(c, &c.Printings[0])
	if own.Flavor != "Deutsch" || own.Image == "" {
		t.Errorf("own printing = %+v", own)
	}

	other := l.Printing(c, &c.Printings[1])
	if other.Title != "Zorn" || len(other.Traits) != 1 || other.Text == "" ||
		other.Flavor != "" || other.Image != "" {
		t.Errorf("other printing = %+v", other)
	}

	c.Printings[1].Text = "Play: Something else."
	if got := l.Printing(c, &c.Printings[1]).Text; got != "" {
		t.Errorf("a printing with its own text takes %q", got)
	}
}

func TestNilLocalizedIsEnglish(t *testing.T) {
	c, _ := localSample()

	var l *Localized
	if l.Title(c) != "Anger" || l.Printing(c, &c.Printings[0]).Title != "" {
		t.Error("a nil Localized is not English")
	}
}
