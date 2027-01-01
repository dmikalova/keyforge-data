# 0009: The deck catalog is an in-memory roaring index

Status: accepted (2026-11-30), amended (2026-12-03). This ADR replaces the
deck storage part of ADR 0003 and the "AST-to-SQL compiler" part of ADR
0004.

## Context

decks.keyforge.cards needs search and statistics over all decks. The feed
had 3,623,320 decks on 2026-11-30. Each deck has 36 cards.

ADR 0003 put the decks in Postgres (Supabase) as a small-integer array per
deck. That design has these problems:

- The Supabase free tier has a 500 MB limit. Supabase Pro costs $25 a month,
  and point-in-time recovery (PITR) adds about $100 a month.
- A normalized table of deck cards has about 130M rows, or 8 to 12 GB with
  indexes.
- The important queries are not simple. Some examples:
  - "Decks in set S that have card X with enhancements E, and that also
    have card Y as a maverick in house H."
  - "Decks with 3 or more creatures with power 5 or more."
  - "For card X: the decks in each set, the average copies, and the cards
    that the decks often have with it."
  These queries are slow on a shared-core Postgres instance.
- The deck catalog is derived data. The raw store is the source of truth
  (ADR 0002). Backups and PITR of the catalog give no value.

The budget is a hobby budget: $10 to $20 a month. The traffic is low. The
user wants fast queries and correct, durable data.

## Decision

### Workload split

- **The deck catalog** is an in-memory index in the Go service. It is not in
  a database. It is derived from the raw store, and a build can make it
  again at any time.
- **App data** (users, owned decks, notes, `deck_delta`, `stats_cache`, and
  the tables of the other apps) is in Postgres. Each app has its own schema.

### Index model

- The index uses roaring bitmaps at the slot level.
- A **slot** is one card copy in one deck. The slot ID is
  `deck_idx * 40 + i`. Each deck owns a block of 40 slots. A deck uses 36
  slots. The other slots are free for tokens, gigantic halves, or later
  extras. The deck of a slot is `slot / 40`, so the index needs no lookup
  table. 3.6M decks use about 144M slots, which fit in `uint32`.
- The index has slot bitmaps for each of these values: card, house,
  maverick, anomaly, legacy, and each enhancement type and count.
- The build sorts the slots of each deck by house. Then the house bitmaps
  are run containers and use almost no memory.
- A card attribute (power, type, trait) is a property of the card ID. A
  predicate on a card attribute is the OR of the bitmaps of the matching
  cards. The index caches each such OR.
- Deck columns are flat slices: deck ID, name, set, and houses.
- A predicate on one card copy ("card X with enhancement E") is an AND of
  slot bitmaps. This keeps the "same copy" meaning. The index then maps the
  slots to decks.
- Counts per deck ("3 or more creatures") walk the matching slots and count
  per deck.
- Statistics come from bitmap cardinalities (for example
  `|result AND set_s|`) and from slot walks for co-occurrence.
- Keep the heap free of pointers (roaring containers and flat slices). Set
  `GOMEMLIMIT`.

### Query language

- decks.keyforge.cards uses the gallery query syntax from
  `keyforge-data/query`. The cards and the decks have one grammar. The deck
  grammar is a superset of the card grammar.
- The deck fields register in the field registry. They evaluate against the
  bitmaps, not against SQL.
- A card subquery takes a full card query in parentheses:
  - `card(<card query>)` matches a deck with 1 or more matching copies.
  - `card(<card query>)>=n` compares the number of matching copies.
  - `-card(<card query>)` matches a deck without a matching copy.
  - A quoted name is a card name: `card("library access")`.
- In a card subquery, the card fields of the gallery apply to the card.
  These fields apply to one copy in one deck:
  - `is:maverick`, `is:enhanced`, `is:legacy`, `is:anomaly`, `is:token`.
  - `deckhouse:<house>`: the house that the copy is in.
  - `bonus:<icon>>=n`: the bonus icons of the copy. The key `house` matches
    a house icon of any house: `card("whirlpool" bonus:house)`.
  - `amber>=n`: the printed and the bonus Æmber of the copy together.
    `card(amber>=2)` matches 1 printed and 1 bonus Æmber. `bonus:` keeps
    only the bonus icons, so it still finds the enhanced copies. ADR 0015
    has the old names of this field.
  A subquery evaluates to one slot bitmap, so all of its terms apply to the
  same copy.
- The deck fields:
  - `set:`, `house:`, `name:` (the deck name), `accolade:`.
  - `is:maverick`, `is:legacy`, `is:anomaly`, `is:enhanced`,
    `is:accoladed`: the deck has 1 or more such copies.
  - `has:<flag>` for each card flag of a copy: `has:anomaly` is
    `card(is:anomaly)`, and `has:gigantic` is `card(is:gigantic)`.
  - Counts by key: `type:<type>` (`type:creature>=12`) and
    `rarity:<rarity>`.
  - Counts: `mavericks`, `legacies`, `anomalies`, `enhanced`, and
    `accolades`.
  - Totals: `amber` (printed and bonus aember), `power`, `armor`, `icons` (all bonus
    icons), and `bonus:<icon>` (every bonus icon kind).
  - Card counts: `keyword:<keyword>` and `trait:<trait>` count the cards
    of the 36 with the keyword or trait. A card counts once, also with a
    keyword value (`assault 3`). `sort:keyword:<keyword>` ranks by it.
