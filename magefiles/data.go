//go:build mage

// Package main holds the keyforge-data mage targets. Run `mage -l` to list
// them, and `mage ci:fix && mage ci:check` before calling work done.
package main

import (
	"path/filepath"
	"strings"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
)

// rawBucket is the raw store in the private bucket (ADR 0002).
const rawBucket = "gs://mklv-keyforge-cards/raw/mv"

// Raw holds the targets that read and write the raw store.
type Raw mg.Namespace

// CrawlSets scans the deck feed of each set into ./raw.
//
// Pass set slugs separated by commas, or "all". A stopped crawl continues
// when you run the same target on the same UTC day.
func (Raw) CrawlSets(slugs string) error {
	return kfdata(append([]string{"crawl-sets"}, split(slugs)...)...)
}

// Cover writes sources/mv/cover/<set>.json from a crawl-sets crawl.
//
// Pass the crawl ID (for example sets-20261126) and the set slugs separated
// by commas, or "all".
func (Raw) Cover(crawl, slugs string) error {
	return kfdata(append([]string{"cover", "-crawl", crawl}, split(slugs)...)...)
}

// Status prints the state of each crawl in ./raw.
func (Raw) Status() error {
	return kfdata("status")
}

// Push copies ./raw to the private bucket. It adds and updates objects,
// and it deletes only the open shards that a crawl closed (rawpush).
func (Raw) Push() error {
	return kfdata("push", rawBucket)
}

// Pull copies the crawls and the linked card objects of the private
// bucket's raw store to the raw root (KFDATA_ROOT or ./raw). It copies only
// the objects that changed.
func (Raw) Pull() error {
	for _, dir := range []string{"crawls", "linked"} {
		if err := sh.RunV("gcloud", "storage", "rsync", "--recursive",
			rawBucket+"/"+dir, filepath.Join(rawRoot(), dir)); err != nil {
			return err
		}
	}

	return nil
}

func kfdata(args ...string) error {
	return sh.RunV("go", append([]string{"run", "./cmd/kfdata"}, args...)...)
}

func split(s string) []string {
	return strings.Split(s, ",")
}
