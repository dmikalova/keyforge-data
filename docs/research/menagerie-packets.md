# Menagerie packets

Research of 2026-12-04. A Menagerie deck (Master Vault expansion 722) gets themed bundles of
cards, the packets. Master Vault does not list the packets. The raw deck object has no packet
field: it has only the name, the houses, the card IDs, the bonus icons and `set_era_cards`. This
page finds the packets from the card lists of all Menagerie decks. The dataset publishes the
packet models. The deck page, the deck list and the gallery card view show the packets of a
deck.

## Summary

Updated 2026-12-06.

- **Rules decide.** Since 2026-12-05, hand-maintained rule files in `sources/packets` decide
  the packets of a deck. The statistics only suggest changes to the rules. See "Rules".
- **Decks:** 7,364 Menagerie decks in the deck index of 2026-12-05, with 1,096 distinct cards
  (token creatures included).
- **Packets:** 59 packets in the rules. Shard got its name from a confirmed deck on
  2026-12-20 (it was Shards, a temporary name). Capture Chaos has no rule rows yet. See "Review of the rules (2026-12-05)".
- **One engine.** The rules become the published rule models (`card.Packet`), and
  `card.DeckPackets` decides the packets for `kfdata packets` and for the sites alike.
- **Test:** the rules find 187 of the 198 confirmed labels (recall 0.944) and give 17 extra
  labels (precision 0.917). See "Test and deck rule changes (2026-12-06)".
- **Two per deck:** with the rules, 6,960 decks have 2 packets, 135 have 1, 0 have 0, 257 have
  3 and 12 have 4.

## Files

- `docs/packets.md`: the rules as a page to read: each packet with its description and its
  cards by role. `kfdata packets` and `kfdata packets-doc` write it. Do not edit it.
- `sources/packets/packet-list.tsv`: the rules, one row per packet. See "Rules".
- `sources/packets/packet-cards.tsv`: the rules, one row per packet and card.
- `sources/packets/card-sources.tsv`: one row per card: does the card come only from a packet?
- `sources/packets/confirmed.tsv`: the packets that a person confirmed, one row per deck and
  packet. The columns are packet, deck ID, description and guesses. The confirmed decks are a
  test set only. The rules do not read them.
- `overrides/_packets.json`: the published models of the packets of the rules. `kfdata packets`
  writes it. Do not edit it.
- `packets`: the rules (`rules.go`), the rule models (`publish.go`), the detector
  (`detect.go`), the test (`evaluate.go`), the review files, and the suggestions
  (`suggest.go`).
- `cmd/kfdata/packets.go`: the `kfdata packets` command.

The command writes these files to `tmp/packets/`:

- `deck-packets.tsv`: one line per deck: the first 2 packets and their scores, the number of
  packets, and the other packets and the possible packets with their scores.
- `packets.tsv`: one row per packet, for a spreadsheet: an empty Notes column, the name,
  description, confidence, titular flag, pool minimum, decks, confirmed decks, missed and extra
  confirmed decks, and the cards of each role with their deck counts and sources.
- `review-<n>-packets.tsv`: the decks with n packets, for each n that is not 2. Paste or
  import a file into Google Sheets. The Notes column is empty for your notes, and the Deck
  column links to the deck page. The other columns are the houses, the packets and the
  possible packets (score 0.5 or more), with their scores.
- `review-<n>-packets.md`: the same decks as a Markdown page, with the deck list image of each
  deck. Open the preview in VS Code to see the images.
- `test.md`: the confirmed decks with a missed or an extra packet, as a Markdown page like
  `review-<n>-packets.md`, with the confirmed, missed and extra packets.
- `test.txt`: the test of the rules against `confirmed.tsv`: per packet, the confirmed decks,
  the missed decks and the extra decks, with links.
- `suggestions.txt`: the suggestions of the statistics. See "Suggestions".
- `rows.tsv`: the evidence of each rule row. See "Suggestions".
- `ask.tsv`: the decks of a Decks of KeyForge export to ask about (`-ask`).

Run the command:

```sh
gsutil cp gs://mklv-keyforge-data/decks/index/<version>.kfdi.zst tmp/packets/index.kfdi.zst
go run ./cmd/kfdata packets -ask ~/Downloads/dok-decks-2026-12-04.csv
```

The first run writes the deck cache `tmp/packets/decks.jsonl`. Delete it to read a newer index.

## Rules

The rule files are TSV files. Edit them in Google Sheets, then download each tab as TSV
(File, Download, Tab-separated values) to its file. The command reads the columns by their
header names, so the column order is free. Add a column for your own notes if you want: the
command does not read it. The examples below show the tabs as spaces.

### Packet list (`packet-list.tsv`)

| Column      | Value                                                                 |
| ----------- | --------------------------------------------------------------------- |
| packet      | The packet name on the reference card.                                |
| description | The text of the reference card, or empty.                             |
| pool_min    | The number of pool cards that the packet adds. Empty is 0.            |
| titular     | `yes` for a titular packet: a leader, Antiquities Dealer, a gigantic. |
| house       | Optional. A card counts only if the deck has a copy in this house.    |
| max         | Optional. The most times that a deck has the packet, once per house.  |
| double      | Optional. `yes`: a deck with only this packet has it twice.           |
| note        | Free text.                                                            |

Example:

```text
packet    description    pool_min    titular    note
Antiquities Dealer    Antiquities Dealer has appeared with his strange and unique wares.    1    yes    analysis
```

### Packet cards (`packet-cards.tsv`)

| Column | Value                                                                 |
| ------ | --------------------------------------------------------------------- |
| packet | The packet name of the packet list.                                   |
| card   | The card title, exactly as on the card. For a trait row, the trait.   |
| role   | `anchor`, `core`, `pool`, `trait`, `member` or `ignore`. See "Roles". |
| legacy | Empty, `yes`, `only` or `no`. See "Legacy column".                    |
| note   | Free text.                                                            |

Example:

```text
packet    card    role    legacy    note
Pennys for Æmber    Bad Penny    anchor        analysis: always a legacy copy, and no other packet names it (226 decks)
Pennys for Æmber    Rad Penny    core        analysis
Dark Æmber Vault    Rad Penny    pool        analysis: a mutant
Shadows Weapons    Miasma    ignore        Miasma is an action, not a weapon.
```

### Card sources (`card-sources.tsv`)

One row per card, because a card can be in the rows of more than one packet.

| Column | Value                                                                         |
| ------ | ----------------------------------------------------------------------------- |
| card   | The card title.                                                               |
| source | `packet`: only a packet brings the card. `pool`: the card also comes from the |
|        | normal deck generation. Empty: not known.                                     |
| note   | The basis of the value.                                                       |

The analysis filled the file on 2026-12-05 for each card of the rules and each legacy card:

- `packet`: all copies in the Menagerie decks are legacy copies. In the Menagerie decks, a copy
  is a legacy copy exactly if its card has no Menagerie printing. So a deck gets the card only
  from a packet, or from a deck rule.
- `pool`: no copy is a legacy copy, so the card has a Menagerie printing.
- Empty: the token creatures, and 2 uncertain legacy cards (Citizen Shrix, Xeno-Fiend). See the
  note of each row.

### Roles

| Role     | Meaning                                                                         |
| -------- | ------------------------------------------------------------------------------- |
| `anchor` | A card that is enough alone.                                                    |
| `core`   | A card that the packet usually has. One core card is not enough alone.          |
| `pool`   | A card of the list that the packet picks pool_min or more cards from.           |
| `trait`  | The card column is a trait. Each card with the trait is a pool card.            |
| `member` | A card of the packet that counts for nothing: other decks have it often too,    |
|          | or another card is enough. It records the packet pool.                          |
| `ignore` | A card that comes with the packet but is not part of it. It counts for nothing, |
|          | and the suggestions leave it out.                                               |

Use card lists, not card text. Use a trait row only for a packet that picks its cards by
trait. No packet has one now. A packet cannot have a trait row and pool rows.

To add a role, add it in `packets/rules.go` (`Role`, `roleWeight`) and in `Rules.Score`, then
document it here.

### Legacy column

| Value  | Meaning                                                                           |
| ------ | --------------------------------------------------------------------------------- |
| empty  | A legacy copy is strong evidence if the card source is `packet`.                  |
| `yes`  | A legacy copy is strong evidence for this packet.                                 |
| `only` | Only a legacy copy counts, and as strong evidence.                                |
| `no`   | A legacy copy is never strong evidence for this packet. Use it for a card that    |
|        | the rows of several packets have (Rad Penny in Pennys for Æmber and Dark Æmber    |
|        | Vault).                                                                           |

## Scoring

The score of a packet in a deck is the sum of the evidence of the rows:

| Evidence                                                        | Score |
| --------------------------------------------------------------- | ----: |
| An anchor card                                                  |  0.75 |
| A core card                                                     |  0.50 |
| pool_min or more pool cards (at least 1), once                  |  0.50 |
| Strong evidence: an anchor, core or pool card as a legacy copy  | +0.25 |
| of a packet-only card (see "Legacy column")                     |       |

A deck has 2 packets. The detector gives a deck:

1. Each packet that is not titular with a score of 1.0 or more (Enough).
2. If the deck has fewer than 2 packets, the fill-in packets, best score first, up to 2
   packets in all. A fill-in packet is a titular packet with a score of 0.75 or more, or
   another packet with a score of 0.75 or more (Fill).

Examples:

- A packet-only anchor (Bad Penny, 1.0) is enough alone.
- A pool anchor (Antiquities Dealer, 0.75) only fills a deck with fewer than 2 packets.
- A packet-only core card (Nightmare Inducer, 0.75) only fills a deck.
- 2 core cards (1.0), or a core card and pool_min pool cards (1.0), are enough.

The scores are constants in `packets/rules.go`. A decision of 2026-12-05 made a card that
comes only from a packet strong evidence, and a card that can come from the normal deck
generation weaker evidence.