- The user terms: `is:mine`, `tag:<tag>` and `note:<text>`. They match by
  the data of the person who searches: the decks that the person marked as
  theirs, the decks with their tag, and the decks with the text in their
  note. The index does not hold this data. The site gives the deck IDs of
  each user term to `SearchFor`, and the index makes a bitmap of them. A
  query with a user term never puts a result in the shared caches.
  `Search` matches no deck for a user term. The `user:<name>` term is a
  user term too: the site gives the decks that the named person marked as
  theirs, if that person shares their decks.
- The counts and the printed totals are flat `uint8` columns per deck. The
  build computes them. The bonus, keyword, and trait totals come from a
  walk of the slots.
- A pod is the copies in one of the three houses of a deck.
  `pod(<card query>)>=n` matches a deck with a pod of n or more matching
  copies. `podbonus:<icon>>=n` matches a deck with n or more bonus icons of
  a kind in one pod. A card has at most one house icon, so a house icon
  count is also a copy count. Other icons, such as damage, can be more than
  one on a copy, so `podbonus:` counts icons and `pod(bonus:...)` counts
  copies.
- The sorts: `name`, `set`, `seen` (the first fetch), `random` (with
  `seed:`), each count or total, each count by type and rarity
  (`sort:type:creature`), each bonus icon total (`sort:bonus:damage`), and
  the bonus icon total of the best pod (`sort:podbonus:geistoid`).
- `shards_bonus` is an unused Master Vault feature. The index ignores it.
- Chains, power level, wins, and losses are not in the index. The game no
  longer uses them. They stay in the raw store.

### Deck ratings (later)

- Deck ratings will give each deck and each pod a score for each of about
  100 to 200 mechanics, for example "archive 5.4". Each score is the sum of
  the scores of the cards.
- Do not store these scores as dense columns per deck. 4M decks × 200
  mechanics × 4 (the deck and 3 pods) × 2 bytes is about 6.4 GB.
- Store the scores per card (about 3,000 cards × 200 mechanics). Compute
  the deck and pod sums from a walk of the slots, and cache them per query
  and snapshot. Add a `uint8` column only for a mechanic that people sort
  by often (about 4 MB each).

### Snapshot and build

- `kfdata build-index` builds the index from all crawls in the raw store.
  It keeps one copy of each deck ID, and the newest fetch wins. Data cleanup
  happens in this build.
- The build writes one index file: the roaring bitmaps in the portable
  format, plus the flat columns, compressed with zstd. The header has the
  snapshot version and the last `deck_delta` sequence number that the build
  folded in.
- The build writes the index file to the private GCS bucket
  `mklv-keyforge-data`, under `decks/index/`. The decks are private data,
  and the bucket does not publish them.
  - Soft delete is off.
  - Object versioning is off.
  - The build deletes the old snapshots and keeps the newest 2. A lifecycle
    rule by age can delete the current snapshot, so the bucket has none.
  - The build changes `manifest.json` only after the upload is complete.
  - The build uploads only if the content changed.
- The build runs every hour on den (every 24 hours since 2026-12-31, see the amendment of that date), from a systemd timer. Later it becomes
  a daily build in a GitHub Actions workflow (amended 2026-12-04). The
  `deck_delta` rows keep the sites current between two builds. The full
  Master Vault crawl stays on den.
- There is no Parquet file. The raw store is the source of truth.

### Deck dump (2026-12-01)

- A friend's crawler dump (a SQLite file, crawled 2026-10-11 to
  2026-11-18) has 3,623,466 decks, about all of Master Vault. We compared
  it with the 57,781 decks of our crawl. Every deck was in it. The name,
  expansion, houses, card multiset, bonus icons, and counters were the
  same in all decks. The card order differs in 39% of decks. Master Vault
  does not keep one order, and nothing reads it.
- The dump did not keep `set_era_cards`, the accolades, the print
  languages, or a fetch time per deck.
- `kfdata import-dump` writes the dump as the crawl `dump-20261118`, mode
  `dump`. Each record has the source `dump` and a deck object in the
  Master Vault form with the fields that the dump kept. Its fetch time is
  the newest cursor time of its slice (expansion and houses). The import
  adds the card objects that the raw store does not have.
- The crawler does not read the dump crawl. It plans and tails from its own
  fetches.
- The build prefers our fetches. A fetch replaces a dump record at any
  fetch time, and a dump record never replaces a fetch. The dump record
  can still set the first-seen time.
- The build infers the legacy cards of a dump record: a card object from
  another expansion than the deck, without a printing of the card in the
  deck's set, and not a token creature, a reference card, or an anomaly.
  On our 57,781 decks, 57,728 matched `set_era_cards`, 53 had an extra
  legacy copy, and none missed one.
- Measured on 3.62M decks: the snapshot is 558 MB. The build takes about
  2.5 minutes, with a live heap of about 7.3 GB. The site heap is 1.26 GiB
  after the load. The searches take 3 to 300 ms.
- Snapshot format 3 (2026-12-02) is a stream of chunks in place of one gob
  value. The gob decoder buffered the whole value, so the load of format 2
  peaked at about 3 GB. The load of format 3 has a live heap of at most
  1.34 GB, so the service can go back to 2Gi with a GOMEMLIMIT of about
  1600MiB. Load still reads formats 1 and 2.
