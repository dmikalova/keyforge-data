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
- **Scans:** 50 cards from 29 of your decks, in one table. They cover every
  bonus kind, every house bonus that your decks have, the stack sizes,
  printed Æmber 1 to 4 with and without enhancements, a clean ribbon for
  each of the 18 houses in your decks, and the maverick, anomaly, evil twin
  and gigantic variations. The scans need 7 A4 beds of 3 x 3 cards: 1 check
  card and 8 scan cards on each bed. See [Scan list](#scan-list).
- **Crops:** the card cut is not exact. Crop relative to the printed frame,
  not the card edge. See [Crop normalization](#crop-normalization-required).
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

### Crop normalization (required)

The cut of the cards is not exact (miscut). The offset of the print to the
card edge changes from deck to deck and from card to card. A crop from the
card edge then puts the icon column at a different place on each card.

1. Crop relative to printed features, not to the card edge. Use the frame
   border and the house icon as anchors.
2. Find the offset of each scan with template matching against a reference
   card (for example the frame corner and the house icon of one good scan).
3. Store the offset of each card in the scan manifest, next to the crop box.
4. Check the result. Overlay the crops of all cards and make sure that the
   frame, the house icon and the icon column line up.

## Scan list

Pull these cards. Put each bed together from its decks, so you open each
deck one time.

- "Bed/slot" is the bed and the place on the bed. Slot 1 is the check card
  on every bed (see [Check card](#check-card)). Slots 2 to 9 hold the scan
  cards, in reading order. See [Scanning guidance](#scanning-guidance).
- "Æ" is the printed Æmber of the card.
- "Icons" is the enhancement icons of the copy. For a deck with more copies
  of the card, pull the copy with these icons. "none" means a copy without
  enhancement.

| # | Bed/slot | Deck | Card | Set | Æ | Icons | Covers |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | 1/2 | [Extavour, the Borrower of Earthkenny](https://decksofkeyforge.com/decks/6a7e09a7-c1dd-43d6-a234-93101ef777d8) | Sandwyrm | AS | 2 | Brobnar, capture | Brobnar house icon, push-down of 2 Æmber |
| 2 | 1/3 | same deck | Wind Shield (upgrade) | AS | 1 | Ekwidon, damage | Ekwidon house icon, upgrade |
| 3 | 1/4 | same deck | Dreadstarr the Lone | AS | 0 | Mars | Mars house icon, push-down of 0 Æmber |
| 4 | 1/5 | same deck | Cacophonous Riot | AS | 1 | none | Brobnar clean ribbon |
| 5 | 1/6 | same deck | Fortune Reverser | AS | 1 | none | Ekwidon clean ribbon |
| 6 | 1/7 | [Wolf Stanley Ruingust](https://decksofkeyforge.com/decks/c4b7a131-03c9-4814-8fb8-dbca5f8804c5) | Hoist Operations | DM | 1 | Unfathomable, draw, power | Unfathomable house icon |
| 7 | 1/8 | same deck | Blank Check | DM | 1 | none | Shadows clean ribbon |
| 8 | 1/9 | same deck | Brackish Shoreline | DM | 1 | none | Unfathomable clean ribbon |
| 9 | 2/2 | [Björk of Noctistore Aqueduct](https://decksofkeyforge.com/decks/18a20676-67ef-4fc5-bc45-cab75d0522e5) | Weigh the Anchor | AS | 1 | Dis, damage, discard | Dis house icon |
| 10 | 2/3 | same deck | A Gift of Æmber | AS | 1 | Æmber, discard, draw | 3 icons under 1 Æmber |
| 11 | 2/4 | same deck | Clipped Wings | AS | 1 | none | Dis clean ribbon |
| 12 | 2/5 | same deck | Connectome Transfer | AS | 1 | none | Logos clean ribbon |
| 13 | 2/6 | same deck | Seeker Missiles | AS | 1 | none | Skyborn clean ribbon |
| 14 | 2/7 | [Lifesculptor David Mikalova](https://decksofkeyforge.com/decks/c72d9dad-a5e9-4edc-919b-83246544aa82) | Sabotage Mission | GR | 1 | capture, capture, discard, draw | 4 icons under 1 Æmber |
| 15 | 2/8 | same deck | Survey | GR | 1 | none | Star Alliance clean ribbon |
| 16 | 2/9 | [Collingwood, the Thegn of Federations](https://decksofkeyforge.com/decks/2d30e634-46d6-4013-9b56-6a39fd883949) | Infinity Strop | AS | 1 | Geistoid, capture | Geistoid house icon |
| 17 | 3/2 | [The Judge that Stands on Notion](https://decksofkeyforge.com/decks/0425f414-d82c-46cc-8ef9-66f4eccb8d71) | Empathic Malice | DM | 0 | Ouboros, damage, power | Ouboros house icon, power icon |
| 18 | 3/3 | same deck | Transmutation | DM | 1 | Ouboros | Push-down of 1 Æmber |
| 19 | 3/4 | same deck | Crepuscular Rays | DM | 1 | none | Geistoid clean ribbon |
| 20 | 3/5 | same deck | Orbital Bombardment | DM | 1 | none | Mars clean ribbon |
| 21 | 3/6 | same deck | Arcane Relief | DM | 1 | none | Ouboros clean ribbon |
| 22 | 3/7 | [Papon of Wickermoor Steeple](https://decksofkeyforge.com/decks/9cdda99e-a48a-4c49-a280-d9821ecd38a3) | CPO Zytar | WoE | 0 | Æmber, damage, draw, draw | Stack of 4 |
| 23 | 3/8 | same deck | Timequake | WoE | 1 | none | Anomaly ribbon (also legacy) |
| 24 | 3/9 | [Stroehmbum, Laboratory Guardian](https://decksofkeyforge.com/decks/0b30869e-04d3-4090-9d72-c4cf4a11ebf3) | Haunting Deck | AS | 1 | Logos, discard | Logos house icon |
| 25 | 4/2 | [Lilod, the Only Accountant](https://decksofkeyforge.com/decks/40e17a33-a99e-45d4-9e20-7b4c430027db) | Redhand Registry | DT | 1 | none | Clean column of 1 Æmber, Sanctum clean ribbon |
| 26 | 4/3 | same deck | Deepwater Gruen | DT | 2 | none | Clean column of 2 Æmber, Untamed clean ribbon |
| 27 | 4/4 | same deck | Strange Ordination | DT | 3 | none | Clean column of 3 Æmber |
| 28 | 4/5 | same deck | Fertility Chant | DT | 4 | none | Clean column of 4 Æmber |
| 29 | 4/6 | [A. Blaze, Skullchapel’s Solid Mutant](https://decksofkeyforge.com/decks/8714a879-58e9-4eee-9a80-33979de7d70a) | Fertility Chant | MM | 4 | capture | 1 icon under 4 Æmber |
| 30 | 4/7 | same deck | Exile | MM | 1 | none | Saurian clean ribbon |
| 31 | 4/8 | [The Spirit who Angrily Fumes at Freedom](https://decksofkeyforge.com/decks/431a8b35-ece5-4704-94e0-ba1c19866c3f) | Bawretchadontius (top half) | MoMu | 0 | draw (on one half) | Plate on a gigantic card |
| 32 | 4/9 | same deck | Bawretchadontius (bottom half) | MoMu | 0 | see card 31 | Plate on a gigantic card |
| 33 | 5/2 | [Arnvid, the Lord of Canggrave](https://decksofkeyforge.com/decks/ad662afe-642e-47cc-b6f5-ebd5d6176915) | Sedimentary Nap | PV | 1 | Redemption, discard | Redemption house icon |
| 34 | 5/3 | [The Demon that Preaches for Chains](https://decksofkeyforge.com/decks/d532cee7-106e-4ced-8edd-0c3f7e0f6922) | Ritual of Tognath | CC | 3 | Sanctum | Sanctum house icon, push-down of 3 Æmber |
| 35 | 5/4 | [Bastcrypt of the Merchant’s Heath](https://decksofkeyforge.com/decks/903d9e13-6441-430a-bda3-7e1fe6f22866) | Word of Returning | PV | 1 | Saurian, draw | Saurian house icon |
| 36 | 5/5 | [Titan Chan of Blankmars](https://decksofkeyforge.com/decks/b81c3faa-f3a8-4230-be55-7159fddcebf9) | Further Investigations | PV | 1 | Shadows, damage | Shadows house icon |
| 37 | 5/6 | [The Advanced Seneschal of Inneruk](https://decksofkeyforge.com/decks/847ad6d8-78fd-4280-a64d-33a846d9f94a) | Radix of Suffering (artifact) | CC | 1 | Skyborn, Æmber | Skyborn house icon, artifact |
| 38 | 5/7 | [Arnkatla “Hornnose” Xieen](https://decksofkeyforge.com/decks/f75fc512-afbe-45cc-bcc6-2042ba43cd46) | Lifeward (artifact) | PV | 1 | Star Alliance, damage | Star Alliance house icon, artifact |
| 39 | 5/8 | [Shyxh “Bully” Gutveakh](https://decksofkeyforge.com/decks/b76fdd62-736f-4b40-be82-f8df0e1986fa) | Hamstrung | PV | 1 | Untamed, draw | Untamed house icon |
| 40 | 5/9 | [Giselle l'électrique](https://decksofkeyforge.com/decks/15b3d524-1348-4bc2-89f4-4638ab9fccd7) | Seeker of Truth | MM | 0 | Æmber, capture, damage | Stack of 3, MM era |
| 41 | 6/2 | [The Bandit that Interests Commitment](https://decksofkeyforge.com/decks/65f871b2-4bd9-479e-93ea-9bbd1fc887e9) | The Grim Reaper | GR | 0 | capture, damage, damage, discard | Stack of 4, GR era |
| 42 | 6/3 | [M. Trebellius, the Beach Cultist](https://decksofkeyforge.com/decks/0ea4e41e-244a-4ac3-9d78-c27424b632f8) | Protective Playmate (the copy with 4 icons) | DM | 0 | capture, draw, draw, power | Stack of 4 with power |
| 43 | 6/4 | [Arturo the Microscopic](https://decksofkeyforge.com/decks/d2182396-291c-44ee-870a-72ad6b072207) | Pax Sauriana | WoE | 2 | damage | 1 icon under 2 Æmber |
| 44 | 6/5 | [Greasy Elder Logician](https://decksofkeyforge.com/decks/712d857c-7c7d-4558-8e7b-8001d08821bd) | Deep Probe | MCW | 1 | none | Elders clean ribbon |
| 45 | 6/6 | [The Ironyx Rookie of Capital](https://decksofkeyforge.com/decks/a05f08bd-9d17-4626-83c9-afe27778ba15) | Ironyx Propaganda (upgrade) | MCW | 1 | none | Ironyx Rebels clean ribbon |
| 46 | 6/7 | [Marino R. Hammerglare, Junior](https://decksofkeyforge.com/decks/42f7a620-5ce3-404e-bb45-41fae9de78a1) | Defend the Keyraken! | Men | 1 | none | Keyraken clean ribbon |
| 47 | 6/8 | [The Armored Champion of Bournestore](https://decksofkeyforge.com/decks/76adf938-78eb-4bcb-ae86-d1667f832065) | Corrode | PV | 1 | none | Redemption clean ribbon |
| 48 | 6/9 | [Hagfhy Mora-Garcia, Harrier](https://decksofkeyforge.com/decks/0b86f8f4-818c-465f-90a8-055029e17a54) | Hock | ToC | 1 | none | Maverick ribbon (a Shadows card in Untamed) |
| 49 | 7/2 | [Rivas the Terrible, the Mistress Abject](https://decksofkeyforge.com/decks/5f451d64-b29c-4290-b09a-fc6a0823c100) | Caught You Napping | DM | 1 | damage | Maverick ribbon with an enhancement (a Shadows card in Mars) |
| 50 | 7/3 | [Evil Twin of Creeptoro Cyricallus, Rhetor](https://decksofkeyforge.com/decks/169f7bbb-3ce3-4311-a695-de9c6bcdedd2) | Hobnobber – Evil Twin | DT | 0 | capture | Plate on the evil twin frame |

Total: 50 cards from 29 decks, on 7 beds. Beds 1 to 6 are full. Bed 7 holds
only the check card and cards 49 and 50.

### Coverage

- **House bonus icons:** 1 for each of the 15 houses with a house bonus in
  your decks.
- **Push-down rule:** 0, 1, 2 and 3 printed Æmber (cards 3, 18, 1 and 34).
- **Bonus kinds:** every kind on at least 3 houses and 2 eras. This shows if
  the plate or the pips change with the house or the era.
- **Stack sizes:** 1, 3 and 4 icons on 0 printed Æmber (cards 3, 17, 40,
  22, 41 and 42).
- **Icons under printed Æmber:** 1, 2 and 4 printed Æmber (cards 14, 43 and
  29).
- **Clean printed Æmber columns:** 1 to 4 (cards 25 to 28).
- **Clean house ribbons:** all 18 houses in your decks.
- **Ribbon under an enhancement:** the cards with printed Æmber and icons.
  They show it on 8 houses: Dis, Ekwidon, Geistoid, Logos, Mars, Saurian,
  Star Alliance and Untamed.
- **Other ribbons and frames:** maverick (48), maverick with an enhancement
  (49), anomaly (23), evil twin (50) and gigantic (31 and 32).
- **Card types:** creature, action, artifact, upgrade.
- **Eras:** MM, DT, WoE, GR, AS, ToC, PV, CC, DM, MCW, Men and MoMu.

### Why we picked these cards

- Cards 31 and 32: pull both halves. The deck data does not tell which half
  has the icon. Keyteki turns the plate on the gigantic halves.
- Cards 31, 32 and 50 have no printed Æmber, so they have no ribbon. They
  show the enhancement plate on other frames.
- We found no token creatures in the deck data. Token cards are not deck
  cards.

**After the scans:** make sure that the scans have each ribbon variation:

- the clean ribbon of each of the 18 houses,
- the ribbon under an enhancement,
- the maverick ribbon, without and with an enhancement,
- the anomaly ribbon,
- the enhancement plate on the evil twin frame and on a gigantic card.

If a variation is missing or is not clear, pull another card for it.

### Check card

Put the same card in slot 1 (top left) of every bed: **Virtuous Works**
(CotA, Sanctum) from
[Breaker P. Dimmancer, the Hidden](https://decksofkeyforge.com/decks/851e1970-1bd5-4d08-af81-6bd79a2f751f).

- The card has large flat areas: a pale cream text box with little text and
  a saturated blue title banner.
- It has black (the frame and the text) and gold (3 printed Æmber pips on a
  blue ribbon).
- The deck is not in the scan list. So the check card never moves between
  beds, and you never pull it by mistake as a scan card.
- Use the same physical card for all beds. We compare its color on each bed
  to correct the color differences between beds.

### How we picked the cards

- The card list is from the Decks of KeyForge API, `POST /api/decks/filter`
  with `{"owner": "dmikalova"}`. It needs no login. It gave 1678 decks in 17
  pages of 100. The response gives the bonus counts of each copy, but not the
  order.
- For the bonus icon cards, we left out mavericks and anomalies, because
  their house corner is different. Cards 23, 48 and 49 add them on purpose,
  for the ribbons.
- For the clean ribbons, we took a copy without enhancement, maverick,
  anomaly or legacy marks. Where we could, we took the card from a deck that
  is already in the list.
- The printed Æmber is from our dataset.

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
- **Bed:** the scanner glass is A4 (210 x 297 mm). 4 cards in a column
  (4 x 88 mm = 352 mm) do not fit.
- **Layout:** 9 cards in 3 columns and 3 rows, upright, face down, with
  5 mm between cards. The grid is 199 x 274 mm (3 x 63 + 2 x 5 mm wide,
  3 x 88 + 2 x 5 mm high).
  - Leave a margin of about 5 mm at the left and right edges, and about
    11 mm at the top and bottom edges.
  - Put the cards square to the edge of the glass.
  - Put white paper behind the cards, because the card edges are dark.
- **Order:** put the cards in reading order (left to right, then down).
  - Slot 1 (top left) is the check card on every bed.
  - Slots 2 to 9 are the scan cards in `#` order: bed 1 has #1 to #8, bed 2
    has #9 to #16, and so on. The "Bed/slot" column of the
    [Scan list](#scan-list) gives the place of each card.
- **Check card:** Virtuous Works, see [Check card](#check-card). Use the
  same physical card on every bed, also for the Adventures beds.
- **File names:** `enhanced-bed-01.png` to `enhanced-bed-07.png`.
  - Adventures: `kfa001-bed-01.png` to `kfa001-bed-04.png` (29 cards) and
    `kfa002-bed-01.png` to `kfa002-bed-05.png` (34 cards). Put the cards in
    card number order, 8 for each bed after the check card.
  - Put the files in `tmp/scans/` of keyforge-data, or tell us where they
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
7. **Bed layout:** the scanner is A4. Scan 3 x 3 cards for each bed: the
   check card in slot 1 and 8 scan cards. Keep the cards of one deck
   together, on one bed where possible.
8. **Crop normalization:** this step is required. Crop relative to the
   printed frame and house icon, not the card edge. Find the offset with
   template matching, store it in the manifest, and check the crops in an
   overlay. See [Crop normalization](#crop-normalization-required).

## Second pass: card fonts and new card text

Do this after the scan pipeline works. It is not part of the enhanced card
images.

- **Goal:** blank the text box of a card image and write new text in the
  original look. Example use: show the regenerated text of Vex cards, or
  errata, on the card image.
- **Find the fonts:**
  - Use the cleaned (descreened) scans. The halftone dots make the glyph
    edges unclear on the raw scans.
  - Collect the font families that the Master Vault website loads (its CSS
    `@font-face` rules). The website fonts are not always the print fonts,
    so compare them against the scans.
  - Compare glyph shapes from the scans (title, type line, traits, body
    text, bold keywords, italic flavor text, power and armor numbers)
    against the candidate fonts. A font matching tool can help to find
    candidates.
  - Record the font, size, leading and color for each text role and each
    frame era.
  - Check the license of each font before we use it on the sites.
- **Blank the text box:**
  - The text box is a flat or lightly textured area, so fill it from the
    clean background of other cards with the same frame and house.
  - Keep the inline icons (Æmber, damage, capture) as sprites, so the new
    text can place them.
- **Render the text:** lay out the text in the text box with the same
  rules as the print: bold keywords, line breaks, inline icons, and a
  smaller size when the text is long.
- **Check:** render the original text of scanned cards and overlay it on
  the scans. The two must match before we render new text.
