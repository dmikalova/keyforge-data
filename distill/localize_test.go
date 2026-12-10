package distill

import (
	"encoding/json/v2"
	"reflect"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
)

const mvImages = "https://mastervault-storage-prod.s3.amazonaws.com/media/card_front/"

// TestTranslated checks the rule that tells a real translation from an
// English fallback: the locale of the front image path.
func TestTranslated(t *testing.T) {
	cases := []struct {
		image, locale string
		want          bool
	}{
		{mvImages + "de/341_345_V9F9WCXJ5VHR_de.png", "de", true},
		// Some objects have a path that starts with the language folder.
		{"/de/479_116_8JHCW75J6RX_de.png", "de", true},
		// The fallback of a card without a German print.
		{mvImages + "en/874_010_6158fad0da7c_en.png", "de", false},
		// The image of another language is not a translation.
		{mvImages + "fr/341_345_ABC_fr.png", "de", false},
		// The suffix alone is enough.
		{mvImages + "341_345_ABC_de.png", "de", true},
		// Separators in the code do not matter.
		{mvImages + "zh-hans/341_345_ABC_zh-hans.png", "zhhans", true},
		{mvImages + "zh_hans/341_345_ABC_zh_hans.png", "zhhans", true},
		// English is never a translation, and an empty image is not one.
		{mvImages + "en/341_345_ABC_en.png", "en", false},
		{"", "de", false},
	}
	for _, c := range cases {
		if got := Translated(c.image, c.locale); got != c.want {
			t.Errorf("Translated(%q, %q) = %t, want %t", c.image, c.locale, got, c.want)
		}
	}
}

