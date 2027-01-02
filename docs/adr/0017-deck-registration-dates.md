# 0017: Deck registration dates

Status: accepted (2026-12-31). This ADR amends ADR 0001, 0002, 0003 and
1. It replaces the Notion pages "Deck registration dates — proposal"
and "Deck scan order".

## Context

A Master Vault deck object has no date. The index has only `seen`, the
time of our first fetch. The user wants the registration date of every
deck: the time that a person registered the deck in Master Vault.

The word "scan" is not used for this. A scan is a card scan
(`package scan`) or a deck scan of Amasser.

### What each source gives

| Source | Gives | Limit |
| --- | --- | --- |
| A feed place (`raw.FeedPos`) | The exact order of the decks of one query | A query gives 10,000 decks in each order, so 20,000 decks at most |
| A feed count (`raw.FeedPos.Count`) | The deck count of a query at the time of our fetch | Only from 2026-11 |
| Decks of KeyForge (DoK) `id` | One order of all decks | The order of the DoK import, not of Master Vault |
| DoK `importDateTime` | The time that DoK got the deck | Only from 2019-06-01. It is not the registration time |
| The registration sheets (`sources/registrations`) | The deck count of each set at a time | Each week to 2024-04-28, then about each day |

Master Vault gives the order of decks, and never a time. Thus more
requests to Master Vault cannot give a time to a deck from before
2019-06-01. Only the weekly counts do that.

### The DoK export of 2026-12-30

The export has 3,629,337 decks. The checks:

- **`id` is a counter with gaps.** The ids go from 1 to 25,978,598. In
  2019 each deck used one id. In 2021 the decks used about 38 ids each,
  and in 2023 about 14. The cause is not known. Thus the `id` gives an
  order, and the rank of a deck is its place among the ids of the export.
- **`id` follows the import time.** Of the 2,747,936 decks with a date,
  2,108 are before an earlier deck, each by less than one minute.
- **No date before 2019-06-01.** 859,250 Call of the Archons decks (66%
  of the set) and 22,151 Age of Ascension decks (3%) have no date. They
  are the ids 1 to 895,061.
- **The DoK source explains the order.** The old import read the feed
  with `ordering=date` from page 1, and the `id` comes from a sequence.
  A deck that a person looked up before the import reached it has an
  early `id`. The import of today reads the newest 50 decks each 30
  seconds, and the order in one batch is not exact.
- **The start of the old sets agrees with Master Vault.** The crawl
  `sets-20261126` read the feed of each set from the oldest deck. Its 87
  Call of the Archons decks have the DoK ids 1 to 197, all in order. Of
  its 235 Age of Ascension decks, 230 of 234 neighbours are in order,
  and the last deck is the 5,923rd Age of Ascension deck of DoK, after
  about 6,190 feed places. The ids 200 to 860,000 have no check yet.
- **The totals agree with the sheets.** The count of DoK decks at the
  time of each sheet row differs from the sheet by a median of 0.00% in
  most sets, and by 1.15% in the worst set (Grim Reminders).
- **Most dates agree with the feed.** In most feed queries of our crawl,
  more than 90% of the decks have a date within 24 hours of their feed
  neighbours. The worst query has 76%.
- **A date can be late.** DoK got a set some time after Master Vault did.
  All earlier decks of the set have a date on that day or later: about
  6,400 Winds of Exchange decks, about 7,300 Grim Reminders decks, and
  about 18,000 Worlds Collide decks. Also, at least 8,664 decks have a
  DoK date after the day of our first fetch.
- **A date is never early.** DoK cannot import a deck before its
  registration.
- **The rate changes in a day.** The hour with the most imports has 2 to
  4 times the imports of the hour with the least. The low is 05:00 to
  08:00 UTC, and the high is 17:00 to 21:00 UTC, in each year.
- **The stores differ by few decks.** We have 1,625 decks that DoK does
  not have. DoK has one deck that Master Vault removed
  (`af676498-0141-4160-ae11-fc58f9f80fba`).

### The crawl rate

Master Vault limits the requests of one IP address. den gets about 2,400
requests each day. One cover of all decks is 362,000 requests or more,
about 150 days. The `search` filter of the feed matches a part of the
deck name, ignores the case, and gives an exact count (checked
2026-12-17).

## Decision

### The claim

- Each deck has one registration date: an estimate and a bound.
- The bound is the time between the earliest and the latest possible
  registration, by the model below.
