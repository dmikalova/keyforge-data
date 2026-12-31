# Full deck crawl and deck database (deferred)

Status: deferred. This ADR records the design so that the work now does not
block it. ADR 0009 replaces the deck storage part: the decks are in an
in-memory roaring index, not in Postgres.

## Context

decks.keyforge.cards needs all decks. Measured facts about the Master Vault
deck feed (2026-11-25):

- The feed has about 3.62M decks. Call of the Archons has about 1.30M.
- The maximum `page_size` is 10.
- A query returns at most about 50,000 decks. Page 5000 returns 403. The `v2`
  endpoint has the same limit.
- Update 2026-12-03: the den crawl shows a lower limit. Every query stops
  after page 1000 (10,000 decks), also the feed with no filter. This was
  true from 2026-11-30 for Æmber Skies, Grim Reminders, the newest decks,
  and Worlds Collide house slices. Both orders of one slice reach 20,000
  decks. The crawler now splits a set with more than 20,000 decks into
  house slices. A house slice of Call of the Archons has about 37,000 decks
  on average, so the feed cannot reach all of them. It is not known if the
  limit is the same for every client IP address.
- `ordering=date` gives the oldest decks first. `ordering=-date` gives the
  newest first.
- Any set can get new decks at any time, but the rate is slow.

Decks of KeyForge calls the feed directly from its server, one page each
minute. It sends single deck imports through a separate proxy service, which
gives it a second IP address.

## Decision

- Use one paced crawler. Do not use a proxy or many IP addresses.
- Crawl from the oldest deck to the newest. Divide each query that is larger
  than two queries at the limit into slices: set, then set × house
  combination, until each slice is below the limit. Compare the stored count
  of each slice with the feed count.
- Keep the place of each deck in its feed query (`raw.Record.Feed`). The
  deck object has no date, so this is the only record of the order in which
  decks were added. For the records from before 2026-12-03, the command
  `kfdata feed-order` wrote the places that it could recover to the file
  `feed-order.jsonl` in each crawl directory: all of the `decks` crawl
  (from the crawl log), and the sets of the feed-sets crawls whose page
  count is exact. The command ran on den for all 3 crawls, and was removed
  on 2026-12-06.
- After the full crawl, read the newest decks every 10 minutes.
- When a user asks to import a deck, put the request in a priority queue on the
  same paced client. Send the result to the user when the fetch is complete.
  Do not use a second crawler.
- Store the decks in Postgres (Supabase) in a compact form: card indexes as a
  small-integer array, the houses, and the enhancements. The raw store stays
  the source of truth.

## Consequences

- The full crawl takes about four weeks. It runs one time.
- The deck query engine compiles the query AST to SQL. The card search
  evaluates the same AST in memory (see ADR 0004).
- The Supabase plan must grow to hold about 4M decks.

## Amendment (2026-12-06): order slices

### Context of the amendment

- A Call of the Archons house slice has about 37,000 decks. The two orders
  of a query read 20,000. Thus the middle of each large house slice has no
  feed place, and the decks that only the dump has have none.
- The deck registration date estimate needs the rank of each deck in its
  set (ADR 0017). The registration counts in `sources/registrations/`
  give the curve of each set.
- The Master Vault feed takes a `search` filter. It matches the text
  anywhere in the deck name.
- Deck names are random in a set. Thus the decks of a name filter are a
  random sample of the set over time. The place of a deck in a slice that
  the crawl read in full gives its rank in the set: about
  place / slice count × set count.

### Decision of the amendment

- After the `Decks` backfill, the crawler runs the order crawl
  (`crawl.OrderSlices`, crawl ID `order`, `crawl-decks -order`). It uses the
  same paced client. The refresh queue, the tail, and the language backfill
  still go first.
- The plan (`kfdata plan-order` prints it) reads every stored deck, the dump
  crawls included, and finds the decks that have no feed place: no
  `raw.Record.Feed`, no row in `feed-order.jsonl`, and no order row. For
  each set, it picks name fragments of 3 to 5 letters with a greedy cover.
  Each fragment matches at most 20,000 decks of the set by the local names.
  Each step takes the fragment with the most decks without a place for each
  page.
- The plan does Call of the Archons and Age of Ascension first, then the
  other sets in the order of `sets.All`.
- The crawl reads each slice oldest first, then newest first, as for a
  house slice. `raw.FeedPos.Search` keeps the filter.
- A deck that the crawls do not have gets a feed record in the `order`
  crawl. A deck that the crawls have gets an order row
  (`crawl.FeedOrder`) in `order/<YYYY-MM-DD>.jsonl` in the crawl directory.
  Thus the store does not keep a second copy of a deck.
- After each round, the crawl makes a new plan from the places in the
  store. It stops when a plan has no slices, or when a round gives no new
  place. The decks that no fragment matches go to `left.txt` in the crawl
  directory.
- The order slices replace the planned single-deck lookups of the decks
  that the feed did not reach. A single lookup gives the deck, but no feed
  place.

### Consequences of the amendment

- One cover of Call of the Archons and Age of Ascension (about 2M decks) is
  about 200,000 pages: about 35 days at 15 seconds for each page.
- The `search` filter is not checked against Master Vault yet. The slice
  state keeps the Master Vault count of each slice. A slice with more than
  20,000 decks is short, and the crawl logs it. The next plan covers its
  middle decks again.
- The decks in `left.txt` need a single lookup, or no place.

## Amendment (2026-12-31): the crawl follows the registration dates

ADR 0017 gives every deck a registration date with a bound. The user
decided that den works on the decks with the largest bounds first.

### Context (2026-12-31)

- den gets about 2,400 Master Vault requests each day, not one page each
  15 seconds: Master Vault throttles about each second request. One
  cover of all decks takes about 150 days.
- A house slice of a large set has more than 20,000 decks, so its middle
  has no feed place. The house slices do not overlap, so they give no
  order between them.
- The `search` filter is checked (2026-12-17): it matches a part of the
  name, ignores the case, and gives an exact count.
- The Decks of KeyForge export gives an order of all decks that den can
  check (ADR 0017).

### Decision (2026-12-31)

- The goal of den is a feed place and a Master Vault record for every
  deck. The work takes 6 months or more.
- A slice is a feed query of one set, with or without houses, with or
  without a part of the deck name, that gives 20,000 decks or fewer.
- The daily dates job writes the list of slices by score (ADR 0017). The
  crawler takes the next slice from the list. The list replaces the
  house slices of the `Decks` backfill, the greedy plan of
  `crawl.OrderSlices`, and the "Call of the Archons and Age of Ascension
  first" rule.
- The first slice is the gate of ADR 0017.
- Each slice read has the linked cards, so a deck gets its record and
  its place in one read.
- The refresh queue, the tail, the prophecy backfill and the language
  backfill still go first.
- den runs alone. Relays are a very low priority option (ADR 0017).

### Consequences (2026-12-31)

- The estimate "about 35 days" for one cover of two sets is wrong. Use
  about 2,400 requests each day.
- `progress.csv` shows the progress of each day (ADR 0017). Check it and
  the den journal each month.
