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
- **Scans:** 81 rows from 28 of your decks, in one table: 64 card fronts and
  17 card backs. They cover every bonus kind, every house bonus that your
  decks have, the stack sizes, printed Æmber 1 to 4 with and without
  enhancements, a clean ribbon for each of the 18 houses in your decks, and
  the maverick, anomaly, evil twin and gigantic variations. The backs give a
  clean generic back and each house circle. The scanner bed is US legal
  size. It holds 10 cards: 1 check card and 9 scan cards. You scanned 27
  fronts on beds 1 to 3. Beds 4 to 9 hold the other 54 rows. See
  [Scan list](#scan-list).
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
  (Agent Buuff, The Grim Reaper, CPO Zytar, Sabotage Mission) answer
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

`kfdata scan-cards` does these steps. It matches each card against the
Master Vault image of the card, not against one reference scan. It leaves
out the icon column and the outer 2 mm of the card, because a miscut can
cut off that part of the print. The check report is in
[card-scan-checks.md](card-scan-checks.md).

**Special borders:** some decks have a special printed border, for example
the Dragonscale border of Gordon, the Mercenary of Unusual (DM) and the
border of Arnkatla “Hornnose” Xieen (PV). The Master Vault image shows the
normal frame.

- If the fit score of the full card is below 0.85, the pipeline aligns the
  card again on the house badge and the art only.
- The manifest and the report mark the card as "special border". The card
  does not fail.
- On beds 1 to 3, all cards have a normal border. Their fit scores are
  from 0.92 to 0.98.

## Scan list

Pull these cards. Put each bed together from its decks, so you open each
deck one time.

- "Bed/slot" is the bed and the place on the bed. Slot 1 is the check card
  on every bed (see [Check card](#check-card)). Slots 2 to 10 hold the scan
  cards, in reading order. See [Scanning guidance](#scanning-guidance).
- "scanned" in the "Bed/slot" column marks a card that you scanned on
  2026-12-04. These cards are in the raw files `Scan.png`, `Scan 1.png` and
  `Scan 2.png` (beds 1 to 3). They stay in the table because they give
  coverage. Do not scan them again.
- "Æ" is the printed Æmber of the card.
- "Icons" is the enhancement icons of the copy. For a deck with more copies
  of the card, pull the copy with these icons. "none" means a copy without
  enhancement.
- Rows 65 to 81 are card backs. See [Card backs](#card-backs).

| # | Bed/slot | Deck | Card | Set | Æ | Icons | Covers |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | scanned | [Extavour, the Borrower of Earthkenny](https://decksofkeyforge.com/decks/6a7e09a7-c1dd-43d6-a234-93101ef777d8) | Sandwyrm | AS | 2 | Brobnar, capture | Brobnar house icon, push-down of 2 Æmber |
| 2 | scanned | same deck | Wind Shield (upgrade) | AS | 1 | Ekwidon, damage | Ekwidon house icon, upgrade |
| 3 | scanned | same deck | Dreadstarr the Lone | AS | 0 | Mars | Mars house icon, push-down of 0 Æmber |
| 4 | scanned | same deck | Cacophonous Riot | AS | 1 | none | Brobnar clean ribbon |
| 5 | scanned | same deck | Fortune Reverser (upgrade) | AS | 1 | none | Ekwidon clean ribbon |
| 6 | scanned | [Björk of Noctistore Aqueduct](https://decksofkeyforge.com/decks/18a20676-67ef-4fc5-bc45-cab75d0522e5) | Weigh the Anchor | AS | 1 | Dis, damage, discard | Dis house icon, push-down of 1 Æmber |
| 7 | scanned | same deck | A Gift of Æmber | AS | 1 | Æmber, discard, draw | 3 icons under 1 Æmber |
| 8 | scanned | same deck | Placeholder | AS | 1 | draw | 1 icon under 1 Æmber |
| 9 | scanned | same deck | Library of the Damned (artifact) | AS | 0 | Logos | Logos house icon, artifact |
| 10 | scanned | same deck | Quantum Fingertrap (artifact) | AS | 1 | capture | Logos artifact with an icon |
| 11 | scanned | same deck | Quantum Compass (artifact) | AS | 1 | Æmber | Logos artifact, plate color pair with card 14 |
| 12 | scanned | same deck | Efficient Æmber Burner (upgrade) | AS | 0 | damage, damage | Stack of 2 of one kind |
| 13 | scanned | same deck | Clipped Wings | AS | 1 | none | Dis clean ribbon |
| 14 | scanned | same deck | Connectome Transfer | AS | 1 | none | Logos clean ribbon |
| 15 | scanned | same deck | Seeker Missiles | AS | 1 | none | Skyborn clean ribbon |
| 16 | scanned | [Lifesculptor David Mikalova](https://decksofkeyforge.com/decks/c72d9dad-a5e9-4edc-919b-83246544aa82) | Sabotage Mission | GR | 1 | capture, capture, discard, draw | 4 icons under 1 Æmber |
| 17 | scanned | same deck | Mating Season | GR | 1 | capture | Mars ribbon under an enhancement |
| 18 | scanned | same deck | Lieutenant Halasta | GR | 0 | capture or discard (2 enhanced copies) | 1 icon on 0 Æmber |
| 19 | scanned | same deck | Survey | GR | 1 | none | Star Alliance clean ribbon |
| 20 | scanned | [Papon of Wickermoor Steeple](https://decksofkeyforge.com/decks/9cdda99e-a48a-4c49-a280-d9821ecd38a3) | CPO Zytar | WoE | 0 | Æmber, damage, draw, draw | Stack of 4 |
| 21 | scanned | same deck | Photon Blast | WoE | 0 | Æmber, draw | Stack of 2 |
| 22 | scanned | same deck | Scout Chief Korijir | WoE | 0 | damage, or none | 1 icon on 0 Æmber |
| 23 | scanned | same deck | Request Donations | WoE | 0 | draw, or none | 1 icon on 0 Æmber |
| 24 | scanned | same deck | Ornate Talking Tray (artifact) | WoE | 1 | none | Ekwidon artifact ribbon, plate color pair with card 64 |
| 25 | scanned | same deck | Absolve | WoE | 1 | none | Sanctum clean ribbon |
| 26 | scanned | same deck | Stronger Together | WoE | 1 | none | Star Alliance clean ribbon |
| 27 | scanned | same deck | Timequake | WoE | 1 | none | Anomaly ribbon (also legacy) |
| 28 | 4/2 | [Lilod, the Only Accountant](https://decksofkeyforge.com/decks/40e17a33-a99e-45d4-9e20-7b4c430027db) | Redhand Registry | DT | 1 | none | Clean column of 1 Æmber, Sanctum clean ribbon, artifact |
| 29 | 4/3 | same deck | Deepwater Gruen | DT | 2 | none | Clean column of 2 Æmber, Untamed clean ribbon |
| 30 | 4/4 | same deck | Strange Ordination | DT | 3 | none | Clean column of 3 Æmber |
| 31 | 4/5 | same deck | Fertility Chant | DT | 4 | none | Clean column of 4 Æmber |
| 32 | 4/6 | [A. Blaze, Skullchapel’s Solid Mutant](https://decksofkeyforge.com/decks/8714a879-58e9-4eee-9a80-33979de7d70a) | Fertility Chant | MM | 4 | capture | 1 icon under 4 Æmber |
| 33 | 4/7 | same deck | Exile | MM | 1 | none | Saurian clean ribbon |
| 34 | 4/8 | [The Spirit who Angrily Fumes at Freedom](https://decksofkeyforge.com/decks/431a8b35-ece5-4704-94e0-ba1c19866c3f) | Bawretchadontius (top half) | MoMu | 0 | draw (on one half) | Plate on a gigantic card |
| 35 | 4/9 | same deck | Bawretchadontius (bottom half) | MoMu | 0 | see card 34 | Plate on a gigantic card |
| 36 | 4/10 | [Arturo the Microscopic](https://decksofkeyforge.com/decks/d2182396-291c-44ee-870a-72ad6b072207) | Pax Sauriana | WoE | 2 | damage | 1 icon under 2 Æmber |
| 37 | 5/2 | [Crius, Realm Royal Advisor](https://decksofkeyforge.com/decks/520885a2-a5da-4dd0-bfef-fff65aa4054a) | Agent Buuff | DM | 0 | damage, draw, power, power | Stack of 4 with power |
| 38 | 5/3 | same deck | Brine Reckoning | DM | 1 | power | Power icon under 1 Æmber, Unfathomable ribbon under an enhancement |
| 39 | 5/4 | same deck | Flash Freeze | DM | 1 | none | Unfathomable clean ribbon |
| 40 | 5/5 | same deck | Ecto-Charge | DM | 1 | none | Geistoid clean ribbon |
| 41 | 5/6 | same deck | Digging Up the Monster | DM | 1 | none | Mars clean ribbon |
| 42 | 5/7 | [Wintery Bell of the River](https://decksofkeyforge.com/decks/4bb8ac62-1c88-486e-8ba0-7d8859e396fe) | Ley Lines | DM | 1 | none | Ouboros clean ribbon |
| 43 | 5/8 | same deck | Subtle Chain | DM | 1 | none | Shadows clean ribbon |
| 44 | 5/9 | [Gordon, the Mercenary of Unusual](https://decksofkeyforge.com/decks/85b3f3d5-349e-442f-bf17-c1b8a351d50e) | Memette | DM | 0 | Unfathomable | Unfathomable house icon. Optional: Dragonscale border. Use the icon only |
| 45 | 5/10 | – | (empty, or #54 Ritual of Tognath if you find Bookworm Xo Jeckeax) | – | – | – | – |
| 46 | 6/2 | [Arnkatla “Hornnose” Xieen](https://decksofkeyforge.com/decks/f75fc512-afbe-45cc-bcc6-2042ba43cd46) | Lifeward (artifact) | PV | 1 | Star Alliance, damage | Star Alliance house icon, artifact |
| 47 | 6/3 | same deck | Into the Warp | PV | 0 | Sanctum | Sanctum house icon |
| 48 | 6/4 | [Arnvid, the Lord of Canggrave](https://decksofkeyforge.com/decks/ad662afe-642e-47cc-b6f5-ebd5d6176915) | Sedimentary Nap | PV | 1 | Redemption, discard | Redemption house icon |
| 49 | 6/5 | [Bastcrypt of the Merchant’s Heath](https://decksofkeyforge.com/decks/903d9e13-6441-430a-bda3-7e1fe6f22866) | Word of Returning | PV | 1 | Saurian, draw | Saurian house icon |
| 50 | 6/6 | [Shyxh “Bully” Gutveakh](https://decksofkeyforge.com/decks/b76fdd62-736f-4b40-be82-f8df0e1986fa) | Hamstrung | PV | 1 | Untamed, draw | Untamed house icon |
| 51 | 6/7 | [“Ninja” Fridgerdr, Canal Warleader](https://decksofkeyforge.com/decks/62415780-0e7f-46a0-b7fa-bc7d8ea63fd8) | Strategic Feint | PV | 1 | Shadows | Shadows house icon |
| 52 | 6/8 | same deck | Vial of Mutation | PV | 1 | none | Redemption clean ribbon |
| 53 | 6/9 | [The Advanced Seneschal of Inneruk](https://decksofkeyforge.com/decks/847ad6d8-78fd-4280-a64d-33a846d9f94a) | Radix of Suffering (artifact) | CC | 1 | Skyborn, Æmber | Skyborn house icon, artifact |
| 54 | 6/10 | [Bookworm Xo Jeckeax](https://decksofkeyforge.com/decks/3de473af-6354-4861-aa24-538daf09473c) | Ritual of Tognath | CC | 3 | Untamed | Push-down of 3 Æmber |
| 55 | 7/2 | [Stroehmbum, Laboratory Guardian](https://decksofkeyforge.com/decks/0b30869e-04d3-4090-9d72-c4cf4a11ebf3) | Vĕsted Harŏld | AS | 0 | Geistoid, capture | Geistoid house icon |
| 56 | 7/3 | [The Bandit that Interests Commitment](https://decksofkeyforge.com/decks/65f871b2-4bd9-479e-93ea-9bbd1fc887e9) | The Grim Reaper | GR | 0 | capture, damage, damage, discard | Stack of 4, GR era |
| 57 | 7/4 | [Kiki, Firefighter of the Evolved Domicile](https://decksofkeyforge.com/decks/ea55e00d-5ab6-4ba6-b6dd-cb3d0b2a1120) | Sacro-Alien | MM | 0 | capture, capture, draw | Stack of 3, MM era |
| 58 | 7/5 | [Greasy Elder Logician](https://decksofkeyforge.com/decks/712d857c-7c7d-4558-8e7b-8001d08821bd) | Deep Probe | MCW | 1 | none | Elders clean ribbon |
| 59 | 7/6 | [The Ironyx Rookie of Capital](https://decksofkeyforge.com/decks/a05f08bd-9d17-4626-83c9-afe27778ba15) | Ironyx Propaganda (upgrade) | MCW | 1 | none | Ironyx Rebels clean ribbon |
| 60 | 7/7 | [Marino R. Hammerglare, Junior](https://decksofkeyforge.com/decks/42f7a620-5ce3-404e-bb45-41fae9de78a1) | Defend the Keyraken! | Men | 1 | none | Keyraken clean ribbon |
| 61 | 7/8 | [Hagfhy Mora-Garcia, Harrier](https://decksofkeyforge.com/decks/0b86f8f4-818c-465f-90a8-055029e17a54) | Hock | ToC | 1 | none | Maverick ribbon (a Shadows card in Untamed) |
| 62 | 7/9 | [V. Mowbray, the Deep Mutant](https://decksofkeyforge.com/decks/6cfaf3bc-c419-4898-b054-083f10f54f66) | Life for a Life | ToC | 1 | discard | Maverick ribbon with an enhancement (a Shadows card in Skyborn) |
| 63 | 7/10 | [Evil Twin of Creeptoro Cyricallus, Rhetor](https://decksofkeyforge.com/decks/169f7bbb-3ce3-4311-a695-de9c6bcdedd2) | Hobnobber – Evil Twin | DT | 0 | capture | Plate on the evil twin frame |
| 64 | 8/2 | [Extavour, the Borrower of Earthkenny](https://decksofkeyforge.com/decks/6a7e09a7-c1dd-43d6-a234-93101ef777d8) | Hoist Operations | AS | 1 | none | Ekwidon action, plate color pair with card 24 |
| 65 | 8/3 | same deck | Card back | AS | – | – | Back: Brobnar, Ekwidon, Mars |
| 66 | 8/4 | [Björk of Noctistore Aqueduct](https://decksofkeyforge.com/decks/18a20676-67ef-4fc5-bc45-cab75d0522e5) | Card back | AS | – | – | Back: Dis, Logos, Skyborn |
| 67 | 8/5 | [A. Blaze, Skullchapel’s Solid Mutant](https://decksofkeyforge.com/decks/8714a879-58e9-4eee-9a80-33979de7d70a) | Card back | MM | – | – | Back: Logos, Saurian, Untamed |
| 68 | 8/6 | [Lilod, the Only Accountant](https://decksofkeyforge.com/decks/40e17a33-a99e-45d4-9e20-7b4c430027db) | Card back | DT | – | – | Back: Logos, Sanctum, Untamed |
| 69 | 8/7 | [Papon of Wickermoor Steeple](https://decksofkeyforge.com/decks/9cdda99e-a48a-4c49-a280-d9821ecd38a3) | Card back | WoE | – | – | Back: Ekwidon, Sanctum, Star Alliance |
| 70 | 8/8 | [Lifesculptor David Mikalova](https://decksofkeyforge.com/decks/c72d9dad-a5e9-4edc-919b-83246544aa82) | Card back | GR | – | – | Back: Geistoid, Mars, Star Alliance |
| 71 | 8/9 | [Hagfhy Mora-Garcia, Harrier](https://decksofkeyforge.com/decks/0b86f8f4-818c-465f-90a8-055029e17a54) | Card back | ToC | – | – | Back: Logos, Skyborn, Untamed |
| 72 | 8/10 | [The Advanced Seneschal of Inneruk](https://decksofkeyforge.com/decks/847ad6d8-78fd-4280-a64d-33a846d9f94a) | Card back | CC | – | – | Back: Dis, Skyborn, Untamed |
| 73 | 9/2 | [The Spirit who Angrily Fumes at Freedom](https://decksofkeyforge.com/decks/431a8b35-ece5-4704-94e0-ba1c19866c3f) | Card back | MoMu | – | – | Back: Saurian, Shadows, Star Alliance |
| 74 | 9/3 | [“Ninja” Fridgerdr, Canal Warleader](https://decksofkeyforge.com/decks/62415780-0e7f-46a0-b7fa-bc7d8ea63fd8) | Card back | PV | – | – | Back: Redemption, Shadows, Star Alliance |
| 75 | 9/4 | [Crius, Realm Royal Advisor](https://decksofkeyforge.com/decks/520885a2-a5da-4dd0-bfef-fff65aa4054a) | Card back | DM | – | – | Back: Geistoid, Mars, Unfathomable |
| 76 | 9/5 | [Wintery Bell of the River](https://decksofkeyforge.com/decks/4bb8ac62-1c88-486e-8ba0-7d8859e396fe) | Card back | DM | – | – | Back: Ouboros, Shadows, Skyborn |
| 77 | 9/6 | [Greasy Elder Logician](https://decksofkeyforge.com/decks/712d857c-7c7d-4558-8e7b-8001d08821bd) | Card back | MCW | – | – | Back: Elders |
| 78 | 9/7 | [The Ironyx Rookie of Capital](https://decksofkeyforge.com/decks/a05f08bd-9d17-4626-83c9-afe27778ba15) | Card back | MCW | – | – | Back: Ironyx Rebels |
| 79 | 9/8 | [Marino R. Hammerglare, Junior](https://decksofkeyforge.com/decks/42f7a620-5ce3-404e-bb45-41fae9de78a1) | Card back | Men | – | – | Back: Ekwidon, Keyraken, Shadows |
| 80 | 9/9 | [Evil Twin of Creeptoro Cyricallus, Rhetor](https://decksofkeyforge.com/decks/169f7bbb-3ce3-4311-a695-de9c6bcdedd2) | Card back | DT | – | – | Evil twin back: Logos, Saurian, Shadows |
| 81 | 9/10 | [Steward Yuuma Lavawash’s Evil Twin](https://decksofkeyforge.com/decks/607aee2c-83d9-4205-a1aa-c53498557fdf) | Card back | DT | – | – | Evil twin back: Sanctum, Shadows, Unfathomable |

Total: 81 rows from 28 decks.

- 27 card fronts are scanned (beds 1 to 3).
- 37 card fronts and 17 card backs are still to scan, on 6 beds (4 to 9).
  Beds 4 to 7 hold fronts only. Bed 8 holds card 64 and 8 backs. Bed 9
  holds 9 backs. All 6 beds are full.

### Replaced cards

You cannot easily find 9 decks: Wolf Stanley, Collingwood, The Judge, The
Demon that Preaches, Titan Chan, Giselle, M. Trebellius, The Armored Champion
and Rivas the Terrible. We replaced each of their cards with a card for the
same variation from another deck.

| Old deck | Old card | Variation | New card (#) |
| --- | --- | --- | --- |
| Wolf Stanley | Hoist Operations | Unfathomable house icon, power icon | Memette (37), Brine Reckoning (38) |
| Wolf Stanley | Blank Check | Shadows clean ribbon | Counterfeit Controversy (45) |
| Wolf Stanley | Brackish Shoreline | Unfathomable clean ribbon | Abyssal Sight (39) |
| Collingwood | Infinity Strop | Geistoid house icon | Vĕsted Harŏld (55) |
| The Judge | Empathic Malice | Ouboros house icon, power icon | Grammy Taps (42), Brine Reckoning (38) |
| The Judge | Transmutation | Push-down of 1 Æmber | Weigh the Anchor (6), scanned |
| The Judge | Crepuscular Rays | Geistoid clean ribbon | Ecto-Charge (40) |
| The Judge | Orbital Bombardment | Mars clean ribbon | Digital Manipulation (44) |
| The Judge | Arcane Relief | Ouboros clean ribbon | Arcane Relief (43), from Telemyth |
| The Demon | Ritual of Tognath | Sanctum house icon, push-down of 3 Æmber | Into the Warp (47), Ritual of Tognath (54) |
| Titan Chan | Further Investigations | Shadows house icon | Strategic Feint (51) |
| Giselle | Seeker of Truth | Stack of 3, MM era | Sacro-Alien (57) |
| M. Trebellius | Protective Playmate | Stack of 4 with power | Agent Buuff (41) |
| The Armored Champion | Corrode | Redemption clean ribbon | Vial of Mutation (52) |
| Rivas the Terrible | Caught You Napping | Maverick ribbon with an enhancement | Life for a Life (62) |

- Haunting Deck (Stroehmbum, Logos house icon) is not in the list now.
  Library of the Damned (9, scanned) gives the Logos house icon.

### No replacement

The user also cannot find Telemyth and Bookworm Xo Jeckeax. Gordon has a
Dragonscale border, which can confuse the frame alignment. Bed 5 now uses
Crius and Wintery Bell of the River.

- **Ouboros house icon:** only Telemyth and The Judge have it, and the user
  cannot find either deck. Make the sprite from parts: the orange circle of
  the other house icons and the Ouboros glyph from a card or a card back.
- **Unfathomable house icon:** only Gordon and Wolf Stanley have it. Scan
  Memette from Gordon for the icon only. Do not use it for the frame
  alignment.
- **3 printed Æmber under a house icon:** only Ritual of Tognath from
  Bookworm Xo Jeckeax has it. It is optional. The push-down uses a fixed
  step, so the scans with 1 printed Æmber under a house icon show the rule.
  The card checks a long column of 4 icons.

### Card backs

The card back shows the archon art, the deck name and 3 house circles. The
frame color changes from deck to deck. Master Vault gives no data for the
card back, so we do not know the color of a deck before you look at it. We
make our own clean, generic back: we remove the archon art and the deck name
from the scans.

Variants that we know of (from the Keyteki back images, read only):

| Variant | What changes | How to find it |
| --- | --- | --- |
| Standard back, 7 ring colors | The color of the ring around the archon art: blue, green, orange, purple, red, silver and yellow | Look at the deck backs |
| Evil twin back | A dark version of the frame | The evil twin decks (DT in your decks) |
| Era | Not known. The back design can change between the FFG sets (CotA to DT) and the Ghost Galaxy sets (WoE and later). | Compare the backs of cards 65 to 81 |
| Single-house decks | Not known. Master Vault gives 1 house for the MCW decks. The back can show other circles. | Cards 77 and 78 |

Keyteki picks a ring color from a hash of the deck name. That is not the real
color of a deck. Do not use it to pick decks.

- **Pick:** cards 65 to 81 cover each set group and both evil twin
  examples. Before you scan, sort the backs by ring color. Make sure that
  each ring color has 2 or 3 backs. If a color has fewer than 2, add a back
  of that color from any owned deck. If a color has more than 3, leave out
  the extra backs.
- **House circles:** the backs also give high-resolution cut-outs of the
  house circles. Cards 65 to 81 show each of the 18 houses in your decks at
  least once: Brobnar, Dis, Ekwidon, Elders, Geistoid, Ironyx Rebels,
  Keyraken, Logos, Mars, Ouboros, Redemption, Sanctum, Saurian, Shadows,
  Skyborn, Star Alliance, Unfathomable and Untamed. If you change a back,
  keep this coverage.
- **Card:** use any card of the deck. Pull it when you pull the front cards
  of the deck. Put it face up on the glass, so the scanner sees the back.

### Coverage

- **House bonus icons:** 1 for each of the 15 houses with a house bonus in
  your decks: Brobnar (1), Ekwidon (2), Mars (3), Dis (6), Logos (9),
  Unfathomable (37), Ouboros (42), Star Alliance (46), Sanctum (47),
  Redemption (48), Saurian (49), Untamed (50, 54), Shadows (51), Skyborn (53)
  and Geistoid (55).
- **Push-down rule:** 0, 1, 2 and 3 printed Æmber (cards 3, 6, 1 and 54).
- **Bonus kinds:** every kind on at least 2 houses and 2 eras. Power is the
  exception: it is on Unfathomable (38) and Mars (41), in DM only.
- **Stack sizes on 0 printed Æmber:** 1, 2, 3 and 4 icons (cards 22, 21, 57,
  20, 41 and 56).
- **Icons under printed Æmber:** 1, 2 and 4 printed Æmber (cards 8, 36 and
  32), and stacks of 3 and 4 under 1 Æmber (cards 7 and 16).
- **Clean printed Æmber columns:** 1 to 4 (cards 28 to 31).
- **Clean house ribbons:** all 18 houses in your decks.
- **Ribbon under an enhancement:** the cards with printed Æmber and icons.
  They show it on 8 houses: Dis, Ekwidon, Logos, Mars, Saurian, Star
  Alliance, Unfathomable and Untamed.
- **Other ribbons and frames:** maverick (61), maverick with an enhancement
  (62), anomaly (27), evil twin (63) and gigantic (34 and 35).
- **Card types:** creature, action, artifact, upgrade.
- **Eras:** MM, DT, WoE, GR, AS, ToC, PV, CC, DM, MCW, Men and MoMu.
- **Card backs:** see [Card backs](#card-backs).

### Why we picked these cards

- Cards 34 and 35: pull both halves. The deck data does not tell which half
  has the icon. Keyteki turns the plate on the gigantic halves.
- Cards 34, 35 and 63 have no printed Æmber, so they have no ribbon. They
  show the enhancement plate on other frames.
- Cards 11 and 14, 24 and 64, and 28 and 30 are same-house pairs of an
  artifact and an action. See the plate color check below.
- We found no token creatures in the deck data. Token cards are not deck
  cards.

**After the scans:** make sure that the scans have each variation:

- the clean ribbon of each of the 18 houses,
- the ribbon under an enhancement,
- the maverick ribbon, without and with an enhancement,
- the anomaly ribbon,
- the enhancement plate on the evil twin frame and on a gigantic card,
- the plate of each icon. Each icon sits on its own plate:
  - A printed Æmber pip sits on a plain colored plate.
  - An enhancement pip sits on a plate with blue lightning.
  - A house enhancement is an orange circle with the house glyph.
- the color of the printed Æmber plate for each house and card type. On the
  first scans, the plate of an artifact has a different color from the other
  cards of its deck. Ornate Talking Tray (24, an artifact) has a dark brown
  plate. Sabotage Mission (16, a Star Alliance action) has an orange-tan
  plate. Compare the same-house pairs to decide if the color follows the
  house or the card type:
  - Logos: Connectome Transfer (14, action) and Quantum Compass (11,
    artifact), from one deck and one set.
  - Ekwidon: Hoist Operations (64, action) and Ornate Talking Tray (24,
    artifact).
  - Sanctum: Strange Ordination (30, action) and Redhand Registry (28,
    artifact), from one deck and one set.
- one back of each ring color, and each house circle.

If a variation is missing or is not clear, pull another card for it.

Note: you described Ornate Talking Tray as a Saurian artifact. Master Vault
and Decks of KeyForge give it as an Ekwidon card (WoE). Check the house icon
on the scan.

### Check card

Put the same card in slot 1 (top left) of every bed: **Virtuous Works**
(Disc, Sanctum) from
[Damlip, Spawn of Hurvhowh](https://decksofkeyforge.com/decks/a2adaedc-e645-4b5b-a652-34a2275d5412).

- The card has large flat areas: a pale cream text box with little text and
  a saturated blue title banner.
- It has black (the frame and the text) and gold (3 printed Æmber pips on a
  blue ribbon).
- The deck is not in the scan list. So the check card never moves between
  beds, and you never pull it by mistake as a scan card.
- Use the same physical card for all beds, also for the card back beds. Put
  it face down, so the scanner sees the front. We compare its color on each
  bed to correct the color differences between beds.

### How we picked the cards

- The card list is from the Decks of KeyForge API, `POST /api/decks/filter`
  with `{"owner": "dmikalova"}`. It needs no login. It gave 1678 decks in 17
  pages of 100. The response gives the bonus counts of each copy, but not the
  order.
- For the bonus icon cards, we left out mavericks and anomalies, because
  their house corner is different. Cards 27, 61 and 62 add them on purpose,
  for the ribbons.
- For the clean ribbons, we took a copy without enhancement, maverick,
  anomaly or legacy marks. Where we could, we took the card from a deck that
  is already in the list.
- We left out the 9 decks that you cannot easily find. See
  [Replaced cards](#replaced-cards).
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
- **Bed:** the scanner glass is US legal size (8.5 x 14 in, 216 x 356 mm).
  At 600 dpi, a bed scan is 5100 x 8400 px.
- **Layout:** 10 cards in 2 columns and 5 rows, sideways (landscape), face
  down, with 5 mm between cards. The grid is 181 x 335 mm (2 x 88 + 5 mm
  wide, 5 x 63 + 4 x 5 mm high).
  - Leave a margin of about 17 mm at the left and right edges, and about
    10 mm at the top and bottom edges.
  - A card can point either way. The pipeline finds the orientation of each
    card and turns it.
  - Put the cards square to the edge of the glass.
  - Put white paper behind the cards, because the card edges are dark.
  - For a card back, put the card face up, so the scanner sees the back.
- **Order:** put the cards in reading order (left to right, then down).
  - Slot 1 (top left) is the check card on every bed.
  - Slots 2 to 10 are the scan cards in `#` order: bed 4 has #28 to #36,
    bed 5 has #37 to #45, and so on. The "Bed/slot" column of the
    [Scan list](#scan-list) gives the place of each card.
  - Beds 1 to 3 are done. They hold the 27 cards with "scanned" in the
    "Bed/slot" column. We find the place of each card when we process the
    files.
- **Check card:** Virtuous Works, see [Check card](#check-card). Use the
  same physical card on every bed, also for the card back beds and the
  Adventures beds.
- **File names:**
  - Beds 1 to 3: the raw files `Scan.png`, `Scan 1.png` and `Scan 2.png` in
    `~/Pictures/KF Scans`. Do not change, move or upload them. We read them
    only.
  - Beds 4 to 9: `enhanced-bed-04.png` to `enhanced-bed-09.png`.
  - Adventures: `kfa001-bed-01.png` to `kfa001-bed-04.png` (29 cards) and
    `kfa002-bed-01.png` to `kfa002-bed-04.png` (34 cards). Put the cards in
    card number order, 9 for each bed after the check card.
  - Put the files in `~/Pictures/KF Scans`, next to the first scans, or tell
    us where they are.
- **Do not edit** the scans. We crop and straighten them in a script.

## Scan results

Results of beds 1 to 3 (2026-12-04). `kfdata scan-cards` made them. The
full check report is in [card-scan-checks.md](card-scan-checks.md).

- **Cards:** the pipeline found, identified and aligned all 30 cards (27
  scan cards and 3 check cards). The print offset from the cut is up to 19
  pixels (0.8 mm).
- **Icon order:** the column uses the Master Vault order on all 6 cards
  with 2 or more bonus icons that are not houses. The house icon is first
  on all 5 cards with a house icon. Example: Sabotage
  Mission shows capture, capture, draw, discard. That is the Master Vault
  order, not the alphabetical order in the "Icons" column of the scan list.
- **Copies:** Master Vault gives an enhanced copy its own card ID. Two
  copies of a card in one deck have two card IDs.
- **Plates:** each icon sits on its own plate.
  - A printed Æmber pip sits on a plain plate in the house color.
  - An enhancement pip sits on a dark blue plate with blue lightning.
  - We checked the plates by eye on the crops. The automatic lightning
    measure does not separate the two plates. Do not trust it.
  - Push-down is not the same on all cards. On Sandwyrm the 2 printed
    Æmber pips sit on the lightning plate. On Wind Shield the printed pip
    keeps the green Mars plate. Check this again on card 54.
- **House bonus icon:** a circle with the house glyph. The circle color
  changes with the house: orange for Brobnar and Logos, red for Ekwidon,
  dark for Dis, purple for Mars. "Orange circle" is true for some houses
  only. Cut one circle for each house from the scans.
- **Plate color:** the printed Æmber plate color follows the house, not
  the card type.
  - On the Master Vault images of the 29 scan decks, all card types of a
    house have the same plate color. Example: Logos is `#4d676a` on
    actions, artifacts and upgrades.
  - The scans agree. Connectome Transfer (action) and Quantum Compass
    (artifact) have the same Logos plate. Ornate Talking Tray (artifact)
    and Fortune Reverser (upgrade) have the same brown Ekwidon plate.
  - The first observation compared two houses: the brown Ekwidon plate
    and the tan Star Alliance plate.
- **Ornate Talking Tray:** the house badge on the scan matches the
  Ekwidon badge (score 0.94). It is an Ekwidon card, as Master Vault says.
- **Descreen:** the notch filter removes most of the dot pattern. A weak
  rosette stays in flat areas. Use `-blur` for a Gaussian low-pass if a
  sprite needs a smoother look.
- **Limits of the automatic column check:**
  - We set its thresholds on these 3 beds. Check them again on new beds.
  - For a house icon it checks only that the place changed. It does not
    read the house.
  - It does not read the power icon. Beds 1 to 3 have no power icon.

## Decisions

Decided on 2026-12-04.

1. **Where to compose:** in the browser. The number of bonus icon
   combinations has no practical limit, so a server cache does not help.
   The browser draws the sprites on the base card image.
   - Draw on a canvas, then show the result as a PNG blob in a normal
     `<img>`. Save, copy, drag and long press then work as for any image.
   - Add a Download button (`<a download>` on the same blob) and the share
     sheet on phones (`navigator.share` with the file).
   - Second step: a service worker answers `/enhanced/<card>/<icons>.png`
     and draws the image in the browser. Open in a new tab, reload and
     bookmarks then work for visitors who loaded the site once.
   - The bucket must send CORS headers for the card images and the sprites,
     and the page loads them with `crossOrigin = "anonymous"`. Else the
     canvas cannot export.
   - Link previews (Discord, search engines) cannot run our code. They keep
     the server-made deck image.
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
7. **Bed layout:** the scanner is US legal size (8.5 x 14 in). Scan 10 cards
   for each bed, sideways, in 2 columns and 5 rows: the check card in slot 1
   and 9 scan cards. A card can point either way. The pipeline turns it.
   Keep the cards of one deck together, on one bed where possible.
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
