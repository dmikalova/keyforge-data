# 0015: One query model for decks, pods and cards

Status: accepted on 2026-12-13. The prophecy form was decided on
2026-12-11: the canonical form writes the explicit `and`.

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
- Each site keeps a daily count of the use of each alias. The counts are
  data for the maintainer, not a page. Check them about one month after the
  build, and remove an alias when its use is zero. Keep `podbonus` longer:
  links with it are posted in public.
- Shortcuts stay: a space is AND, a comma is OR, short field names (`n:`,
  `s:`, `h:`).
- No regular expressions.

### Three groups: deck, card() and pod()

| Group     | Matches                                    | A number reads          |
| --------- | ------------------------------------------ | ----------------------- |
| the deck  | the deck                                   | the deck total          |
| `card(q)` | the copies that meet `q`                   | the count of the copies |
| `pod(q)`  | a deck with one or more pods that meet `q` | a pod total, inside `q` |

A pod is the copies of one house in a deck. It is like a small deck.

- Inside `card()`, each condition is on one card:
  `card(trait:giant power>=5)` is a giant with 5 or more power.
  `card(q)>=n` counts the copies. `card()` has no total.
- Inside `pod()`, a bare card field means "a card in this pod has it".
  A stat means the pod total. `card(...)>=n` counts inside the pod:
  - `pod(card(trait:giant) power>=20)` is a pod with a giant and 20 or more
    power in all.
  - `pod(power>=40)` is a pod with 40 or more power.
- A sort key of a group reads the best pod with a dot:
  `sort:pod(card(name:aemberdrake bonus:geistoid)).bonus:geistoid` sorts by
  the most Geistoid icons in a pod that meets the filter, and
  `sort:pod().power` by the pod with the most power. The dot is for sort
  keys only. A filter writes the stat inside `pod()`.
