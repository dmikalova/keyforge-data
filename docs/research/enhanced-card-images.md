# Enhanced card images

Research of 2026-12-04 for one request: show the bonus icons of a card copy
on the hover image of the deck page. The image must look like the printed
enhanced card, with perfect crops.

## Summary

- **Verdict: feasible.** All printed bonus icons sit in one column at the
  top left. The column has a fixed position and a fixed step on every card
  type and every set that we measured.
- **Recommended approach:** compose the image in Go on the server, with one
  sprite sheet and one layout table. Cache the result by card image and icon
  signature. See [Approach](#approach).
- **Scans:** 28 cards from 21 of your decks cover every bonus kind,
  every house bonus that your decks have, the stack sizes 1 to 4, printed
  Æmber 1 to 4 under enhancements, and 4 frame eras. 4 more cards from 1 deck
  (in the 28) give clean printed Æmber columns. 22 more cards from 15 decks
  (8 of them new) give the house ribbons: a clean ribbon for each of the 18
  houses in your decks, and the maverick, anomaly, evil twin and gigantic
  variations. Total: 50 cards from 29 decks, on 7 scanner beds. See
  [Scan list](#scan-list).
- **KeyForge Adventures:** we do not have these cards anywhere. Master Vault
  does not have them. The Archon Arcana sheets give the card lists: 29 card
  fronts for Rise of the Keyraken and 34 for Abyssal Conspiracy. See
  [KeyForge Adventures](#keyforge-adventures).
- **Two findings in our code:**
  - The deck index keeps the bonus icons as one bitmap per kind. It loses the
    Master Vault order of the icons of a copy. The deck page shows them in
    the alphabetical order of the Master Vault values.
  - The deck page shows `?` for the `power` bonus icon. `bonusLabels` in
    keyforge-decks `internal/web/icons.go` has no `power` entry, but
    `assets/icons/bonus/power.svg` exists.

## Keyteki

Source: <https://github.com/keyteki/keyteki> at commit `02c8840` (2026-12-03).
The license is AGPL-3.0. We can learn from the method. Do not copy its code or
its image files into our repositories.

### How it works

- `client/Components/GameBoard/CardImage.jsx` draws a card on a fabric.js
  canvas when the card has enhancements, is a maverick or anomaly, or is in
  play. Otherwise it shows the plain image.
- `buildCard` in `client/archonMaker.js` draws on a 300 x 420 canvas, the size
  of the card images:
  1. It draws the card image.
  2. For a maverick, an anomaly or a houseless card, it draws a house corner
     image. A 90 x 84 variant includes one Æmber pip on a house ribbon
     (`maverick/maverick-<house>-amber.png`).
  3. It draws a "base" plate: `enhancements/base-<n>.png`, n = 1 to 5. The
     plate is 32 px wide and 52, 87, 120, 154 or 188 px high. It is a dark
     blue plate with electric lines. It is the same for all houses.
  4. It draws one 32 x 32 pip per enhancement on the plate.
- Positions:
  - Plate: `left = 14`, `top = 59 + 30 * printedAmber`.
  - Pip `i`: `left = 21`, `top = plateTop + 10 + 31 * i`.
  - So the pip centre is at about x = 37, y = 85 + 30a + 31i.
- Pip art: `amber`, `capture`, `damage`, `draw`, `discard`, `power`, and one
  house-colored disc for each of the 15 houses (`enhancements/<house>.png`).
- Gigantic cards: for the half images, it turns the plate 90 degrees and runs
  it along the top edge.

### Limits

- The pips are 32 px raster images. They are soft at a larger hover size.
- The step is 30 px for printed Æmber and 31 px for pips. The printed step is
  about 32 px (see [Geometry](#geometry)). The error grows down the column.
- It draws the pips in the order of the enhancement list, after the printed
  Æmber. It does not put house bonus icons first. It does not move the printed
  Æmber down.
- It draws at most 5 enhancements.
- The plate is one generic image. It is not a crop of a real enhanced card.

## Geometry

### Measurements

We measured the cards in `gs://mklv-keyforge-cards-public/images/cards/`. The
images are 300 x 420 px. These are the sizes of the Master Vault originals.
The units below are pixels of a 300 x 420 image.

| Card | Set | Type | Printed Æmber | Pip centres (y) |
| --- | --- | --- | --- | --- |
| Anger | CotA | action | 1 | 79 |
| Break-key | MM | action | 1 | 80 |
| Barehanded | WoE | action | 1 | 80 |
| Art Project | DM | action | 1 | 80 |
| Pax Sauriana | WoE | action | 2 | 80, 114 |
| Ritual of Tognath | MM | action | 3 | 80, 113, 145 |
| Fertility Chant | CotA | action | 4 | 80, 113, 145, 176 |
| Autocannon | CotA | artifact | 1 | 79 |
| Annihilation Ritual | PV | artifact | 1 | 80 |
| Timetraveller | AoA | creature | 1 | 80 |
| Pitlord | CotA | creature | 2 | 80, 113 |
| Reckless Experimentation | DT | upgrade | 1 | 80 |
| Strength Within | CC | upgrade | 1 | 80 |

The results:

- The pip centre is at x = 40 (0.133 of the width).
- The first pip centre is at y = 80 (0.190 of the height).
- The step is about 32 px (0.076 of the height): 80, 113, 145, 176.
- The gold core of a pip is about 27 px wide. With its dark outline it is
  about 34 px wide.
- The position is the same on creatures, actions, artifacts and upgrades, and
  in all eras from CotA to DM. On upgrades, the pip overlaps the left edge of
  the text box.

### Background of the column

- The printed Æmber pips sit on a **house-colored ribbon**. The ribbon starts
  under the house icon (y = 60) and ends with a chevron under the last pip.
  Its color is the house color: red for Brobnar, pink for Mars, teal for
  Saurian, and so on. Its length depends on the printed Æmber.
- A card without printed Æmber has no ribbon. The dark frame line runs down
  from the house icon.
- The Master Rulebook (v18.4, page 13, "Enhance") says that "bonus icons
  that have been added by enhance can be identified by the graphical element
  shown here". The text does not describe the element. Keyteki draws it as a
  dark blue plate. We could not confirm the real look from a source. The
  scans must confirm it.

### Order rule

- You report that house bonus icons are always first in the column. They
  come before the printed Æmber and push it down.
- Master Vault does not list the house first. Examples: Empathic Malice is
  `Damage, Ouboros, power`. Hoist Operations is `Draw, power, Unfathomable`.
  (This is the order on our deck page. It is the alphabetical order of the
  Master Vault values, see the finding above. The raw Master Vault order is in
  the raw deck records.)
- So the layout must sort the icons. Proposed column, top to bottom:
  1. The house bonus icons.
  2. The printed Æmber pips, on the house ribbon.
  3. The other enhancement pips, on the enhancement plate.
- Open question: the order of the other enhancement pips. It can be the
  Master Vault order or a fixed kind order. The multi-icon scans
  (Protective Playmate, The Grim Reaper, CPO Zytar, Sabotage Mission) answer
  it.

### Maximum number of icons

- In your 1678 decks, 7026 card copies are enhanced. The largest number of
  enhancement icons on one copy is 4 (9 copies).
- Printed Æmber goes up to 4.
- A card has at most 5 bonus icons in its column. The printed Æmber and the
  enhancement icons count together. For example, Fertility Chant has 4
  printed Æmber, so it can have only 1 enhancement icon.
- At the 32 px step, the fifth icon centre is at y = 208. Plan the layout
  for up to 5 icons. Treat data with more than 5 icons as an error.

### Bonus kinds

From the Master Vault deck data (`bonus_icons`) and the deck index:

| Kind | Master Vault value | Sets with it in your decks |
| --- | --- | --- |
| Æmber | `amber` | MM and later |
| Capture | `capture` | MM and later |
| Damage | `damage` | MM and later |
| Draw | `draw` | MM and later |
| Discard | `discard` | MM and later |
| +1 power | `power` | DM only (345 copies) |
| House | the house name, for example `star alliance` | AS, PV, CC, DM, VM26 (704 copies) |

House bonus icons in your decks: Brobnar, Dis, Ekwidon, Geistoid, Logos,
Mars, Ouboros, Redemption, Sanctum, Saurian, Shadows, Skyborn, Star
Alliance, Unfathomable and Untamed. We found none for Elders, Ironyx Rebels
or Keyraken. No copy has more than one house bonus icon.

## Approach

### What to build

- A **sprite sheet**, cut from the scans:
  - 1 pip for each kind: Æmber, capture, damage, draw, discard, power.
  - 1 house bonus icon for each house.
  - The enhancement plate in 3 parts: top cap, 1 repeat segment, bottom cap.
    Then one sprite set draws any stack length.
  - The printed Æmber pip, without background.
  - The house ribbon in 3 parts for each house: top, 1 segment, chevron end.
    The base card images give these parts at 300 x 420 for every house. The
    scans give them at a higher resolution.
  - An alpha mask for each part, so the edges are clean.
- A **layout table**: the column x, the first y, the step, the plate offsets,
  and the gigantic-card rule. Our measurements show one table for all types
  and eras. Keep a per-type override in case a scan shows a difference.

### How to compose

- **No house bonus:** keep the base image as it is. Draw the plate and the
  pips under the printed Æmber, at `y = 80 + 32 * (printed + i)`.
- **House bonus:** draw the full new column over the old one: the house icon,
  then a new ribbon with the printed Æmber pips, then the plate. The new
  column starts at the same top and is always longer than the old ribbon.
  So it covers the old ribbon fully. We do not need to cut the printed Æmber
  out of the base image, and we do not need to restore art under it.
- So: redraw the printed Æmber from a sprite. Do not crop it from each card.

### Browser or server

| | Browser (canvas) | Server (Go, cached) |
| --- | --- | --- |
| Code | New JavaScript in `decks.js`. The sites use Go, templ and Datastar, with little JavaScript. | Go package, next to the decklist image code in keyforge-ui |
| Reuse | Hover only | Hover, `decklist.png`, gallery, Discord bot, social previews |
| Cost | No server cost | One render per new signature, then a cache hit |
| Cache key | Not needed | Card image + icon signature, for example `dm/037?h=unfathomable&p=1&e=draw,power`. Many decks share a signature. |
| Image format | The browser handles it | PNG is about 240 KB. JPEG at quality 90 is about 40 KB. A pure-Go WebP encoder is lossless only. |
| Risk | A canvas readback of a bucket image needs CORS. Drawing alone does not. | A render bug needs a cache purge. Add a layout version to the key. |

**Recommendation: server-side Go.** One implementation serves every place
that shows a card. The decklist image already renders in Go. The hover then
only changes `data-img` to the composed image URL. Keep the sprite sheet and
the layout table as data (PNG + JSON in `assets/`), so a browser version can
use the same data later.

### Data that the composer needs

- The icons of each copy: the deck index has them, by kind.
- The order: if the scans show that the print uses the Master Vault order
  for the non-house pips, the index must keep that order. Today it does not.

## Scan list

Pull these cards. "Icons" is the enhancement icons of the copy. For a deck
with more copies of the card, pull the copy with these icons. The `#` gives
the place on the scanner bed, in reading order.

### House bonus icons (1 per house)

| # | Deck | Card | Set | Printed Æmber | Icons |
| --- | --- | --- | --- | --- | --- |
| 1 | [Extavour, the Borrower of Earthkenny](https://decks.keyforge.cards/d/6a7e09a7-c1dd-43d6-a234-93101ef777d8) | Sandwyrm | AS | 2 | Brobnar, capture |
| 2 | same deck | Wind Shield (upgrade) | AS | 1 | Ekwidon, damage |
| 3 | same deck | Dreadstarr the Lone | AS | 0 | Mars |
| 4 | [Björk of Noctistore Aqueduct](https://decks.keyforge.cards/d/18a20676-67ef-4fc5-bc45-cab75d0522e5) | Weigh the Anchor | AS | 1 | Dis, damage, discard |
| 5 | [Collingwood, the Thegn of Federations](https://decks.keyforge.cards/d/2d30e634-46d6-4013-9b56-6a39fd883949) | Infinity Strop | AS | 1 | Geistoid, capture |
| 6 | [Stroehmbum, Laboratory Guardian](https://decks.keyforge.cards/d/0b30869e-04d3-4090-9d72-c4cf4a11ebf3) | Haunting Deck | AS | 1 | Logos, discard |
| 7 | [The Judge that Stands on Notion](https://decks.keyforge.cards/d/0425f414-d82c-46cc-8ef9-66f4eccb8d71) | Empathic Malice | DM | 0 | Ouboros, damage, power |
| 8 | same deck | Transmutation | DM | 1 | Ouboros |
| 9 | [Arnvid, the Lord of Canggrave](https://decks.keyforge.cards/d/ad662afe-642e-47cc-b6f5-ebd5d6176915) | Sedimentary Nap | PV | 1 | Redemption, discard |
| 10 | [The Demon that Preaches for Chains](https://decks.keyforge.cards/d/d532cee7-106e-4ced-8edd-0c3f7e0f6922) | Ritual of Tognath | CC | 3 | Sanctum |
| 11 | [Bastcrypt of the Merchant’s Heath](https://decks.keyforge.cards/d/903d9e13-6441-430a-bda3-7e1fe6f22866) | Word of Returning | PV | 1 | Saurian, draw |
| 12 | [Titan Chan of Blankmars](https://decks.keyforge.cards/d/b81c3faa-f3a8-4230-be55-7159fddcebf9) | Further Investigations | PV | 1 | Shadows, damage |
| 13 | [The Advanced Seneschal of Inneruk](https://decks.keyforge.cards/d/847ad6d8-78fd-4280-a64d-33a846d9f94a) | Radix of Suffering (artifact) | CC | 1 | Skyborn, Æmber |
| 14 | [Arnkatla “Hornnose” Xieen](https://decks.keyforge.cards/d/f75fc512-afbe-45cc-bcc6-2042ba43cd46) | Lifeward (artifact) | PV | 1 | Star Alliance, damage |
| 15 | [Wolf Stanley Ruingust](https://decks.keyforge.cards/d/c4b7a131-03c9-4814-8fb8-dbca5f8804c5) | Hoist Operations | DM | 1 | Unfathomable, draw, power |
| 16 | [Shyxh “Bully” Gutveakh](https://decks.keyforge.cards/d/b76fdd62-736f-4b40-be82-f8df0e1986fa) | Hamstrung | PV | 1 | Untamed, draw |

These 16 cards also show the push-down rule with 0, 1, 2 and 3 printed
Æmber (cards 3, 8, 1 and 10).

### Bonus kinds, stack sizes and eras

| # | Deck | Card | Set | Printed Æmber | Icons |
| --- | --- | --- | --- | --- | --- |
| 17 | [Giselle l'électrique](https://decks.keyforge.cards/d/15b3d524-1348-4bc2-89f4-4638ab9fccd7) | Seeker of Truth | MM | 0 | Æmber, capture, damage |
| 18 | [Papon of Wickermoor Steeple](https://decks.keyforge.cards/d/9cdda99e-a48a-4c49-a280-d9821ecd38a3) | CPO Zytar | WoE | 0 | Æmber, damage, draw, draw |
| 19 | [The Bandit that Interests Commitment](https://decks.keyforge.cards/d/65f871b2-4bd9-479e-93ea-9bbd1fc887e9) | The Grim Reaper | GR | 0 | capture, damage, damage, discard |
| 20 | [M. Trebellius, the Beach Cultist](https://decks.keyforge.cards/d/0ea4e41e-244a-4ac3-9d78-c27424b632f8) | Protective Playmate (the copy with 4 icons) | DM | 0 | capture, draw, draw, power |
| 21 | [Lifesculptor David Mikalova](https://decks.keyforge.cards/d/c72d9dad-a5e9-4edc-919b-83246544aa82) | Sabotage Mission | GR | 1 | capture, capture, discard, draw |
| 22 | [A. Blaze, Skullchapel’s Solid Mutant](https://decks.keyforge.cards/d/8714a879-58e9-4eee-9a80-33979de7d70a) | Fertility Chant | MM | 4 | capture |
| 23 | [Arturo the Microscopic](https://decks.keyforge.cards/d/d2182396-291c-44ee-870a-72ad6b072207) | Pax Sauriana | WoE | 2 | damage |
| 24 | [Björk of Noctistore Aqueduct](https://decks.keyforge.cards/d/18a20676-67ef-4fc5-bc45-cab75d0522e5) | A Gift of Æmber | AS | 1 | Æmber, discard, draw |

Coverage of cards 1 to 24:

- Every kind on at least 3 houses and 2 eras. This shows if the plate or the
  pips change with the house or the era.
- Stack sizes 1, 2, 3 and 4 on 0 printed Æmber (cards 3, 8, 17, 18, 19, 20).
- Enhancements under 1, 2 and 4 printed Æmber (cards 21, 23, 22).
- All card types: creature, action, artifact, upgrade.
- Eras: MM, WoE, GR, AS, PV, CC, DM. DT and ToC are not in the list. Add a
  card from them only if the eras in the list differ.

### Clean printed Æmber columns

One deck has a non-enhanced card for each printed Æmber count:
[Lilod, the Only Accountant](https://decks.keyforge.cards/d/40e17a33-a99e-45d4-9e20-7b4c430027db) (DT).

| # | Card | Printed Æmber |
| --- | --- | --- |
| 25 | Redhand Registry | 1 |
| 26 | Deepwater Gruen | 2 |
| 27 | Strange Ordination | 3 |
| 28 | Fertility Chant | 4 |

### House ribbons

Decision 3 adds the house ribbons. The cards below have printed Æmber and no
enhancement, so the ribbon is clean. Cards 25 (Sanctum) and 26 (Untamed)
already give a clean ribbon for those 2 houses.

| # | Deck | Card | Set | House | Printed Æmber |
| --- | --- | --- | --- | --- | --- |
| 29 | [Extavour, the Borrower of Earthkenny](https://decks.keyforge.cards/d/6a7e09a7-c1dd-43d6-a234-93101ef777d8) | Cacophonous Riot | AS | Brobnar | 1 |
| 30 | [Björk of Noctistore Aqueduct](https://decks.keyforge.cards/d/18a20676-67ef-4fc5-bc45-cab75d0522e5) | Clipped Wings | AS | Dis | 1 |
| 31 | [Extavour, the Borrower of Earthkenny](https://decks.keyforge.cards/d/6a7e09a7-c1dd-43d6-a234-93101ef777d8) | Fortune Reverser | AS | Ekwidon | 1 |
| 32 | [Greasy Elder Logician](https://decks.keyforge.cards/d/712d857c-7c7d-4558-8e7b-8001d08821bd) | Deep Probe | MCW | Elders | 1 |
| 33 | [The Judge that Stands on Notion](https://decks.keyforge.cards/d/0425f414-d82c-46cc-8ef9-66f4eccb8d71) | Crepuscular Rays | DM | Geistoid | 1 |
| 34 | [The Ironyx Rookie of Capital](https://decks.keyforge.cards/d/a05f08bd-9d17-4626-83c9-afe27778ba15) | Ironyx Propaganda (upgrade) | MCW | Ironyx Rebels | 1 |
| 35 | [Marino R. Hammerglare, Junior](https://decks.keyforge.cards/d/42f7a620-5ce3-404e-bb45-41fae9de78a1) | Defend the Keyraken! | Men | Keyraken | 1 |
| 36 | [Björk of Noctistore Aqueduct](https://decks.keyforge.cards/d/18a20676-67ef-4fc5-bc45-cab75d0522e5) | Connectome Transfer | AS | Logos | 1 |
| 37 | [The Judge that Stands on Notion](https://decks.keyforge.cards/d/0425f414-d82c-46cc-8ef9-66f4eccb8d71) | Orbital Bombardment | DM | Mars | 1 |
| 38 | same deck | Arcane Relief | DM | Ouboros | 1 |
| 39 | [The Armored Champion of Bournestore](https://decks.keyforge.cards/d/76adf938-78eb-4bcb-ae86-d1667f832065) | Corrode | PV | Redemption | 1 |
| 40 | [A. Blaze, Skullchapel’s Solid Mutant](https://decks.keyforge.cards/d/8714a879-58e9-4eee-9a80-33979de7d70a) | Exile | MM | Saurian | 1 |
| 41 | [Wolf Stanley Ruingust](https://decks.keyforge.cards/d/c4b7a131-03c9-4814-8fb8-dbca5f8804c5) | Blank Check | DM | Shadows | 1 |
| 42 | [Björk of Noctistore Aqueduct](https://decks.keyforge.cards/d/18a20676-67ef-4fc5-bc45-cab75d0522e5) | Seeker Missiles | AS | Skyborn | 1 |
| 43 | [Lifesculptor David Mikalova](https://decks.keyforge.cards/d/c72d9dad-a5e9-4edc-919b-83246544aa82) | Survey | GR | Star Alliance | 1 |
| 44 | [Wolf Stanley Ruingust](https://decks.keyforge.cards/d/c4b7a131-03c9-4814-8fb8-dbca5f8804c5) | Brackish Shoreline | DM | Unfathomable | 1 |

With cards 25 and 26, this gives a clean ribbon for all 18 houses in your
decks.

### Ribbon variations

| # | Deck | Card | Set | House | Printed Æmber | Icons | Variation |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 45 | [Hagfhy Mora-Garcia, Harrier](https://decks.keyforge.cards/d/0b86f8f4-818c-465f-90a8-055029e17a54) | Hock | ToC | Untamed | 1 | none | Maverick (a Shadows card) |
| 46 | [Rivas the Terrible, the Mistress Abject](https://decks.keyforge.cards/d/5f451d64-b29c-4290-b09a-fc6a0823c100) | Caught You Napping | DM | Mars | 1 | damage | Maverick (a Shadows card), enhanced |
| 47 | [Papon of Wickermoor Steeple](https://decks.keyforge.cards/d/9cdda99e-a48a-4c49-a280-d9821ecd38a3) | Timequake | WoE | Ekwidon | 1 | none | Anomaly, legacy |
| 48 | [Evil Twin of Creeptoro Cyricallus, Rhetor](https://decks.keyforge.cards/d/169f7bbb-3ce3-4311-a695-de9c6bcdedd2) | Hobnobber – Evil Twin | DT | Shadows | 0 | capture | Evil twin frame, enhanced |
| 49 | [The Spirit who Angrily Fumes at Freedom](https://decks.keyforge.cards/d/431a8b35-ece5-4704-94e0-ba1c19866c3f) | Bawretchadontius (top half) | MoMu | Saurian | 0 | draw (on one half) | Gigantic, enhanced |
| 50 | same deck | Bawretchadontius (bottom half) | MoMu | Saurian | 0 | see card 49 | Gigantic |

- The ribbon under an enhancement is already in the list. Cards 1, 2, 4, 5, 6,
  8, 9, 10, 11, 12, 13, 14, 15, 16, 21, 22, 23 and 24 have printed Æmber and
  enhancement icons. They show it on 8 houses: Dis, Ekwidon, Geistoid, Logos,
  Mars, Saurian, Star Alliance and Untamed.
- Cards 48 to 50 have no printed Æmber, so they have no ribbon. They show
  the enhancement plate on the evil twin frame and on a gigantic card.
  Keyteki turns the plate on the gigantic halves. Pull both halves, because
  the deck data does not tell which half has the icon.
- We found no token creatures in the deck data. Token cards are not deck
  cards.

**After the scans:** make sure that the scans have each ribbon variation:

- the clean ribbon of each of the 18 houses,
- the ribbon under an enhancement,
- the maverick ribbon, without and with an enhancement,
- the anomaly ribbon,
- the enhancement plate on the evil twin frame and on a gigantic card.

If a variation is missing or is not clear, pull another card for it.

Total: 50 cards from 29 decks. That is 7 scanner beds of 8 cards. Bed 7 has
only cards 49 and 50.

### How we picked the cards

- The card list is from the Decks of KeyForge API, `POST /api/decks/filter`
  with `{"owner": "dmikalova"}`. It needs no login. It gave 1678 decks in 17
  pages of 100. The response gives the bonus counts of each copy, but not the
  order.
- For cards 1 to 28, we left out mavericks and anomalies. Their house corner
  is different. Cards 45 to 47 add them on purpose, for the ribbons.
- The printed Æmber is from our dataset.
- For the ribbon cards (29 to 50), we used the same 17 pages. We took a
  copy without enhancement, maverick, anomaly or legacy marks for the clean
  ribbons. Where we could, we took the card from a deck that is already in
  the list.

## KeyForge Adventures

### Status

- **Our dataset:** no. It has only the Master Vault sets.
- **Our bucket:** no. `images/cards/` has only the Master Vault sets and the
  `de` and `fr` folders.
- **Master Vault:** no. Adventure cards are not deck cards.
- **Keyteki:** no. It has no Adventures cards.
- **Archon Arcana:** yes, the card data and the images. The data is in two
  public Google Sheets, linked from `data/spreadsheets.json` of
  [archonarcanabots](https://github.com/blinkingline/archonarcanabots) as
  `kfa001` and `kfa002`. The images (`KFA01-001.png` and so on) are on the
  wiki. The wiki sends scripts to a human check, and the repository has no
  license. Use the sheets as a card list only.

### What a scan set needs

| Adventure | Sheet | Card fronts | Card numbers | Content |
| --- | --- | --- | --- | --- |
| Rise of the Keyraken | `kfa001` | 29 | 000 to 046 | High Tide / Low Tide card, The Keyraken, 6 creatures (arms and tentacles), 15 actions, 3 artifacts, 2 upgrades |
| Abyssal Conspiracy | `kfa002` | 34 | 000 to 057 | High Tide / Low Tide card, 9 locations, 5 seals, The Vaultbinder, 7 actions, 3 turrets, 7 evil twin creatures |

- Scan one copy of each card front: 29 + 34 = 63 scans. Many numbers are
  copies of one card (for example Devour Whole is 020, 021 and 022).
- Scan both sides of the double-sided cards: the tide cards, The Keyraken,
  and the locations and seals if their backs have game text.
- Some Adventures cards have printed bonus icons. The sheets have the
  `EnhanceAmber`, `EnhanceCapture`, `EnhanceDamage` and `EnhanceDraw`
  columns.
- We know of no other Adventure with a card list. Tell us if you have one.

## Scanning guidance

- **Resolution:** 600 dpi. A card (63 x 88 mm) becomes about 1490 x 2080 px.
  That is 5 times the 300 x 420 card images. Do not scan at a lower value.
  1200 dpi gives no better crops after we scale them down. A 600 dpi scan is
  about 2.5 times a 2x upscale (600 x 840) of the card images, so it is also
  enough as an upscaler reference. At 1200 dpi most flatbed scanners do not
  resolve more real detail. The scan then shows the print dot pattern, and
  the files are 4 times as large.
- **Color:** 24-bit color (48-bit if the scanner offers it). Use the same
  settings for every bed.
- **Turn off** auto exposure, auto color correction, sharpening, descreen,
  dust removal and the automatic crop. We need the same raw look for all beds.
  If the software resets the settings, save a profile.
- **File format:** PNG or TIFF. Do not use JPEG.
- **Cards:** take them out of the sleeves. Clean the glass. Put a heavy book
  on the lid if a card curls.
- **Layout:** 8 cards in 2 columns of 4, upright, face down, with about 5 mm
  between cards. Put the cards square to the edge of the glass. Put white
  paper behind them, because the card edges are dark.
- **Order:** put the cards in `#` order, in reading order (left to right,
  then down): bed 1 has #1 to #8, bed 2 has #9 to #16, and so on.
- **Check card:** put the same check card on each bed as a 9th card if it
  fits, so we can compare the color of the beds.
- **File names:** `enhanced-bed-01.png` to `enhanced-bed-07.png`. For
  Adventures: `kfa001-bed-01.png` and so on, with the cards in card number
  order. Put the files in `tmp/scans/` of keyforge-data, or tell us where they
  are.
- **Do not edit** the scans. We crop and straighten them in a script.

## Decisions

Decided on 2026-12-04.

1. **Where to compose:** in the browser. The number of bonus icon
   combinations has no practical limit, so a server cache does not help.
   The browser draws the sprites on the base card image.
2. **Order of the pips:** use the Master Vault order, because the order of
   the bonus icons matters. The house icon is always first, then the printed
   Æmber, then the other bonus icons. The deck index keeps the order of each
   copy.
3. **Ribbons:** scan the ribbons too. Add 1 card for each house to the scan
   list. After the scans, make sure that we have each ribbon variation, for
   example the maverick ribbon and the ribbon under an enhancement.
4. **Adventures:** the user scans the 63 card fronts. We add an `adventures`
   set to our bucket only (not the Master Vault dataset).
5. **Storage of the scans:** keep the scans in the bucket, not in the repo.
   - Put the full bed scans in `scans/raw/` and the cropped cards in
     `scans/cards/`. Do not make these paths public.
   - Keep a manifest in the repo: the card, the scan file and the crop box.
   - Publish only the small sprite sheet and its layout file to the public
     image paths.
   - Reason: the scans are large binary files (about 5 to 10 MB for each card
     as PNG). Git keeps each version forever, so the repo grows with each
     rescan.
6. **Resolution:** 600 dpi. This is also enough as a reference for the
   upscaler. See [Scanning guidance](#scanning-guidance).