- Memory cuts (2026-12-03), with the same snapshot format:
  - The deck ID lookup is a list of deck indexes in the order of the IDs
    (14 MB), in place of a Go map (about 110 MB).
  - A stat column keeps one byte per deck until a value is over 255. No
    stat column of the 3.62M decks is over 255 (69 MB in place of
    138 MB).
  - The query cache and the sort cache have a byte limit (96 MB and
    64 MB, then 64 MB and 48 MB since 2026-12-09) as well as an entry
    limit. Before, 24 broad queries added about 260 MB.
  - The live heap is 1,096 MiB after the load and 1,254 MiB after 24
    broad queries, in place of 1,278 and 1,534 MiB. With a GOMEMLIMIT
    of 1700MiB, the peak RSS is 1.44 GB in place of 1.94 GB.
- Name ranks (2026-12-09), at the end of the format 3 stream:
  - `sort:name` sorted all 3.62M folded names on each new query. On the
    site (1 vCPU), that took about 8 s.
  - The build gives each deck the rank of its folded name. Decks with the
    same folded name have the same rank. The snapshot keeps the ranks
    (`uint32`, one per deck).
  - At the load, a counting sort makes the decks in rank order. A tie
    goes to the newer deck, as before. A broad result walks this order
    until the page is full. A narrow result sorts its decks by rank.
  - A deck that `deck_delta` adds or renames has no correct rank. The
    search sorts these decks by name and merges them into the page.
  - A snapshot without the ranks still loads. Then `sort:name` sorts the
    names, as before. A reader from before the ranks stops after the
    bonus orders, so it reads a snapshot with the ranks.
  - Cost: the snapshot is about 14 MB larger, the heap is about 28 MiB
    larger, and the load time does not change.
- Snapshot format 4 (2026-12-09) keeps the built index:
  - The load of format 3 made these parts again: the folded names (about
    1.2 s of one CPU), the deck ID lookup, the house and set bitmaps, and
    the bitmap of all slots. Format 4 keeps them, with the name ranks.
  - The file is the magic `KFDI4`, a gob meta frame, and then sections.
    The meta has the small parts and the list of the sections. Each
    section is one zstd frame with a part of one column (about 8 MB raw),
    and its compressed length comes before it. The flat columns are
    little endian. The bitmaps are in the roaring portable format.
  - The load reads the sections in order and gives them to workers
    (`GOMAXPROCS`, at least 2). Each worker decompresses a section and
    decodes it into its own range of the column, while the reader reads
    the next sections.
  - `deckstore` downloads a snapshot in parts of 16 MiB, with 4 parts in
    flight. One GCS stream gives less than the bandwidth of the instance.
  - `LoadIDs` reads the meta and the deck ID sections, and stops.
  - Load still reads formats 1 to 3. Write writes only format 4. Deploy
    the readers (the decks site and data.keyforge.cards) before the build
    on den writes format 4.
  - Measured on the 3.63M decks, from a local file: the load takes 0.85 s
    in place of 4.2 s on one CPU, and 0.43 s on two CPUs. The snapshot is
    607 MB in place of 576 MB. The heap after the load is about the same
    (1,130 to 1,150 MiB).