- The sites always show the year, the month, the day and the hour of the
  estimate, and nothing smaller (changed 2026-12-31). The bound does not
  change what they show. The bound of many old decks can never be one
  hour or less, so a rule that waits for it hides their hour for all
  time. The estimate gets better as den reads more slices.
- The sites show the date in the time zone of the person, with no mark
  for an estimate.
- The registration dates are only in the sites for now. A data export is
  a later feature.

### Order

Each set has one sequence of its decks.

1. The base is the order of the DoK `id`.
2. A feed place of a fully read query is a hard rule: two decks of one
   query keep the order of the query. If the base disagrees, the deck
   moves.
3. Overlapping queries link their decks, so the order of one query also
   places the decks of another.
4. A deck without a DoK row gets its place from its feed places. Without
   a feed place, it goes by our first fetch.

### Time

1. **A DoK date is a latest time.** The latest time of a deck is the
   earliest of these: its DoK date, our first fetch, and the latest time
   of each deck after it in the sequence. This rule corrects a late
   import and the pile-up at the start of a set.
2. **A count is an anchor on both sides.** A sheet row or a feed count
   gives a time and a count. The decks up to that rank are from before
   the time, and the other decks are from after it.
3. **A DoK date is also an earliest time while DoK kept up.** Then a
   deck is from after the import of the deck before it. DoK did not keep
   up in these cases:
   - A burst of imports comes after a time with no imports.
   - The Master Vault order contradicts the date.
   - The deck has no date.

   In these cases the earliest time is the last anchor at or below the
   rank of the deck.
4. **The estimate.** A deck with a bound of one hour or less takes its
   latest time. The other decks go between their two limits by rank,
   with the rate profile.
5. **The rate profile** is the share of registrations in each hour of
   the week, from the DoK dates. The decks from before 2019-06-01 use
   the dates of 2019 only, because the pandemic changed 2020. A later
   gap uses the 12 months around it.

About 76% of the decks have a DoK date. Most of them get a bound of one
hour or less. The hour of a deck in a pile-up, and of each deck from
before 2019-06-01, is a model and not a fact.

### The gate for the old DoK order

- den reads one name slice of Call of the Archons first: about 20,000
  decks from all the time of the set, about 2,000 pages, about one day.
- The gate uses only the decks of the slice without a DoK date, because
  only those decks use the DoK order in place of a date (decided
  2026-12-31). A deck with a date can be out of order because DoK
  imported it late. The "Order" and "Time" rules correct such a deck.
- The DoK order passes if 99% or more of these decks are in the order of
  the DoK `id`, and no block is in the reverse order.
- After a pass, the DoK order is the base for the decks without a date.
- After a fail, such a deck without a feed place has the bound of the
  whole time without dates, until den gives it a place.

**Result: pass (2026-12-31).** den read the slices `341/arch` and
`341/agge` in full.

| Slice | Decks | Compared | In order | Longest reverse run |
| --- | --- | --- | --- | --- |
| `341/arch` (the gate) | without a date | 13,095 | 13,019 (99.42%) | 3 |
| `341/arch` | with a date | 5,354 | 5,259 (98.23%) | 4 |
| `341/agge` | without a date | 1,324 | 1,324 (100%) | 1 |
| `341/agge` | with a date | 614 | 609 (99.19%) | 2 |

DoK does not have 4 of the 18,453 decks of `341/arch`. In 99% of the decks
without a date, the place in the slice differs by 1 or less, and the most
is 6. Thus the DoK order is the base for the decks without a date.

### The DoK import

- Import the export one time. The crawler does not read DoK again. From
  2026-12-02 the tail of data.keyforge.cards reads the new decks each 10
  minutes, and its fetch time is the date of a new deck.
- Keep only `keyforgeId`, `id` and `importDateTime`, as one file in the
  private bucket. Do not keep the SAS values, the scores, or the card
  data of DoK.
- The export allows a share with a credit and a link. The about page of
  the decks site credits Decks of KeyForge and Archon Arcana for the
  deck dates.

### The dates artifact

- A daily job on den makes the `deck-dates` file from the raw store, the
  DoK file, the sheets and the anchors. It has, for each deck: the
  estimate, the bound, the rule that gave the date, and the model
  version.
- `build-index` reads the file into a column. It does not compute the
  dates.
- A deck of `deck_delta` that the file does not have uses its fetch
  time.
- `sort:registered` is the default order, the newest deck first. `seen`
  stays as an alias. `registered>=2019-06` is a range filter.