## Publish

1. Edit the rule files.
2. Run `go run ./cmd/kfdata packets`. It writes `overrides/_packets.json` and the files of
   `tmp/packets/`. Read `test.txt` and `suggestions.txt`.
3. Run `mage dataset:distill`. The dataset gets a `packets` section (`card.Packet`).
4. Commit the files, then run `mage dataset:publish`.

Each published packet is a rule model: `card.Packet.MinScore` (1.0), `Fill` (0.75), and for
each feature a `weight` and `packetOnly`. The anchor and core rows are card features, the pool
rows are one list feature (`anyOf`, `min`), a trait row is one trait feature, and each strong
pool card adds a card feature of 0.25. In the Menagerie decks a legacy copy is a copy of a
card without a Menagerie printing, so the model knows the strong evidence by the card title.
`card.Packet.Score` and `card.Packet.Has` read the model, and `card.DeckPackets` applies the
fill-in rule. `kfdata packets` uses the same models, so the sites show the packets of the
rules.

A model can also have:

- `house`: a card counts only in this house (Auto-Frog: Untamed, Dis Damage: Dis, Epic Quest:
  Sanctum).
- `max`: the most times that a deck has the packet, once per house.

A fill-in packet does not count the cards of the packets that the deck has without a fill-in:
a deck with all the Gizelhart's Legacy cards needs another leader for Leader.

The model also keeps the naive Bayes fields (`prior`, `in`, `out`), fitted on the decks of the
rules. A reader with keyforge-data v1.91.0 or older ignores the new fields and reads these
fields: its packets are near the rules, but not the same. The sites (keyforge-decks,
keyforge-gallery) need only a bump of keyforge-data to read the rule models. Their code does
not change.

The confidence of a published packet comes from its rows: `high` with an anchor row, `low`
for a titular packet without an anchor row (the sites show "likely"), `medium` for the other
packets, and `none` without rows.

## Suggestions

The statistics compare a card in the decks of a packet with the same card in the other decks
that have the house of the packet. A rate over all decks is not enough: a card of a house is
in every deck with the house, so each card of the house looks like a packet card. For each
deck of the packet, the expected count adds the rate of the card in the other decks with the
house of the packet in that deck. The lift is the count over the expected count. The p-value
is the Poisson upper tail.

`suggestions.txt` has 3 parts:

1. For each packet: the cards in its house that its decks (the decks of the rules and the
   confirmed decks) have far more often than expected (in 5 or more decks, lift 2 or more,
   p below 0.0001), and that its rows do not name.
2. The cards that the decks with fewer than 2 packets have far more often than the decks with
   2 packets, in the same house: the cards of a packet that the rules do not know yet.
3. The legacy cards that no packet of the deck names, and the decks without a packet.

`rows.tsv` has one row per rule row: the lift of its card, and the decks whose packets change
without the row (`changed`), with the confirmed decks among them. A row with a high lift is a
real part of the packet. A row that changes no deck adds nothing to the rules. To decide on a
new pool card: add it, run the command, and read its row.

Add a row to the rules only after you check a suggestion.

## Trait features

A packet can pick its cards by trait, so that no single card is in all of its decks. In the
rules, a trait row does this. Bräkken had one until 2026-12-06: Hallafest brings all 4 Bräkken
titles (a deck rule), so the trait row counted the cards of Hallafest again. Now Hallafest is a
packet-only card and the 4 titles are member rows. No deck changed packets.
The published model has a trait feature: `card.PacketCard.Trait` and `Min`.

## Statistical analysis

The statistical analysis (naive Bayes models) decided the packets until 2026-12-05. The code
was removed on 2026-12-05. The sections below record its method and its results.

### Method

1. **Seeds.** Read `confirmed.tsv`. Fold the names (case, "Æ", accents) and map the spellings
   to one name ("Dark AEmber Vault" and "Sark Aember Vault" are "Dark Æmber Vault"). Split a
   cell with two packets ("Tangaika, Leader"). Correct the deck link typo
   `b0160d50-...-8553` to `...-8443`.
2. **Blocks.** In each seed deck, link two cards if they co-occur in 5 or more decks with a
   lift of 10 or more over all Menagerie decks. A block is a connected group of linked cards.
   Packet cards co-occur far above chance, so a packet is a block.
3. **Claim.** Each named packet claims one block in each seed deck. A block scores 2 for a card
   with the packet name, 0.5 plus the guessed share for cards that the guesses name, the share
   of the other seed decks with a card of the block, and -1 if only deck rules ("Always with")
   link it. A packet without any block takes the last free block of a seed deck by
   elimination, if the other packets of the deck have theirs.
4. **Enrichment.** For the packet decks, compute the lift of each card, the one-sided Fisher
   exact p-value (hypergeometric upper tail), and the Benjamini-Hochberg q-value over all 1,096
   cards. A core card has q ≤ 0.001, lift ≥ 5 and rate ≥ 3%. It must also be a start card, have
   a link to one, or come with one in 90% of its decks. If the packet has a card with its name,
   only links to that card count.
5. **Sort.** An anchor has rate ≥ 0.9. A core card has rate ≥ 0.25. The rest are optional:
   random pulls from the theme pool.
6. **Classify.** A naive Bayes model over the core cards gives the log odds of the packet in
   each deck. A deck needs a signature card (an anchor, or a core card with purity ≥ 0.5).
7. **Iterate.** Add the decks with a posterior ≥ 0.99, keep the decks with ≥ 0.5, refit, and
   repeat until the decks do not change (at most 12 steps). The seeds stay fixed, the named
   anchors stay fixed, and one step adds at most max(20, current size) decks.
8. **Two per deck.** Each deck gets the best 2 packets with a posterior ≥ 0.5.
9. **Discover.** In the decks with fewer than 2 packets, find the blocks that no packet
   explains and that no deck rule explains. A block that 10 or more decks share starts an
   unknown packet. Its most common card names it. A card of a named packet does not start one.
10. **Hold out.** Run steps 1 to 9 without 1 in 5 of the confirmed decks and score those decks.

## Held-out accuracy

The held-out run leaves out 1 in 5 of the confirmed decks. A hash of the deck ID picks them,
so each run leaves out the same decks. On 2026-12-05, it finds 21 correct labels, 3 wrong ones
and misses 6. 1 label is a packet without a model in the held-out run.

| Measure   | Value |
| --------- | ----- |
| Precision | 0.875 |
| Recall    | 0.778 |

Before 2026-12-05, the held-out run left out the user's decks instead (precision 0.891, recall
0.845). The notes below are from that run.

The 3 community decks of 2026-12-05 (6 packets) got the correct labels before they were seeds.

The misses are mostly packets with a weak signal: Total Exhaustion (4), Leader (2), Brobnar
Weapons, Treachery, Exchange Officer and Mars Abduction. The wrong labels are Bot Team, Miss
Chievous, Shadys, Dis Damage and Dark Æmber Vault.

The discovery step also works on held-out data. Without the user's labels, it finds
"Unknown: Kaspara" in the user's Kaspara deck. It finds the unknown packets "Flash Freeze" and
"Unsettling Ancestry" in 3 of the 4 user decks with Total Exhaustion.

## Results per packet

Confidence:

- **High:** anchors, 20 or more decks, 80% of the seeds found.
- **Medium:** anchors or core cards, 10 or more decks, 50% of the seeds found.
- **Low:** a pool of single cards with no links, or a weak result. The cards also come
  without the packet, so the decks can be wrong.

Each line gives the confidence, the decks, the anchors, the core cards and a thematic check:
our reading of the card names and texts. "Fits" means that they match the packet theme.

- **Antiquities Dealer** (high, 317 decks): Antiquities Dealer, plus 8 optional legacy wares.
  Fits.
- **Auto-Frog** (high, 178): Keyfrog; core Unsuspecting Prey, The Common Cold, Fangtooth
  Cavern, Dino-Beast. Fits: Keyfrog and removal.
- **Blorb Hive** (high, 302): Blorb Hive, Blorb token; core Mk.2 Generator, Borka Rikk, Grondal,
  Martian Revolution. Fits.
- **Bot Team** (high, 652): Bot Bookton. Check: Bot Bookton is a common card, so 652 decks is
  likely too many.
- **Brobnar Weapons** (medium, 697): core Might Club, 8 optional weapons. Check: Might Club is a
  common card.
- **Buggies** (high, 323): Conductor Jărroyă and the 3 buggies. Fits.
- **Clocks** (high, 238): Tick-Tock, Ancestral Timekeeper, Chronometer, Synchronizer. Fits.
- **Cursed Relic** (high, 346): Cursed Relic; core Market Fluctuation, Ravening Morphazoid. Fits.
- **Dark Discovery** (high, 259): Dark Discovery, Dive Deep, Drawn Down. Fits.
- **Dark Æmber Vault** (high, 1,323): Dark Æmber Vault, plus 10 optional mutants. Fits.
- **Data Forge** (high, 157): Data Forge, plus 22 optional cards. Fits: a random pool.
- **Deusillus** (high, 261): Deusillus, It's Coming.... Fits: a gigantic.
- **Dino Piñata** (medium, 117): Exile; core Saury About That; 14 optional Saurian cards. Fits.
  The model misses the user's deck `b17d2b56`, which has only Exile of these cards.
- **Dis Damage** (medium, 355): core Maleficorn, Hystricog, Dark Minion. Fits.
- **Epic Quest** (high, 172): Epic Quest; core Round Table; 35 optional knights. Fits.
- **Exchange Officer** (high, 285): Exchange Officer. Fits: one card.
- **GenKA** (high, 575): Key Abduction; core Martian Generosity. Fits.
- **Gizelhart's Legacy** (high, 171): the 4 Gizelhart cards. Fits.
- **Hastatus Raptor** (high, 165): Hastatus Raptor, as legacy copies. Fits.
- **Horseman** (high, 166): the 4 Horsemen. Fits.
- **Kaspara** (high, 236): Kaspara, Precocious Fragment. Fits.
- **Kelifi Dragon** (high, 261): Kelifi Dragon; core The Warchest, The Flex. Fits.
- **Keyraken** (high, 716): Legendary Keyraken; 12 core tentacle and tide cards. Fits.
- **Leader** (low, 669): core Kaloch Stonefather, Eldest Bear, Lord Invidius. A pool of single
  leaders. These cards also come without the packet.
