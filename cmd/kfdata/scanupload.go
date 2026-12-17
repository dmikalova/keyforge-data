package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"cloud.google.com/go/storage"
	"google.golang.org/api/iterator"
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

// deleteExcept deletes the objects under the sub folder of the prefix whose
// path under the prefix is not in keep. It returns the number of deleted
// objects.
func (u *scanUploader) deleteExcept(
	ctx context.Context,
	sub string,
	keep map[string]bool,
) (int, error) {
	base := sub
	if u.prefix != "" {
		base = u.prefix + "/" + sub
	}
	it := u.bucket.Objects(ctx, &storage.Query{Prefix: base})
	n := 0
	for {
		a, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return n, nil
		}
		if err != nil {
			return n, err
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(a.Name, u.prefix), "/")
		if keep[rel] {
			continue
		}
		if err := u.bucket.Object(a.Name).Delete(ctx); err != nil &&
			!errors.Is(err, storage.ErrObjectNotExist) {
			return n, err
		}
		n++
	}
}
