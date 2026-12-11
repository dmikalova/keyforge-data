# 0015: One query model for decks, pods and cards

Status: proposed. The user reviews this ADR before the build starts.

## Context

The deck query language grew one field at a time. Now it has many ways to
write one thing:

- `card(is:anomaly)`, `has:anomaly`, `anomalies>0` and `is:anomaly` find the
  same decks.
- `pod(name:x)>=2` counts copies in a pod. `podbonus:damage>=5` is a
  separate field for a pod stat. There is no general pod stat.
- `accolades` is a count and `accolade:` is a text match. `accolade:` with
  no value is an error.
- `bonus:` and `icons:` inside `card()` both read icons.
- `sort:`, `order:` and `seed:` are three directives for one order.
- `unique:` picks the printing on gallery. Decks has no `limit:`.
- Gallery has its own card query engine. Decks uses `cardquery`. A gallery
  query does not always work inside `card()`.

Each form has its own code path, its own tests and its own syntax guide
entry.

## Decision

### Principle: one canonical form for each concept

- The parser accepts the old forms and the aliases. The canonical form
  (`Query.String`) rewrites them. The search box and the URL show the
  canonical form.
- Each concept has one code path. An alias is a parse-time rewrite, not a
  second evaluator.
- The syntax guide shows only the canonical forms.
- The admin page counts the use of each alias. Remove an alias when its use
  is zero for a few weeks. Keep `podbonus` longer: links with it are posted
  in public.
- Shortcuts stay: a space is AND, a comma is OR, short field names (`n:`,
  `s:`, `h:`).
- No regular expressions.

### Three groups: deck, card() and pod()

| Group     | Matches                                    | A stat reads           |
| --------- | ------------------------------------------ | ---------------------- |
| the deck  | the deck                                   | the deck total         |
| `card(q)` | the copies that meet `q`                   | the total of the match |
| `pod(q)`  | a deck with one or more pods that meet `q` | the pod total          |

A pod is the copies of one house in a deck. It is like a small deck.

- Inside `pod()`, a bare card field means "a card in this pod has it".
  A stat means the pod total. `card(...)>=n` counts inside the pod.
- `.stat` reads a total of a group:
  - `card(trait:giant).power>=20`
  - `pod().power>=40`
  - `sort:pod(card(name:aemberdrake bonus:geistoid)).bonus:geistoid` sorts
    by the best pod that meets the filter.
- The sort repeats the filter. There are no labels.

### One stat registry

- One registry holds the stats: the sums of card values (power, armor,
  amber, each bonus icon, and later the ratings such as archive and
  efficiency), and the computed pod scores.
- The deck, `card()` and `pod()` read the same registry, in filters and in
  sorts.
- Rule: each value that you can compare (`x>=n`) you can sort by. Each sort
  key you can compare.

### Lift rule

A single card condition comes out of `card()`. Use `card(...)` only for two
or more conditions on one card.

| Old forms                                        | Canonical           |
| ------------------------------------------------ | ------------------- |
| `card(type:creature)>=12`                        | `type:creature>=12` |
| `card(is:anomaly)`, `has:anomaly`, `anomalies>0` | `is:anomaly`        |
| `card(is:maverick)>=2`, `mavericks>=2`           | `is:maverick>=2`    |
| `is:accoladed`, `accolades>0`                    | `accolade:`         |

The same applies to legacies, anomalies and enhanced cards. `has:` becomes
an alias.

### Fields

- One singular field for each list: `accolade:"Name"` (has it, with name
  autocomplete), `accolade:` (has any), `accolade>=2` (count). `accolades`
  becomes an alias. Tags, cards and the other list fields use the same
  pattern.
- An empty value means "has any": `accolade:`, `tag:`, `note:`.
- A bare word is a name and text search. If a bare word is a field name and
  finds nothing, the page shows "Did you mean accolade:?".
- Inside `card()`, `bonus:` and `icons:` merge into one icon field. It counts
  printed and enhanced icons.
- `amber` is the canonical spelling in fields, stats and sort keys.
  `aember` and `æmber` are aliases. The page text still says Æmber.
- `is:mine` becomes `user:me`.
- One text-match rule for name, accolade, tag, note, user and flavor: bare
  words match as "contains", quotes match a phrase.
- Before the build, check the gallery fields `first:` and `group:` for
  duplicates of other fields.

### Directives

Few keys, many values. No `do:` namespace. No toggles.

| Directive        | Values                                       | Aliases   |
| ---------------- | -------------------------------------------- | --------- |
| `sort:`          | a sort key; a minus reverses (`sort:-power`) | `order:`  |
| `sort:random(N)` | a seed; any integer or a short word (hashed) | `seed:`   |
| `limit:`         | a number of results, on every site           |           |
| `print:`         | `match` (default), `newest`, `oldest`, `all` | `unique:` |

- `sort:-relevance` gives the default order.
- `sort:random` is rewritten to `sort:random(N)` with a new N from 0 to 99,
  so the URL keeps the order.
- `print:newest` shows the newest image of a card when the filter names an
  older set (a gallery request). It replaces the planned `prefer:`.

### One card engine

Gallery search and decks `card()` use one card query engine and one card
schema (`cardquery`). A gallery query pasted into `card()` works.

### Performance

- There are about 10.8M pods. The index keeps the common pod stats ready.
- A stat of a card filter is computed only for the decks that pass the rest
  of the query.

## Open question

The `pair:` field needs a decision before this ADR is accepted.
`card("forge ahead" pair:"stars aligned")` finds a prophecy card with Forge
Ahead on one side and Stars Aligned on the other side. 49 decks match on the
live site. Only the decks in the prophecy pairs list of the dataset match.
In context it is clear. Alone, it is not clear what "pair" means or what it
applies to. The options:

| Option          | Example                                         |
| --------------- | ----------------------------------------------- |
| Keep `pair:`    | `card("forge ahead" pair:"stars aligned")`      |
| `otherside:`    | `card("forge ahead" otherside:"stars aligned")` |
| `flip:`         | `card("forge ahead" flip:"stars aligned")`      |
| A prophecy form | `prophecy("forge ahead","stars aligned")`       |

Also decide where it is allowed: only inside `card()`, or also at the deck
level.

## Consequences

- A new stat is one registry entry. It works at once in the deck, `card()`
  and `pod()`, in filters and sorts.
- Old links keep working. The page shows them in the canonical form.
- The syntax guide gets shorter.
- `pod()` changes meaning: today `pod(q)>=n` counts copies in a pod. The
  alias rewrites the old form to `pod(card(q)>=n)`.
- Gallery loses its own engine. Its tests move to `cardquery`.
- The index gets larger by the ready pod stats.