- Memory cuts (2027-01-01), with the same snapshot format:
  - Snapshot format 9 put the decks in the order of their registration
    time. The sets then mix in each range of decks, and the slot bitmaps
    of the prints went from 1.05 million roaring containers to 4.89
    million. A container is two heap objects with pointers, about 80 bytes
    past its values. The heap after the load went from 1,312 MiB to
    1,535 MiB, and from 2.4 million objects to 9.5 million. With the two
    caches the live heap was over the GOMEMLIMIT of 1600MiB, and Cloud Run
    stopped the site at 2Gi several times a day.
  - The load kept the slot bitmaps of the prints in one byte slice, in
    the roaring portable format: 288 MiB in place of about 610 MiB. The
    chunk slots (below) replace that slice.
  - The load packs the three string columns of the deck names: the length
    of each value (1 byte) and the start of each 16th value, in place of
    a reference of 8 bytes. 12 MiB in place of 76 MiB. A value that Apply
    changes or adds goes in a small map and a tail.
  - The registration time is the start of its hour: the query language
    and the sites have no smaller unit (ADR 0017). The decks are in the
    order of that time, so the load keeps the first deck of each hour
    (`hourTable`): 0.3 MiB in place of 14 MiB. A registration filter tests
    each hour one time, not each deck.
  - The load packs a stat column without a value over 15 to two values in
    each byte. 9 of the 20 stat columns are such columns: 16 MiB less.
  - The column of the slot prints gets room for 65,536 new decks, as the
    deck columns have. It had room for 1,638, and a full column grows by a
    copy of 280 MiB.
  - Measured on 3,631,167 decks with one CPU: the heap after the load is
    1,128 MiB in place of 1,535 MiB, with 0.34 million objects in place of
    9.5 million. The load takes 3.0 s in place of 5.7 s. The peak RSS of a
    load and 20 queries with a GOMEMLIMIT of 1600MiB is 1.73 GB in place
    of 2.04 GB. Each query of the benchmark gives the same decks, and none
    is slower.
  - One key column for the name search (2027-01-01). The load kept the
    folded name of each deck (104 MiB) and the word key of each name with
    punctuation (73 MiB). It now keeps the word key of every deck in one
    column (100 MiB): the key of a name without punctuation is its folded
    name. The load writes the keys over the folded names, so it makes no
    new column. The snapshot format does not change.
    - A name search reads one column in its order: 51 ms in place of
      89 ms for `name:kjell` on one CPU.
    - An index with the name ranks does not keep the folded names. These
      paths fold a name again: the sort of the decks without a rank, a
      deck that Apply changes or adds, and the writer of a snapshot. A
      new twin deck compares the keys first, and folds only a name with
      the same key. The load pairs the twins before it drops the names.
    - An index without the name ranks (a build, or an old snapshot)
      keeps the folded names, because `sort:name` sorts by them.
    - Measured on 3,631,167 decks with one CPU: the heap after the load
      is 1,052 MiB in place of 1,128 MiB. The load time (3.0 s) and the
      peak RSS of the load (1.73 GB) do not change. Each query of the
      benchmark gives the same decks.
  - One structure for the slots (2027-01-01). The index had the same
    facts twice: the print of each slot (a column of 282 MiB) and the
    slots of each print (288 MiB). The chunk slots (`chunkSlots`) hold
    them one time, in 288 MiB. The snapshot format does not change: the
    load makes the chunk slots from the column, and drops the column.
    - A chunk is 65,536 slots, the range of one roaring container: 1,638
      decks. An entry is the slots of one print in one chunk, as the low
      16 bits of each slot. A chunk has its entries in the order of their
      prints. The 3.63M decks have 2,217 chunks and 4.89 million entries.
    - The slots of prints: a bit matrix says which chunks have a print. A
      join of prints (`slotJoin`) reads one chunk after the other and
      writes one container of the result for each chunk. The entries and
      the values of a chunk are together in the memory. A join of few
      prints finds their entries with a search, and a join of many prints
      reads every entry. The join makes no bitmap of a print.
    - The print of a slot: a reader decodes the chunk of the slot to one
      value for each slot (40 µs). The index keeps the last 8 decoded
      chunks. A pass over many decks decodes each chunk one time. A deck
      page decodes to a table of a pool and keeps nothing.
    - The pod of a slot needs no print. The copies of a deck are in the
      order of its houses, so a deck has a layout (`podLayout`): the slot
      after the last copy of each pod. The 3.63M decks have 7 layouts.
      The load keeps one byte for each deck.
    - A query on the Æmber of a copy needs the printed Æmber of the copies
      with bonus Æmber. The first such query makes their bitmaps (60 ms),
      and a later query reads only the decks that Apply changed. Snapshot
      format 10 replaces this rule (amendment of 2027-01-01).
    - Apply reads the slots of a known deck one time (`pin`). It changes
      the decoded chunk of a deck with other cards, and makes the entries
      of each changed chunk one time, after the last row.
    - Measured on 3,631,167 decks with one CPU:

      | Measure                              | Before    | After   |
      | ------------------------------------ | --------- | ------- |
      | Heap after the load                  | 1,052 MiB | 781 MiB |
      | Load                                 | 3.0 s     | 2.6 s   |
      | Peak RSS of the load (limit 1600MiB) | 1.73 GB   | 1.61 GB |
      | `pod(amber>=10)`                     | 1,352 ms  | 436 ms  |
      | `pod(power>=30)`                     | 1,599 ms  | 667 ms  |
      | `card(n:a)`                          | 445 ms    | 375 ms  |
      | `card(t:creature power>=3)`          | 254 ms    | 222 ms  |
      | `keyword:elusive>=5`                 | 53 ms     | 46 ms   |
      | `is:mverror`                         | 294 ms    | 273 ms  |
      | `card(house:logos t:action)`         | 55.5 ms   | 59.5 ms |
      | `card(n:troll)`                      | 14.4 ms   | 15.8 ms |
      | A deck page, each deck in its chunk  | 42 µs     | 90 µs   |
      | Apply, a new deck                    | 581 µs    | 580 µs  |
      | Apply, a known deck, the same cards  | 86 µs     | 115 µs  |
      | Apply, a known deck, other cards     | 537 µs    | 831 µs  |

      Each of the 41 queries of the benchmark gives the same decks. 21
      are in 5% of their time before, 16 are faster, and 2 are slower
      (`card(house:logos t:action)` and `card(n:troll)`). The first query
      on the Æmber of a copy is 60 ms slower one time for each process.

### Live updates

- Every writer puts compact deck rows in the `deck_delta` table. Each row
  has a `seq bigserial`. The writers are the den crawler now and
  data.keyforge.cards later. There is one writer at a time, so a lower
  `seq` cannot commit after a higher `seq`.
- Each instance keeps a cursor: the highest `seq` that it applied. On each
  warming ping and on `/admin/apply-delta`, the instance applies all rows
  with `seq > cursor`. A missed ping does not lose rows.
- Roaring bitmaps are mutable. A new deck gets a new `deck_idx`. An updated
  deck clears its 40 slots and sets them again.
- An instance reads a snapshot only at boot. Then it sets the cursor from
  the snapshot header and applies the newer rows. There is no reload while
  the instance runs. This keeps one copy of the index in memory.
- Two paths bring newer data to a running service without a second copy.
  The instance takes the card data of each new dataset into the index that
  it has (`Index.RefreshCards`): a fixed text or a new architect needs no
  snapshot. The deck counts that the build made from the cards, such as the
  rarity totals, wait for the next snapshot.
