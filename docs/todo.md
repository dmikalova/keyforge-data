# Todo

The open work for keyforge-data. The vocabulary is in
[../CONTEXT.md](../CONTEXT.md). Phases 0 to 5 and 8 of the first plan are done,
and git history has them. The keyfordle and vex moves are in the todo files of
those repositories.

## Cards

- When the crawl has a set with Redemption cards, give a card a second
  house. A card that Master Vault prints in its own house and in Redemption
  has two houses, for example Shadows and Redemption. Redemption is always
  the second house when the card has another house. Then replace the
  "Appears in house Redemption in Tokens of Change" notes with the second
  house. Do not do this before the crawl has the Redemption cards.
- Check the anomaly rarity icon (`rarity/anomaly.svg`) against a printed
  anomaly.

## Decks and data.keyforge.cards (ADR 0006, ADR 0007)

- Make data.keyforge.cards the master crawler. All Master Vault calls go
  through its one paced client. The Mac does not crawl. Move the scheduled
  crawl and the dataset publish to it, so they do not depend on this Mac.
- Started 2026-11-30: the full deck crawl (`kfdata crawl-decks`) runs on den
  in the `keyforge-data` quadlet (den repo, docs/keyforge-data.md). It is on
  den, not Cloud Run, because a Cloud Run instance that runs all the time
  costs about $50 a month. After the full crawl, data.keyforge.cards reads
  the new decks. Update ADR 0003 and ADR 0006 for this. The den cleanup
  items are in the den backlog in Notion.
  - The feed had 3,623,320 decks on 2026-11-30.
  - Check the house slices of each split set: the sum of their counts must
    be the set count. A house that no stored deck had gets no slice.
- Send `docs/master-vault-errors.md` to Ghost Galaxy. Write it again with
  `kfdata mv-report` (it reads the deck index from the bucket).
- Deck catalog (ADR 0009). Do the steps in this order:
  1. Memory at 3.6M decks. The index heap is 1,096 MiB after the load
     (ADR 0009). The next cuts, if the service needs them: skip the
     folded copy of the ASCII deck names (about 70 MB, 64% of the names
     are ASCII), and keep one slot bitmap per card (about 2,700) in place
     of one per Master Vault card object (about 53,000). The build has a
     live heap of about 7.3 GB on den.
  2. `den-db-dump` adds a `pg_dump` of Supabase.
  3. Move the card fields of keyforge-gallery to `cardquery`, so the two
     sites share them.
  4. A deck field for the print languages and the deck flavor text.
  5. Start the user data on Supabase Postgres (the `mklv` database). Move
     it to Cloud SQL later, together with the other schemas (ADR 0009,
     amendment of 2026-12-03).
  6. Go login with Google, Discord and email (SES) at login.keyforge.cards.
     User decks come after it.
- Document the endpoints with the standard that all repos use. Add an MCP
  server so that AI clients can search cards (ADR 0007).
- Discord card bot: a `/card` slash command and `[[Card Name]]` in messages
  (ADR 0007).
- The full Master Vault crawl stays on den. The hourly index build stays on
  den for now (the `keyforge-data-index` quadlet). Later, make it a daily
  build in a GitHub Actions workflow (ADR 0009). The `deck_delta` rows keep
  the sites current between two builds. Before the move:
  - Cut the build memory. On 2026-12-04 the build on den had a peak of
    12.8 GB with `GOMEMLIMIT=12GiB`. A local build of 43k decks had a live
    heap of about 2.2 KB for each deck in the builder, so 3.6M decks hold
    about 8 GB. The runner has 16 GB.
  - Step 1: keep a compact deck in the builder: card ordinals (`uint16`),
    house and set numbers, the times, and the bonus icons as small numbers,
    not strings. Estimate: about 250 bytes a deck, a peak of about 3 GB.
  - Step 2, only if needed: build in two passes. Pass 1 reads the records
    and keeps the newest fetch and the first fetch of each deck (about
    100 bytes a deck), and sorts the decks. Pass 2 reads the records again
    and writes each kept fetch to its deck slot. Estimate: a peak of about
    2 GB, and the raw store is read two times.
  - Keep the raw store in an Actions cache, so a build does not download
    all of `raw/mv` each day.

## Languages

