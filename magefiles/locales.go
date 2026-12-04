//go:build mage

package main

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/magefile/mage/sh"
)

// The files of the language step.
const (
	locPublished = "tmp/published-cards.json"
	locListFile  = "tmp/locales.json"
	locListURL   = "https://storage.googleapis.com/mklv-keyforge-cards-public/data/locales.json"
	// locImageWorkers is the number of images that the fill downloads and
	// converts at one time. The images come from the Master Vault image
	// host, not the API, so the pacer does not apply.
	locImageWorkers = 8
)

// PullLocales copies the card objects of every language from the private
// bucket to ./raw. The den crawler adds them one language at a time.
func (Raw) PullLocales() error {
	return sh.RunV("gcloud", "storage", "rsync", "--recursive",
		rawBucket+"/linked/cards", filepath.Join(rawRoot(), "linked", "cards"))
}

// Localize writes and publishes the file of each language that ./raw has
// (cards.<locale>.json), fills the card images of each language, and
// publishes the list of the languages (data/locales.json). It uses the
// published English dataset, so the card IDs match the dataset of the
// sites. Run it again when the crawl adds languages: it publishes only the
// files that changed.
func (Dataset) Localize() error {
	locales, err := rawLocales()
	if err != nil {
		return err
	}
	if len(locales) == 0 {
		fmt.Println("no language other than English in the raw store")
		return nil
	}
	if err := downloadPublished(); err != nil {
		return err
	}
	published := publishedLocales()
	var files []string
	for _, loc := range locales {
		f, err := localize(loc, published[loc].Version)
		if err != nil {
			return err
		}
		files = append(files, f)
	}
	if err := kfdata(append([]string{"locales", "-out", locListFile}, files...)...); err != nil {
		return err
	}
	return sh.RunV("gcloud", "storage", "cp", "-Z",
		"--cache-control=public, max-age=60", "--content-type=application/json",
		locListFile, publicBucket+"data/locales.json")
}

// localize makes, fills and uploads the file of one language. It returns
// the local file.
func localize(loc, publishedVersion string) (string, error) {
	file := "tmp/cards." + loc + ".json"
	fills := "tmp/images." + loc + ".json"
	run := func() error {
		return kfdata("-root", rawRoot(), "localize", "-locale", loc,
			"-dataset", locPublished, "-out", file, "-fills", fills)
	}
	if err := run(); err != nil {
		return "", err
	}
	n, err := fillLocaleImages(loc, fills)
	if err != nil {
		return "", err
	}
	if n > 0 {
		// The new images get their version query in the file.
		if err := run(); err != nil {
			return "", err
		}
	}
	v, err := localizedVersion(file)
	if err != nil {
		return "", err
	}
	if v == publishedVersion {
		fmt.Println(loc, v, "is already published")
		return file, nil
	}
	dst := publicBucket + "data/cards/" + v + "." + loc + ".json"
	return file, sh.RunV("gcloud", "storage", "cp", "-Z",
		"--cache-control=public, max-age=31536000, immutable",
		"--content-type=application/json", file, dst)
}

// rawLocales returns the languages other than English that the raw store
// has card objects of.
func rawLocales() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(rawRoot(), "linked", "cards"))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != "en" {
			out = append(out, e.Name())
		}
	}
	slices.Sort(out)
	return out, nil
}

// downloadPublished copies the published English dataset to
// tmp/published-cards.json.
func downloadPublished() error {
	v, _ := publishedVersion()
	if v == "" {
		return errors.New("no published dataset: run mage dataset:publish first")
	}
	return sh.Run("gcloud", "storage", "cp", publicBucket+"data/cards/"+v+".json", locPublished)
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

// localizedVersion returns the version of a language file.
func localizedVersion(file string) (string, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	var l struct {
		Version string `json:"version"`
	}
	err = json.Unmarshal(b, &l)
	return l.Version, err
}

// fillLocaleImages downloads the images of a language that the bucket does
// not have, makes 300×420 webp files, and uploads them in one copy. It
// returns the number of images that it uploaded.
func fillLocaleImages(loc, fills string) (int, error) {
	b, err := os.ReadFile(fills)
	if err != nil {
		return 0, err
	}
	var todo []struct {
		Path string   `json:"path"`
		URLs []string `json:"urls"`
	}
	if err := json.Unmarshal(b, &todo); err != nil {
		return 0, err
	}
	if len(todo) == 0 {
		return 0, nil
	}
	dir, err := os.MkdirTemp("tmp", "images-"+loc+"-")
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	jobs := make(chan int)
	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	for range locImageWorkers {
		wg.Go(func() {
			for i := range jobs {
				t := todo[i]
				if err := makeLocaleImage(dir, i, t.Path, t.URLs); err != nil {
					fmt.Println("image failed:", t.Path, err)
					continue
				}
				mu.Lock()
				done++
				if done%250 == 0 {
					fmt.Println(loc, "images:", done, "of", len(todo))
				}
				mu.Unlock()
			}
		})
	}
	for i := range todo {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	if done == 0 {
		return 0, nil
	}
	// The webp files are at their bucket paths under dir/out, so one
	// recursive copy uploads them all.
	if err := sh.RunV("gcloud", "storage", "cp", "-r",
		"--cache-control=public, max-age=31536000, immutable",
		"--content-type=image/webp",
		filepath.Join(dir, "out", loc), publicBucket+"images/cards/"); err != nil {
		return 0, err
	}
	fmt.Println(loc, "uploaded", done, "images")
	return done, nil
}

// makeLocaleImage downloads one image (or the two halves of a gigantic
// creature) and writes the webp file at dir/out/<path>.
func makeLocaleImage(dir string, i int, path string, urls []string) error {
	png := filepath.Join(dir, fmt.Sprintf("%d.png", i))
	switch len(urls) {
	case 1:
		if err := sh.Run("curl", "-sfL", "--retry", "3", "-o", png, urls[0]); err != nil {
			return err
		}
	case 2:
		if err := sh.Run(
			"go",
			"run",
			"./cmd/kfdata",
			"gigantic",
			"-out",
			png,
			urls[0],
			urls[1],
		); err != nil {
			return err
		}
	default:
		return fmt.Errorf("%d image URLs", len(urls))
	}
	out := filepath.Join(dir, "out", filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(out), 0o750); err != nil {
		return err
	}
	if !strings.HasSuffix(out, ".webp") {
		return fmt.Errorf("%s: not a webp path", path)
	}
	// -exact keeps the transparent edges of a gigantic tile.
	return sh.Run("cwebp", "-quiet", "-q", "80", "-exact", "-resize", "300", "420", png, "-o", out)
}