- The job adds one row each day to `progress.csv` in the private data
  bucket: the decks, the decks with a feed place, the decks with a
  Master Vault record, the decks with a bound of one hour or less, the
  sum of the bounds in hours, and the requests and the throttles of den
  on that day. `kfdata status` prints the last rows and an estimate of
  the end date.

#### The dates file, model 1 (2026-12-31)

`kfdata deck-dates` (package `dates`) writes
`gs://mklv-keyforge-data/dates/deck-dates.tsv.zst`. The index build (T-108)
reads it.

- The file is zstd. Each line is a deck, with five tab-separated fields.
  The first line starts with `#` and names the fields. A reader skips
  every line that starts with `#`. `dates.Read` reads the file.
- The fields: `id` (the Master Vault deck ID, lower case), `estimate`
  (Unix seconds, UTC), `bound` (seconds from the earliest to the latest
  possible time), `rule`, and `model` (the model version, 1).
- The rule is `dok` (the DoK date is the latest time, and the bound is
  short), `fetch` (our first fetch), `order` (the latest time comes from a
  deck after it in the sequence), `anchor` (a sheet or feed count), or
  `rank` (a long bound: the estimate is a place between the limits).
- Every deck of the raw stores has one line, and a deck has one line only.
  The lines are in the order of the sequence of each set, set by set. The
  estimates of a set do not decrease along the lines, and each estimate is
  between its earliest and its latest time. The sites show the hour of the
  estimate. A reader must not depend on the line order.
- The job reads the raw store, the records of data.keyforge.cards, the DoK
  file and `sources/registrations/counts.csv`. It runs each day at 00:30
  UTC, and at start if the row of yesterday is not in `progress.csv`.

The constants of model 1 (`dates/limits.go`):

- The DoK order is the base of the sequence. For each feed query of any
  size, in all orderings, the decks of one set keep the order of the query:
  the longest run of the DoK order stays, and the other decks of the query
  move to a place between their neighbours. Four passes over the queries
  at most.
- A deck without a DoK number and without a feed place goes after the last
  deck whose latest time is not after its first fetch.
- Anchors: the rows of `counts.csv`, and the deck count of each feed
  query of one whole set (an hour has one anchor, the largest count). A row
  that has a lower count than the row before it is dropped.
- The earliest time of a deck that DoK kept up with is the later of the
  DoK date of the deck before it and its own DoK date minus 30 minutes. A
  gap of more than 30 minutes in the imports, followed by more than twice
  the usual number of imports in the next 10 minutes, is a burst: the
  decks of the burst have the date before the gap as their earliest time.
  The burst has as many decks as the rate of the 6 hours before the gap
  gives for the gap (and the imports of the first 10 minutes at least).
- A sheet or feed anchor that disagrees with a DoK date (the deck at the
  rank of the count has a DoK date before the time of the row) loses: the
  earliest time is cut to the latest time, and the deck takes its DoK date.
- A run of decks with the same earliest time and a long bound shares the
  time from that earliest time to the latest time of the last deck by rank.
  The share of each hour of the week is the profile of the DoK dates of 12
  months around the run, or of 2019 for a run before 2019-06-01.
- A deck that has no earlier anchor has the earliest time 14 days before the
  release of its set, and not before 2018-11-01.

`progress.csv` is `gs://mklv-keyforge-data/dates/progress.csv`. Its columns
are `date` (the UTC day), `decks`, `feed_places`, `records`, `short_bound`,
`bound_hours`, `requests`, `throttles`. The row of a day has the state at
00:30 UTC of the next day. The crawler counts its requests and the 429
answers of Master Vault in `requests.json` in the raw store root, and the
job reads the day from it. Rows before the first release of the crawler with
the counter have 0.

`sources/registrations/anchors.csv` is for the start model (model 2). In model 1 it
had the header `set,at,count,source,note` and no rows. The dates job did not
read it.

#### The check of model 1 (2026-12-31)

`kfdata dates-check` runs the model on the real data and prints the numbers
below. The data: the raw store of den, the records of data.keyforge.cards,
the DoK file of 2026-12-30 and the sheets.

- 3,631,150 decks. 483,880 have a feed place and 520,999 have a Master
  Vault record. 68.2% have a bound of one hour or less.
