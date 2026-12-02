# Font sources

This file lists the source of each font. See ADR 0011.

## Noto Color Emoji v50

The Noto Color Emoji font by Google, version v50 on Google Fonts. The license
is the SIL Open Font License 1.1, in `noto-color-emoji/v50/OFL.txt` (from
`google/fonts`, `ofl/notocoloremoji/OFL.txt`). The font source is
<https://github.com/googlefonts/noto-emoji>.

The files are the Google Fonts chunks as Google serves them, with no change.
They were downloaded on 2026-12-01 from
`https://fonts.googleapis.com/css2?family=Noto+Color+Emoji` and the
`fonts.gstatic.com/s/notocoloremoji/v50/` URLs in that CSS. Google sends
other files for each browser, by the user agent:

| Directory | User agent       | Color format | Total  |
| --------- | ---------------- | ------------ | ------ |
| `colrv1/` | Chrome, Firefox  | COLRv1       | 2.0 MB |
| `svg/`    | Safari, iOS      | OpenType-SVG | 3.8 MB |

Both sets have 11 chunks with the same `unicode-range` values. Chunk `<n>` is
the font file at position `<n>` in the CSS, from 0. The mklv-ui theme package
has the `unicode-range` of each chunk (`theme/emoji_data.go`). A new version
can split the chunks in another way, so a new version needs a new table in
mklv-ui.

| Chunk | COLRv1 bytes | SVG bytes | Main content                     |
| ----- | ------------ | --------- | -------------------------------- |
| 0     | 708608       | 1179088   | Flags (regional indicators)      |
| 1     | 14804        | 33284     | Flag sequences                   |
| 2     | 64932        | 129196    | Symbols, keycaps, colored shapes |
| 3     | 163148       | 330452    | Objects                          |
| 4     | 100760       | 218976    | Activities                       |
| 5     | 121144       | 252388    | Travel and places                |
| 6     | 124640       | 287996    | Food and drink                   |
| 7     | 211652       | 495804    | Animals and nature               |
| 8     | 423936       | 711728    | People                           |
| 9     | 140992       | 295700    | Smileys and emotion              |
| 10    | 10124        | 19764     | Emoji 18.0                       |
