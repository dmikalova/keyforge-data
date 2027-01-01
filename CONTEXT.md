# keyforge-data

The shared KeyForge card data and query engine. This file is a glossary only.
It has no implementation detail.

## Card model

**Card**:
One playable card identity: a name and a house. Two cards with the same name in
different houses are two cards. An evil twin is a separate card from the card
with the same name.
_Avoid_: card printing, oracle card.

**Card ID**:
The stable key of a card: the slug of the folded name, plus the house, plus a
suffix for an evil twin (`ancient-bear-untamed`,
`armadrone-logos-evil-twin`).

**Printing**:
One appearance of a card in one set, with that set's collector number, rarity,
image, and anomaly status. A reprint is a printing of a card in a later set.
Its text is in the printing only when it differs from the card text, which
is the text of the newest printing. Master Vault changes the text of a
reprint for errata and new wording.

**Localization**:
The text of a printing in one language: the title, the card text, the flavor
text, the traits, and the image. Each field is set only where Master Vault
has a real translation, so a missing field means the English value. Each
language has its own file next to the English dataset.

**Default printing**:
The printing that a result tile shows. Use the newest set. Prefer a printing
that is not an anomaly. Use only printings that the query's set filter allows.

**Folded name**:
The name in lowercase ASCII, without diacritics or punctuation. `Æ` becomes
`ae`. Name search matches the folded name and the aliases.

**Alias**:
An extra folded name that name search also matches. Generic aliases come from a
digit map (0→o, 1→i, 3→e, 4→a, 5→s, 7→t). Curated aliases come from the
overrides (`ANT1-10NY` → `anthony`).

**Set**:
A KeyForge expansion, with a Master Vault expansion ID, a code (`GR`), a slug
(`grimreminders`), and a name.
_Avoid_: expansion (except for the Master Vault ID).

**House**:
One of the real KeyForge houses. A card that is not in a real house has the
house "none".

**Reference card**:
A card that is not part of a deck's 36 cards: an archon power, a prophecy, or
the tide. Master Vault gives these cards a pseudo-house (`archonpower`,
`prophecy`, `thetide`). The flag is `is:reference`.

**Community card**:
A card of Community, an unofficial variant by Bad Penny Press. It is not a
Master Vault card and not a **Card**. Each turn, a player reveals a
Community card that changes the turn, or pays its skip cost to skip it.
Each card names a community project, for example a site or a store.
_Avoid_: creator card.

**Vault Assault card**:
A card of Vault Assault, an official variant for three or more players by
Ghost Galaxy (2024). It is not a Master Vault card and not a **Card**. The
set code is VA. The cards are the first player title and six boons. Each
boon has an initiative from 1 to 6.
_Avoid_: VA boon card.

**Certain Darkness card**:
A card of Certain Darkness, an official event set by Ghost Galaxy (2025). It
is not a Master Vault card and not a **Card**. The set slug is
`certaindarkness` and the set code is CD. The 7 cards are a fixed side deck
in the Darkness house. They purge cards and shuffle cards back from the
void. The PURGED and VOID marker cards and the title card are art only.
_Avoid_: CD card, Darkness card.

**Prophecy order**:
The Master Vault order of the 4 prophecies of a Prophetic Visions deck. The
first two are the sides of one prophecy card, and the last two the sides of
the other. Only a single-deck fetch shows it (`raw.Record.Prophecies`).
An order counts only if it has all 4 prophecies (`mv.WholeOrder`).
The deck index keeps the decks with the order in `ProphecyPairs`, and
`card(pair:<name>)` searches the other side of a prophecy card.

**Houseless card**:
A card that is in a deck but not in one of the deck's three houses. All
houseless cards have the flag `is:houseless`. There are three groups:

- The houseless kinds: skybeasts (Æmber Skies), revenants (Grim Reminders),
  mercenaries (a later set). The overrides give each kind a label, and the
  label becomes a flag (`is:skybeast`).