- The sheets, with every second row held out. A held-out row says that the
  deck at the rank of its count is from after the row before and not after
  the row. The estimate is inside that interval for 37% to 65% of the rows of
  the large sets (Call of the Archons 37%, Age of Ascension 33%, Worlds
  Collide 52%, Mass Mutation 53%, Dark Tidings 65%, Winds of Exchange 58%),
  and for 62% to 89% of the rows of 10 small sets. Five sets are worse:
  Draconian Measures (0%), Prophetic Visions (23%), Tokens of Change (25%),
  Grim Reminders (40%) and Æmber Skies (46%). The median error is 0 to 1h49m for the large sets, and
  the 90th percentile is 24 to 77 hours. The
  rows themselves are not exact: the sheet time and the DoK date of the deck
  at the same rank differ by several hours (the 25th to 75th percentile is
  about -9 to +7 hours in the large sets).
- The feed. Without the feed places, the DoK order puts 95.9% of the
  neighbour pairs of the feed queries in order. The place of a deck in a
  query moves 78,013 decks by more than an hour and 61,848 by more than a day
  when the model uses them. With them, 1 pair of neighbours is not in order.

#### The dates file, model 2 (2027-01-02)

The file format is the one of model 1. The `model` field is 2.
`sources/registrations/anchors.csv` is read by the job (`dates.ReadAnchors`,
embedded with `sources.RegistrationAnchors`). Its header is
`set,at,count,source,note`. Each row has a source link or a name.

- A row with a count of 0 is the start of the set in Master Vault: a floor,
  and no deck is earlier. A set with such a row does not use the 14 days
  before its release any more. A set without one keeps model 1.
- A row with a count above 0 is an anchor like a row of `counts.csv`: the
  decks up to the count are from before the time. A DoK date still wins
  against an anchor, and the rules of order and time do not change.
- The rows now: Call of the Archons `2018-11-15T14:00Z` count 0 (9am EST,
  the user) and `2018-11-16T14:00Z` count 30000 (about 30,000 decks on the
  first day, the user); Winds of Exchange `2023-06-05T00:00Z` count 0
  (Ghost Galaxy updated Master Vault on that Monday to scan the set; the
  source has no hour, so the floor is the start of the day in UTC).
- Only an earliest time is a row. Posts that say that decks "were already
  scannable by" a date give a latest start and are not rows. The research
  (2027-01-02) found no other exact start. Unchained 2022 is not a row:
  DoK has decks of it from 2022-10-28, before the update of 2023-06-05.
  Other sets with a known upper bound only: Mass Mutation (decks scanned
  by 2020-05-30, Asian release 2020-05-29), Æmber Skies (by 2024-09-09),
  Draconian Measures (preview decks by 2026-02-15), Dark Tidings (not
  scannable on 2021-03-21, so from April 2021). Add a row when a post gives
  the start.

Only rows of `anchors.csv` are start rows: a count of 0 in `counts.csv` (a
daily sheet with no decks yet) stays dropped, as in model 1. The sheet check
never holds out a row of `anchors.csv`.

Check of model 2 on the real data (DoK 2026-12-30, 3,631,221 decks; model 1
in brackets). Only Call of the Archons and Winds of Exchange change:

- Call of the Archons: the earliest estimate is 2018-11-15 14:00 UTC
  (2018-11-01 00:00). The first 24 hours from 2018-11-15 14:00Z have 30,000
  decks (66,077). The 30,000 is the count of the approximate row, so it
  shows that the row is applied, not that the model is right.
- Winds of Exchange: the decks that share the earliest estimate are 1
  (6,401 at 2023-06-11 08:00); the earliest estimate is 2023-06-05 00:00.
- The other sets are the same as in model 1. Still a pile-up at the start
  of a set with no start row: Draconian Measures 384 decks at 2026-04-28
  15:57, Grim Reminders 227 and Menagerie 161 at 2023-11-19 09:00. Their
  DoK dates are before the 14 days before the release, so the decks
  exist early (events or backers) and the dates are a latest time: they
  need a start row, not a rule.
- The sum of the bounds is 160M hours (188M) and 68.0% of the decks have a
  bound of one hour or less (68.2%). The sheet check (every second row held
  out) gives the same numbers as model 1 for every set, and the feed check
  has 1 neighbour pair out of order as before.

#### The slice list (2027-01-01)

`kfdata deck-dates` also writes the list of slices,
`gs://mklv-keyforge-data/dates/slices.tsv.zst` (`-slices`). The crawler of den
reads it (`kfdata crawl-decks -scored <url>`, `crawl.ScoredSlices`).

- The file is zstd, tab-separated, with a first line that starts with `#`:
  `expansion`, `houses` (comma-separated, or empty), `search` (or empty),
  `count` (our count of the decks), `open` (decks without a feed place that
  the slice reaches after the slices before it), `priority` (of those, the
  decks of the window 2026-11-30 to 2026-12-03, or with a DoK date in it),
  `hours` (their bound that a place can remove), `pages`
  (`count/10 + 1`). `crawl.ReadSliceList` reads it. The lines are in the order
  to read.