- The sort repeats the filter. There are no labels.
- On 2026-12-15 the owner dropped the `card(q).stat` total. It read like a
  condition on each card (`card(trait:giant).power>=20` reads as "a giant
  with 20 or more power"). A total of a pod is `pod(card(q) stat>=n)`.

### One stat registry

- One registry holds the stats: the sums of card values (power, armor,
  amber, each bonus icon, and later the ratings such as archive and
  efficiency), and the computed pod scores.
- The deck and `pod()` read the same registry, in filters and in sorts.
- Rule: each value that you can compare (`x>=n`) you can sort by. Each sort
  key you can compare.

### Lift rule

A single card condition comes out of `card()`. Use `card(...)` only for two
or more conditions on one card.

| Old forms                                        | Canonical              |
| ------------------------------------------------ | ---------------------- |
| `card(type:creature)>=12`                        | `type:creature>=12`    |
| `card(is:anomaly)`, `has:anomaly`, `anomalies>0` | `is:anomaly`           |
| `is:maverick>=2`, `mavericks>=2`                 | `card(is:maverick)>=2` |
| `is:accoladed`, `accolades>0`                    | `accolade:`            |

A count of a flag stays in `card()`. Then a reader can add a condition to
the same card, such as `card(is:maverick house:mars)>=2`, without a rewrite.
On 2026-12-13 the owner changed the canonical form from `is:maverick>=2` to
`card(is:maverick)>=2` for this reason. `is:maverick>=2` is an alias.

The same applies to legacies, anomalies and enhanced cards. `has:` becomes
an alias.

### Fields

- One singular field for each list: `accolade:"Name"` (has it, with name
  autocomplete), `accolade:` (has any), `accolade>=2` (count). `accolades`
  becomes an alias. Tags, cards and the other list fields use the same
  pattern.
- An empty value means "has any": `accolade:`, `my.tag:`, `my.note:`.
- A bare word is a name and text search. If a bare word is a field name and
  finds nothing, the page shows "Did you mean accolade:?".
- The icon fields are `amber` and `bonus:`. They mean the same in a deck, in
  `pod()` and in `card()`:

  | Term                      | Counts                                    |
  | ------------------------- | ----------------------------------------- |
  | `amber>=3`                | printed and bonus Æmber                   |
  | `amber:printed>=3`        | printed Æmber                             |
  | `bonus:amber>=3`          | bonus Æmber                               |
  | `bonus:draw>=3`           | bonus icons of one kind                   |
  | `bonus:order:draw,damage` | a draw icon and a later damage icon       |

  A comma in `bonus:draw,capture` is an "or", as in each other list.
  `bonus:order:` is on one card, so a deck query writes it in `card()`.
- `amber` is the canonical spelling in fields, stats and sort keys.
  `aember` and `æmber` are aliases. The page text still says Æmber.
- `is:mine` becomes `user:me`.
- One text-match rule for name, accolade, tag, note, user and flavor: bare
  words match as "contains", quotes match a phrase.
- Before the build, check the gallery fields `first:` and `group:` for
  duplicates of other fields.

### The private fields: my

The private data of the reader is in one namespace, `my.`, so its names
cannot collide with the deck fields.

- `my.tag:"x"` and `my.note:"x"` find the tags and the notes of the reader.
  `tag:` and `note:` become aliases.
- A custom deck field is `my.<name>`: `my.location:"box 3"` for a text
  field, `my.wins>=3` for a number field, and `my.location:` for "has a
  value".
- A custom field cannot have the name of a built-in `my.` field: `tag`,
  `tags`, `note` or `notes`.
- A `my.` term needs a signed-in reader. Without one, the page shows "Sign
  in to search your own data".

### Directives

Few keys, many values. No `do:` namespace. No toggles.

| Directive        | Values                                       | Aliases   |
| ---------------- | -------------------------------------------- | --------- |
| `sort:`          | a sort key; a minus reverses (`sort:-power`) | `order:`  |
| `sort:random(N)` | a seed; any integer or a short word (hashed) | `seed:`   |
| `limit:`         | a number of results, on every site; no limit |           |
| `print:`         | `match` (default), `newest`, `oldest`, `all` | `unique:` |

- `limit:` is for a reader who wants fewer results, such as the top 10 of a
  sort. It is not a guard on the server: it has no maximum. The pages and
  the page size stay as they are.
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
- A pod stat with a card filter is computed only for the decks that pass
  the rest of the query.

### Prophecy pairs

A prophecy card has one prophecy on each side. `prophecy(...)` replaces the
`pair:` field.

- `prophecy("forge ahead" "stars aligned")` finds a deck with a prophecy
  card that has Forge Ahead on one side and Stars Aligned on the other side.
  The canonical form writes the explicit `and`:
  `prophecy("forge ahead" and "stars aligned")`.
- `or` is OR: `prophecy("forge ahead" or "stars aligned")` finds a deck
  with a prophecy card that has either prophecy. A comma does not join bare
  words, in `prophecy()` or anywhere else.
- `prophecy()` is a deck-level group only. A prophecy card belongs to the
  deck, not to a pod, so `prophecy()` is not allowed inside `pod()`.
- `card(x pair:y)` becomes an alias. It is rewritten to
  `prophecy(x and y)`.
- Only the decks in the prophecy pairs list of the dataset match, as today
  (49 decks on 2026-12-11).

## Consequences

- A new stat is one registry entry. It works at once in the deck and in
  `pod()`, in filters and sorts.
- Old links keep working. The page shows them in the canonical form.
- The syntax guide gets shorter.
- `pod()` changes meaning: today `pod(q)>=n` counts copies in a pod. The
  alias rewrites the old form to `pod(card(q)>=n)`.
- Gallery loses its own engine. Its tests move to `cardquery`.
- The index gets larger by the ready pod stats.

## Implementation notes

- 2026-12-15: `sort:-key`, `sort:random(N)` and `limit:` are built.
  `order:` and `seed:` are aliases.
- 2026-12-15: `prophecy()` is built. `card(x pair:y)` is an alias when the
  `card()` has no count. A `card()` with a count or with `pair!=` keeps the
  old `pair:` field.
- 2026-12-15: `pod()` reads pod totals for amber, power, armor, `bonus`,
  `type:`, `rarity:`, `keyword:` and `trait:`. `sort:pod(q).stat` sorts by
  the best pod. `podbonus:x>=n` is an alias of `pod(bonus:x>=n)`, and
  `sort:podbonus:x` of `sort:pod().bonus:x`.
- An uncounted `pod(q)` changes meaning without an alias: a stat in it is
  now a pod total. A card field in it means the same as before.
- The pod totals of amber, power and armor are made at the first query
  that needs them, and the query cache keeps them. They are not in the
  snapshot.
- 2026-12-16: the gallery builds its search on `cardquery.Fields` and
  `cardquery.Flags`. A `cardquery.Item` with `Printings` stands for every
  printing of a card. The gallery adds only its own fields: packet,
  language, notes, and its name, text, house and artist values. On the live
  dataset, 66 queries and the completions gave the same answers before and
  after the change.
- 2026-12-16: each card has one type. The tide, the token creature, the
  prophecy and the archon power are types (`cardquery.ExtraTypes`). On a
  count, `:` before a number means that number or more: `enhance:2` is
  `enhance>=2`.
- 2026-12-31: `icons:` and `bonusorder:` are aliases. `icons:amber` is
  `amber`, and `icons:draw` is `bonus:draw`, because a card prints only
  Æmber. `bonusorder:"a,b"` is `bonus:order:a,b`. The old field matched only
  the icons in the list. The new key allows other icons between them.
- 2026-12-31: `amber` counts the bonus Æmber too. Before, it counted only the
  printed Æmber. The snapshot keeps the printed total (`aember`). The index
  makes the sum at the first query that needs it.
