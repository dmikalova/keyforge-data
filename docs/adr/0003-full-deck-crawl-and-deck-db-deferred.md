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
  count is exact.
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
