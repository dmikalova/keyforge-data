//go:build mage

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/magefile/mage/sh"
)

// stateBucket keeps the files that a publish needs from the last publish, so
// a new clone does not start without them. It is in the private bucket.
const stateBucket = "gs://mklv-keyforge-cards/state/publish/"

// pullState replaces a local state file with the copy in stateBucket. If the
// bucket has no copy, it keeps the local file.
func pullState(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	src := stateBucket + filepath.Base(path)
	var stderr bytes.Buffer
	_, err := sh.Exec(nil, nil, &stderr, "gcloud", "storage", "cp", src, path)
	if err == nil {
		return nil
	}
	if bytes.Contains(stderr.Bytes(), []byte("matched no objects")) {
		fmt.Println("no saved state at", src)
		return nil
	}
	return fmt.Errorf("pull %s: %w: %s", src, err, strings.TrimSpace(stderr.String()))
}

// pushState copies a local state file to stateBucket.
func pushState(path string) error {
	return sh.Run("gcloud", "storage", "cp", path, stateBucket+filepath.Base(path))
}