- The snapshot holds the Menagerie packets of the decks (amended 2026-12-31).
  The build finds them with the packet models of its dataset. An instance
  has the packets when it boots, and does not wait for the dataset. When a
  dataset has other packet models, the instance finds the packets again
  (`Index.SetPackets`).
- `build-index -roll <service>` sets the template annotation
  `mklv.tech/index-version` of the service after a new snapshot, at most
  once per `-roll-every` (24 hours). Cloud Run then rolls a new revision,
  and the old revision serves until the new one boots on the snapshot. The
  infrastructure module ignores the annotation.
- A `deck_delta` row has only the sequence number (amended 2026-12-28).
  The decks of one write are one segment object in
  `gs://mklv-keyforge-data/decks/delta`: the decks, their accolades and
  their new card objects, as JSON with zstd.
  - The writer uploads the segment, and then writes one row for each deck
    with the name of the segment and the place of the deck in it.
  - A reader takes the rows after its cursor from the database, and the
    segments from the bucket. Supabase bills the egress of the database, and
    the decks were about 75 MB of it each day. The rows are about 2 MB.
  - `KFDATA_DELTA_URL` names the prefix. A writer without it, or with the
    value `inline`, keeps the decks in the rows, as before. A reader reads
    both.
  - A row whose segment is gone moves the cursor and adds no deck. The next
    snapshot has the deck.
  - The build deletes a segment when it prunes its last row. It also deletes
    a segment that no row names after 24 hours: a failed write can leave one.
- The build prunes the `deck_delta` rows that a snapshot has and that are
  older than 3 hours. An instance boots from the newest snapshot, so it
  needs only the rows after it. The Supabase free tier has 500 MB, and
  the crawl adds about 66,000 decks a day.

### Refresh queue

- The decks site is only a display layer. It never calls Master Vault.
- The `deck_refresh` table is a queue of deck IDs. The site adds a row when
  a person asks for a deck that the index does not have, or presses the
  refresh button of a deck. The site then shows an hourglass until a newer
  `deck_delta` row for the deck arrives.
- The crawler reads the queue between pages, in this order:
  1. Missing decks (priority 0).
  2. Refreshes (priority 1).
  3. The crawl.
- The crawler fetches the deck, writes it to the raw store and to
  `deck_delta`, and marks the queue row done. A deck that Master Vault does
  not have is marked `missing`.
- A missing deck gets a backoff (2026-12-03). The row counts its misses. The
  site takes the deck again 7 days after the first miss, and each next miss
  doubles the wait, up to 180 days. A fetch of the deck sets the count back
  to zero. So a bad deck ID costs one Master Vault request, and a visit to
  its page shows "not found" and does not queue it again.
- The site accepts one refresh for each deck in 24 hours. The queue holds at
  most 1,000 open rows.
- A refresh brings the accolades of a deck up to date.

### data.keyforge.cards (2026-12-02)

- data.keyforge.cards is a Cloud Run service with request billing
  (`kfdata serve`, the same image). den runs only the deck backfill and the
  language backfill (`crawl-decks -tail 0 -queue=false`).
- `POST /run` drains the refresh queue. With `?tail=1` it then reads the
  newest feed pages until a page has no new deck. Cloud Scheduler calls
  `/run?tail=1` every 10 minutes, and the decks site calls `/run` after it
  adds a request. A Google ID token of a service account in
  `KFDATA_RUN_CALLERS` authorizes a call. The work runs inside the request,
  because Cloud Run gives the CPU only while a request is open.
- The known decks of the tail are the deck IDs of the current snapshot
  (`deckindex.LoadIDs`, about 60 MB, with the dump) and the `deck_delta`
  decks after it.
- A deck that a person asks for can be in the catalog before the tail reads
  its feed page. The tail then writes its feed place to `feed-order.jsonl` in
  the live crawl, so each new deck has a place and a fetch time.
- Each instance writes a crawl `live-<time>-<revision>` in a local store and
  pushes it after each run to `gs://mklv-keyforge-cards/raw/mv-live`, with
  the new linked objects and its own `pacer.json`. The service is a second
  Master Vault client from another IP, with its own learned pace.
- The index build on den pulls that prefix (`build-index -live`) after it
  reads the `deck_delta` cursor, and reads it with the raw store. Later,
  all crawl data moves to the bucket and den runs batch jobs only.

### Schema ownership

- keyforge-data owns all KeyForge data: the cards and the decks. It owns
  the `keyforge_data` schema, with `deck_delta` and `deck_refresh`.
- The `infrastructure` stack `gcp/apps/keyforge-data` makes the schema, its
  role, and the secret `keyforge-data-db`.
- data.keyforge.cards does not exist yet, and the CI schema apply is only
  for Cloud Run services. So the crawler applies the tables at start with
  `CREATE TABLE IF NOT EXISTS`.
- The decks site uses the same role for now. It reads `deck_delta` and
  adds rows to `deck_refresh`.

### Statistics cache

- The cache key is (normalized query, snapshot version). A new snapshot
  changes the key, so the cache needs no manual invalidation.
- Statistics use the snapshot only, not `deck_delta`. They can be one
  snapshot old. Deck pages show `deck_delta` at once.
- The cache is in memory (LRU) and in the `stats_cache` table. A sweep
  deletes the rows of old versions.

### Serving

- The service is the `keyforge-decks` repository: Go, templ, and
  Datastar. The index package is in `keyforge-data`, so the build and the
  service share it.
