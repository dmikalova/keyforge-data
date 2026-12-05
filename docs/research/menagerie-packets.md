# Menagerie packets

Research of 2026-12-04. A Menagerie deck (Master Vault expansion 722) gets themed bundles of
cards, the packets. Master Vault does not list the packets. The raw deck object has no packet
field: it has only the name, the houses, the card IDs, the bonus icons and `set_era_cards`. This
page infers the packets from the card lists of all Menagerie decks. The dataset publishes the
packet models. The deck page, the deck list and the gallery card view show the packets of a
deck.

## Summary

Updated 2026-12-05.

- **Decks:** 7,364 Menagerie decks in the deck index of 2026-12-05, with 1,096 distinct cards
  (token creatures included).
- **Packets:** 57 known packets (44 with high confidence) and 4 proposed unknown packets.
  Capture Chaos has no model yet.
- **Held-out accuracy:** precision 0.875, recall 0.778 on 1 in 5 of the confirmed decks (the
  method did not see them).
- **Two per deck:** the strongly anchored packets agree with "2 per deck". Some weak pool
  packets (see below) also fire on decks that have 2 other packets.
- **Pool lists:** many packets are one anchor card and 1 to 3 cards from a list of cards that
  are not in the Menagerie pool. See "Theme check".
- **To look up:** Kaspara, Precision Exploiters and all unknown packets have no description.

## Files

- `packets`: the analyzer (statistics, seeds, blocks, iteration).
- `cmd/kfdata/packets.go`: the `kfdata packets` command.
- `sources/packets/confirmed.tsv`: the packets that a person confirmed, one row per deck and
  packet. The columns are packet, deck ID, description and guesses.
- `sources/packets/titular.tsv`: the titular packets.
- `sources/packets/curation.tsv`: the thematic check (cards taken out of a packet).
- `overrides/_threads.json`: the deck rules. The analysis adds the "Always" rules of the file to the
  rules of the dataset, for example Shadys and Purse-a-phone, which every deck of every set has
  together.
- `sources/packets/packets.json`: the proposal, one entry per packet.
- `overrides/_packets.json`: the published models of the known packets. `kfdata packets` writes
  it. Do not edit it.
- `tmp/packets/deck-packets.tsv`: one line per deck with the 2 packets and their scores. A score
  is the log odds: 0 is a posterior of 0.5, and 4.6 is 0.99.
- `tmp/packets/report.txt`: the full per-card statistics of each packet.
- `tmp/packets/packets.tsv`: one row per packet, for a spreadsheet: an empty Notes column, the
  name, description, confidence, decks, confirmed decks, and the anchor, core and optional
  cards with their deck counts.
- `tmp/packets/review-<n>-packets.tsv`: the decks with n confident packets, for each n that is
  not 2. Paste or import a file into Google Sheets. The Notes column is empty for your notes,
  and the Deck column links to the deck page. The other columns are the houses, the confident
  packets and the possible packets, with their log odds.
- `tmp/packets/ask.tsv`: the decks of a Decks of KeyForge export to ask about.

Run the analysis:

```sh
gsutil cp gs://mklv-keyforge-data/decks/index/<version>.kfdi.zst tmp/packets/index.kfdi.zst
go run ./cmd/kfdata packets -ask ~/Downloads/dok-decks-2026-12-04.csv
```

The first run writes the deck cache `tmp/packets/decks.jsonl`. Delete it to read a newer index.

## Trait features

A packet can pick its cards by trait, so that no single card is in all of its decks. Bräkken is
an example: Hallafest and 3 or 4 of the Bräkken giants. Each deck has a trait feature for each
trait that 3 or more of its card titles have (`trait:bräkken 3+`, `trait:bräkken 4+`).

- Only a packet whose name is the trait can use a trait feature. A common trait (alien, imp)
  otherwise looks like a packet because of the deck houses.
- A trait feature does not make a block, so it does not start an unknown packet.
- A card title matches a packet name without the plural ending: Moor Wolf matches Moor Wolves.

The published model has the trait features too: `card.PacketCard.Trait` and `Min`. Build a
`card.PacketDeck` with the titles and traits of the deck, and call `card.Packet.Has`.

## Publish

The raw data is in `sources/packets/`. The analysis makes the distilled data from it:

1. Edit `confirmed.tsv` or `curation.tsv`.
2. Run `go run ./cmd/kfdata packets`. It writes `packets.json` and `overrides/_packets.json`.
3. Run `mage dataset:distill`. The dataset gets a `packets` section (`card.Packet`).
4. Commit the files, then run `mage dataset:publish`.

The dataset has only the known packets. An unknown packet stays out until a person names it in
`confirmed.tsv`. A packet without a model (no labelled deck in the data) has only its name and
description, with the confidence `none`.

Each published packet is a naive Bayes model: a prior, and for each card the share of the packet
decks (`in`) and of the other decks (`out`) that have it. A deck has the packet if it has a
signature card and its log odds are 4.6 (a posterior of 0.99) or more. Use `card.Packet.Has` to
find the packets of a deck. `kfdata packets` checks that the published models give the counts of
the analysis, and warns if they do not.

In `packets.json`, each packet has a name, a description or null, the anchor, core and
optional cards with their statistics, the number of decks, the seed hits, a confidence and 5
example decks. Each card has `rate` (share of the packet decks), `base` (share of all decks),
`lift`, `q` (BH q-value), `purity` (share of the decks with the card that have the packet),
and the share of copies that are mavericks, legacies, or out of the card's own house.

## Method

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
- **Curation.** `curation.tsv` takes Miasma out of Shadows Weapons. Miasma is an action, not a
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

Updated 2026-12-05. Edict of Nerotaurus is now Saurian Laws. Flash Freeze and Deep Priest Glebe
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
- **Crocag Khawla Weiwnag** (token Æmberling): Norbyn's Cavern; suspicious Edict of Nerotaurus,
  Election. <https://decksofkeyforge.com/decks/779bded1-6c87-4f95-8f94-1baba4009ae7>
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
- **R. Wren, the Marketplace Spiritcaller** (token Senator): Precision Exploiters.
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

## Next steps

1. Add the pool feature to the models and measure it.
2. Get the user's approval of the deck rules above, then add them to `_threads.json`.
3. Look up the missing descriptions, Capture Chaos decks and the decks to ask about.
4. Add the answers to `confirmed.tsv` and run the analysis again.

## Titular packets (2026-12-05)

Some packets are one titular card that a deck can also get without the packet: the leaders,
Antiquities Dealer, and the gigantic creatures (Deusillus, Niffle Kong, Ultra Gravitron).
`sources/packets/titular.tsv` lists them, and the published model has `titular: true`.

- A deck has 2 packets. If a deck has 2 confident packets that are not titular, it does not get a
  titular packet. `card.DeckPackets` applies the rule for the sites, and `Result.Assigned` applies
  it in the analysis.
- Example: 42f7a620 (Keyraken + Shadows Weapons) has the Antiquities Dealer card and a maverick
  legacy artifact. Before the rule, Antiquities Dealer took the place of Shadows Weapons.
- Held-out result: recall 0.845 to 0.879, precision 0.875 to 0.911.