// localObj returns a card object as JSON.
func localObj(t *testing.T, m map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestLocalize checks the translation of each printing: a fallback object
// is left out, and each field counts only when it differs from English.
func TestLocalize(t *testing.T) {
	ds := card.Dataset{
		Version: "v1",
		Cards: []card.Card{
			{ID: "ancientbear-untamed", Printings: []card.Printing{
				{
					Set:    "callofthearchons",
					Number: "345",
					Image:  "callofthearchons/345.webp?v=1",
					MVIDs:  []string{"bear"},
				},
				{
					Set:    "windsofexchange",
					Number: "200",
					Image:  "windsofexchange/200.webp?v=2",
					MVIDs:  []string{"bear2"},
				},
			}},
			{ID: "triumph-saurian", Printings: []card.Printing{
				{
					Set:    "darktidings",
					Number: "234",
					Image:  "darktidings/234.webp?v=3",
					MVIDs:  []string{"tri"},
				},
			}},
			{ID: "pride-dis", Printings: []card.Printing{
				{
					Set:    "tokensofchange",
					Number: "064",
					Image:  "tokensofchange/064.webp?v=4",
					MVIDs:  []string{"pride"},
				},
			}},
			{ID: "maverick-dis", Printings: []card.Printing{
				{
					Set:      "callofthearchons",
					Number:   "001",
					Maverick: true,
					Image:    "worldscollide/001.webp?v=5",
					MVIDs:    []string{"mav"},
				},
			}},
		},
	}
	flavor := "„Und wenn ich ‚Bär‘ sage …“"
	de := [][]byte{
		localObj(t, map[string]any{
			"id": "bear", "card_title": "Uralter  Bär ", "card_title_en": "Ancient Bear",
			"card_type": "Creature", "card_text": "Ansturm 2.", "traits": "Biest",
			"flavor_text": flavor, "front_image": mvImages + "de/341_345_X_de.png",
		}),
		// A second printing with an image in the bucket already.
		localObj(t, map[string]any{
			"id": "bear2", "card_title": "Uralter Bär", "card_title_en": "Ancient Bear",
			"card_type": "Creature", "card_text": "Ansturm 2.", "traits": "Biest",
			"front_image": mvImages + "de/600_200_Y_de.png",
		}),
		// Dark Tidings: the German title and image, the English text.
		localObj(t, map[string]any{
			"id": "tri", "card_title": "Triumph", "card_title_en": "Triumph",
			"card_type": "Action", "card_text": "Play: Gain 1A.",
			"front_image": mvImages + "de/496_234_Z_de.png",
		}),
		// A fallback: the English image, title and text.
		localObj(t, map[string]any{
			"id": "pride", "card_title": "Pride", "card_title_en": "Pride",
			"card_type": "Creature", "card_text": "After Reap: Ward.",
			"front_image": mvImages + "en/855_064_W_en.png",
		}),
		localObj(t, map[string]any{
			"id": "mav", "card_title": "Wilder", "card_title_en": "Wild",
			"card_type": "Action", "card_text": "Spielen.",
			"front_image": mvImages + "de/341_001_M_de.png",
		}),
	}
	en := [][]byte{
		localObj(t, map[string]any{
			"id": "bear", "card_title": "Ancient Bear", "card_title_en": "Ancient Bear",
			"card_text": "Assault 2.", "traits": "Beast", "flavor_text": "“And when I say bear …”",
		}),
		localObj(t, map[string]any{
			"id": "bear2", "card_title": "Ancient Bear", "card_title_en": "Ancient Bear",
			"card_text": "Assault 2.", "traits": "Beast",
		}),
		localObj(t, map[string]any{
			"id": "tri", "card_title": "Triumph", "card_title_en": "Triumph",
			"card_text": "Play:  Gain 1A.\r\n",
		}),
		localObj(t, map[string]any{
			"id": "pride", "card_title": "Pride", "card_title_en": "Pride",
			"card_text": "After Reap: Ward.",
		}),
		localObj(t, map[string]any{
			"id": "mav", "card_title": "Wild", "card_title_en": "Wild", "card_text": "Play.",
		}),
	}
	got, fills := Localize(LocalizeInput{
		Dataset: ds, Locale: "de", Cards: de, English: en,
		Images: []string{"de/windsofexchange/200.webp?v=9"},
	})
	want := map[string]map[string]card.Localization{
		"ancientbear-untamed": {
			"callofthearchons/345": {
				Title: "Uralter Bär", Traits: []string{"Biest"}, Text: "Ansturm 2.",
				Flavor: flavor,
			},
			"windsofexchange/200": {
				Title: "Uralter Bär", Traits: []string{"Biest"}, Text: "Ansturm 2.",
				Image: "de/windsofexchange/200.webp?v=9",
			},
		},
		"triumph-saurian": {"darktidings/234": {}},
		// A maverick printing has the image of another printing: no image.
		"maverick-dis": {"callofthearchons/001": {Title: "Wilder", Text: "Spielen."}},
	}
	if !reflect.DeepEqual(got.Printings, want) {
		t.Errorf("Printings = %+v\nwant %+v", got.Printings, want)
	}
	if got.Cards != 4 || got.Translated != 3 || got.Dataset != "v1" || got.Version == "" {
		t.Errorf(
			"Cards %d, Translated %d, Dataset %q, Version %q",
			got.Cards,
			got.Translated,
			got.Dataset,
			got.Version,
		)
	}
	wantFills := []ImageFill{
		{Path: "de/callofthearchons/345.webp", URLs: []string{mvImages + "de/341_345_X_de.png"}},
		{Path: "de/darktidings/234.webp", URLs: []string{mvImages + "de/496_234_Z_de.png"}},
	}
	if !reflect.DeepEqual(fills, wantFills) {
		t.Errorf("fills = %+v\nwant %+v", fills, wantFills)
	}
}

// TestCheckRule checks the counts of the rule check.
func TestCheckRule(t *testing.T) {
	de := [][]byte{
		localObj(t, map[string]any{
			"id": "a", "card_title": "Uralter Bär", "card_title_en": "Ancient Bear",
			"card_text": "Ansturm 2.", "front_image": mvImages + "de/a_de.png",
		}),
		localObj(t, map[string]any{
			"id": "b", "card_title": "Triumph", "card_title_en": "Triumph",
			"card_text": "Play.", "front_image": mvImages + "de/b_de.png",
		}),
		// A fallback that differs: the rule would miss a translation.
		localObj(t, map[string]any{
			"id": "c", "card_title": "Stolz", "card_title_en": "Pride",
			"card_text": "Ernte.", "front_image": mvImages + "en/c_en.png",
		}),
		localObj(t, map[string]any{
			"id": "d", "card_title": "Wut", "card_title_en": "Rage",
			"card_text": "Play.", "front_image": mvImages + "de/d_de.png",
		}),
	}
	en := [][]byte{
		localObj(
			t,
			map[string]any{"id": "a", "card_title": "Ancient Bear", "card_text": "Assault 2."},
		),
		localObj(t, map[string]any{"id": "b", "card_title": "Triumph", "card_text": "Play."}),
		localObj(t, map[string]any{"id": "c", "card_title": "Pride", "card_text": "Reap."}),
		localObj(t, map[string]any{"id": "d", "card_title": "Rage", "card_text": "Play."}),
	}
	got := CheckRule("de", de, en)
	want := RuleCheck{
		Objects: 4, Translated: 3, FallbackDiffers: []string{"c"}, TranslatedSame: 1,
		EnglishText: 1,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("CheckRule = %+v, want %+v", got, want)
	}
}