- **Logos Draw-ma** (medium, 73): core Fission Bloom, Infomorph, Chronus, Wild Bounty. Fits.
- **Lycanthropy** (high, 164): Narl Gibbus, Werewolf Curse. Fits.
- **Mars Abduction** (high, 253): Memrox the Red; core Collector Worm, Sample Collection,
  Suspended Animation, Mass Abduction. Fits.
- **Miss Chievous** (high, 197): Miss Chievous, Protective Playmate. Fits.
- **Molluscaller** (high, 326): Molluscaller, Strange Shell token; 9 optional. Fits.
- **Moor Wolves** (high, 190): Moor Wolf. Fits.
- **Nautilixian** (high, 328): Nautilixian and the 4 Aeronauts. Fits.
- **Niffle Kong** (high, 202): Niffle Kong, It's Coming.... Fits: a gigantic.
- **Norbyn's Cavern** (high, 212): Norbyn's Cavern, Æmberling token; core Grunt Work. Fits.
- **Obsidian Forge** (high, 188): Obsidian Forge; core Soul Snatcher, Neffru, Truebaru. Fits.
- **Omnipus** (high, 247): Omnipus, Tentaclid. Fits.
- **Pennys for Æmber** (medium, 226): core Bad Penny, Rad Penny, Throwing Stars, Mack the Knife,
  One Last Job. Fits.
- **Precision Exploiters** (high, 150): Anomaly Exploiter; core Groupthink Tank, Poke, Dino-Bot;
  8 optional. Fits.
- **Rocket Tezzy** (high, 169): Rocket Boots, always a maverick legacy. Tezmal is in each deck,
  but it is a pool card, so it is not a signature. Fits: the Rocket Boots and Tezmal combo.
- **Revna Starsong** (high, 236): Revna Starsong, Berserker token; core Endless Hordes. Fits.
- **Sanctum Laws** (medium, 310): core Redhand Registry, Heavy Subsidies. Fits.
- **Saurian Laws** (high, 152): Edict of Nerotaurus; Election in about half of the decks.
  Fits.
- **Saurian Philosophers** (medium, 75): core Eclectic Ambrosius, Rhetor Gallim, Platopelta,
  Socraterosaurus, Aristotlmimus, Livia the Elder, Philophosaurus. Fits.
- **Shadows Weapons** (medium, 244): core Miasma Bomb, Longfused Mines, Spike Trap. Fits after
  the curation.
- **Shadys** (high, 233): Shadys, Purse-a-phone. Fits.
- **Star Alliance Laws** (high, 164): Peace Accord; core General Order 24, Ceaseforge. Fits.
- **Super Charged Infurnace** (high, 171): Infurnace; core Favor of Rex, Sci. Officer Morpheus,
  Kompsos Haruspex, Hysteria. Fits.
- **Tangaika** (high, 283): Tangaika, Primordial Vault, Cultist token. Fits.
- **The Sins** (medium, 157): core the 7 Sins. Fits.
- **Thing from the Deep** (high, 261): Thing from the Deep, Open the Seal. Fits.
- **Total Exhaustion** (medium, 33): core Nightmare Inducer, Echo Pearl. Check: see below.
- **Training Costs** (high, 161): Training Costs, Bellatoran Warrior token. Fits.
- **Treachery** (medium, 175): Infiltrator; core the 7 Curses. Fits.
- **Ultra Gravitron** (high, 155): Ultra Gravitron, It's Coming.... Fits: a gigantic.
- **Varad** (high, 234): Varad the Indulgent, Tribute Collector. Fits.
- **Verokter's Theorem** (high, 178): Dr. Verokter and his 3 cards. Fits.

Not found (no block in the seed decks): Capture Chaos (1 seed deck, which has only the
Lycanthropy legacies).

Notes:

- **Gigantics.** "It's Coming..." comes with every gigantic packet (Deusillus, Niffle Kong,
  Ultra Gravitron). Only the named card is the signature of these packets.
- **Mavericks and legacies.** Many pool cards arrive as legacies (Antiquities Dealer wares,
  Keyfrog, Hastatus Raptor, Infurnace) or as out-of-house mavericks (Curses, Favor of Rex). The
  `maverick`, `legacy` and `outOfHouse` fields show it per card. The analysis does not use these
  fields as features yet.
- **Curation.** An ignore row of the rules (before 2026-12-05, `curation.tsv`) takes Miasma out of Shadows Weapons. Miasma is an action, not a
  weapon, but it comes with Miasma Bomb in every deck.
- **Saurian Laws.** The user confirmed that Edict of Nerotaurus and Election are Saurian Laws.
- **Total Exhaustion.** The 6 labelled decks have Sparkfist (5), Nightmare Inducer (4), Call of
  the Void (3), Sleep with the Fishes (3) and Echo Pearl (2). Nightmare Inducer and Echo Pearl
  are not in the Menagerie pool (85 and 86 decks), so only a packet brings them. Sparkfist,
  Sleep with the Fishes and Call of the Void are pool cards. The model of 2026-12-04 used the
  pool cards and found 570 decks (too many). The model of 2026-12-05 uses the non-pool cards and
  finds 33 decks (too few). The pool feature (see "Theme check") is the planned fix.
- **Weak pools.** Leader, Brobnar Weapons, Bot Team and Total Exhaustion have anchors that also
  come without a packet (3% to 9% of all decks). Their deck counts are too high.

## Proposed unknown packets

Updated 2026-12-05. Edict of Nerotaurus is now Saurian Laws. Witch Queen is the Leader packet (see "Witch Queen and the Leaders"). Flash Freeze and Deep Priest Glebe
are no longer separate unknown packets: their cards are part of Total Exhaustion.

- **Grey Monks** (155 decks): Batariel of the Grey, Disciple token, Grey Abbess, Revered Monk,
  Grey Augur. Example: <https://decksofkeyforge.com/decks/038ba056-847f-4f11-9471-e22ef69e436d>
- **Witch Queen** (150 decks): Witch Queen and 21 optional witches. Witch Queen is in about 8
  times the decks of a normal rare, so it is likely a packet with its name.
  Example: <https://decksofkeyforge.com/decks/00209911-4c34-4cc7-ad23-e9dcc6161c5f>
- **Lumilu** (413 decks): Lumilu, Witch Queen, Mercy, Malkin Queen, and 16 optional cards.
  The deck rule "Mercy, Malkin Queen always with one of Floomf, Lumilu, Eunoia" explains a part
  of it. The rest can be a cat packet.
  Example: <https://decksofkeyforge.com/decks/0011be78-535d-4dc4-943c-e12a83714348>
- **Flounderight** (229 decks): Flounderight, Soleft.
  Example: <https://decksofkeyforge.com/decks/01202ca5-98af-40a9-9861-c850a387daec>

Caution: Flounderight and Soleft are always together in every set (a deck rule), so this
proposal is weak. Witches and Lumilu overlap: they can be one packet.

## Packets per deck

| Packets with posterior ≥ 0.99 | Decks |
| ----------------------------- | ----: |
| 0                             |   117 |
| 1                             | 1,278 |
| 2                             | 3,717 |
| 3                             | 1,780 |
| 4 or more                     |   472 |

If we count only the packets with a strong anchor (all but Total Exhaustion, Brobnar Weapons,
Bot Team, Leader, Lumilu, Witches, Sanctum Laws, Star Alliance Laws, Dis Damage, Exchange
Officer, Moor Wolves and Hastatus Raptor), 3,378 decks have 2, 2,787 have 1, 554 have 0, and
645 have 3 or more. The data agrees with "2 per deck" for the strong packets. The extra
packets come mostly from the weak pools. The decks with fewer than 2 are likely decks with a
packet that we do not know yet, or with a weak packet that the model misses.

`deck-packets.tsv` gives each deck its best 2 packets. The `more` column lists the other
packets with a posterior ≥ 0.5, for review.

## Packets without a description

Only a deck with a token creature has a reference card with the packet descriptions. Each
example deck below has a token creature.

- Kaspara (token Diplomat):
  <https://decksofkeyforge.com/decks/010aae96-734d-4168-be30-9c18d627642c>
- Precision Exploiters (token Defender):
  <https://decksofkeyforge.com/decks/010dc1b6-2c8f-4476-a479-e07f377d8e19>
- Unknown: Batariel of the Grey (token Disciple):
  <https://decksofkeyforge.com/decks/038ba056-847f-4f11-9471-e22ef69e436d>
- Unknown: Edict of Nerotaurus (token B0-T):
  <https://decksofkeyforge.com/decks/00c1bebf-1cca-4486-bfea-bef4ac48b9d9>
- Unknown: Witch Queen (token Researcher):
  <https://decksofkeyforge.com/decks/00209911-4c34-4cc7-ad23-e9dcc6161c5f>
- Unknown: Lumilu (token Priest):
  <https://decksofkeyforge.com/decks/0011be78-535d-4dc4-943c-e12a83714348>
- Unknown: Flounderight (token Strange Shell):
  <https://decksofkeyforge.com/decks/01202ca5-98af-40a9-9861-c850a387daec>
- Unknown: Flash Freeze (token Priest):
  <https://decksofkeyforge.com/decks/330faf0a-da55-442e-83db-e03dae3b5152>
- Unknown: Deep Priest Glebe (token Raider):
  <https://decksofkeyforge.com/decks/184a6647-90b5-483c-be2c-98b7fe19d9f2>

## Decks to ask about

