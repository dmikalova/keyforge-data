# Operations

The recurring tasks of keyforge-data. The vocabulary is in
[../CONTEXT.md](../CONTEXT.md). The open work is in the tracker at tasks.mklv.tech (the project
`keyforge/data`). The older items are in Notion, on the "Projects /
KeyForge" page.

## Card languages

Master Vault has 13 languages: English and de, fr, es, it, pl, zhhans,
zhhant, ru, pt, th, vi and ko. A language that Master Vault does not have
cannot come from the crawl.

### The crawl

The language crawl is off by default. The translated cards of a released set
do not change. Run it only after a new release or a new language:

- Add `-locales all`, or a list such as `-locales de,fr`, to the
  `crawl-decks` command on den.
- Remove the flag when the log shows `left=0` for the last language.

Do not start a second `crawl-decks` for it. Two Master Vault clients on one
IP address share the rate limit.

`crawl-decks -locales all` fetches the translated cards into the crawl `locales`
(`crawl.Locales`). The Master Vault image URL of a card has its language:
`card_front/de/..._de.png`. The image of a language exists exactly when
Master Vault has the card in that language.

1. **Plan.** For each language, the crawler checks the translated image of
   each English card object of a cover deck that the store does not have
   translated yet. It sends a HEAD request to S3 for each image. The check
   does not use the Master Vault client, and it runs in the background.
2. **Fetch.** The crawler fetches the cover deck with the most planned cards
   of the language, until no cover deck has a planned card. It does one
   language at a time, in the order above, before the feed backfill.
3. **Stop a language.** A card can have a translated image and no
   translated text. If 3 decks in a row send no planned card in the
   language, the crawler stops that language until the next plan.

The store is the state, so a restart with the flag plans again and continues. A new plan
runs 7 days after the last one (`crawl.LocalesEvery`), for the cards of a
new release.

On 2026-12-06 the translated images show which sets each language has:

| Language | Sets |
| --- | --- |
| es, it, pl | CotA, AoA, WC, MM, DT, WoE; es also PV |
| pt | CotA, AoA, WC, MM, DT, WoE, GR, PV, Discovery |
| th | AoA, WC, MM |
| zhhans, zhhant | CotA, AoA, WC, MM, DT, WoE, GR, AS, PV, CC, DM |
| vi | WoE, GR, AS, MoMu, PV, Discovery, DM |
| ru | MM, DT |
| ko | MM, DT, WoE |

No language other than German and French has Vault Masters, Unchained,
Martian Civil War, Menagerie or Tokens of Change.

### The translation rule

`distill.Localize` applies the rule to each card object:

- An object is a translation if its `front_image` is in the folder of the
  language (`card_front/de/..._de.png`).
- A fallback object has the English image (`card_front/en/...`).
- Each field (title, traits, text, flavor) counts only if it differs from
  the English object. For example, Master Vault has the German titles and
  images of Dark Tidings, but the English text.

`kfdata localize` prints the counts of each run (`distill.CheckRule`). The
German data of 2026-12-04 has no exception: 15,317 objects and 8,524
translations. No fallback has a title or a text that differs from English.

### The files

- Each language has its own file, `data/cards/<version>.<locale>.json`
  (`card.Localized`). The key is the card ID and the printing key. The
  English dataset keeps its size.
- `data/locales.json` lists the current file of each language, with the
  share of cards that have a translation.
- The images of each language are at
  `images/cards/<locale>/<set>/<number>.webp`, from `front_image`. The fill
  downloads from the image host, not the API, so it does not use the pacer.

### The schedule

Den runs `kfdata publish-locales -every 1h` in the `keyforge-data-locales`
quadlet. It reads the raw store of the crawler, so a new language is public
within an hour of its crawl. It publishes only the files that changed. It
encodes the images in Go (`gen2brain/webp`, quality 80), because the den
image has no `cwebp`. The `keyforge-data-den` service account writes to the
public bucket for it.

To publish by hand:

1. Run `mage raw:pullLocales`.
2. Run `mage dataset:localize`. It runs `kfdata publish-locales` one time.

`mage dataset:publish` also runs it.

### The sites

The sites read the language files. `card.Localized` has `Title` and
`Printing`, with the English value for each field that has no translation.
`card.LocaleTag` gives the BCP 47 tag ("zhhans" is "zh-Hans").

## When the crawl adds a set

1. Run `mage artists:scan`. Then review the artists with the user
   (`mage artists:review`).
2. Run `mage threads:rules` again. It imports the rules that link cards and
   the notes about one card (docs/sources.md).
3. Run `kfdata check-art` after the image fill.
4. Fix a blank art box with `kfdata fix-art` and the art of another
   printing.
5. Add the collector number to `blankArt` in the set file, so
   `kfdata mv-report` keeps the error.

## Local groups

learn.keyforge.cards/local reads the curated file
`sources/groups/groups.json`. It has the 133 groups of the Archon Arcana page
that the user saved on 2026-12-04, and the local groups and stores of the
Community card QR codes (`sources/groups/community-cards.json`).

1. Run `kfdata groups import -in <saved page>` or `kfdata groups merge`.
2. Check the diff.
3. Run `mage groups:publish`.

Add the reviewed group submissions from the Discord feedback channel with
`kfdata groups merge`.

The research on the sources is in
[research/community-and-local-groups.md](research/community-and-local-groups.md).
No source allows a script now. Do not build a fetcher before a source owner
says yes.

## Registration dates

The design is ADR 0017. The work is in the tracker (the project
`keyforge/data`). Most of it is not built yet.

Check the crawl on den each month:

1. Read the last lines of the den journal:
   `ssh den journalctl --user -u keyforge-data -n 200`. Look for a long
   throttle and for a slice that does not end.
2. Run `kfdata status` for the state of each crawl.
3. Read `progress.csv` in the private data bucket, when the dates job
   writes it. Compare the decks with a feed place, and the sum of the
   bounds, with the rows of the month before.
4. Write the numbers as a note on the check item in the tracker. Add a
   new item if the progress stops.

### The gate slice

The gate of ADR 0017 compares one Call of the Archons name slice with the
Decks of KeyForge order. den reads the slices `341/agge` (1,938 decks, a
first look) and `341/arch` (18,449 decks, the gate) before the feed backfill:
`crawl-decks -slices 341/agge,341/arch`. The crawl `slices` keeps them.

1. Wait until the den journal has `msg="slices done"`.
2. Run `mage raw:pull`.
3. Run `go run ./cmd/kfdata dok check -slice 341/arch`. The line `undated`
   is the result for the decks that the gate is about.
4. Write the result in ADR 0017 and in the tracker.
5. Remove `-slices` from the den quadlet.

The gate passed on 2026-12-31. ADR 0017 has the result. Use the same steps to
compare another slice.