- Cloud Run: 1 vCPU, 2 GiB, request-based billing, and
  `max_instance_count = 2` (the module default). The `mklv` warming service
  keeps the service warm.
- Load the index before `ListenAndServe`. The default TCP startup probe
  then passes only when the index is ready. Cloud Run does not send traffic
  to an instance before that.
- Put a semaphore with `GOMAXPROCS` slots around the heavy queries. Give
  each query a timeout through its context.
- Write one structured `slog` line per query: the normalized query, the AST
  hash, the result count, the time of each phase, and the cache hit. A mage
  target reads these lines with `gcloud logging read` and adds them to the
  benchmark list.

### Benchmarks

The index must pass these queries on 1 vCPU and 2 GiB. There is no
synthetic index. The benchmarks run on the decks that the raw store has,
and the targets for 3.6M decks are estimates from those measurements:

1. Set S, card X with enhancements E, and card Y as a maverick in house H.
2. Decks with 3 or more creatures with power 5 or more in set S.
3. Card X: the decks in each set, the average copies, and the 20 cards that
   the decks have most often with it.
4. Houses A and B, without card Z, sorted, page 1.

The targets:

- The heap is 1.5 GiB or less.
- The snapshot loads in 3 seconds or less.
- The p95 time is 100 ms or less for bitmap queries.
- The p95 time is 500 ms or less for slot walks and co-occurrence.

### Database and durability

- Supabase Free keeps the app data for now. den `den-db-dump` adds a
  `pg_dump` of Supabase. Kopia sends it to Backblaze B2 every day and keeps
  14 days. The raw store is in kopia and in GCS.
- Supabase Free has no PITR. This is acceptable while all the data can be
  made again or is small.
- Move to Cloud SQL before v1 stores user data. See the amendment below:
  the user data starts on Supabase. The plan:
  - `db-f1-micro`, 7 days of PITR, 14 daily backups, deletion protection,
    no HA.
  - Move each schema with `pg_dump` and restore, then cut over.
  - Delete the Supabase project after one week of good backups.
  - den reaches Cloud SQL through `cloud-sql-proxy`. The service account has
    only `roles/cloudsql.client`. The dump uses a read-only `backup` role.
- Auth moves from Supabase Auth to Go OIDC (Google and Discord) in v1. The
  Supabase Auth users are dropped. The `login` service can stay broken
  until v1. See the amendment below: the Go login comes before v1.

## Fallbacks

If the index does not meet the benchmarks, use these in order:

1. **Parquet and DuckDB.** The build writes Parquet files (deck cards sorted
   by card ID) to GCS. The service embeds DuckDB (`duckdb-go`, cgo, a
   `distroless/cc` image) and compiles the query AST to parameterized SQL.
   The costs: cgo, a second meaning of the query syntax that can drift from
   the gallery evaluator, and a 5 to 15 second rebuild at startup if the
   service loads the files into tables.
2. **Cloud SQL with the full catalog.** One row per deck with a card ID
   array and a GIN index. Precompute the statistics. Use
   `db-custom-1-3840` or larger (about $50 a month) for the aggregates.

Options that this decision rejects:

- Supabase Pro with PITR: about $125 a month.
- Neon: it is outside GCP.
- MotherDuck: the free tier has 10 compute hours a month, and the next plan
  is $250 a month.

## Consequences

- Cost: about $0 a month now (Cloud Run free tier, GCS, B2). About $12 to
  $18 a month after Cloud SQL.
- The Cloud Run free tier belongs to the billing account. All services
  share about 50 vCPU-hours of request time each month. Warming costs about
  0.25% of the vCPU free tier for each app.
- A new deck field or card attribute needs Go code in the index, not only a
  registry entry.
- The index must fit in memory. If the deck count or the slot attributes
  grow past about 1.5 GiB of heap, use 4 GiB. That halves the free-tier
  hours.
- The local crawls (`sets-20261126`, `rescan-20261126`,
  `anomalies-20261126`, about 46k decks) go to GCS through `rawpush`. The
  crawler does not change. The build merges them.
- The full crawl on den writes to the raw store and to `deck_delta`, so new
  decks reach the site within one warming ping.

## Amendment (2026-12-03): accounts start on Supabase

The user decided to build the accounts before the move to Cloud SQL.

**The Go login service starts on Supabase Postgres, in the `login` schema
of the `mklv` database. It moves to Cloud SQL later, together with every
other schema.**

- The login service is Go at login.keyforge.cards (the `login` repo, its
  ADR 0001). It signs in with Google and Discord (OIDC and OAuth 2) and with
  email links through Amazon SES.
- It keeps its own users, identities and sessions. It does not use Supabase
  Auth and does not read `auth.users`. The old `domain_logins` table is
  gone.
- The first user data is small: accounts and sessions. Game progress stays
  in the browser for now. The daily `pg_dump` of den covers the `login`
  schema with the other schemas.
- Supabase Free still has no PITR. This is acceptable for accounts: a lost
  session needs only a new sign-in. Move to Cloud SQL, with the plan above,
  before the sites store user decks or synced game progress.
- User decks come after the login service.

| Option                            | Cost now   | Risk                                    |
| --------------------------------- | ---------- | --------------------------------------- |
| Login on Supabase now, move later | $0         | No PITR for the accounts until the move |
| Cloud SQL first, then login       | $12 to $18 | The login waits for the database move   |