These decks are in the user's Decks of KeyForge export (local community). The analysis finds
fewer than 2 known packets in them, so they likely have a packet that we do not know. The
decks with a token creature come first: their owners can read the reference card. The list
leaves out the user's labelled decks.

- **Admin Minkuthai Valerius** (token Cadet): answered 2026-12-05: Rocket Tezzy and Dino
  Piñata. <https://decksofkeyforge.com/decks/b17d2b56-63ca-4517-b40f-72b4b7339ad1>
- **Moron, Easterwood's Logician** (token Squire): Dark Æmber Vault.
  <https://decksofkeyforge.com/decks/d4272bee-5433-44e2-b42a-aca15b0ac581>
- **Crocag Khawla Weiwnag** (token Æmberling): answered 2026-12-31: Leader (Captain Val Jericho)
  and Saurian Laws. <https://decksofkeyforge.com/decks/779bded1-6c87-4f95-8f94-1baba4009ae7>
- **Rustihammer of the Crony's Alleyway** (token Fish): Super Charged Infurnace.
  <https://decksofkeyforge.com/decks/b3b6090a-5e2b-4d2a-a9f5-e238fa249971>
- **Maric of Dowtunnel Amphitheater** (token Warrior): Treachery.
  <https://decksofkeyforge.com/decks/dcb15d2d-3565-4795-b493-b72c0bbda15a>
- **Chair Zenjoker, the Elderly Madre** (token Defender): Omnipus; suspicious Flounderight,
  Soleft. <https://decksofkeyforge.com/decks/0d9bd282-395e-4c07-aace-465218272330>
- **Svidana, the Diviner of the Einherjar** (token Cleric): Keyraken.
  <https://decksofkeyforge.com/decks/edbcf637-c1cd-4f40-942c-c7bf6c3c6166>
- **Misteress "Arsenal" Sagittarii** (token Prospector): Horseman; suspicious Witch Queen,
  Lumilu. <https://decksofkeyforge.com/decks/6c9054b2-6159-4f2f-b0fa-b5cbeddfc88e>
- **V. Creighton, the College Interpreter** (token Cleric): Lycanthropy.
  <https://decksofkeyforge.com/decks/57856acc-ff78-4bdc-b7ac-8842b8fc0438>
- **The Counterfeit Distiller** (token Senator): Dark Æmber Vault.
  <https://decksofkeyforge.com/decks/ada39e03-024e-4eca-9302-be6269174178>
- **R. Wren, the Marketplace Spiritcaller** (token Senator): answered 2026-12-31:
  Leader (Saurus Rex) and Precision Exploiters.
  <https://decksofkeyforge.com/decks/439c340c-0384-4d39-806c-8f3765238deb>
- **"No-Fingers" Ynez, Gridiron Viceroy** (no token): Leader; suspicious General Order 24,
  Ceaseforge. <https://decksofkeyforge.com/decks/b7d6a871-91a8-4bdd-84d9-ddc4c9f47726>
- **Digibog, the Shield-holder of Conquest** (no token): Cursed Relic.
  <https://decksofkeyforge.com/decks/980a6ca6-f018-4d9f-a6a8-4f64c35e8f50>

"No suspicious cards" means that the unknown packet has no co-occurring cards:
it can be a single card, like Exchange Officer or a Leader. Ask for the reference card.

## Seed data problems

- The friend's Keyraken and Treachery rows had the mistyped ID `b0160d50-46ac-4b2c-...`. The deck
  is `b0160d50-46ac-4b2d-aea0-207323be8553`. It has Legendary Keyraken and the Treachery curses.
- The Moor Wolves row needs no change: the card Moor Wolf now matches the name Moor Wolves.
- The friend's "Dino Piñata" guess lists cards of Dark Æmber Vault. The blocks separate them.

## Legacy and rarity signals (2026-12-04)

- Legacy: 5.6% of the card copies in Menagerie decks are legacies, but 28% of the copies of
  packet cards. Many packet cards are always legacies (Rocket Boots, Election, the Treachery
  curses, Infurnace). A card that is not in the Menagerie pool comes in only with a packet, as a
  legacy, and as a maverick if it is in another house. The packet models explain 93% of the
  14,835 legacy copies. The largest unexplained legacies are Citizen Shrix (270) and Xeno-Fiend
  (163): likely unknown packets.
- Rarity: a rare card that is in no packet is in about 20 to 60 Menagerie decks. The packet
  rares are in 150 to 350. So about 40 decks of a packet that one rare card defines can be
  random picks of the card. Rares far above 60 decks that no packet explains: The Shadow Council
  (358), Captain Val Jericho (266), Citizen Shrix (239), Zenzizenzizenzic (199), Saurus Rex (172),
  Xeno-Fiend (157), The Chosen One (114).
- Rocket Tezzy is Rocket Boots: every copy is a maverick legacy, and Tezmal is in each deck.
- Saurian Laws is Edict of Nerotaurus, with Election in about half of the decks.
- Packet frequency: most packets are in 130 to 350 decks. Dark Æmber Vault (1,323), Keyraken
  (716), and GenKA (575) are much more common. A packet that can be in any house can be in more
  decks.

## More than 2 packets, and sub-packets (2026-12-04)

The test of the idea that a deck can have more than 2 packets, or sub-packets, used the decks
with exactly 2 confident packets that have an anchor and high confidence (2,377 decks).

- Partial third packet: the count of the cards of another packet in these decks is the count
  of random draws that keep the card frequency and the deck houses (k=1: 1.02 times,
  k=2: 1.6 times, 65 against 39 pairs of 54,000). The small excess is in the loose packets
  (Pennys for Æmber, the Total Exhaustion cards, Saurian Philosophers, Star Alliance Laws).
  It is a classifier miss, not a hidden packet.
- Sub-packets: in the decks of a packet, the pairs of its other cards co-occur at chance when
  the test keeps the deck houses and removes the deck rules. Without the house check, Dark
  Æmber Vault seems to have a Shadows group and a Star Alliance group. That is only the house.
- Extra packets: in the decks of a typical packet, the mean number of other strong packets is
  about 1.0. A packet on top of 2 would give about 2. Flounderight (1.6) and Bot Team (1.4)
  are high, and the gigantic packets Ultra Gravitron, Deusillus, and GenKA are a little high
  (1.2 to 1.3). These are loose models or card rules, or a gigantic packet works differently.
- The labelled decks have 2 packets each. Where the analysis finds a third, it is a loose
  packet in place of a missed one.

Result: the data does not support hidden third packets or sub-packets. To test it further,
look at a physical deck with Bot Team or a gigantic packet and 2 other packets.

## Theme check of the user's candidates (2026-12-05)

The user named candidate cards and themes for 11 packets. The check compares each card in the
decks with the packet and in the other Menagerie decks with the house of the card. "Pool"
means that the card has a Menagerie printing. A card without one comes only with a packet.

Main result: most packets are an anchor card plus 1 to 3 cards from a list of non-pool cards.
Each list card is in only 8% to 34% of the packet decks, and in almost no other deck. The
pool cards that fit the theme (Consul Primus, Library Access, Brikk Nastee) are not more
common in the packet decks. They come from the pool by chance.

| Packet | Confirmed | Not confirmed | Theme cards per deck |
| --- | --- | --- | --- |
| Bot Team | Bot Bookton (all); Doc Bookton and Helper Bot (61% against 33%) | the -Bot mutants | |
| Brobnar Weapons | Might Club (92%), Autocannon; non-pool The Big One, Irestaff, Screechbomb, Cannon, Soul Bomb, Flamethrower | Mighty Javelin, Broken Axe Outpost | 4+ weapons: 25% against 1.2% |
| Cursed Relic | Cursed Relic, Market Fluctuation, Ravening Morphazoid; Trade Secrets (2.9 times) | Tutor Bin-Rillo (1.6 times) | discard: 8.9 against 5.8 |
| Data Forge | Data Forge; non-pool Q-Mechs, Quixo, The Howling Pit, Professor Terato, Archon's Callback, Neuro Syphon, Academy Training, Final Analysis, Brain Eater, Daughter, Tautau Vapors, Babbling Bibliophile, Spectral Tunneler, Library Card, Library of Babble | Titan Guardian, Library Access, Binate Rupture, Doc Bookton, Eclectic Inquiry, Fila (pool cards) | draw: 6.4 against 2.2; archive: 4.3 against 3.0 |
| Dino Piñata | Exile, Crassosaurus (9 times), Tribune Pompitus, Saury About That; non-pool Centurion Stenopius, Hedonistic Intent, Epic Poem, Chant of Hubris, Thero Centurion, Decadence, Aquilia, City-State Interest, City Gates, Altruist's Rostrum, Spoils of Battle | Praefectus Ludo, Tribute, Imperial Scutum, Curia Saurus, Faust the Great, Consul Primus, Ostracize (pool cards) | exalt: 3.7 against 1.0; move Æmber: 2.3 against 0.9 |
| Kelifi Dragon | Kelifi Dragon, The Warchest, The Flex; non-pool Warsong, Looter Goblin, Headhunter, Loot the Bodies, Foozle | Brikk Nastee | |
| Leader | 1 or more Leader cards in all packet decks (23% of others) | | see below |
| Logos Draw-ma | Fission Bloom, Chronus, Infomorph, Wild Bounty | | draw: 4.5 against 2.2 |
| Precision Exploiters | Anomaly Exploiter, Groupthink Tank, Poke, Dino-Bot; non-pool Mini Groupthink Tank, Entropic Swirl, Diametric Charge, Twin Bolt Emission, Thorium Plasmate, Static Charge, Positron Bolt, Mind Bullets | Standardized Testing | |
| Total Exhaustion | Sparkfist, Sleep with the Fishes, Frigorific Rod (3.6 times), Echo Pearl, Nightmare Inducer | Azure Basin Outpost (1.4), Flash Freeze (2.1), Deep Priest Glebe (2.3), Unsettling Ancestry (2.6): weak | exhaust: 3.9 against 0.5 |

