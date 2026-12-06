# 0014: Copies of the accolade images in the public bucket

Status: accepted.

## Context

A deck page and the deck list image showed the accolade images from the
Master Vault bucket. The sites then depended on a bucket that we do not
control, and the images were PNG files.

## Decision

The index build (`kfdata build-index -public <bucket>`) copies the image of
each accolade of the index to the public bucket before it publishes the
index. The path is `images/accolades/<file name>.webp`
(`deckindex.AccoladeImagePath`). The copy is lossless WebP.

- The build copies only an image that the bucket does not have.
- A failed image is logged. The next build tries again.
- The cache header is 7 days, not immutable: Master Vault can change the art
  at one file name.

## Consequences

- The sites show the accolade images from the public bucket.
- An accolade that a refresh adds between two builds has no copy until the
  next build. This is at most 1 hour.
- To get new art at a file name, delete the copy. The next build copies it
  again.
