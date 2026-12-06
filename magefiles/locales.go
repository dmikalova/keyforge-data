//go:build mage

package main

import (
	"encoding/json/v2"
	"net/http"
	"path/filepath"
	"time"

	"github.com/magefile/mage/sh"
)

// locListURL is the published list of the languages.
const locListURL = "https://storage.googleapis.com/mklv-keyforge-cards-public/data/locales.json"

// PullLocales copies the card objects of every language from the private
// bucket to ./raw. The den crawler adds them one language at a time.
func (Raw) PullLocales() error {
	return sh.RunV("gcloud", "storage", "rsync", "--recursive",
		rawBucket+"/linked/cards", filepath.Join(rawRoot(), "linked", "cards"))
}

// Localize writes and publishes the file of each language that ./raw has
// (cards.<locale>.json), fills the card images of each language, and
// publishes the list of the languages (data/locales.json). It runs kfdata
// publish-locales, which den also runs every hour. It uses the published
// English dataset, so the card IDs match the dataset of the sites. It
// publishes only the files that changed.
func (Dataset) Localize() error {
	// Den fills the images of each language every hour, so this run does
	// not get images from Master Vault.
	return kfdata("-root", rawRoot(), "publish-locales", "-fill-images=false")
}

// publishedLocales returns the published list of the languages, or an empty
// list.
func publishedLocales() map[string]struct{ Version string } {
	out := map[string]struct{ Version string }{}
	client := &http.Client{Timeout: time.Minute}
	resp, err := client.Get(locListURL)
	if err != nil {
		return out
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusOK {
		_ = json.UnmarshalRead(resp.Body, &out)
	}
	return out
}
