package main

import (
	"context"
	"encoding/json/v2"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/distill"
	"github.com/dmikalova/keyforge-data/raw"
)

// localizeCmd runs "kfdata localize": it writes the file of one language
// (card.Localized) from the English dataset and the card objects of the
// language in the raw store, and the list of the images to fill.
func localizeCmd(ctx context.Context, store *raw.Store, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("localize", flag.ContinueOnError)
	locale := fs.String("locale", "", "the Master Vault language code, such as de")
	dataset := fs.String("dataset", "tmp/cards.json", "the English dataset")
	out := fs.String("out", "", "the language file (default tmp/cards.<locale>.json)")
	fills := fs.String("fills", "", "the images to fill (default tmp/images.<locale>.json)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *locale == "" || *locale == "en" {
		return fmt.Errorf("localize: give -locale, a language other than en")
	}
	if *out == "" {
		*out = "tmp/cards." + *locale + ".json"
	}
	if *fills == "" {
		*fills = "tmp/images." + *locale + ".json"
	}
	d, err := readFullDataset(*dataset)
	if err != nil {
		return err
	}
	cards, err := distill.LoadLocaleCards(store, *locale)
	if err != nil {
		return err
	}
	english, err := distill.LoadCards(store)
	if err != nil {
		return err
	}
	images, err := distill.ListImages(ctx, &http.Client{Timeout: time.Minute})
	if err != nil {
		return err
	}
	l, missing := distill.Localize(distill.LocalizeInput{
		Dataset: d, Locale: *locale, Cards: cards, English: english, Images: images,
		Now: time.Now(),
	})
	if err := writeSorted(*out, l); err != nil {
		return err
	}
	if err := writeSorted(*fills, missing); err != nil {
		return err
	}
	rc := distill.CheckRule(*locale, cards, english)
	printings := 0
	for _, ps := range l.Printings {
		printings += len(ps)
	}
	_, err = fmt.Fprintf(stdout,
		"%s %s: %d of %d cards, %d printings, %d images to fill\n"+
			"rule: %d objects, %d translated, %d translated with the English text, "+
			"%d translated and the same as English, %d fallbacks that differ %v\n",
		*locale, l.Version, l.Translated, l.Cards, printings, len(missing),
		rc.Objects, rc.Translated, rc.EnglishText, rc.TranslatedSame,
		len(rc.FallbackDiffers), rc.FallbackDiffers[:min(5, len(rc.FallbackDiffers))])
	return err
}

// writeSorted writes v as JSON with sorted keys.
func writeSorted(file string, v any) error {
	b, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return err
	}
	return os.WriteFile(file, b, 0o600)
}

// localesCmd runs "kfdata locales": it writes the list of the published
// languages (card.LocalesPath) from the language files.
func localesCmd(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("locales", flag.ContinueOnError)
	out := fs.String("out", "tmp/locales.json", "the list to write")
	if err := fs.Parse(args); err != nil {
		return err
	}
	list := map[string]card.LocaleEntry{}
	for _, f := range fs.Args() {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		var l card.Localized
		if err := json.Unmarshal(b, &l); err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		list[l.Locale] = card.LocaleEntry{
			Version: l.Version, URL: publicBase + card.LocalizedPath(l.Locale, l.Version),
			Generated: l.Generated, Cards: l.Cards, Translated: l.Translated,
		}
		_, _ = fmt.Fprintf(
			stdout,
			"%s %s: %d of %d cards\n",
			l.Locale,
			l.Version,
			l.Translated,
			l.Cards,
		)
	}
	return writeSorted(*out, list)
}
