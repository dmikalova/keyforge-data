//go:build mage

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/magefile/mage/sh"
)

// cacheImmutable is the cache header of a public file whose name never gets
// other content.
const cacheImmutable = "public, max-age=31536000, immutable"

// cacheManifest is the cache header of an asset manifest: a new publish
// reaches the next build of keyforge-ui within minutes.
const cacheManifest = "public, max-age=300"

// hashLen is the number of hex digits of the content hash in a published
// name.
const hashLen = 10

// hashedSync uploads each file of dir under a name with its content hash,
// such as stat/tide.3f2a9c1b0d.svg, and then dst/manifest.json, which maps
// each plain name to its hashed name (ADR 0016). A hashed name never gets
// other content, so it is immutable for a year. New content gets a new
// hash, and so a new address, with no new name to choose. A file whose name
// matches exclude stays local.
func hashedSync(dir, dst string, exclude *regexp.Regexp) error {
	stage, err := os.MkdirTemp("tmp", "hashed-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stage) }()

	manifest, err := hashedCopy(dir, stage, exclude)
	if err != nil {
		return err
	}
	if err := sh.RunV("gcloud", "storage", "rsync", "--recursive", "--no-clobber",
		"--cache-control="+cacheImmutable, stage, dst); err != nil {
		return err
	}

	b, err := json.MarshalIndent(manifest, "", " ")
	if err != nil {
		return err
	}
	file := filepath.Join(filepath.Dir(stage), filepath.Base(stage)+"-manifest.json")
	if err := os.WriteFile(file, append(b, '\n'), 0o600); err != nil {
		return err
	}
	defer func() { _ = os.Remove(file) }()

	return sh.RunV("gcloud", "storage", "cp", "--cache-control="+cacheManifest,
		"--content-type=application/json", file, dst+"manifest.json")
}

// hashedCopy copies each file of dir to stage under its hashed name and
// returns the manifest: plain name to hashed name, with slashes.
func hashedCopy(dir, stage string, exclude *regexp.Regexp) (map[string]string, error) {
	manifest := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if exclude != nil && exclude.MatchString(rel) {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name := hashedName(rel, b)
		out := filepath.Join(stage, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(out), 0o750); err != nil {
			return err
		}
		manifest[rel] = name
		return os.WriteFile(out, b, 0o600)
	})
	return manifest, err
}

// hashedName puts the content hash of b before the extension of rel.
func hashedName(rel string, b []byte) string {
	sum := sha256.Sum256(b)
	ext := filepath.Ext(rel)
	return strings.TrimSuffix(rel, ext) + "." + hex.EncodeToString(sum[:])[:hashLen] + ext
}
