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

## Noto Sans SC, KR and Thai, Bold

The Noto Sans fonts by Google, at weight 700. The decklist image of
keyforge-ui draws a deck name in Chinese, Korean or Thai with them. The
license is the SIL Open Font License 1.1, in `OFL.txt` of each directory
(from `google/fonts`, `ofl/notosans<script>/OFL.txt`).

Google Fonts sends one static TrueType file for a weight to a client that
does not support WOFF2. The files were downloaded on 2026-12-04 from
`https://fonts.googleapis.com/css2?family=Noto+Sans+<script>:wght@700` with
the user agent `curl/8`, and the `.ttf` URL in that CSS.

| File | Source file | Source SHA-256 |
| --- | --- | --- |
| `noto-sans-sc/v41/NotoSansSC-Bold-subset.ttf` | `fonts.gstatic.com/s/notosanssc/v41/k3kCo84MPvpLmixcA63oeAL7Iqp5IZJF9bmaGzjCnYw.ttf` | `0066a522a1ac007c` |
| `noto-sans-kr/v40/NotoSansKR-Bold-subset.ttf` | `fonts.gstatic.com/s/notosanskr/v40/PbyxFmXiEBPT4ITbgNA5Cgms3VYcOA-vvnIzzg01eLQ.ttf` | `7c81aeacbc15d1a1` |
| `noto-sans-thai/v29/NotoSansThai-Bold.ttf` | `fonts.gstatic.com/s/notosansthai/v29/iJWnBXeUZi_OHPqn4wq6hQ2_hbJ1xyN9wd43SofNWcd1MKVQt_So_9CdU3NqpzE.ttf` | `fd475b89dca5b9b2` |

The Thai file is the source file, byte for byte. The SC and KR source files
are 11 MB and 6.2 MB, over the 5 MB limit of a file in git. So the SC and KR
files are subsets. A scratch Go program made them with
`github.com/tdewolff/font` (`SFNT.Subset`, the minimum tables). It is not in
this repo. Each subset keeps these characters:

- Both: U+0020 to U+024F (Latin), U+2000 to U+206F (punctuation), U+2E80 to
  U+2FDF (CJK radicals), U+3000 to U+303F (CJK punctuation), and U+FF00 to
  U+FFEF (full-width forms).
- SC: the GB2312 characters (the simplified hanzi), and Big5 level 1 (lead
  bytes A4 to C6, the common traditional hanzi).
- KR: the KS X 1001 characters (2,350 Hangul syllables and the hanja), and
  the Hangul compatibility jamo (U+3130 to U+318F).

A test on 2026-12-04 took 3,132 random deck names from decks.keyforge.cards.
289 have Chinese, Korean or Thai letters. The fonts draw 288 of them. The
other one has 婭, which is not in Big5 level 1.