## Amendment (2026-12-10): the prophecy order

The user decided that each Prophetic Visions deck shows its prophecies in
the Master Vault order, and that den fetches the order of all of them now.

**A single-deck fetch keeps the prophecy order in the record. The index
lists the prophecies of a deck in that order. A den backfill fetches each
Prophetic Visions deck without the order, before the other backfills.**

- Master Vault orders the 4 prophecies by the `sort_override` of each
  prophecy card object in a single-deck response
  (`/api/decks/v2/<id>/?links=cards`). The first two are the sides of one
  prophecy card. The last two are the sides of the other card. keyteki
  uses the same rule (`server/services/DeckService.js`).
- A feed page has one card object list for its 10 decks, so it cannot show
  the order of one deck. The dump has one row for each card object, so it
  cannot show the order either.
- `mv.ParseDeck` gives the card object IDs in the order
  (`mv.Deck.Prophecies`). The record keeps them (`raw.Record.Prophecies`),
  as it keeps the accolade names. `deckindex.Deck.Prophecies` takes them
  into the build and into the `deck_delta` rows.
- The build sorts the prophecies of a deck by the order. A deck without an
  order keeps the order of the card list, which is the number order.
- A later fetch without the order (a feed page) keeps the order of an
  earlier fetch with the same prophecies. This is true in the build and
  when an instance applies a `deck_delta` row.
- The raw store keeps one version of a prophecy card object for all decks:
  the content hash does not count the `sort_override`. Without this rule,
  each fetched deck adds up to 4 card object files, about 190,000 files for
  all the Prophetic Visions decks.
- The crawler runs the prophecy backfill (`crawl.Prophecies`) after the
  refresh queue and the tail, and before the language backfill and the feed
  backfill. The plan has the Prophetic Visions decks of the raw store, the
  dumps too, and of the copy of the records of data.keyforge.cards
  (`-live-dir`), without a record with the order. On 2026-12-09 this is
  47,108 decks.
- A plan with no deck left runs again after 24 hours. So a deck that a feed
  reads later, such as a new deck of the tail of data.keyforge.cards, gets
  its fetch within about a day. A refresh of the deck on the site also
  gets the order.

## Amendment (2026-12-10): the prophecy pairs and snapshot format 5

The user asked for a search of two prophecies on one physical card.

**Snapshot format 5 adds the deck bitmap `ProphecyPairs`: the decks whose
prophecy slots are in the Master Vault order. In a card subquery,
`pair:<name>` matches a prophecy copy whose other side matches the name.
Only the decks of `ProphecyPairs` can match.**

- A deck is in `ProphecyPairs` when its fetch has the prophecy order and
  the order has each prophecy copy of the deck. An index has no other way
  to tell the Master Vault order from the number order.
- The two sides of one card are the prophecy slots 1 and 2, or 3 and 4, of
  a deck. `card("forge ahead" pair:"stars aligned")` finds the decks with
  Forge Ahead With Confidence and Stars Aligned on one card. The value of
  `pair:` is a card name, as in `name:`.
- A `deck_delta` row with the order adds the deck to `ProphecyPairs`. A row
  without the order (a feed page) keeps the order of the slots. It keeps
  the deck in `ProphecyPairs` only if the deck was in it.
- The results grow while the den prophecy backfill runs. On 2026-12-10
  about 46,000 decks have no order yet.
- Format 5 has the same file as format 4, with one more column
  (`prophecypairs`) after the legacy bitmap. Load reads formats 1 to 5. A
  snapshot before format 5 loads with no pairs. Deploy the readers (the
  decks site and data.keyforge.cards) before the build on den writes
  format 5.

## Amendment (2026-12-30): a partial prophecy order does not count

**A prophecy order counts only if it has all 4 prophecies
(`mv.WholeOrder`).**

- The records of 53 decks have an order with only 1 to 3 prophecies. The
  current Master Vault responses of 3 of these decks have all 4 values.
- The plan of the prophecy backfill has the decks with a partial order. The
  backfill fetches such a deck again at most one time each 24 hours, until
  the order is whole.
- The record keeps a partial order as received. The index build and the
  `deck_delta` rows drop it, so it does not replace a whole order.
- A new record of a single-deck fetch also keeps the `sort_override` values
  (`raw.Record.ProphecySorts`). The values do not come from the card or the
  deck: each prophecy of each deck has its own number between 100,000 and
  999,999. An old record has only the order, and only a new fetch can add the
  values.

## Amendment (2026-12-31): the registration date and a daily build

ADR 0017 gives every deck a registration date. The user also decided
that the hourly jobs of den become daily jobs.

**The index has a registration date for each deck, from the daily
`deck-dates` file. `build-index` and `publish-locales` run one time each
day.**

- The snapshot has one registration column: the estimate. The sites do not
  show the bound, so the index does not have it. The build reads the
  estimate from the `deck-dates` file (`build-index -dates`, default
  `gs://mklv-keyforge-data/dates/deck-dates.tsv.zst`) and does not compute
  it. A deck that the file does not have uses its first fetch. With no file
  the build works as before, and logs it.
- This is snapshot format 9. The layout is the one of format 8: the `seen`
  column holds the estimate and not the first fetch, and the deck index is
  the order of that time, so the newest deck has the highest index. A reader
  of format 8 refuses format 9. Deploy the readers (the decks site and
  data.keyforge.cards) before the build on den writes format 9. A reader of
  format 9 loads format 8 too, and then the column is the first fetch.
