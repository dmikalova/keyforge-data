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
- Deck catalog (ADR 0009). Do the steps in this order:
  1. Push the local crawls (`sets-20261126`, `rescan-20261126`,
     `anomalies-20261126`, about 46k decks) to GCS with `rawpush`.
  2. Write the index package and `kfdata build-index`: slot-level roaring
     bitmaps, stride 40, one copy of each deck ID (the newest fetch wins).
     Add benchmarks with the four ADR 0009 queries, on the stored decks.
  3. On den: an hourly systemd timer for `kfdata build-index`, the crawler
     writes to `deck_delta` and reads the `deck_refresh` queue (in Supabase), and `den-db-dump` adds a
     `pg_dump` of Supabase.
  4. The `keyforge-decks` repository (Go, templ, Datastar), with
     its stack in `infrastructure/gcp/apps/`.
  5. Card subqueries with the attributes per slot, and the full deck field
     list of ADR 0009.
  6. Move all schemas from Supabase to Cloud SQL, before v1.
  7. v1: Go OIDC auth (Google, Discord) and user decks.
- Document the endpoints with the standard that all repos use. Add an MCP
  server so that AI clients can search cards (ADR 0007).
- Discord card bot: a `/card` slash command and `[[Card Name]]` in messages
  (ADR 0007).

## When the crawl adds a set

- Run `mage artists:scan`, then review the artists with the user
  (`mage artists:review`).
- Run `mage threads:rules` again. It imports the rules that link cards and
  the notes about one card (docs/sources.md).
- Run `kfdata check-art` after the image fill. Fix a blank art box with
  `kfdata fix-art` and the art of another printing.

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
  This needs `byID(cover)` crawls for the eleven other locales. The raw store
  has only English now.
- Images for the other locales.
- Print proxies of the results. This is only an idea. It is not planned.
