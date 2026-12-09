# The query engine is shared and backend-agnostic

Status: accepted. ADR 0009 replaces the AST-to-SQL compiler for decks: the
deck fields evaluate against an in-memory roaring index.

## Context

gallery.keyforge.cards and decks.keyforge.cards use one query language. The
deck language adds more fields. Card ratings come later as more fields. Cards
fit in memory (about 7,500 rows). Decks are in Postgres (about 4M rows).

## Decision

Put the query engine in `keyforge-data/query`:

- The lexer, the parser, and the AST.
- A field registry. Each site registers its fields with a name, one alias, a
  value type (text, name, enum, number), and an accessor.
- An in-memory evaluator for cards.
- Later: an AST-to-SQL compiler for decks.

The AST does not know about the backend. Move the engine to its own module
only if its release cycle becomes different from the data.

The parser fixes some mistakes of a typed query, and the canonical form
(`Query.String`) shows the fix in the search bar:

- A space around the operator: `set: men` is `set:men`.
- A missing `)` at the end, and a `)` without a `(`.
- An empty value in a comma list: `is:anomaly,maverick,`.
- An `and` without a term before it.
- The bare words right after a name term: `name:scrivener favian` is
  `name:"scrivener favian"`.

The canonical form writes full field names, the canonical enum values
(`set:menagerie`, not `set:men`), and an explicit `and`.

## Consequences

- A new field (a deck field or a rating) is one registry entry.
- The parser tests and fuzz tests apply to both sites.