- The anomalies that have no printing in a playable set.
- The cards that Master Vault prints in the house of the deck (Dark Æmber
  Vault, It's Coming...). If other sets print the card in a house, the
  card has that house, and the houseless printing has the house "none"
  (Clone Home in Martian Civil War).

**Maverick** and **legacy**:
A maverick is a card in a house that is not its own. A legacy is a card from
an older set in a newer deck. Card search ignores both: they are copies of a
printing that the dataset already has. One exception: a printing that
Master Vault sends only as mavericks (Exchange Officer in Vault Masters
1) is kept in the house of the card's other printings. Master Vault and the
print also mark some copies of a card without a house as mavericks (a
Skybeast, or an anomaly). The deck index keeps that mark.

**Anomaly**:
A card with the anomaly frame and its own rarity symbol. Master Vault keeps
the Worlds Collide anomalies in a separate expansion (453). Players never see
that expansion: the anomalies come in Worlds Collide decks, so they are
Worlds Collide printings with the numbers A01 to A10. If an anomaly has a
printing in a playable set, that printing replaces the expansion 453 card.

**Enhanced copy**:
A card object that Master Vault makes for a card with Enhance icons in one
deck. A deck needs the icons. The card gallery ignores enhanced copies: they
are the same card as the base card.

**Counter type**:
A named counter that a card text puts on a card, such as a doom counter or a
time counter. These counters have no official game component, and the card
that makes them gives their rules. The counters with an official component
(+1 power, ward, enrage, stun) are not counter types. The field is
`counter:doom`, and `counter:` finds every card with a counter type.

**Gigantic creature**:
One card with two halves: the base half and the art half. The base half has the
power, the armor, and the text. The image is a composite: the two halves side
by side, rotated, and scaled to one card tile.

**Evil twin**:
A separate card with the same name and house as a normal card, with its own
number, text, stats, and image. The flag is `is:eviltwin`.

**Token creature**:
A creature that a deck brings as its token. Its type is creature. The flag is
`is:tokencreature`.

**Power**:
A number, or X. A card with X power matches `power:x`. Numeric comparisons do
not match a card with X power.

**Bonus aember**:
The printed aember icons on a card (`aember`). Other bonus icons exist only on
enhanced cards in decks, so they are deck data, not card data. In a deck
search, `amber:printed` is this number. `amber` adds the aember icons that an
enhancement put on the copies.

**Enhance**:
The number of bonus icons that a card gives to other cards ("Enhance …"), in
total and per icon type. Distillation derives it from the card text.

**Keyword**:
A rules keyword in the card text (Elusive, Assault 2, Deploy …). Distillation
derives it from the card text.

**Artist**:
The artist name that a printing prints at the bottom left. Master Vault does
not send it. An OCR scan reads it from the card image and matches it to the
known artists. The user answers the matches that are not sure.

**Known artists**:
The list of artist names that the scan can match. The user adds a name in the
review.

**Artist alias**:
A different spelling of a known artist: a native and an anglicized name, a
short form, a studio's other name, or a misprint. The dataset uses the
canonical name for all spellings. The dataset `artistAliases` map gives the
other spellings, so that search finds them.

**Variant**:
The printed rarity that Master Vault gives to house variants. A variant group
links the members of one variant family.

**Note**:
A short fact about how a card appears in decks, for example "Always a
Maverick". The notes come from the deck rules of the Archon Arcana sheet
(docs/sources.md). They are override data, not Master Vault data. A copies
rule ("Always 3+ copies") is not a note: it is the flag `is:copies3`.

## Data pipeline

**Master Vault (MV)**:
The official KeyForge deck API. It is the only data source.

**Crawl**:
One run of the crawler. A crawl reads Master Vault pages and writes the raw
store. A crawl has a manifest, so it can continue after a stop.

**Raw store**:
The Master Vault responses as received, in the private bucket. Decks are in
zstd JSONL shards. Card objects are stored one time each, by ID, locale, and
content hash.
_Avoid_: cache.

**Feed place**:
The place of a deck in one feed query in date order: the query, the page,
the index in the page, and the deck count (`raw.FeedPos`). The deck object
has no date, so the feed place is the only Master Vault record of the order
of the decks. It gives an order, and never a time.

**Slice**:
A feed query of one set, with or without houses, with or without a name
filter (`search`), that matches at most 20,000 decks, so both orders read
all of it. den reads slices to give every deck a feed place (ADR 0017).
_Avoid_: order slice.

**Registration date**:
The time that a person registered a deck in Master Vault. It is an estimate
with a bound (ADR 0017).
_Avoid_: scan date. A scan is a card scan or a deck scan of Amasser.

**Bound**:
The time between the earliest and the latest possible registration of a
deck. It tells den which decks to read next. A site does not show it: a site
shows the hour of the estimate of every deck.

**Anchor**:
A time with a deck count of a set: a row of the registration sheets or the
count of a feed query. The decks up to that rank are from before the time.

**DoK order**:
The order of the decks by the `id` of the Decks of KeyForge export. It
places a deck that has no feed place yet.

**Cover decks**:
The smallest list of decks that together contain every card object of a set.
The list is committed. A refresh fetches only the cover decks.

**Distillation**:
The pure function that makes the dataset from the raw store. It does not
fetch. It runs again in seconds after a rule change.
_Avoid_: import (for this step).

**Overrides**:
The files in overrides/. They hold the override data: the curated data that
distillation puts over the Master Vault data (ADR 0008). All files have one
format (package overrides). A set file has the card fixes, the artists, the
houseless kind labels, and the name aliases of one set. The shared files
start with "_": the curated threads and notes, the deck rules, and the
artists. `mage overrides:lint` checks them.

**Override data**:
The data that the overrides add to the Master Vault data, or put in its
place. The dataset keeps the Master Vault data where it can.
`Card.Overrides` (JSON `overlay`) names the card fields that an override set.
_Avoid_: overlay (the card art overlay is another thing).

**Anomaly report**:
The list of cards that the distillation rules do not recognize. Distillation
writes it to `docs/dataset-problems.md` and does not fail.
