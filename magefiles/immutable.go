//go:build mage

package main

import (
	"crypto/md5"
	"encoding/base64"
	"fmt"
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

// immutableSync uploads the files of dir that dst does not have, with a
// cache time of one year. A browser keeps such a file for a year, so a
// file name must never get other content. The sync stops before it uploads
// anything if a local file has other content than the object of its name:
// the new image needs a new name, and the sites a new reference. A file
// whose name matches exclude stays local.
func immutableSync(dir, dst string, exclude *regexp.Regexp) error {
	out, err := sh.Output("gcloud", "storage", "objects", "list", dst+"**",
		"--format=value(name,md5_hash)")
	if err != nil {
		return err
	}
	remote := map[string]string{}
	prefix := strings.TrimPrefix(dst, "gs://")
	_, prefix, _ = strings.Cut(prefix, "/")
	for line := range strings.SplitSeq(out, "\n") {
		name, sum, ok := strings.Cut(line, "\t")
		if ok {
			remote[strings.TrimPrefix(name, prefix)] = sum
		}
	}
	var changed []string
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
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
		sum, ok := remote[rel]
		if !ok {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		h := md5.Sum(b)
		if base64.StdEncoding.EncodeToString(h[:]) != sum {
			changed = append(changed, rel)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(changed) > 0 {
		return fmt.Errorf(
			"%s has other content at these names, and browsers cache them for a year: "+
				"give each new image a new name and update its references: %s",
			dst, strings.Join(changed, ", "))
	}
	args := []string{"storage", "rsync", "--recursive", "--no-clobber",
		"--cache-control=" + cacheImmutable}
	if exclude != nil {
		args = append(args, "--exclude="+exclude.String())
	}
	return sh.RunV("gcloud", append(args, dir, dst)...)
}