- The query language: `sort:registered` (newest first, `sort:-registered`
  for the oldest first) is the default order. `sort:seen` is an alias, and
  the canonical form writes `registered`. The field `registered` is a date
  (`query.KindDate`), in UTC: `2019`, `2019-06`, `2019-06-15`, or
  `2019-06-15T08` (an hour). A value is a period. `registered>=2019-06` is
  from the start of June 2019, `registered>2019-06` is from July,
  `registered<=2019-06` is to the end of June, `registered:2019-06` (or
  `=`) is the month, and `registered:2019-05..2019-08` runs from the start
  of May to the end of August. `Summary.Registered` and `View.Registered`
  have the time.
- `sort:registered` is the default order, the newest deck first. `seen`
  is an alias of it. `registered>=2019-06` is a range filter.
- A deck of `deck_delta` uses its fetch time until the next dates file
  has it.
- The build runs each day. The `deck_delta` rows keep the sites current
  between two builds, so an instance applies the rows of one day or less
  at boot.
- The language publish runs each day: the language crawl is off.
- The copy of the raw store to the bucket stays hourly. It is the backup
  of the source of truth.
- The build reads only the raw store of den after den copies the records
  of data.keyforge.cards into it (amendment of 2026-12-31 in ADR 0002).

## Amendment (2027-01-01): snapshot format 10

The user asked why the first query of some types is slow, and why the
snapshot does not have the parts that such a query makes. The user also
approved three more memory cuts.

**The snapshot has each part that the load or the first query made from a
pass over all the decks. A delta keeps these parts current. The deck names
are numbers of words.**

- **The name words** (`nameWords`). The 3.63M names have 14.9M words, and only
  1.26M different words. The snapshot has the word key and the form of each
  word, and 3 bytes for each word of a name. A name comes back byte for
  byte.
  - The form is the text before and after the key, and the uppercase first
    letter. 87 forms make 75% of the words. The other words are complete in
    the snapshot.
  - The names and their keys use about 70 MiB in place of 212 MiB.
  - A name search finds the words that have the text, and then reads the
    numbers of the words of all the names. A phrase reads the names with its
    longest part. If these are more than 1/16 of the decks, one pass over the
    numbers finds the words in a row.
  - A name that Apply changes or adds is in a map until the next snapshot.
- **The slot loader** (`slotLoader`). The load makes the chunk slots from each
  section of the slot prints. It does not make the column of all the slot
  prints (282 MiB).
- **The copy sets** (`copySets`). The snapshot has the copies with printed and
  bonus Æmber, the copies outside the houses of their deck, and the copies of
  `is:mverror`. Apply reads only the decks that it changed. A new house, or a
  card whose facts change, makes the sets again.
- **The name order, the pod layouts and the twins** are in the snapshot too.
- **No bitmap of all the slots** (17 MiB). Only a query with NOT needs the
  slots with a copy, and the pod layouts give them in about 1 ms.
- **No second copy of the name order** (14 MiB). The rank of a deck was the
  inverse of the order. A result of 4,096 decks or less sorts by its names,
  and a larger result reads the order.

Measured on 3,631,167 decks with one CPU:

| Measure                              | Format 9 | Format 10 |
| ------------------------------------ | -------- | --------- |
| Snapshot file                        | 395 MB   | 292 MB    |
| Heap after the load                  | 781 MiB  | 602 MiB   |
| Load                                 | 2.7 s    | 1.6 s     |
| Peak RSS of the load (limit 1600MiB) | 1.62 GB  | 0.93 GB   |
| `is:mverror`                         | 278 ms   | 2.5 ms    |
| `card(amber>=2)`, the first query    | 91 ms    | 25 ms     |
| `name:kjell`                         | 50 ms    | 38 ms     |
| `name:the`                           | 110 ms   | 38 ms     |
| `name:"of the"`                      | 131 ms   | 109 ms    |
| `name="kjell"`                       | 12 ms    | 38 ms     |
| `name="the"`                         | 12 ms    | 99 ms     |
| Apply, a new deck                    | 611 µs   | 652 µs    |
| Apply, a known deck, the same cards  | 113 µs   | 118 µs    |
| Apply, a known deck, other cards     | 860 µs   | 884 µs    |

- The Apply times of format 9 are from the new code on a snapshot of format 9.
- Each of the 41 queries of the benchmark gives the same decks. The queries
  that are not in the table do not change.
- An exact name search (`name=`) is slower: the keys of the names were one
  column, and a comparison of the lengths skipped most of them. The time is
  now the time of each other name search.
- The new code loads a snapshot of format 9 in 3.4 s. It makes the new parts
  at the load.

These results are still made again after each delta, because a delta clears
the query cache:

- The sums of a pod (`pod(amber)`, `pod(power)`): 450 to 670 ms.
- The Æmber of a deck (`amber>=30`): about 20 ms.

A column for each pod sum costs about 11 MiB. Add one if the use of the site
shows that people need it.

The order of the rollout:

1. Deploy the readers (the decks site and data.keyforge.cards) with the code
   that reads format 10 and writes format 9 (`writeFormat`).
2. Set `writeFormat` to 10, and deploy the build on den.

1.293.1 is the first version that reads format 10. To go back, set
`writeFormat` to 9 and run a build: the readers load each format.