- The plan (`dates.PlanSlices`) has for each set the groups "the set" and
  "the decks of three houses". A group of 20,000 decks or fewer is a
  slice. A larger group gives name slices: the 3 to 5 letter fragments of
  2,000 to 20,000 decks, the 150 with the most decks without a place.
- The pick is greedy for each set: the most hours of bound for each page, then
  the most decks without a place for each page. A deck that an earlier slice
  reaches gives nothing to a later slice. A deck from before 2019-06-01 has
  no hours, so only the second key orders it. A deck of the priority window
  has a weight of 10 years of hours. The sets are joined by the same score.
  The list has 4,000 slices at most.
- Master Vault answers to a query of two houses: the crawler sends one query
  (Call of the Archons, the first two houses) once, and writes the answer to
  `crawls/scored/houses-probe.json`. If the count is the local count of the
  decks that have both houses (5% or 5 decks of margin), the job adds the
  groups of two houses to the plan, and the name slices of them.
- The crawler reads the first slice of the list that it did not read. It
  reads it in both orders with its linked cards, and finishes it before it
  takes the next, also if a new list has another slice first. It reads the
  list again each hour while it has a slice to read.

### den

- The goal of den is a feed place and a Master Vault record for every
  deck. This takes 6 months or more.
- Run den alone. Relays in other regions are a very low priority option
  (see "Later work").
- A slice is a feed query of one set, with or without houses, with or
  without a part of the deck name, that gives 20,000 decks or fewer. We
  have the name and the houses of every deck, so the plan has the decks
  of each slice before a request.
- The dates job writes the list of slices in the order of their score.
  The score of a slice is the hours of bound that its feed places can
  remove, for each page. The next key is the decks without a feed place
  for each page. The decks from before 2019-06-01 have a bound that a
  feed place cannot change, so only the second key orders them.
- The crawler takes the next slice from the list. It reads the slice in
  both orders with the linked cards, so the record and the place come
  together. The list replaces the house slices of the `Decks` backfill
  and the greedy plan of `crawl.OrderSlices`.
- A deck is complete when it has a place in one fully read query or
  more, and agrees with its neighbours there. A proof of one order of
  all decks is not possible: a query gives 20,000 decks at most.
- It is not known if Master Vault accepts a filter of two houses. den
  tries it. If it does, such a query links house slices.
- About 600 decks from 2026-11-30 to 2026-12-03 have no exact place.
  They are on the list.

## Later work

### The model of a set start

The hour of a pile-up deck is a weak estimate now. A better estimate
needs the real start of each set and the usual rate of a new set. Do not
build the model now. Make these parts now:

1. An anchors file in git, next to the sheets: the start time of a set,
   and other counts, each with its source (a post, a notice, a sheet).
   Search the public posts, such as "set X is in Master Vault", for the
   start times.
2. The rule of each date and the model version, in the dates file.
3. The first weeks of each set that DoK read from its first deck, for
   example Mass Mutation, Dark Tidings, Æmber Skies and Prophetic
   Visions, as data.

The trigger is a test on those sets: hide the dates of the first weeks,
estimate them from the counts and a start model, and compare with the
dates. Use the model when it gives half the median error of the plain
rule, or less, on 5 sets or more. Run the test again when den completes
the start of a set, or when the anchors file gets a row.

### Other items

- **A statistics page for the registration rates** is a new site. Its
  notes are in the tracker (tasks.mklv.tech), not here.
- **Relays.** About 10 small Cloud Run services in different regions,
  with den as the only coordinator and one pacer for each exit, can make
  one cover in about 2 weeks for about $5 to $10 a month. The risk is
  that Master Vault blocks the Google ranges, and then the tail of
  data.keyforge.cards also stops. The design notes are in the tracker.
- **The DoK API** is not necessary: the export has the dates.

## Consequences

- Every deck gets a date after the DoK import, before den has more
  order.
- The bound of each deck is the measure of the work that is left. The
  sum goes down as den reads slices.
- The dates of the decks from before 2019-06-01 are a model. Their bound
  is the time between two sheet rows, and den cannot make it smaller.
- The registration date of a deck can change from one day to the next,
  until the deck is complete.
- The index build depends on the dates file. With no file, a deck uses
  its first fetch, as before.
