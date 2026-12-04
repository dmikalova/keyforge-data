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

## Languages

Started 2026-12-02: `crawl-decks` fetches the cover decks in the 11 other
languages into the crawl `locales` (crawl.Scheduler). It does one language
at a time, before the feed backfill.

- Find the rule that tells a real translation from a fallback. Do this with
  the first German decks, before the distillation. Master Vault can give a
  card in English when the card has no print in the language. A set can have
  a language for only some of its cards, for example its reprints. So decide
  for each card object, not for each set. Compare these signals:
  - the locale in the `front_image` path (`card_front/de/..._de.png`);
  - `card_title` against `card_title_en`;
  - the card text against the English card text.

  A title alone is not enough: some titles are the same in all languages.
- Distill `Printing.Localizations` from `store.Linked("cards", <locale>)`.
  Add only the translations that pass the rule.
- Publish one file for each language (`cards.<locale>.json`), so the English
  dataset keeps its size.
- Fill the images of each language from `front_image` to
  `images/cards/<locale>/<set>/<number>.webp`. The image host is not the
  Master Vault API, so this does not use the pacer.
- Master Vault has 12 languages. A language that Master Vault does not have
  cannot come from the crawl.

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

## Later

- Set release dates: check the dates in `sets.All` that the sources do not
  agree on. These are AoA, DT, WoE, VM25, AS, ToC, PV, and CC. MoMu has only a
  month. MCW has the start of the store event, and UC22 and the Vault Masters
  sets have event dates. The anomaly expansion has no date.
- "Seen in N decks" on the card view, and the cards that a card is often
  with. This needs the deck crawl.
- A full breakdown of each card and its mechanics. This needs vex first.
- Localization: translate the whole search page, with a language button
  ("en") next to the download button. Use the official translated terms.
  This needs the Languages section first.
- Print proxies of the results. This is only an idea. It is not planned.