Leader: the frequent rares that no packet explains (The Shadow Council, Zenzizenzizenzic and
others) can be Leader decks. A trait feature "leader 1+" does not separate the packet, because
23% of the other decks have a Leader card too.

Capture Chaos has 1 seed deck, so the check has no packet decks. The capture cards are in 2.8
titles per Menagerie deck. More labelled decks are necessary.

Planned fix: a pool feature for each packet, "has 1 or more of the non-pool cards of the
packet". It counts the list cards together, so that a deck with the anchor and one list card
gets the packet.

## Deck rules (2026-12-05)

All the card links are now in `overrides/_threads.json`: the curated threads, the deck rules
and the card notes. `mage threads:rules` adds the new rules of the Archon Arcana sheet and keeps
the entries of the file. The import of 2026-12-05 added 25 rules and 1 note that the old
generated file did not have, because the dataset of that import did not have the cards yet.
The packet analysis reads the "Always" rules of the file.

The packet analysis found the missing links because a pair of cards that is always together
looks like a packet. With the rules in the file, the analysis knows them.

A scan of all decks of all sets found these pairs, which are always together (every deck with
the first card has the second) and which the file does not link. They wait for the user's
approval:

| Cards | Sets and decks | Rule |
| --- | --- | --- |
| Narl Gibbus, Werewolf Curse | GR 6,151, Menagerie 164 | always together |
| Open the Seal, Thing from the Deep | GR 1,897, DM 835, VM24 109, VM25 113, VM26 102, Menagerie 261 | always together |
| Kaspara, Precocious Fragment | GR 1,896, ÆS 1,582, VM25 81, Menagerie 236 | always together |
| Ancestral Timekeeper, Chronometer, Synchronizer, Tick-Tock | GR 1,860, Menagerie 238 | always together |
| Miss Chievous → Protective Playmate | GR 1,901, ToC 721, DM 640, VM25 119, Menagerie 197 | always with (the other way 41% to 86%) |
| Help From Another Self, Omega TT | PV 177 | always together |
| Tranquil Reiner → Arcane Relief | DM 948 of 949 | almost always with |
| Mercy, Malkin Queen → Witch Queen | GR 20 of 20 | too few decks |

The pairs that only Menagerie decks have (Keyraken cards, Gizelhart cards, Rocket Boots and
Tezmal) are packets, not deck rules. The trait scan found no new trait rule: each one has a
card rule already (Mutations and Toad with their witch, Mercy with Floomf, Lumilu or Eunoia).

## Third packet check: Ironyx (2026-12-05)

The deck `f09696c9` has Super Charged Infurnace and Niffle Kong. Its Mars cards include Ironyx
Banner, 2 Ironyx Rebel and 2 Ironyx Vatminder. The check:

- 41% of the Menagerie Mars decks with Ironyx Banner have 3 or more Ironyx cards. Only 15% of
  the other Mars decks have 3 or more.
- Winds of Exchange has the same pattern: 43% against 18%. So the deck generation couples
  Ironyx Banner and the Ironyx cards in all sets. A packet does not cause it.
- The Ironyx cards are pool cards, and no Ironyx copy in Menagerie is a legacy. Packets
  usually bring non-pool or legacy cards.
- 81 of the 1,925 Menagerie Mars decks have 5 or more Ironyx cards, like this deck.

Result: a third Ironyx packet is unlikely. The community entry for this deck also lists only
Super Charged Infurnace.

## Titular packets (2026-12-05)

Some packets are one titular card that a deck can also get without the packet: the leaders,
Antiquities Dealer, and the gigantic creatures (Deusillus, Niffle Kong, Ultra Gravitron). The
titular column of the packet list marks them (before 2026-12-05, `titular.tsv`), and the
published model has `titular: true`.

- A titular packet only fills a deck with fewer than 2 other packets (see "Scoring").
  `card.DeckPackets` applies the rule for the sites, and `Rules.Assign` in the detector.
- Example: 42f7a620 (Keyraken + Shadows Weapons) has the Antiquities Dealer card and a maverick
  legacy artifact. Before the rule, Antiquities Dealer took the place of Shadows Weapons.

## Witch Queen and the Leaders (2026-12-05)

- Witch Queen is a leader card (trait leader). It has no Menagerie printing: all 150 copies
  are legacy copies, in 150 decks, always in Untamed.
- 14 legacy witch cards (Harmonia, Duskwitch, The Feathered Shaman and others) are only in
  Witch Queen decks (purity 1.00). A Witch Queen deck has 0 to 9 of them (median 2).
- The confirmed Leader deck d31049c9 (Leader and Mars Abduction) has Witch Queen as its only
  leader, with the witches Harmonia and Dharna.
- Result: the Leader packet brings Witch Queen, with some witches. The rules put Witch Queen as a
  Leader anchor and the 14 witches as Leader pool cards. "Unknown: Witch Queen" of the analysis
  is the Leader packet.
- The other leaders (The Shadow Council 358 decks, Kaloch Stonefather 275, Captain Val Jericho
  266, Eldest Bear 218, Zenzizenzizenzic 199, Lord Invidius 189, Saurus Rex 172) have
  Menagerie printings. A normal rare is in about 40 decks (median), so most of their decks have
  the Leader packet. In the decks of their own house, no other card comes with them (lift below
  1.4). So their packet is one card.
- Mad Prophet Gizelhart is a leader too: 160 decks have it without the other Gizelhart's
  Legacy cards. It is a Leader anchor and a Gizelhart's Legacy core card.
- 163 decks have 2 leader cards and 9 have 3.

## Pennys for Æmber (2026-12-05)

- Bad Penny (226 decks), Rad Penny (312), Throwing Stars (100) and Mack the Knife (89) have no
  Menagerie printing. One Last Job (133) has one.
- Throwing Stars and Mack the Knife are only in decks with a Penny.
- Rad Penny is a mutant. 109 decks have Rad Penny and Dark Æmber Vault but no Bad Penny, and
  100 of them have no other Pennys card. So Dark Æmber Vault brings Rad Penny as a mutant. The
  rules put Rad Penny in the Dark Æmber Vault pool.
- Bad Penny is now an anchor: no other packet names it.
- In the Shadows decks, no pool card that deals 1 damage (A. Vinda, J. Vinda, Kerwollop,
  Seeker Needle) is more common with Bad Penny (lift below 1.4). The data does not show them as
  Pennys cards. The other legacy cards of the Bad Penny decks belong to other packets.

## Uncertain legacy cards (2026-12-05)

A legacy card usually comes from a packet, but not always:

- **Citizen Shrix** (239 decks): the deck rule "Monument to Shrix always with Citizen Shrix"
  brings it with a pool card in 146 decks. 2 confirmed decks have it without a packet that names
  it.
- **Xeno-Fiend** (157 decks): no card comes with it, 157 decks is normal for a Special card, and
  2 confirmed decks have it without a packet that names it.

`card-sources.tsv` has an empty source for both.

## Double packets and packets per house (2026-12-05)

The check used the deck cache of 2026-12-04 (7,364 decks) and the anchor cards of the rules.

- **Leader can come twice.** 163 decks have 2 leader cards and 9 have 3. Of the decks with 2
  leaders, 31 have no other packet, 117 have 1 and 15 have 2. If a deck draws its 2 packets
  with replacement, about 38 decks get Leader twice. The confirmed deck 90acaf96 (Kronware,
  Spawn of Plasmapanda) has "Leader, Leader". A leader card also comes without the packet, so
  some decks with 2 leaders have only 1 Leader packet.
- **Other packets do not come twice.** No packet other than Leader has its anchor in 2 houses
  of one deck, except Exchange Officer (4 decks), Clocks (3), Omnipus (2) and 3 packets with 1
  deck. Dark Æmber Vault goes to 4 houses (Shadows 308 decks, Star Alliance 211, Untamed 195,
  Saurian 168), but never twice in one deck. Draws with replacement give about 37 decks with 2
  Dark Æmber Vault packets and 17 with 2 Keyraken packets. The data has 0.
- **No rule of one packet per house.** In 5,442 decks with 2 packets and 1 house for each
  anchor, 365 (6.7%) have both anchors in the same house. That is near the rate of random
  pairs. Examples: Bot Team and Verokter's Theorem (14 decks), Data Forge and Precision
  Exploiters (11), Brobnar Weapons and Bräkken (42).
- **Keyraken house means the Keyraken packet.** 717 decks have the Keyraken house, and the
  rules give all 717 the Keyraken packet. 666 of them have 2 packets in all, so Keyraken uses
  one of the 2 packets. 2 decks have no Legendary Keyraken: another packet took its place in
  the Keyraken house.
  - 962ad48f: 5 Moor Wolf cards in the Keyraken house. The rules give Buggies and Keyraken,
    and Moor Wolves (0.75) as a third packet.
  - df8b79e3: the Star Alliance Laws cards (General Order 24, Peace Accord, Ceaseforge) in
    the Keyraken house.

Open questions:

1. The packet models (`card.DeckPackets`) give a packet name once. A deck with 2 Leader
   packets shows 1 Leader packet.
2. Ask the owners of decks with 2 leaders and no other packet to confirm "Leader, Leader".

## Review of the rules (2026-12-05)

The user reviewed each packet of `docs/packets.md`. The checks used the within-house lift
(see "Suggestions") and the decks that a row changes (`rows.tsv`).

