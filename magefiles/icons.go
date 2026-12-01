//go:build mage

package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
)

// iconsDst is where the sites read the icons.
const iconsDst = "gs://mklv-keyforge-cards-public/images/icons/"

// Icons holds the targets for the icons in assets/icons (ADR 0005).
type Icons mg.Namespace

// Publish converts the PNG icons to webp, copies the SVG and webp icons, and
// uploads all icons to the public bucket at images/icons/<group>/<name>.<ext>.
// The cache time is one day, so a redrawn icon replaces the old one soon.
func (Icons) Publish() error {
	dir, err := os.MkdirTemp("tmp", "icons-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	groups := []string{"bonus", "house", "rarity", "set", "stat", "token", "type"}
	for _, g := range groups {
		out := filepath.Join(dir, g)
		if err := os.MkdirAll(out, 0o750); err != nil {
			return err
		}
		files, err := filepath.Glob(filepath.Join("assets/icons", g, "*"))
		if err != nil {
			return err
		}
		for _, f := range files {
			name := filepath.Base(f)
			switch filepath.Ext(name) {
			case ".png":
				webp := filepath.Join(out, strings.TrimSuffix(name, ".png")+".webp")
				if err := sh.Run(
					"cwebp",
					"-quiet",
					"-q",
					"90",
					"-exact",
					f,
					"-o",
					webp,
				); err != nil {
					return err
				}
			case ".svg", ".webp":
				if err := sh.Copy(filepath.Join(out, name), f); err != nil {
					return err
				}
			}
		}
	}
	return sh.RunV("gcloud", "storage", "rsync", "--recursive",
		"--cache-control=public, max-age=86400", dir, iconsDst)
}

// artDst is where the sites read the game art.
const artDst = "gs://mklv-keyforge-cards-public/images/art/"

// Art holds the targets for the game art in assets/art (ADR 0010).
type Art mg.Namespace

// Publish uploads the webp files in assets/art to the public bucket at
// images/art/<group>/<name>.webp. The files are already web size, so the
// upload copies them as they are. The cache time is one day.
func (Art) Publish() error {
	return sh.RunV("gcloud", "storage", "rsync", "--recursive",
		"--cache-control=public, max-age=86400",
		`--exclude=.*\.md$`,
		"assets/art", artDst)
}