Started 2026-12-02: `crawl-decks` fetches the cover decks in the 11 other
languages into the crawl `locales` (crawl.Scheduler). It does one language
at a time, before the feed backfill. The order is de, fr, es, it, pl,
zhhans, zhhant, ru, pt, th, vi.

Done 2026-12-04 (`distill.Localize`, `mage dataset:localize`):

- The rule is for each card object: an object is a translation if its
  `front_image` is in the folder of the language (`card_front/de/..._de.png`).
  A fallback has the English image (`card_front/en/...`). Then each field
  (title, traits, text, flavor) counts only if it differs from the English
  object. Master Vault has the German titles and images of Dark Tidings,
  but the English text.
- The German data of 2026-12-04 has no exception: 15,317 objects, 8,524
  translations. No fallback has a title or text that differs from English.
  `kfdata localize` prints these counts for each run (`distill.CheckRule`).
- Each language has its own file, `data/cards/<version>.<locale>.json`
  (`card.Localized`), keyed by card ID and printing key. `data/locales.json`
  lists the current file of each language, with the share of cards that
  have a translation. The English dataset keeps its size.
- The images of each language are at
  `images/cards/<locale>/<set>/<number>.webp`, from `front_image`. The fill
  downloads from the image host, not the API, so it does not use the pacer.
- Master Vault has 12 languages. A language that Master Vault does not have
  cannot come from the crawl.

Scheduled 2026-12-05: den runs `kfdata publish-locales -every 1h` in the
`keyforge-data-locales` quadlet. It reads the raw store of the crawler,
so a new language is public within an hour of its crawl. It publishes only
the files that changed. It encodes the images in Go (`gen2brain/webp`,
quality 80), because the den image has no `cwebp`. The `keyforge-data-den`
service account writes to the public bucket for it.

To run it by hand: `mage raw:pullLocales` and then `mage dataset:localize`,
which runs `kfdata publish-locales` one time. `mage dataset:publish` runs
it too.

The sites read the language files. `card.Localized` has `Title` and
`Printing`, with the English value for each field without a translation, and
`card.LocaleTag` gives the BCP 47 tag ("zhhans" is "zh-Hans"). The plan of
the sites is in keyforge-gallery `docs/todo.md`, section "Languages". The
gallery shows the cards in each language since 2026-12-05.

## When the crawl adds a set

- Run `mage artists:scan`, then review the artists with the user
  (`mage artists:review`).
- Run `mage threads:rules` again. It imports the rules that link cards and
  the notes about one card (docs/sources.md).
- Run `kfdata check-art` after the image fill. Fix a blank art box with
  `kfdata fix-art` and the art of another printing. Add the collector number
  to `blankArt` in the set file, so `kfdata mv-report` keeps the error.

## Community cards and local groups

The research is in
[research/community-and-local-groups.md](research/community-and-local-groups.md).
No source allows a script now. Do not build a fetcher before a source owner
says yes.

- Ask the Archon Arcana team for bot access to the `Community` and
  `Local_Groups_and_Shops` pages, and for the content license.
- Ask Bad Penny Press for permission to show the Community card images in
  the gallery, and for the QR code targets.
- Ask Playstile for a feed of the KeyForge venues. Until then, link to the
  venues page.
- After a yes: build `kfdata community`, the weekly workflow, and the
  `kfdata-publish` service account of the infrastructure plan.
- Local groups (learn.keyforge.cards/local): the curated file is
  `sources/groups/groups.json`. It has 133 groups from the Archon Arcana
  page that the user saved on 2026-12-04, and the local groups and stores
  of the Community card QR codes (`sources/groups/community-cards.json`).
  Run `kfdata groups import -in <saved page>` or `kfdata groups merge`,
  check the diff, then run `mage groups:publish`. Add the reviewed group
  submissions from the Discord feedback channel with `groups merge`.

## Later

- Set release dates: check the dates in `sets.All` that the sources do not
  agree on. These are AoA, DT, WoE, VM25, AS, ToC, PV, and CC. MoMu has only a
  month. MCW has the start of the store event, and UC22 and the Vault Masters
  sets have event dates. The anomaly expansion has no date.
- "Seen in N decks" on the card view, and the cards that a card is often
  with. This needs the deck crawl.
- A full breakdown of each card and its mechanics. This needs vex first.
- Localization of the page text: see keyforge-gallery `docs/todo.md`,
  section "Languages".
- Print proxies of the results. This is only an idea. It is not planned.