"A card brings another card" means the deck algorithm: a deck rule ("Always with", "Always
together") adds the linked cards to any deck with the card. A packet adds its cards on top
of the deck algorithm, and it does not override it.

Changes to the rules:

| Packet | Change | Evidence |
| --- | --- | --- |
| Auto-Frog | House Untamed; Maleficorn and Hystricog pool cards | They are in Untamed only in Auto-Frog decks (51 and 31 of 179). They gave 15 false Dis Damage packets |
| Dis Damage | House Dis | See Auto-Frog |
| Buggies | The 3 buggies are core cards | Conductor Jărroyă is the anchor and brings them (deck rule) |
| Clocks | Synchronizer is core; Chronometer and Tick-Tock count through the clock trait | Ancestral Timekeeper is the anchor (deck rule) |
| Dark Discovery | Drawn Down and Dive Deep are core | The 3 cards always come together (deck rule) |
| Deusillus | Gladiodontus removed | Gladiodontus is a mutant: all 37 Deusillus decks with it also have Dark Æmber Vault in Saurian |
| Epic Quest | House Sanctum; Siphonapterian and The Terror pool cards | Knights of other houses that are in Sanctum only in Epic Quest decks (13 and 14) |
| GenKA | Key Abduction and Martian Generosity are both core | Key Abduction without Martian Generosity is in 9.8% of the Mars decks with 1 other packet and 10.3% with 2: a natural copy, not GenKA |
| Gizelhart's Legacy | Fangs of Gizelhart is the anchor; the other 3 are pool cards with a minimum of 3 | 171 decks have all 4 cards, and Fangs of Gizelhart is only in them. Before, 238 decks had the packet |
| Leader | Max 2; the witches count for nothing (ignore) | A deck can have a Leader packet in each of 2 houses. A fill-in Leader does not count Mad Prophet Gizelhart in a Gizelhart's Legacy deck |
| The Sins | Noname removed | 7 decks, lift 2.6, changes no deck |
| Grey Monks (new, temporary name) | Batariel of the Grey anchor; 11 pool cards | 9 Sanctum cards are only in Batariel decks (25 to 72 of 155); Battlefield Evangelist and Master of the Grey have lift 26 and 8 |
| Shards (new, temporary name) | The 7 Menagerie shards are core cards | 50 decks have 2 or 3 different shards, among them all 7 decks that had no packet |

Checks without a change:

- **Antiquities Dealer.** Every deck with the card has 2 to 4 legacy Ekwidon artifacts (149
  with 2, 164 with 3, 4 with 4). Only 26 of 1,482 other Ekwidon decks have 2 or more. The
  confirmed deck 42f7a620 (Keyraken and Shadows Weapons) has the card and 2 legacy artifacts.
  So the artifacts come with the card, and a legacy artifact row does not tell the packet from
  the card. The rules can not use it.
- **Auto-Frog, Dino-Beast.** 63 of 179 decks (35%) against 9% of the other Untamed decks
  (lift 3.8). The other Untamed mutants have a lift of 0.4 to 0.9. Dino-Beast stays.
- **Bot Team.** Helper Bot (50% against 33%), Doc Bookton (46% against 34%) and
  Seismo-entangler (18% against 13%) have a lift of only 1.4 to 1.5. Helper Bot as a core card
  changes 113 decks and loses a confirmed label. Not added.
- **Brobnar Weapons.** No other Brobnar weapon is enriched: Mighty Javelin has a lift of 1.1,
  and Seeker Needle is in 1 deck.
- **Cursed Relic.** Of the Ekwidon cards that discard, Shopping Spree (lift 2.6) and Trade
  Secrets (2.8) are enriched, and Tutor Bin-Rillo less (1.7). As pool cards they change 8 and
  9 decks and no confirmed deck, and 14% of the other Ekwidon decks have them. They are member
  rows: in the packet pool, but they count for nothing.
- **Dark Æmber Vault.** It goes to Dis, Logos, Sanctum, Saurian, Shadows, Star Alliance and
  Untamed: the houses of Mass Mutation. Brobnar, Geistoid, Mars and Unfathomable have a mutant
  in the Menagerie pool, but no deck has the vault there. The packet note records this.
- **Dis Damage, Snarette.** 52 of 254 decks against 0.3% of the other Dis decks (lift 77). It
  changes 33 decks. It stays.
- **Keyraken.** All 717 decks with the Keyraken house have the packet. 37 have 3 packets
  (5.2%, against 4.8% of the other decks) and 12 have 1 (1.7%, against 3.1%). So Keyraken
  decks are like the others: Keyraken is one of the 2 packets, and the third packet is a
  false packet of the rules, as in other decks.
- **Leader twice.** 89 decks have 2 Leader packets. Each has 2 different leaders; no deck has
  the same leader as both packets. 38 decks have 2 copies of one leader, always in the same
  house: 2 have 2 Leader packets (from 2 other leaders), 23 have 1 Leader packet and 13 have
  none. A leader has 2 copies in 1.2% to 2.3% of its decks; the other cards in 150 to 400 decks
  have 2 copies in 10.1% (all rarities). So the packet likely does not give a leader that the
  deck already has. The 23 decks with 2 copies and 1 Leader packet are the decks to ask about.
- **Lycanthropy, Untamed Ambassador.** 7 of 164 decks against 16 of 7,200 (lift 19), always in
  Sanctum. It changes no deck. It stays.
- **Obsidian Forge, Dust Imp.** 57% against 36% (lift 1.6). It changes 23 decks. Not added.
- **Omnipus and Varad.** As titular packets, each loses a confirmed deck (e9253f93, 8080327d):
  the packet is there with 2 other packets that the rules find. Not titular.
- **Rocket Tezzy.** All 169 decks with Rocket Boots have Tezmal. Rocket Boots is packet-only,
  so it is enough alone. Tezmal is a member row: in the packet, but it counts for nothing.
- **Shards.** 50 decks have the packet, the fewest of all packets (the next is Logos Draw-ma
  with 77). A deck rule ("Always with another") puts a second shard with each shard, so 2
  shards together are normal: 38 decks have 2 shards, 12 have 3, and none have 1. Without the
  Shards rule, 24 of the 50 shard decks (48%) have fewer than 2 packets, against 1.7% of the
  other decks, and none have 3 packets, against 5.2%. So about half of the shard decks look
  like a real packet. The other 26 have 2 other packets; Bot Team (11), Bräkken (8) and
  Brobnar Weapons (7) are frequent there. Shards is likely a real packet, but some of those
  decks can have shards from the normal deck generation.
- **Decks with fewer than 2 packets.** 134 decks, none with 0 packets. 76 have Scrivener
  Favian (see Capture Chaos). Sanctum is in 2.8 times its normal share of these decks, and
  Unfathomable in 1.3 times. Of the other 58 decks, 16 have Ceaseforge (a core card of Star
  Alliance Laws, so the deck has only part of that packet) and 9 have The Chosen One
  (Unfathomable, lift 4.3). 124 of the 134 have a token creature (86% of all decks).
- **Capture Chaos.** The confirmed deck is 5bfa046f. Its 4 bonus icons are all capture
  icons, on Blood Money, Request Donations, Floomf and Growth Surge. It has 6 Sanctum cards
  with capture in the text: Absolve, General Xalvador, Lightbringer Outpost, Request
  Donations, Scrivener Favian and Sequis.
  - Bonus icons: the decks with fewer than 2 packets have 3.0 capture icons a deck, against
    1.4 in the 2-packet decks. Scrivener Favian ("Enhance capture capture") explains the
    difference: with Favian, the 2 groups have 4.0 and 3.9; without Favian, 1.6 and 1.2.
  - Scrivener Favian is in 75 of the 133 decks with fewer than 2 packets, and in 358 of the
    6,847 2-packet decks (lift 3.7 over the Sanctum decks).
  - The other cards with capture in the text have a lift of 1.2 or less over the Sanctum
    decks. The capture cards of the confirmed deck are normal Sanctum cards.
  - As an anchor (0.75), Favian fills 76 decks, but it also takes the second slot from Leader
    and Dark Æmber Vault fill-ins (a tie, and Capture Chaos is first by name). It loses the
    confirmed Leader of d4272bee. So Favian is a member row, and the rules do not find
    Capture Chaos yet. Ask the owners of decks with Favian and fewer than 2 packets.

- **Scrivener Favian in Dark Æmber Vault (2026-12-06).** Favian is a mutant. 63% of the
  Sanctum decks with the vault in Sanctum have it, against 22% of the other Sanctum decks. It
  is a pool row of Dark Æmber Vault now: 2 more confirmed vault decks, 2 fewer false Niffle
  Kong packets, 24 changed decks. Only 7 of the 76 Favian decks with fewer than 2 packets have
  the vault, so Favian is still the Capture Chaos clue there.
- **The Chosen One in Total Exhaustion (2026-12-06).** 17% of the Unfathomable decks with the
  packet have it, against 4.5% of the other Unfathomable decks. 7 of the 11 Chosen One decks
  with fewer than 2 packets have 1 other Total Exhaustion card. It is a pool row now: 5 decks
  with 1 packet get Total Exhaustion, 19 decks change, no confirmed deck changes.

## Test and deck rule changes (2026-12-06)

The misses of the confirmed decks were almost all trades: a wrong packet took the slot of the
confirmed packet. These changes fix the causes:

| Change | Found | Missed | Extra | Unconfirmed | Precision | Recall | Decks with 3 packets |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Before | 183 | 12 | 31 | — | 0.855 | 0.938 | 377 |
| After | 187 | 11 | 17 | 4 | 0.917 | 0.944 | 257 |

- **Deck rules count once.** A natural copy of Shadys, Thing from the Deep, Nautilixian, Dr.
  Verokter or Hallafest brings its deck rule partners. The partners are now member rows, so
  one natural card is not a full packet. Shadys took the slot of Dark Æmber Vault (b7a3b23a)
  and Saurian Laws (fb2c6e0f). Verokter's Theorem took the slot of Leader (e9b7d4bd) and Moor
  Wolves (6aa03d37). Bräkken went from 4 extra decks to 1.
- **Not all deck rules.** A rule for all packets lost 10 confirmed labels: all 6 Buggies decks,
  for example. Natural decks do not get the Buggies cards, so each card is evidence. Make a
  partner a member row only if natural decks also get the rule cards.
- **Keyraken from the house.** Each of the 717 decks with the Keyraken house has the Keyraken
  packet. The test adds Keyraken to a confirmed deck with the Keyraken house
  (`houseSeeds`): 49b7a844, af5a34e6 and fab1e9df.
- **Open slots.** A confirmed deck with 1 known packet has an open slot. The test counts a
  packet in that slot as unconfirmed, not as extra.
- **No tie rule.** A tie of 2 fill-in packets still goes to the first name. A tie rule by
  packet frequency moved hundreds of decks (Leader 1,011 to 1,549) for a change of 1 confirmed
  deck either way. The confirmed decks cannot tell the tie rules apart.

## Enrichment table and spread (2026-12-09)

### The enrichment table

Run `kfdata packets -enrich "<packet>"` to see the cards of a packet. The command writes no
files. It compares 3 groups of decks. Each group has only the decks with the house of the
packet, and a card counts only with a copy in that house:

- The packet decks: the decks of the rules and the confirmed decks.
- The base: all the other decks. A deck with a titular fill-in or with 1 packet stays in the
  base.
- The open decks: the decks with 1 packet.

For each card, the table gives the share in each group, the lift, and the 2-proportion z-score
against the base. A packet takes slots of its house, so a normal card of the house is in fewer
packet decks than base decks. The dilution is the median lift of the common cards (base share
10% or more) that no packet has a row for. The adjusted z-score compares the packet share with
the base share times the dilution. "Brought" estimates the share of the packet decks where the
packet brings the card. The shared-card check gives the share of a card in the decks of this
packet without the other packet, and in the decks of the other packet without this packet.

Options:

- `-enrich-house <house>` or `-enrich-house any` sets the house.
- `-enrich-copies 2` counts a card only with 2 or more copies.
- `-enrich-min` and `-enrich-top` set the least count and the number of rows.

### Total Exhaustion

The dilution of Total Exhaustion is 0.79. The table is from before the new rows. Common
Unfathomable cards have a small lift, but a
high adjusted z-score:

| Card                  | Packet decks | Base | Adjusted z | Brought | Open decks (of 7) |
| --------------------- | -----------: | ---: | ---------: | ------: | ----------------: |
| Call of the Void      |          48% |  36% |        7.2 |     27% |                 5 |
| Hukaru Icefin         |          23% |  15% |        6.0 |     13% |                 3 |
| Giltspine Netcaster   |          42% |  38% |        4.4 |     17% |                 3 |
| Storm Surge           |          25% |  34% |       -0.7 |      0% |                 2 |
| Sleep with the Fishes |          30% |  15% |        9.4 |     21% |                 2 |
| Dirge of the Deep     |          28% |  15% |        8.5 |     18% |                 3 |

- Call of the Void, Hukaru Icefin and Giltspine Netcaster are weak rows now. Storm Surge is not
  enriched. With 2 or more copies, no card is enriched more than with 1 copy.
- Weak cards count only for a fill-in now (`card.PacketCard.FillOnly`). Before, the weak cards
  and a strong core card made 1.00 and gave a third packet: the new rows gave 6 to 17 more decks
  with 3 packets. Weak cards also do not win a slot from another fill-in packet.
- Result: 1-packet decks 17 to 12, 3-packet decks 205 to 204, 7 decks change, precision 0.925
  and recall 0.948 do not change. Resolved: 0421e364, 6a016d3b, 7b86b5f9, 9663aec9, be927664.
- Still at 1 packet: caa4f784 (Dirge of the Deep, Sleep with the Fishes, Giltspine Netcaster
  and Hukaru Icefin, but no core or pool card), and f7884e54 (no Total Exhaustion card).
- Tangaika brings legacy copies of Nightmare Inducer, Frigorific Rod and Echo Pearl. The
  confirmed deck e45b5e87 (Tangaika and Leader) has a legacy Frigorific Rod. 27% of the
  Tangaika decks have a legacy Total Exhaustion card. No other deck has one, except the decks
  of Total Exhaustion and Antiquities Dealer. So these 3 cards are not 100% Total Exhaustion
  in a Tangaika deck. 78 decks have both packets now; no confirmed deck has both.

### Shadows Weapons gives way to the vault

Only 2 of the 309 decks with Dark Æmber Vault in Shadows have Miasma Bomb, Longfused Mines or
Spike Trap, against 17% of the Shadows decks without the vault. So 2 packets do not share
Shadows. Shadows Weapons has the house Shadows now, and it gives way to the vault in Shadows.
This changes 1 deck: 5f3a9fa1 gets Dark Æmber Vault and Star Alliance Laws (2 Ceaseforge).

### The spread

Run `kfdata packets -spread` to compare the rules with a second method. A pod is the cards of
one house of a deck. The spread starts from seeds: the confirmed decks, and the pods where a
rule model has a score of 1.0 or more. Then it learns the enriched cards of each packet from
its pods, and assigns the most certain free pods first, a batch at a time, until each deck has
2 packets. The test uses 5 folds: the confirmed decks of a fold are not seeds.

| Seed score | Rule weight | Same packets as the rules | Precision | Recall |
| ---------: | ----------: | ------------------------: | --------: | -----: |
|        1.5 |           2 |                     64.7% |     0.855 |  0.855 |
|        1.0 |           2 |                     70.9% |     0.867 |  0.867 |
|        1.5 |           4 |                     68.3% |     0.879 |  0.879 |
|        1.0 |           4 |                     74.3% |     0.887 |  0.887 |
|        1.0 |           8 |                     77.3% |     0.895 |  0.895 |
| The rules  |             |                           |     0.925 |  0.948 |

- The spread is worse than the rules. Its precision and recall are the same, because it
  gives each deck 2 packets. The default is seed score 1.0 and rule weight 8.
- Use it to find pool cards. Examples of its proposals: Tangaika gets Nightmare Inducer,
  Frigorific Rod and Echo Pearl (see above); Dark Æmber Vault gets Citizen Shrix and
  Professor Terato; Mars Abduction gets Curse of Disappearances (lift 15); Data Forge gets
  Hysteria (lift 26); Bot Team gets Shard of Knowledge (lift 7).
- The spread gives Bot Team 84 decks, against 342 of the rules. Check Bot Team first.

## Next steps

1. Ask the owners of the decks with 4 packets, with Shards and with Grey Monks (the
   temporary names) for the reference card text.
2. Ask the owners of decks with Scrivener Favian and fewer than 2 packets for Capture Chaos.
   Bonus icons add nothing over Favian.
3. After the sites read the rule models (keyforge-data v1.101 or later), drop the naive Bayes
   fields from `card.Packet`.
4. Add the answers to `confirmed.tsv`, and run `kfdata packets` again.

## Enrichment pass and Leader group (2026-12-11)

`kfdata packets -enrich` ran for each packet on the 2026-12-11 index (7,404 decks). The
changes:

- New weak rows: Bot Team (Helper Bot, which is Momo, and Doc Bookton), Mars Abduction (Curse
  of Disappearances, Scoop Up, Uxlyx the Zookeeper, Glimmerspore), Blorb Hive (Ironyx
  Banner, Nyyon Outpost, Ironyx Vatminder, Space Invaders, Clone Home).
- Data Forge: Hysteria is a core card. Dino-Bot, Lyco-Bot, Infomorph, Dæmo-Bot and Umbra-Bot
  are pool cards.
- Member rows for the cards that a packet always brings: Niffle Ape (Niffle Kong) and
  Gizelhart's Zealot (Gizelhart's Legacy).
