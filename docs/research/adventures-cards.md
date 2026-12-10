# KeyForge Adventures and Vault Assault cards

Research of 2026-12-04. We processed the official print-and-play (PnP) PDFs
of the KeyForge Adventures and Vault Assault. This page lists the card
images that we have, and the cards that the user must still scan.

## Summary

- **Rise of the Keyraken:** we have all 26 card fronts of the adventure
  deck and both tide sides, at 300 dpi. Only The Keyraken (001) is missing.
- **Abyssal Conspiracy:** we have the tide card, the 9 locations and the 5
  seals, at 300 dpi. The 18 card fronts of the Conspiracy deck (015 to
  1) are missing, because we do not have the card pool PDF.
- **Vault Assault:** we have all 7 cards and the deck list card, at 600
  dpi. Nothing to scan. Since 2026-12-10 the 7 cards are in the public
  dataset (`Dataset.VaultAssault`, set code VA, `overrides/_vaultassault.json`).
- **Fall of the House Gormengeist, The Great Hunt and the Nightmare
  cards:** retail only, with no PnP. The user must scan all of them. No
  card list is available.
- **Storage:** the images and the manifest are in the private bucket at
  `gs://mklv-keyforge-cards/reference/pnp/`. Do not commit them to git.
- **Dataset:** we did not add these cards to the public dataset. See
  [Open decisions](#open-decisions).

## Sources

The PDFs are in `~/Downloads/KeyForge PnP/`. A copy of each usable PDF is
in `gs://mklv-keyforge-cards/reference/pnp/source/`.

| Product | PDF | Pages | Content | Status |
| --- | --- | --- | --- | --- |
| Rise of the Keyraken | `printableKeyracken.pdf` | 6 | 47 card images, 9 on each letter page | used: card pool |
| Rise of the Keyraken | `kf_adv_keyraken_tide.pdf` | 2 | High Tide and Low Tide | used |
| Rise of the Keyraken | `kf_adv_keyraken_card_backs.pdf` | 45 | 1 back, 45 times | used: 1 copy |
| Rise of the Keyraken | `kf_adv_keyraken_card_pool_compressed.pdf` | – | partial download (1 MiB) | not usable |
| Rise of the Keyraken | `kf_adv_keyraken_keyraken.pdf` | – | partial download (1 MiB of 47 MB) | not usable |
| Rise of the Keyraken | `kf_adv_rulebook_kr_compressed.pdf` | 6 | rulebook | not a card |
| Abyssal Conspiracy | `kf_adv_conspiracy_locations_compressed.pdf` | 9 | 9 locations | used |
| Abyssal Conspiracy | `kf_adv_conspiracy_seals.pdf` | 5 | 5 seals | used |
| Abyssal Conspiracy | `kf_adv_conspiracy_tide.pdf` | 2 | High Tide and Low Tide | used |
| Abyssal Conspiracy | `kf_adv_conspiracy_card_backs_compressed.pdf` | 57 | 5 different backs | used: 1 copy of each |
| Abyssal Conspiracy | `kf_adv_conspiracy_card_pool-compressed.pdf` | – | not available | missing |
| Abyssal Conspiracy | `kf_adv_rulebook_id_compressed.pdf` | 7 | rulebook | not a card |
| Adventures | `kf_adv_boss_creature_card_back_compressed.pdf` | 1 | back of The Keyraken (oversized) | used |
| Adventures | `kf_adv_card_connector.pdf` | 1 | card connector sheet | used |
| Vault Assault | `KF_Vault_Assault_Cards_PnP.pdf` | 9 | cover, deck list, VA01 to VA07 | used |

- The two Keyraken PDFs of exactly 1,048,576 bytes are cut-off downloads.
  The header of `kf_adv_keyraken_keyraken.pdf` gives a full size of 47 MB.
  Download them again if you need them. `printableKeyracken.pdf` has the
  full card pool, so only The Keyraken card is missing.
- The punchboard, the quickstart and the 4 Mass Mutation PnP decks were
  already processed. They are not in this page.

## Method

- **Extract:** `printableKeyracken.pdf` has one 750 x 1050 px image for
  each card (about 300 dpi). We extracted these images with `mutool
  extract`, so they are the original pixels.
- **Render:** the other Adventure PDFs put vector text over a raster card.
  We rendered each page with `mutool draw` at 304 dpi, which matches the
  embedded images (747 x 1057 px). The Vault Assault cards are vector cards
  with small raster art, so we rendered them at 600 dpi.
- **Identify:** we read the title and the card number of each image with
  the `tools/textocr` tool. Then we matched the title to the Archon Arcana
  sheets `kfa001` and `kfa002` (see [docs/sources.md](../sources.md)).
- **Backs:** we kept one copy of each different back. The pages of a back
  PDF that are the same image are one row in the manifest.

## What we have

The manifest `manifest.tsv` in the bucket has one row for each image:
product, card number, card, side, type, file, source PDF, page, width,
height, dpi and method. The bucket also has the reference card list
`archon-arcana-kfa-card-list.tsv`.

| Product | Bucket folder | Images | Size (px) | Resolution | Quality |
| --- | --- | --- | --- | --- | --- |
| Rise of the Keyraken | `rise-of-the-keyraken/` | 45 card fronts (26 cards, all copies), 2 tide sides | 750 x 1050 | 300 dpi | good, with bleed; slight JPEG softness |
| Rise of the Keyraken | `rise-of-the-keyraken/` | 2 tide sides (tide PDF), 1 card back | 749 x 1063 | 304 dpi | good, with bleed |
| Abyssal Conspiracy | `abyssal-conspiracy/` | 9 locations | 1060 x 748 | 304 dpi | good, landscape |
| Abyssal Conspiracy | `abyssal-conspiracy/` | 5 seals, 2 tide sides, 5 backs | 749 x 1063 | 304 dpi | good, with bleed |
| Adventures | `adventures-common/` | back of The Keyraken | 1064 x 1495 | 304 dpi | good, oversized card |
| Adventures | `adventures-common/` | card connector sheet | 2550 x 3300 | 300 dpi | letter page |
| Vault Assault | `vault-assault/` | 7 cards, cover, deck list | 1500 x 2100 | 600 dpi | very good, sharp vector text |

- The Keyraken copies are separate images. Some copies are not the same
  pixels, but they show the same card and print the same card number.
- The 3 location backs (A, B and C) and the seal back have no game text.
  So the locations and the seals need no back scan.
- 300 dpi is half of our scan resolution (600 dpi). It is 2.5 times the
  Master Vault card images (300 x 420). This is enough for the card
  pages. A 600 dpi scan of these cards is optional.

## Master Vault data

- Master Vault has no Adventure cards and no Vault Assault cards. Our
  dataset, the raw store and the overrides have none.
- **Exception:** Menagerie (expansion 722) has a deck house **Keyraken**
  with 27 cards, numbers 244 to 270. They are deck versions of the Rise of
  the Keyraken cards, for example Legendary Keyraken (244), Devour Whole
  (250) and Crushing Tentacle (261). Some names and texts are not the same
  as the Adventure cards (Crushing Arm became Crushing Tentacle). Master
  Vault has their card images. They do not replace the Adventure cards.
- Master Vault has no Abyssal Conspiracy cards. The Fuzzy Gruen, Murkens
  and other cards with the names of the evil twins are the normal deck
  cards, not the Evil Twin versions.

## Reference card lists

- **Rise of the Keyraken** and **Abyssal Conspiracy:** the Archon Arcana
  sheets `kfa001` (29 rows) and `kfa002` (34 rows) give the full card
  list, with the card numbers of each copy.
- **Fall of the House Gormengeist** and **The Great Hunt:** Archon Arcana
  has a short page for each Adventure, but no card list. The retail box
  lists give the counts only:
  - Gormengeist: 24 Mansion cards, 35 Adventure cards, 9 Archon Essence
    cards, 1 Amalgamator card, 1 Gormengeist Mansion card (70 cards).
  - The Great Hunt: 33 Stormkin Adventure cards, 8 Stormkin Renown cards,
    16 Skybeast cards, 10 Nantucket upgrade cards, 3 oversized cards (70
    cards).
- **Nightmare cards:** the retail Rise of the Keyraken and Abyssal
  Conspiracy boxes add Nightmare cards. We found no list and no count.
- **Vault Assault:** the deck list card gives VA01 to VA07. We have all 7.

## Scan list

These cards are not in a PnP PDF that we have. The user scans them. The
scanning guidance is the same as for the enhanced card scans: 600 dpi, the
legal size bed, 2 columns and 5 rows, and the check card (Virtuous Works
from Damlip, Spawn of Hurvhowh) in slot 1. See
[Scanning guidance](enhanced-card-images.md#scanning-guidance).

- "Count" is the number of copies in the box. Scan one copy of each card.
- "Bed/slot" is the place on the bed. Slot 1 is the check card.
- The rows with an unknown card list have no bed. Scan all their cards in
  box order, 9 cards for each bed. We identify them from the scans.

| # | Bed/slot | Product | Card | Number | Count | Why |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | `kfa002-bed-01`/2 | Abyssal Conspiracy | The Vaultbinder (artifact) | 015 | 1 | PnP missing |
| 2 | `kfa002-bed-01`/3 | Abyssal Conspiracy | Deep Prophecy | 016 to 018 | 3 | PnP missing |
| 3 | `kfa002-bed-01`/4 | Abyssal Conspiracy | Erratic Portal | 019, 020 | 2 | PnP missing |
| 4 | `kfa002-bed-01`/5 | Abyssal Conspiracy | Fiendish Undercurrents | 021 to 023 | 3 | PnP missing |
| 5 | `kfa002-bed-01`/6 | Abyssal Conspiracy | Hypnotic Chant | 024, 025 | 2 | PnP missing |
| 6 | `kfa002-bed-01`/7 | Abyssal Conspiracy | Sabotage | 026, 027 | 2 | PnP missing |
| 7 | `kfa002-bed-01`/8 | Abyssal Conspiracy | Sink to the Depths | 028, 029 | 2 | PnP missing |
| 8 | `kfa002-bed-01`/9 | Abyssal Conspiracy | Truths Uncovered | 030, 031 | 2 | PnP missing |
| 9 | `kfa002-bed-01`/10 | Abyssal Conspiracy | Frost Turret | 032 to 034 | 3 | PnP missing |
| 10 | `kfa002-bed-02`/2 | Abyssal Conspiracy | Riptide Turret | 035 to 037 | 3 | PnP missing |
| 11 | `kfa002-bed-02`/3 | Abyssal Conspiracy | Whirlpool Turret | 038 to 040 | 3 | PnP missing |
| 12 | `kfa002-bed-02`/4 | Abyssal Conspiracy | Deep Priest Anikava (Evil Twin) | 041, 042 | 2 | PnP missing |
| 13 | `kfa002-bed-02`/5 | Abyssal Conspiracy | Dr. Escotera (Evil Twin) | 043, 044 | 2 | PnP missing |
| 14 | `kfa002-bed-02`/6 | Abyssal Conspiracy | Fuzzy Gruen (Evil Twin) | 045 to 047 | 3 | PnP missing |
| 15 | `kfa002-bed-02`/7 | Abyssal Conspiracy | Murkens (Evil Twin) | 048 to 050 | 3 | PnP missing |
| 16 | `kfa002-bed-02`/8 | Abyssal Conspiracy | Scout Pete (Evil Twin) | 051 to 053 | 3 | PnP missing |
| 17 | `kfa002-bed-02`/9 | Abyssal Conspiracy | Senator Bracchus (Evil Twin) | 054, 055 | 2 | PnP missing |
| 18 | `kfa002-bed-02`/10 | Abyssal Conspiracy | Sir Marrows (Evil Twin) | 056, 057 | 2 | PnP missing |
| 19 | `kfa001-bed-01`/2 | Rise of the Keyraken | The Keyraken (oversized, front) | 001 | 1 | PnP missing (cut-off download) |
| 20 | – | Rise of the Keyraken | Nightmare cards | unknown | unknown | no PnP |
| 21 | – | Abyssal Conspiracy | Nightmare cards | unknown | unknown | no PnP |
| 22 | – | Fall of the House Gormengeist | all cards | unknown | 70 | no PnP |
| 23 | – | The Great Hunt | all cards, also the 3 oversized cards | unknown | 70 | no PnP |

- The Keyraken and the 3 oversized Great Hunt cards do not fit a slot of
  the 2 x 5 grid. Put each oversized card on its own bed with the check
  card. Its back (`boss-creature-back.png`) is in the bucket, so scan the
  front only.
- Scan both sides of a card only if the back has game text.
- Optional: scan the 26 Rise of the Keyraken fronts and the Abyssal
  Conspiracy locations, seals and tide card at 600 dpi. We have them at
  300 dpi from the PnP.
- File names: `kfa001-bed-NN.png`, `kfa002-bed-NN.png`, and for the other
  products `kfa003-bed-NN.png` (Gormengeist) and `kfa004-bed-NN.png`
  (The Great Hunt). Put the Nightmare cards on `kfa001-nightmare-bed-NN.png`
  and `kfa002-nightmare-bed-NN.png`.

## Open decisions

The user decided on 2026-12-10: Vault Assault uses the set code VA, the card
data can come from the Archon Arcana sheets, and the Adventures images use
the best art that we have. The Adventures wait for a later decision.

We did not add these cards to the public dataset. These decisions come
first:

1. **Set codes:** the codes for each product. Archon Arcana uses `KFA01`
   and `KFA02` (images `KFA01-001.png`). Gormengeist and The Great Hunt
   are probably `KFA03` and `KFA04`. Vault Assault needs a code too, for
   example `VA`.
2. **Card IDs:** these cards have no Master Vault card ID. Make our own
   stable IDs, for example from the set code and the card number. Decide
   how to show the copies (one card with a count, or one row for each card
   number).
3. **Where they show:** decide if the cards show on the Cards gallery, in
   their own section, or only on a separate Adventures page. They are not
   deck cards, so they must never show in deck search or in deck counts.
4. **Card types:** the Adventures add types that Master Vault does not
   have: Tide, Location, Seal, the boss creature, Title and Boon (Vault
   Assault). Decide if the query language gets these types.
5. **Card data:** the source of the text, the traits and the power. The
   Archon Arcana sheets have them, but the repository has no license. Use
   the sheets as a card list only, or type the data from the scans.
6. **Images:** the PnP images are FFG and Ghost Galaxy art. Decide if we
   publish them on the public image paths, and at what size.
7. **Menagerie Keyraken cards:** decide if a card page links the deck
   version (for example Crushing Tentacle) to the Adventure card (Crushing
   Arm).
