# 0010: Shared game art and token images

Status: accepted

## Context

The keyforge.cards sites need more than card images and the icons of
ADR 0005. The learn-to-play guide shows tokens, keys, bonus icons and the
KeyForge logo. Other sites can use the logos, backgrounds and set art. Each
site kept its own copies before, for example the house backgrounds in
keyforge-bingo and the power and armor icons in keyforge-gallery.

The user collected official game art: token and key images, the bonus icons,
logos, backgrounds, set textures, starter box art and product photos.

## Decision

- keyforge-data is the one repository of shared KeyForge images. The sites
  read them from the public bucket. A site does not keep its own copy.
- Small images that a page shows at icon size go in `assets/icons/<group>/`
  as PNG or SVG sources, as in ADR 0005. The new groups are `token` (tokens,
  status counters, keys, the chain tracker) and `bonus` (the official
  full-color bonus icons). `mage icons:publish` converts the PNG files to
  webp and uploads them to `images/icons/<group>/<name>.<ext>`.
- Large art goes in `assets/art/<group>/<name>.webp`, already converted and
  resized to web size: `logo`, `bg`, `texture`, `box`, `set`, `product` and
  `house` (the large full-color house symbols).
  `mage art:publish` uploads them to `images/art/<group>/<name>.webp`.
- Names are lower case with hyphens. A set name is the set slug of the
  dataset, for example `worldscollide`.
- `assets/icons/SOURCES.md` and `assets/art/SOURCES.md` record the source of
  each file.
- A page uses the bucket URL directly, for an `<img>` and for a CSS mask. The
  cloud-run-app module gives every public bucket a CORS rule for GET from any
  origin, which a cross-origin mask image needs. A site needs no icon proxy.
- Do not put Photoshop sources, QR codes or link-tree images in the
  repository.

## Consequences

- A new site gets every image with no copy step.
- The original PNG files of the art are not in the repository. To redo an art
  file at a larger size, get the original from the user.
- The house icons stay the keyteki copies of ADR 0005. The larger house
  symbols are in `art/house/`.
- The bucket serves the icons and the art as immutable, with a cache time of
  one year (2026-12-17). A file name never gets other content. A redrawn
  image gets a new name, and the sites get the new reference. `mage
  icons:publish`and`mage art:publish` stop if a local file has other
  content than the object of its name.
