# Raw store and pure distillation

## Context

Master Vault changes how it encodes some cards from set to set: gigantic
halves, houseless creatures, evil twins, and token creatures. vex wrote its
rules before it looked at the data, and it lost data:

- It kept one card per number and title, so it dropped gigantic art halves.
- It read power and armor only for creatures and gigantic bases.

vex also kept only the transformed output, so each rule fix needed a new crawl
of one to four hours.

A full crawl of all decks (about 3.6M) is a later goal. The storage format must
work for that size.

## Decision

Split the pipeline into a crawl and a distillation.

The crawl writes the raw store in the private bucket
`gs://mklv-keyforge-cards`:

- Decks: `raw/mv/decks/<crawl-id>/<seq>.jsonl.zst`. Each line is one deck
  response without `_linked`. A shard holds about 10,000 decks.
- Card objects: stored one time each, keyed by ID, locale, and content hash. A
  changed card object gets a new hash, so the history stays. The hash does
  not count the `sort_override` of a prophecy, which is different in each
  deck (amendment of 2026-12-10 in ADR 0009).
- Each crawl has a `manifest.json` with its shards, counts, time range, and the
  last page. A stopped crawl continues from the manifest.

The crawler has these modes:

- `feed(set)`: page the deck feed for one set. Keep a deck only if it adds a
  card object that the crawl has not seen.
- `byID(list)`: fetch a list of decks, one time per locale.
- `feed(all)`: the full crawl. It is not run yet (see ADR 0003).

After a `feed(set)` crawl, a greedy set cover finds the cover decks. Commit the
list to `sources/mv/cover/<set>.json`. A refresh fetches only the cover decks.

Distillation is a pure function from the raw store to the dataset. It does not
fetch. Write the rules for special cards after a look at the real raw data of
each set. Distillation writes unknown cases to the anomaly report and does not
fail.

Use one paced HTTP client for all Master Vault requests. It slows down after
each 429 response. Its base URL is a setting.

## Consequences

- A rule fix runs again in seconds, with no new crawl.
- Measured sizes: one deck is about 1.9 KB of JSON and about 500 B with zstd.
  4M decks are about 1–2 GB with zstd. About 87% of a page with `links=cards`
  is card objects, and the card store removes this repetition.
- A shard is the smallest unit to read. To get one deck, read its shard.

## Amendment (2026-12-31): one copy of each deck object

The raw store has most decks two times or more: a record of the deck
dump, the records of our fetches, and the records of data.keyforge.cards
in a second prefix with one crawl for each run. The user decided to
clean the store. It must still let us make all derived data again from
the Master Vault responses.

**The store keeps each different deck object one time, as received. A
compaction on den removes the repeats.**

- A deck object that is the same, byte for byte, as a stored object of
  the deck is a repeat. The compaction removes it. Its fetch time and
  its feed place go to the places log.
- A deck object that differs stays, so the history of a deck stays.
- The places log of a crawl has each feed place of each fetch: the deck,
  the fetch time and the place. It replaces `feed-order.jsonl` and the
  order rows. The order data does not depend on the deck records.
- The accolades and the prophecy order of an older record go to the
  newest record of the deck, if the newest fetch did not give them.
- A record of the deck dump goes when the deck has a Master Vault
  record. The dump crawl goes when den has a record of every deck
  (ADR 0017).
- den copies the records of data.keyforge.cards into its raw store each
  day, and then deletes them from `raw/mv-live`.
- This changes the rule "keep raw data raw" in AGENTS.md: the deck
  object stays as received, and the compaction can change the other
  fields of a record.

## Amendment (2027-01-01): how the compaction works (T-109)

`kfdata compact` and `kfdata tidy` (package `raw`, `Store.Compact`) do the
amendment of 2026-12-31:

- **A repeat is a record with the same deck object, byte for byte, as the
  record of the same deck and language before it** (in the time order of the
  fetch). The newest record of such a run stays, so the newest fetch of a deck
  stays as it is, and a deck object that comes back after another one (A, B,
  A) stays. This keeps the deck that `build-index` shows the same. The
  accolades and the prophecy order of a removed record go to the record that
  stays, if it has none.
- **The places log** is `crawls/<id>/places.jsonl`: one row for each removed
  record, `{deck, fetched, feed, removed: true}`, and the rows that the
  compaction folds in from `feed-order.jsonl` and `order/*.jsonl`. Read it with
  `raw.ReadPlaces`. A row with `removed` keeps the fetch time of a deck for
  the first fetch (`deckindex.Builder.SeeFetch`, `dates.Loader`). A feed place
  has a page of 1 or more. The set crawls have an empty `ordering`, so the
  page tells.
- **A dump record goes** when the deck has a record that is not from a dump.
- **The compaction rewrites only a settled crawl**: a crawl that is done, or
  that has had no change for 72 hours. The crawler keeps the manifest and the
  open shard of its crawl, so no other crawl is safe to rewrite. A removed
  record goes only if the record that stays is in a settled crawl, or does
  not need the data of the removed one.
- The places log is written before the shards. A reader that reads the
  records before the places never loses a fetch time or a place.
- `kfdata fold-live` copies the settled crawls of `raw/mv-live` into the raw
  store, checks the size and the CRC32C of each file, and only then deletes
  the objects of the crawl from the bucket. A crawl that changed in the last
  72 hours stays, because data.keyforge.cards pulls the crawls of the last day
  before its snapshot.
- `rawpush` deletes `feed-order.jsonl` and the order files of a crawl from the
  bucket when the local store has folded them.