- Ignore rows for the cards of the other Unfathomable packet: Total Exhaustion and Tangaika are
  often in the same decks, so each one's cards look enriched in the other.
- Exchange Officer and Shards need no house: the Exchange Officer card, or 2 different shards
  of any house, are the packet.
- Leader is a group of 9 packets, one for each leader ("Leader: Lord Invidius"). A
  confirmation that says "Leader" gets the leader that the deck has.
- The `analysis` note marks are removed: all rows are reviewed.

With these rules: precision 0.917, recall 0.942 (before: 0.924, 0.946). Two confirmed decks
changed. 7a6c72d6 has Saurus Rex and Eldest Bear but only 1 Leader confirmation. 90acaf96 has 2
Leader confirmations, but the rules give it Batariel the Grey instead of Leader: Mad Prophet
Gizelhart.

## Total Exhaustion and Tangaika split (2026-12-12)

A reader asked why Primordial Vault showed with Total Exhaustion, and if Scoop Up belongs to
Mars Abduction or to Memrox the Red.

Tangaika, Cultist and Primordial Vault are always together: each is in the same 283
Unfathomable pods. In the Tangaika pods without a Total Exhaustion core card, the Total
Exhaustion cards are 3 to 18 times as frequent as in the Unfathomable pods with neither
packet:

| Card                 | Tangaika pods, no other TE core | Neither | TE pods (2+ other core) |
| -------------------- | ------------------------------: | ------: | ----------------------: |
| Nightmare Inducer    |                            9.5% |    1.6% |                   21.8% |
| Echo Pearl           |                            8.4% |    1.3% |                   16.4% |
| Frigorific Rod       |                           12.4% |    0.7% |                   26.3% |
| Sibyl Waimare        |                           15.7% |    2.5% |                   20.0% |
| The Chosen One       |                           15.0% |    2.8% |                   21.1% |
| Deep Priest Glebe    |                           13.1% |    3.1% |                   20.0% |
| Sobogg’s Thingamabob |                            9.8% |    2.8% |                   24.2% |

Nightmare Inducer, Echo Pearl and Frigorific Rod are always legacy copies, and only a packet
brings a legacy copy. The pod packets bring cards of their home house, so Tangaika brings these
cards. The rules gave 37 decks both packets, 33 of them in the same Unfathomable pod.

The house rule is narrow. Only the 5 packets with a House give way, and only to the 2 pod
packets (Dark Æmber Vault, Tangaika). The data suggests a general rule, with Exchange Officer
in Star Alliance (it is always a maverick in another house):

