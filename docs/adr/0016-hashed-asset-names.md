# 0016: Hashed asset names and a manifest

Status: accepted

## Context

The bucket serves the icons and the art as immutable, with a cache time of
one year (ADR 0010). A browser that has a file never asks for it again, so
a file name could never get other content. A redrawn icon needed a new
name, such as `enhance-power-2.svg`, and a new reference in each site.

The card dataset already avoids this: `data/latest.json` points to
`data/cards/<hash>.json`, a name with the content hash.

## Decision

- `mage icons:publish` and `mage art:publish` upload each file under a
  name with the first 10 hex digits of the SHA-256 of its content before
  the extension, for example `images/icons/stat/tide.3f2a9c1b0d.svg`. The
  hashed files are immutable for a year.
- Each publish then uploads a manifest, `images/icons/manifest.json` and
  `images/art/manifest.json`. It maps each plain name to its hashed name,
  for example `"stat/tide.svg": "stat/tide.3f2a9c1b0d.svg"`. The manifest
  has a cache time of 5 minutes.
- keyforge-ui embeds a copy of the two manifests. Its functions give the
  hashed address of a plain name. Its asset reference tool rewrites the
  bucket addresses in the CSS, JS and Go files of a site. The sites use
  only those, never a plain bucket address.
- A redrawn image keeps its name in `assets/`. The publish gives it a new
  hash. A keyforge-ui release with the new manifest, and the site bumps,
  bring it to the pages.

## Consequences

- No new names for a redrawn image, and no stale image in a browser cache.
- The plain-name objects from before stay in the bucket for the old
  releases of the sites. The publish does not upload plain names any more.
- A change of an image still needs a keyforge-ui release and the site
  bumps, as a change of a reference did before.
