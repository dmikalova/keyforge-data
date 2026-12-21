package distill

import (
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/raw"
)

// TestNewestTranslated checks that a translated version goes before an
// English fallback with the same time, as a copy through the bucket gives,
// and that the newer of 2 translated versions wins.
func TestNewestTranslated(t *testing.T) {
	at := time.Date(2026, 12, 9, 16, 14, 17, 0, time.UTC)
	en := raw.LinkedVersion{
		Hash:    "en",
		ModTime: at,
		Raw:     []byte(`{"front_image":"https://x.test/card_front/en/496_397_W_en.png"}`),
	}
	ru := raw.LinkedVersion{
		Hash:    "ru",
		ModTime: at,
		Raw:     []byte(`{"front_image":"https://x.test/card_front/ru/496_397_W_ru.png"}`),
	}
	if got := newestTranslated([]raw.LinkedVersion{en, ru}, "ru"); got.Hash != "ru" {
		t.Errorf("same time: got %q, want the translated version", got.Hash)
	}
	en.ModTime = at.Add(time.Hour)
	if got := newestTranslated([]raw.LinkedVersion{ru, en}, "ru"); got.Hash != "ru" {
		t.Errorf("newer fallback: got %q, want the translated version", got.Hash)
	}
	ru2 := raw.LinkedVersion{Hash: "ru2", ModTime: at.Add(time.Minute), Raw: ru.Raw}
	if got := newestTranslated([]raw.LinkedVersion{ru2, ru}, "ru"); got.Hash != "ru2" {
		t.Errorf("2 translated: got %q, want the newer", got.Hash)
	}
	if got := newestTranslated([]raw.LinkedVersion{en, ru}, "en"); got.Hash != "en" {
		t.Errorf("English: got %q, want the newest", got.Hash)
	}
}
