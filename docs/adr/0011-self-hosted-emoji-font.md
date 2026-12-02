# 0011: Self-hosted Noto Color Emoji font

Status: accepted

## Context

The keyforge.cards sites show emoji, for example the colored squares of the
chains result grid. Each system draws emoji with its own font: Apple Color
Emoji on macOS and iOS, Segoe UI Emoji on Windows, Noto Color Emoji on
Android. The user wants one emoji style on every system: Noto Color Emoji.

Google Fonts serves Noto Color Emoji as 11 WOFF2 chunks, each with a
`unicode-range`. A browser downloads only the chunks that a page uses. Google
selects the files by the user agent:

- Chrome and Firefox get COLRv1 files, 2.0 MB in total.
- Safari gets OpenType-SVG files, 3.8 MB in total. Safari cannot draw COLRv1.
- Chrome cannot draw OpenType-SVG.
- Both sets have the same chunk split and the same `unicode-range` values.

A site cannot select files by the user agent in a static CSS file. The CSS
`tech()` function in `src` does it: a browser skips a source whose
technology it does not support. A test on 2026-12-01 showed this:

| Engine               | `tech(color-COLRv1)` | `tech(color-SVG)` | File that it loads |
| -------------------- | -------------------- | ----------------- | ------------------ |
| Chrome 158 (Blink)   | supported            | not supported     | COLRv1             |
| Safari 27 (WebKit)   | not supported        | supported         | SVG                |

Firefox supports both technologies and selects the first source, COLRv1.
Firefox was not tested on this computer.

The test also showed a Safari problem. Safari gives `-apple-system` and
`system-ui` a cascade list that contains Apple Color Emoji. If the stack
starts with `-apple-system`, Safari never reaches an emoji family later in
the stack. Every keyforge.cards site starts its stack with `-apple-system`.

## Decision

- keyforge-data keeps the font files in
  `assets/fonts/noto-color-emoji/<version>/`, as ADR 0010 does for images.
  `colrv1/<n>.woff2` and `svg/<n>.woff2` are the Google chunks with no
  change. `OFL.txt` is the license. `assets/fonts/SOURCES.md` records the
  source.
- `mage fonts:publish` uploads `assets/fonts` to the public bucket at
  `fonts/noto-color-emoji/<version>/` with
  `Cache-Control: public, max-age=31536000, immutable`. A version directory
  never changes. A new font version gets a new directory, so it gets new
  URLs.
- The mklv-ui theme package writes the `@font-face` rules if the theme config
  has `emoji.url`. keyforge.cards turns it on. Each rule gives the COLRv1 file
  with `tech(color-COLRv1)`, then the SVG file.
- mklv-ui writes two families from the same files:
  - `"Noto Color Emoji First"` has only the code points with
    `Emoji_Presentation=Yes` and the sequence joiners. A site puts it first
    in the stack, so Safari uses it before `-apple-system`. It does not take
    digits, `#`, `©`, `™` or arrows from the text font.
  - `"Noto Color Emoji"` has every code point. A site puts it after the text
    fonts. In Chrome and Firefox it draws text-style symbols with an emoji
    variation selector, such as ❤️, where the text font has none.
- The pages use the bucket URL directly. The bucket has a CORS rule for GET
  from any origin, which a cross-origin font needs.

## Consequences

- All sites on keyforge.cards use the same font URLs. The browser cache is
  partitioned by the top-level site, and all the sites are one site
  (keyforge.cards), so a reader downloads each chunk one time for all sites.
- A page downloads only the chunks of the emoji that it shows. The chains
  result squares need chunks 2 and 6: 190 KB of COLRv1, or 417 KB of SVG.
  Safari also loads the smallest chunk (10, 20 KB) for the metrics of the
  first family in the stack.
- Safari draws text-style symbols with an emoji variation selector, such as
  ❤️ and ☀️, with Apple Color Emoji. They are not in the first family, and
  Safari does not reach the second family.
- In Chrome and Firefox a bare text-style symbol, such as ❤ with no variation
  selector, can show as a Noto emoji if the text font has no glyph for it.
- A browser without `tech()` support skips the COLRv1 source and takes the SVG
  file. An old Chrome then draws no color glyph and falls back to the next
  font.
- The chunk table in mklv-ui is for one font version. A new version needs the
  files here and a new table in mklv-ui.
