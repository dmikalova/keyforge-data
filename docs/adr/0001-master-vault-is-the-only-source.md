# Master Vault is the only data source

## Context

The card data had three possible sources:

- The vex provenance JSON. It has no flavor text, no anomaly flags, and no
  locales. It drops gigantic art halves, and it has null stats for token
  creatures and evil twins.
- The keyteki packs. They have keywords and twelve locales, but no flavor text,
  and they do not have all sets. They are AGPL-3.0.
- Master Vault. It has every field that the cards have, in every locale. It
  has no artist field and no card endpoint, so cards come from deck responses.

## Decision

Use Master Vault as the only source. Get cards from deck responses. Get the
locales from the cover decks with one request per language.

Do not read keyteki or Decks of KeyForge data.

## Consequences

- There is one source and no license question for the data.
- The artist field stays empty until an OCR pass reads the artist from the
  card images (`mage artists:scan`, docs/sources.md).
- A card that no crawled deck contains is not in the dataset. The anomaly
  report and the overrides cover this.

## Amendment (2026-12-31): dates from other sources

The user decided to give every deck a registration date (ADR 0017).
Master Vault has no date of a deck.

**Master Vault stays the only source of the cards and the decks. The
registration dates also use two other sources.**

- Decks of KeyForge: the `keyforgeId`, the `id` and the `importDateTime`
  of each deck, from the data export of 2026-12-30. It is one import.
  Do not read the SAS values, the scores, or the card data of Decks of
  KeyForge.
- The registration sheets in `sources/registrations`.
- The about page of the decks site credits Decks of KeyForge and Archon
  Arcana for the deck dates.