- Of the 95 confirmed decks with 2 packets and 1 house for each anchor, 4 have both packets in
  one house by the deck houses. All 4 have Exchange Officer (with Antiquities Dealer, Revna
  Starsong and Total Exhaustion twice). With Exchange Officer in Star Alliance, 0 have.
- Of the 141 decks with sure anchors of 2 packets, 0 have both in one house.
- Packet-only cards with weight 0.5 or more put 2 packets in one house in 151 decks. Most are
  cards that one packet brings into the house of another: Maleficorn and Hystricog with
  Keyfrog in Untamed (Auto-Frog and Dis Damage, 74), and Poke, Infomorph and Chronus with Data
  Forge in Logos (Data Forge with Precision Exploiters 28 and Logos Draw-ma 31).
- The check of 2026-12-04 (above) found 6.7% of the rule decks with both anchors in one house.
  Those anchors also come without the packet, so the check is weaker.

Changes:

- Total Exhaustion has the house unfathomable, and Tangaika is a pod. Total Exhaustion gives
  way to the Tangaika pod (`yields`).
- The 7 cards above are Tangaika member rows. The ignore rows go.
- Scoop Up is a Mars Abduction member row, not a weak row. The dataset deck rule "Memrox the
  Red: Always with Scoop Up" brings it: it is in 100% of the Mars pods with Memrox, also in
  the 259 pods without another Mars Abduction card.

Result: precision 0.917 to 0.928, recall 0.942 to 0.950. Decks with Total Exhaustion and
Tangaika go from 37 to 0, decks with 3 packets from 207 to 166, decks with 4 packets from 9
to 8, and 54 decks change. The member rows change no packet of a deck.

## Shard confirmed, and double packets (2026-12-20)

The reference card of The Acidic Speaker Actor of Citilium
(<https://decks.keyforge.cards/d/cb56138d-5d09-44f0-8692-f05a60c1be2e>) says only Shard: "This
deck contains the mysterious shards." The deck has Shard of Pain (Dis) and Shard of Hate (Mars).
The rules gave it Shards and Mars Abduction (0.75).

- The temporary name Shards becomes Shard, with the description of the card.
- `confirmed.tsv` has the deck twice with Shard, like the "Leader, Leader" deck.
- Shard is the only packet on the card, so a deck with no other packet has Shard twice. The new
  `double` column of `packet-list.tsv` marks it (`card.Packet.Double`, step 4 of
  `DeckPackets`, before the last-resort packet).
- The per-house `max` rule cannot do it. Every one of the 51 shard decks has 2 or 3 different
  shards, each in its own house, so `max` 2 would give all of them Shard twice.

Result on the deck index of 2026-12-20 (7,442 decks): 8 decks change. The 7 decks with only
Shard get Shard twice. 5b9090c8 (Knottiimir of the Antagonizer’s Grounds) gets Shard twice in
place of the last-resort Capture Chaos. Precision stays 0.931, recall 0.951 to 0.952.

The confirmed deck had a weak second packet (Mars Abduction 0.75), and so do 22 of the other
shard decks (Bot Team 8, Brobnar Weapons 4, Mars Abduction 2, others 1 or 2). See "Double Shard
over a weak packet (2026-12-20)".

The review pages (`tmp/packets/review-*-packets.md`) now mark a packet "required" when the deck
has a sure anchor of it, such as Rocket Boots for Rocket Tezzy.

## Double Shard over a weak packet (2026-12-20)

Question: is a weak second packet in a shard deck real, or chance next to a double Shard?

- **Not every Shard deck is double.** 17 of the 51 shard decks have a second packet with a
  score of 1.5 or more (chance gives that in about 2% of decks). 3 have the Keyraken house and
  1 has the sure anchor Hastatus Raptor.
- **Chance packets.** In the 2,442 decks with 2 distinct packets of 1.5 or more and no Shard,
  remove the cards of one packet and run `DeckPackets` again: 43.5% get a chance packet, and
  89% of those score 0.75. If no shard deck had a real second packet, about 29 would have only
  Shard. 8 have only Shard, so about 14 are Shard-only, and about 6 of them got a chance packet.
- **The weak ones are weak for their packet.** Share of the other decks of the packet that score
  as low as the shard deck: Treachery 0.75 2.3%, Kelifi Dragon 0.75 3.4%, Precision Exploiters
  0.75 10.2%, Mars Abduction 0.75 20.7% (3 decks, the confirmed deck too), Total Exhaustion
  1.00 20.6%. Bot Team and Brobnar Weapons have a median of 0.75, so 0.75 is normal for them.
- **Bot Team is a Logos effect.** Its anchor Bot Bookton is in 38% of the Logos decks. All 9
  shard decks with Bot Team have Shard of Knowledge (Logos). In Logos decks Bot Team is 39% of
  shard decks against 21% of the others.
- **No shard count signal.** The confirmed deck has 2 shards; the Shard-only decks have 2 (5)
  or 3 (3). 10 of the 12 decks with 3 shards have Shard of Knowledge, against 13 of 39 with 2.
- In the confirmed decks, 50 of 60 packets with a score of 0.75 are correct.

Rule: each model has a Typical score, the 25th percentile (nearest rank) of the Score of the
decks with the packet (`card.Packet.Typical`). A Double packet comes twice if the other packet
of the deck scores below its Typical score and is not sure (step 4 of `DeckPackets`).
`Detect` gives the decks their packets, takes the Typical scores from them, and runs again.

Result: 7 decks get Shard twice in place of Mars Abduction (3), Precision Exploiters, Kelifi
Dragon, Treachery and Total Exhaustion. The confirmed deck now matches its card. Precision
0.931 and recall 0.952 stay; unconfirmed packets in confirmed decks go from 6 to 5.

## One-packet decks, a guess, and the 2 strongest (2026-12-20)

The 5 decks with 1 packet had no hidden card set: in each deck, no pair of cards outside the
packet rows comes together more than 1.4 times the chance rate (the packet anchors aside).

Each deck had partial evidence of a second packet. The share of the evidence in the decks of
the packet against the other decks with the house, and the packet's share of those decks:

| Deck | Packet | Evidence | Packet decks | Other decks | Estimate |
| ---- | ------ | -------- | -----------: | ----------: | -------: |
| 7494af97 (Varad) | Brobnar Weapons | The Big One | 14.9% | 1.6% | 76% |
| 8939882b (The Sins) | Sanctum Laws | Proclamation 346E | 51.1% | 2.1% | 67% |
| 99272d55 (Dis Damage) | Bot Team | Doc Bookton | 58.7% | 32.9% | 33% |
| caa4f784 (Molluscaller) | Total Exhaustion | 4 weak cards | 13.4% | 1.7% | 51% |
| f893ab66 (Auto-Frog) | Sanctum Laws | Proclamation 346E | 51.1% | 2.1% | 67% |

A double packet does not explain them. Draws with replacement give 2.17% of the decks the same
packet twice: about 91 decks with 1 packet after the chance fill-ins, against 5. The packet
cards of the 5 decks have normal copy counts (Varad 4, median 4; The Sins 3, median 4).

Changes:

- Proclamation 346E is a core row of Sanctum Laws, not a pool row. 11 decks change; the
  confirmed decks do not. An anchor row changed 15.
- 4 or more different weak cards of a packet add a core weight (`weakManyMin`, fill-in only).
  3 decks change: Total Exhaustion or Blorb Hive in place of Capture Chaos, and caa4f784.
- The Big One stays a pool row of Brobnar Weapons (an anchor row is a rejected idea).
- Step 6 of `DeckPackets`: a deck with 1 packet gets the best other packet (a guess). A tie
  goes to more evidence cards, so 1 weak card is enough. The statistics (enrichment,
  suggestions) use `card.StrictPackets`, without the guess.
- The 2 strongest: a deck with more than 2 candidates keeps 2 (`strongest`): a sure packet,
  then the most score over the typical score, then the best score. The confirmed decks never
  have more than 2 labels (128 have 2, 10 have 1). On the 5 confirmed decks with 3 or more
  candidates, the raw score keeps 8 of 9 labels, the score over the typical score 9 of 9. A tie
  by the typical score alone dropped Keyraken in af5a34e6 for Batariel the Grey, so the best
  score breaks the tie.
- The review pages show the decks by the number of candidates (`card.CandidatePackets`), with
  the dropped candidates and the guess marked.

Result: all 7,442 decks have 2 packets. Precision 0.931 to 0.948, recall 0.952 stays (extra 19
to 14). All 5 one-packet decks get the packet of the table above. A doubtful drop: c93e3861
(The Rajah of Gangadun) keeps Dark Æmber Vault and Logos Draw-ma and drops Molluscaller (2.00,
typical 2.25).

## Double Training Costs (2026-12-20)

The owner of 320e3dd5 (N. Y. Rarirate of the Truculent Coliseum) confirmed Training Costs
twice. The rules give Shard (1.00) and Training Costs (2.25).

- The deck has 1 Training Costs and 1 Bellatoran Warrior, as all 163 decks with Training Costs
  do. A double packet does not bring a second copy of its anchor.
- The deck has 2 Inspiring Oration. Copies do not show a double: Carotruth, the She-wolf of
  Computers has 2 Arm the Plebeians and a separate anchored packet.
- The deck has 2 shards (Knowledge, Hope) without the Shard packet. The confirmed Shard deck
  cb56138d also has 2 shards (Pain, Hate). So 2 shards do not tell Shard from chance.

A test made Training Costs a double packet (`double=yes`). 12 decks changed to Training Costs
twice, all with a weak second packet (0.50 to 1.25). 320e3dd5 did not change: Shard at 1.00 is
not below its typical score. The precision and the recall did not change. The change stays out:
it does not fix the confirmed deck, and nothing confirms the 12 decks. The confirmation is in
`confirmed.tsv`. The statistics count Training Costs in 320e3dd5 as found and Shard as
unconfirmed.
