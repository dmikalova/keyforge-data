package main

import (
	"context"
	"fmt"
	"strings"

	"cloud.google.com/go/storage"
)

// scanUploader writes the scan files to a private bucket prefix. It sets
// no public access: the bucket policy decides who can read.
type scanUploader struct {
	bucket *storage.BucketHandle
	name   string
	prefix string
}

func newScanUploader(ctx context.Context, url string) (*scanUploader, error) {
	rest, ok := strings.CutPrefix(url, "gs://")
	if !ok {
		return nil, fmt.Errorf("scan-cards: %q is not a gs:// URL", url)
	}
	name, prefix, _ := strings.Cut(rest, "/")
	if name == "" {
		return nil, fmt.Errorf("scan-cards: %q has no bucket", url)
	}
	client, err := storage.NewClient(ctx)
	if err != nil {
		return nil, err
	}
	return &scanUploader{bucket: client.Bucket(name), name: name,
		prefix: strings.Trim(prefix, "/")}, nil
}

// put uploads one file and returns its gs:// URL.
func (u *scanUploader) put(ctx context.Context, rel string, b []byte) (string, error) {
	obj := rel
	if u.prefix != "" {
		obj = u.prefix + "/" + rel
	}
	w := u.bucket.Object(obj).NewWriter(ctx)
	w.ContentType = "image/webp"
	if _, err := w.Write(b); err != nil {
		_ = w.Close()
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	return "gs://" + u.name + "/" + obj, nil
}

// putTyped uploads one file with a content type and a cache control, and
// returns its gs:// URL.
func (u *scanUploader) putTyped(
	ctx context.Context, rel string, b []byte, typ, cache string,
) (string, error) {
	obj := rel
	if u.prefix != "" {
		obj = u.prefix + "/" + rel
	}
	w := u.bucket.Object(obj).NewWriter(ctx)
	w.ContentType = typ
	w.CacheControl = cache
	if _, err := w.Write(b); err != nil {
		_ = w.Close()
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	return "gs://" + u.name + "/" + obj, nil
}
