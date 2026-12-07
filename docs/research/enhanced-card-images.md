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
- **Scans: done.** 14 beds, 136 cards: 80 card fronts of your decks, 34
  card backs, 10 Certain Darkness cards and 12 check cards. The pipeline
  identified all cards that Master Vault has. See [Scan list](#scan-list) and
  [Results of beds 1 to 14](#results-of-beds-1-to-14).
- **Composer v1:** a lab page draws enhanced cards in the browser from
  generated parts. See [Composer v1](#composer-v1). Superseded.
- **Composer v3 (current plan, 2026-12-07):** a layer composer. Each place
  is a cell with its own fill, bevel and icon. The parts come from the
  Mass Mutation print-and-play decks, with cleaned scans for the parts that
  the print-and-play decks do not have. See [Composer v3](#composer-v3).
- **Crops:** the card cut is not exact. Crop relative to the printed frame,
  not the card edge. See [Crop normalization](#crop-normalization-required).
- **KeyForge Adventures:** the print-and-play PDFs give us most of Rise of
  the Keyraken and a part of Abyssal Conspiracy, at 300 dpi. 19 cards are
  still to scan, plus the retail-only products. See
  [adventures-cards.md](adventures-cards.md).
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

All the cards in this table are scanned (2026-12-04). The rows are in the
order of the beds and the slots.

- "Bed/slot" is the bed and the place on the bed. Bed 1 is `Scan.png`, and
  bed N is `Scan N-1.png`. Slot 1 is the check card on beds 1 to 12 (see
  [Check card](#check-card)). The other slots are in reading order: left,
  right, then the next row.
- "Set" is the set of the card image. "Æ" is the printed Æmber of the card.
- "Icons" is the bonus icons of the scanned copy, in the Master Vault order.
- "Covers" says what the card gives to the composer.
- Rows with "Card back" are card backs. See [Card backs](#card-backs).
- Rows 109 to 118 are Certain Darkness cards. Master Vault does not have
  this set.

| # | Bed/slot | Deck | Card | Set | Æ | Icons | Covers |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | 1/2 | [Extavour, the Borrower of Earthkenny](https://decksofkeyforge.com/decks/6a7e09a7-c1dd-43d6-a234-93101ef777d8) | Fortune Reverser (upgrade) | AS | 1 | none | Ekwidon, clean ribbon |
| 2 | 1/3 | same deck | Sandwyrm | AS | 2 | brobnar, capture | Ekwidon, push-down, icons |
| 3 | 1/4 | [Lifesculptor David Mikalova](https://decksofkeyforge.com/decks/c72d9dad-a5e9-4edc-919b-83246544aa82) | Sabotage Mission | GR | 1 | capture, capture, draw, discard | Star Alliance, icons |
| 4 | 1/5 | [Extavour, the Borrower of Earthkenny](https://decksofkeyforge.com/decks/6a7e09a7-c1dd-43d6-a234-93101ef777d8) | Wind Shield (upgrade) | AS | 1 | ekwidon, damage | Mars, push-down, icons |
| 5 | 1/6 | [Lifesculptor David Mikalova](https://decksofkeyforge.com/decks/c72d9dad-a5e9-4edc-919b-83246544aa82) | Mating Season | GR | 1 | capture | Mars, icons |
| 6 | 1/7 | [Extavour, the Borrower of Earthkenny](https://decksofkeyforge.com/decks/6a7e09a7-c1dd-43d6-a234-93101ef777d8) | Dreadstarr the Lone | AS | 0 | mars | Brobnar, icons |
| 7 | 1/8 | [Lifesculptor David Mikalova](https://decksofkeyforge.com/decks/c72d9dad-a5e9-4edc-919b-83246544aa82) | Survey | GR | 1 | none | Star Alliance, clean ribbon |
| 8 | 1/9 | [Extavour, the Borrower of Earthkenny](https://decksofkeyforge.com/decks/6a7e09a7-c1dd-43d6-a234-93101ef777d8) | Cacophonous Riot | AS | 1 | none | Brobnar, clean ribbon |
| 9 | 1/10 | [Lifesculptor David Mikalova](https://decksofkeyforge.com/decks/c72d9dad-a5e9-4edc-919b-83246544aa82) | Lieutenant Halasta | GR | 0 | discard | Star Alliance, icons |
| 10 | 2/2 | [Björk of Noctistore Aqueduct](https://decksofkeyforge.com/decks/18a20676-67ef-4fc5-bc45-cab75d0522e5) | Seeker Missiles | AS | 1 | none | Skyborn, clean ribbon |
| 11 | 2/3 | same deck | Weigh the Anchor | AS | 1 | dis, damage, discard | Logos, push-down, icons |
| 12 | 2/4 | same deck | Placeholder | AS | 1 | draw | Logos, icons |
| 13 | 2/5 | same deck | A Gift of Æmber | AS | 1 | amber, draw, discard | Dis, icons |
| 14 | 2/6 | same deck | Library of the Damned (artifact) | AS | 0 | logos | Dis, icons |
| 15 | 2/7 | same deck | Clipped Wings | AS | 1 | none | Dis, clean ribbon |
| 16 | 2/8 | same deck | Quantum Fingertrap (artifact) | AS | 1 | capture | Logos, icons |
| 17 | 2/9 | same deck | Connectome Transfer | AS | 1 | none | Logos, clean ribbon |
| 18 | 2/10 | same deck | Quantum Compass (artifact) | AS | 1 | amber | Logos, icons |
| 19 | 3/2 | [Papon of Wickermoor Steeple](https://decksofkeyforge.com/decks/9cdda99e-a48a-4c49-a280-d9821ecd38a3) | Absolve | WoE | 1 | none | Sanctum, clean ribbon |
| 20 | 3/3 | [Björk of Noctistore Aqueduct](https://decksofkeyforge.com/decks/18a20676-67ef-4fc5-bc45-cab75d0522e5) | Efficient Æmber Burner (upgrade) | AS | 0 | damage, damage | Skyborn, icons |
| 21 | 3/4 | [Papon of Wickermoor Steeple](https://decksofkeyforge.com/decks/9cdda99e-a48a-4c49-a280-d9821ecd38a3) | CPO Zytar | WoE | 0 | amber, damage, draw, draw | Star Alliance, icons |
| 22 | 3/5 | same deck | Ornate Talking Tray (artifact) | WoE | 1 | none | Ekwidon, clean ribbon |
| 23 | 3/6 | same deck | Photon Blast | WoE | 0 | amber, draw | Star Alliance, icons |
| 24 | 3/7 | same deck | Stronger Together | WoE | 1 | none | Star Alliance, clean ribbon |
| 25 | 3/8 | same deck | Timequake | WC | 1 | none | Ekwidon, anomaly, clean ribbon |
| 26 | 3/9 | same deck | Scout Chief Korijir | WoE | 0 | damage | Star Alliance, icons |
| 27 | 3/10 | same deck | Request Donations | WoE | 0 | draw | Sanctum, icons |
| 28 | 4/2 | [A. Blaze, Skullchapel’s Solid Mutant](https://decksofkeyforge.com/decks/8714a879-58e9-4eee-9a80-33979de7d70a) | Fertility Chant | MM | 4 | capture | Untamed, icons |
| 29 | 4/3 | [Lilod, the Only Accountant](https://decksofkeyforge.com/decks/40e17a33-a99e-45d4-9e20-7b4c430027db) | Redhand Registry (artifact) | DT | 1 | none | Sanctum, clean ribbon |
| 30 | 4/4 | [A. Blaze, Skullchapel’s Solid Mutant](https://decksofkeyforge.com/decks/8714a879-58e9-4eee-9a80-33979de7d70a) | Exile | MM | 1 | none | Saurian, clean ribbon |
| 31 | 4/5 | [Lilod, the Only Accountant](https://decksofkeyforge.com/decks/40e17a33-a99e-45d4-9e20-7b4c430027db) | Deepwater Gruen | DT | 2 | none | Untamed, clean ribbon |
| 32 | 4/6 | [The Spirit who Angrily Fumes at Freedom](https://decksofkeyforge.com/decks/431a8b35-ece5-4704-94e0-ba1c19866c3f) | Bawretchadontius (top half) | MoMu | 0 | none | Saurian, gigantic |
| 33 | 4/7 | [Lilod, the Only Accountant](https://decksofkeyforge.com/decks/40e17a33-a99e-45d4-9e20-7b4c430027db) | Strange Ordination | DT | 3 | none | Sanctum, clean ribbon |
| 34 | 4/8 | [The Spirit who Angrily Fumes at Freedom](https://decksofkeyforge.com/decks/431a8b35-ece5-4704-94e0-ba1c19866c3f) | Bawretchadontius (bottom half) | MoMu | 0 | none | Saurian, gigantic |
| 35 | 4/9 | [Lilod, the Only Accountant](https://decksofkeyforge.com/decks/40e17a33-a99e-45d4-9e20-7b4c430027db) | Fertility Chant | DT | 4 | none | Untamed, clean ribbon |
| 36 | 4/10 | [Arturo the Microscopic](https://decksofkeyforge.com/decks/d2182396-291c-44ee-870a-72ad6b072207) | Pax Sauriana | WoE | 2 | damage | Saurian, icons |
| 37 | 5/2 | [Crius, Realm Royal Advisor](https://decksofkeyforge.com/decks/520885a2-a5da-4dd0-bfef-fff65aa4054a) | Digging Up the Monster | DM | 1 | none | Mars, clean ribbon |
| 38 | 5/3 | same deck | Agent Buuff | DM | 0 | damage, draw, power, power | Mars, icons |
| 39 | 5/4 | [Wintery Bell of the River](https://decksofkeyforge.com/decks/4bb8ac62-1c88-486e-8ba0-7d8859e396fe) | Ley Lines | DM | 1 | none | Ouboros, clean ribbon |
| 40 | 5/5 | [Crius, Realm Royal Advisor](https://decksofkeyforge.com/decks/520885a2-a5da-4dd0-bfef-fff65aa4054a) | Brine Reckoning | DM | 1 | power | Unfathomable, icons |
| 41 | 5/6 | [Wintery Bell of the River](https://decksofkeyforge.com/decks/4bb8ac62-1c88-486e-8ba0-7d8859e396fe) | Subtle Chain | DM | 1 | none | Shadows, clean ribbon |
| 42 | 5/7 | [Crius, Realm Royal Advisor](https://decksofkeyforge.com/decks/520885a2-a5da-4dd0-bfef-fff65aa4054a) | Flash Freeze | DM | 1 | none | Unfathomable, clean ribbon |
| 43 | 5/8 | [Gordon, the Mercenary of Unusual](https://decksofkeyforge.com/decks/85b3f3d5-349e-442f-bf17-c1b8a351d50e) | Memette | DM | 0 | unfathomable | Geistoid, icons |
| 44 | 5/9 | [Crius, Realm Royal Advisor](https://decksofkeyforge.com/decks/520885a2-a5da-4dd0-bfef-fff65aa4054a) | Ecto-Charge | DM | 1 | none | Geistoid, clean ribbon |
| 45 | 5/10 | [Bookworm Xo Jeckeax](https://decksofkeyforge.com/decks/3de473af-6354-4861-aa24-538daf09473c) | Ritual of Tognath | CC | 3 | untamed | Dis, push-down, icons |
| 46 | 6/2 | [Shyxh “Bully” Gutveakh](https://decksofkeyforge.com/decks/b76fdd62-736f-4b40-be82-f8df0e1986fa) | Hamstrung | PV | 1 | untamed, draw | Dis, push-down, icons |
| 47 | 6/3 | [Arnkatla “Hornnose” Xieen](https://decksofkeyforge.com/decks/f75fc512-afbe-45cc-bcc6-2042ba43cd46) | Lifeward (artifact) | PV | 1 | star alliance, damage | Dis, push-down, icons |
| 48 | 6/4 | [“Ninja” Fridgerdr, Canal Warleader](https://decksofkeyforge.com/decks/62415780-0e7f-46a0-b7fa-bc7d8ea63fd8) | Strategic Feint | PV | 1 | shadows | Star Alliance, push-down, icons |
| 49 | 6/5 | [Arnkatla “Hornnose” Xieen](https://decksofkeyforge.com/decks/f75fc512-afbe-45cc-bcc6-2042ba43cd46) | Into the Warp | PV | 0 | sanctum | Star Alliance, icons |
| 50 | 6/6 | [“Ninja” Fridgerdr, Canal Warleader](https://decksofkeyforge.com/decks/62415780-0e7f-46a0-b7fa-bc7d8ea63fd8) | Vial of Mutation | PV | 1 | none | Redemption, clean ribbon |
| 51 | 6/7 | [Arnvid, the Lord of Canggrave](https://decksofkeyforge.com/decks/ad662afe-642e-47cc-b6f5-ebd5d6176915) | Sedimentary Nap | PV | 1 | redemption, discard | Saurian, push-down, icons |
| 52 | 6/8 | [The Advanced Seneschal of Inneruk](https://decksofkeyforge.com/decks/847ad6d8-78fd-4280-a64d-33a846d9f94a) | Radix of Suffering (artifact) | CC | 1 | skyborn, amber | Dis, push-down, icons |
| 53 | 6/9 | [Bastcrypt of the Merchant’s Heath](https://decksofkeyforge.com/decks/903d9e13-6441-430a-bda3-7e1fe6f22866) | Word of Returning | PV | 1 | saurian, draw | Untamed, push-down, icons |
| 54 | 6/10 | [The Advanced Seneschal of Inneruk](https://decksofkeyforge.com/decks/847ad6d8-78fd-4280-a64d-33a846d9f94a) | Offering to Invidius | CC | 1 | untamed | Dis, push-down, icons |
| 55 | 7/2 | [The Ironyx Rookie of Capital](https://decksofkeyforge.com/decks/a05f08bd-9d17-4626-83c9-afe27778ba15) | Ironyx Propaganda (upgrade) | MCW | 1 | none | Ironyx Rebels, clean ribbon |
| 56 | 7/3 | [Stroehmbum, Laboratory Guardian](https://decksofkeyforge.com/decks/0b30869e-04d3-4090-9d72-c4cf4a11ebf3) | Vĕsted Harŏld | AS | 0 | geistoid, capture | Ekwidon, icons |
| 57 | 7/4 | [Marino R. Hammerglare, Junior](https://decksofkeyforge.com/decks/42f7a620-5ce3-404e-bb45-41fae9de78a1) | Defend the Keyraken! | Men | 1 | none | Keyraken, clean ribbon |
| 58 | 7/5 | [The Bandit that Interests Commitment](https://decksofkeyforge.com/decks/65f871b2-4bd9-479e-93ea-9bbd1fc887e9) | The Grim Reaper | GR | 0 | capture, damage, damage, discard | Geistoid, icons |
| 59 | 7/6 | [Hagfhy Mora-Garcia, Harrier](https://decksofkeyforge.com/decks/0b86f8f4-818c-465f-90a8-055029e17a54) | Hock | ToC | 1 | none | Untamed, maverick, clean ribbon |
| 60 | 7/7 | [Kiki, Firefighter of the Evolved Domicile](https://decksofkeyforge.com/decks/ea55e00d-5ab6-4ba6-b6dd-cb3d0b2a1120) | Sacro-Alien | MM | 0 | capture, capture, draw | Star Alliance, icons |
| 61 | 7/8 | [V. Mowbray, the Deep Mutant](https://decksofkeyforge.com/decks/6cfaf3bc-c419-4898-b054-083f10f54f66) | Life for a Life | ToC | 1 | discard | Skyborn, maverick, icons |
| 62 | 7/9 | [Greasy Elder Logician](https://decksofkeyforge.com/decks/712d857c-7c7d-4558-8e7b-8001d08821bd) | Deep Probe | MCW | 1 | none | Elders, clean ribbon |
| 63 | 7/10 | [Evil Twin of Creeptoro Cyricallus, Rhetor](https://decksofkeyforge.com/decks/169f7bbb-3ce3-4311-a695-de9c6bcdedd2) | Hobnobber (Evil Twin) | DT | 0 | capture | Shadows, icons |
| 64 | 8/2 | [Bastcrypt of the Merchant’s Heath](https://decksofkeyforge.com/decks/903d9e13-6441-430a-bda3-7e1fe6f22866) | Æmberfly | PV | 0 | star alliance | Untamed, icons |
| 65 | 8/3 | [Extavour, the Borrower of Earthkenny](https://decksofkeyforge.com/decks/6a7e09a7-c1dd-43d6-a234-93101ef777d8) | Hoist Operations | AS | 1 | none | Ekwidon, clean ribbon |
| 66 | 8/4 | [Bastcrypt of the Merchant’s Heath](https://decksofkeyforge.com/decks/903d9e13-6441-430a-bda3-7e1fe6f22866) | Break of Dawn | PV | 1 | saurian | Untamed, push-down, icons |
| 67 | 8/5 | [Stroehmbum, Laboratory Guardian](https://decksofkeyforge.com/decks/0b30869e-04d3-4090-9d72-c4cf4a11ebf3) | Echofly | AS | 0 | logos, capture | Geistoid, icons |
| 68 | 8/6 | [Bastcrypt of the Merchant’s Heath](https://decksofkeyforge.com/decks/903d9e13-6441-430a-bda3-7e1fe6f22866) | Sedimentary Nap | PV | 1 | star alliance | Saurian, push-down, icons |
| 69 | 8/7 | [“Ninja” Fridgerdr, Canal Warleader](https://decksofkeyforge.com/decks/62415780-0e7f-46a0-b7fa-bc7d8ea63fd8) | Odd Clawde | PV | 0 | star alliance, damage | Redemption, icons |
| 70 | 8/8 | [Umbertally, Paradise Vassal](https://decksofkeyforge.com/decks/91e04576-df34-4dc9-8a8f-336b9e830a24) | Zomok (top half) | DM | 0 | none | Skyborn, gigantic |
| 71 | 8/9 | [“Ninja” Fridgerdr, Canal Warleader](https://decksofkeyforge.com/decks/62415780-0e7f-46a0-b7fa-bc7d8ea63fd8) | Ruthless Avenger | PV | 0 | damage, damage | Redemption, icons |
| 72 | 8/10 | [Umbertally, Paradise Vassal](https://decksofkeyforge.com/decks/91e04576-df34-4dc9-8a8f-336b9e830a24) | Recyclops | DM | 0 | capture, discard, power | Geistoid, icons |
| 73 | 9/2 | [Papon of Wickermoor Steeple](https://decksofkeyforge.com/decks/9cdda99e-a48a-4c49-a280-d9821ecd38a3) | Card back | WoE | – | – | back: white ring, token circle |
| 74 | 9/3 | [Crius, Realm Royal Advisor](https://decksofkeyforge.com/decks/520885a2-a5da-4dd0-bfef-fff65aa4054a) | Dammater | DM | 0 | capture, power | Geistoid, icons |
| 75 | 9/4 | [Hagfhy Mora-Garcia, Harrier](https://decksofkeyforge.com/decks/0b86f8f4-818c-465f-90a8-055029e17a54) | Card back | ToC | – | – | back: blue ring, token circle |
| 76 | 9/5 | [Crius, Realm Royal Advisor](https://decksofkeyforge.com/decks/520885a2-a5da-4dd0-bfef-fff65aa4054a) | Dreamcall | DM | 1 | capture, capture | Unfathomable, icons |
| 77 | 9/6 | [Arturo the Microscopic](https://decksofkeyforge.com/decks/d2182396-291c-44ee-870a-72ad6b072207) | Card back | WoE | – | – | back: yellow ring, token circle |
| 78 | 9/7 | [The Ironyx Rookie of Capital](https://decksofkeyforge.com/decks/a05f08bd-9d17-4626-83c9-afe27778ba15) | Card back | MCW | – | – | back: blue ring, token circle |
| 79 | 9/8 | [Marino R. Hammerglare, Junior](https://decksofkeyforge.com/decks/42f7a620-5ce3-404e-bb45-41fae9de78a1) | Card back | Men | – | – | back: orange ring, token circle, menagerie |
| 80 | 9/9 | [Greasy Elder Logician](https://decksofkeyforge.com/decks/712d857c-7c7d-4558-8e7b-8001d08821bd) | Card back | MCW | – | – | back: white ring, token circle |
| 81 | 9/10 | [V. Mowbray, the Deep Mutant](https://decksofkeyforge.com/decks/6cfaf3bc-c419-4898-b054-083f10f54f66) | Card back | ToC | – | – | back: red ring, token circle |
| 82 | 10/2 | [Lifesculptor David Mikalova](https://decksofkeyforge.com/decks/c72d9dad-a5e9-4edc-919b-83246544aa82) | Card back | GR | – | – | back: green ring |
| 83 | 10/3 | [Evil Twin of Creeptoro Cyricallus, Rhetor](https://decksofkeyforge.com/decks/169f7bbb-3ce3-4311-a695-de9c6bcdedd2) | Card back | DT | – | – | back: red ring, evil twin |
| 84 | 10/4 | [Lilod, the Only Accountant](https://decksofkeyforge.com/decks/40e17a33-a99e-45d4-9e20-7b4c430027db) | Card back | DT | – | – | back: green ring |
| 85 | 10/5 | [Gordon, the Mercenary of Unusual](https://decksofkeyforge.com/decks/85b3f3d5-349e-442f-bf17-c1b8a351d50e) | Card back | DM | – | – | back: yellow ring, special border |
| 86 | 10/6 | [“Ninja” Fridgerdr, Canal Warleader](https://decksofkeyforge.com/decks/62415780-0e7f-46a0-b7fa-bc7d8ea63fd8) | Card back | PV | – | – | back: green ring |
| 87 | 10/7 | [Arnkatla “Hornnose” Xieen](https://decksofkeyforge.com/decks/f75fc512-afbe-45cc-bcc6-2042ba43cd46) | Card back | PV | – | – | back: purple ring, special border |
| 88 | 10/8 | [Bastcrypt of the Merchant’s Heath](https://decksofkeyforge.com/decks/903d9e13-6441-430a-bda3-7e1fe6f22866) | Card back | PV | – | – | back: orange ring |
| 89 | 10/9 | [The Bandit that Interests Commitment](https://decksofkeyforge.com/decks/65f871b2-4bd9-479e-93ea-9bbd1fc887e9) | Card back | GR | – | – | back: green ring |
| 90 | 10/10 | [Damlip, Spawn of Hurvhowh](https://decksofkeyforge.com/decks/a2adaedc-e645-4b5b-a652-34a2275d5412) | Card back | Disc | – | – | back: orange ring |
| 91 | 11/2 | [Wintery Bell of the River](https://decksofkeyforge.com/decks/4bb8ac62-1c88-486e-8ba0-7d8859e396fe) | Card back | DM | – | – | back: purple ring |
| 92 | 11/3 | [Stroehmbum, Laboratory Guardian](https://decksofkeyforge.com/decks/0b30869e-04d3-4090-9d72-c4cf4a11ebf3) | Card back | AS | – | – | back: orange ring |
| 93 | 11/4 | [The Spirit who Angrily Fumes at Freedom](https://decksofkeyforge.com/decks/431a8b35-ece5-4704-94e0-ba1c19866c3f) | Card back | MoMu | – | – | back: purple ring |
| 94 | 11/5 | [Ricardo, Temple Admiral](https://decksofkeyforge.com/decks/ad61b44b-699a-41c9-8c54-a70bdee159ca) | Card back | MM | – | – | back: white ring |
| 95 | 11/6 | [Shyxh “Bully” Gutveakh](https://decksofkeyforge.com/decks/b76fdd62-736f-4b40-be82-f8df0e1986fa) | Card back | PV | – | – | back: purple ring |
| 96 | 11/7 | [Extavour, the Borrower of Earthkenny](https://decksofkeyforge.com/decks/6a7e09a7-c1dd-43d6-a234-93101ef777d8) | Card back | AS | – | – | back: white ring |
| 97 | 11/8 | [Björk of Noctistore Aqueduct](https://decksofkeyforge.com/decks/18a20676-67ef-4fc5-bc45-cab75d0522e5) | Card back | AS | – | – | back: purple ring |
| 98 | 11/9 | [Bookworm Xo Jeckeax](https://decksofkeyforge.com/decks/3de473af-6354-4861-aa24-538daf09473c) | Card back | CC | – | – | back: white ring |
| 99 | 11/10 | [Kiki, Firefighter of the Evolved Domicile](https://decksofkeyforge.com/decks/ea55e00d-5ab6-4ba6-b6dd-cb3d0b2a1120) | Card back | MM | – | – | back: purple ring |
| 100 | 12/2 | [Osiris “Gulch” Boltgon](https://decksofkeyforge.com/decks/c9dd3ad4-b9f8-4308-bece-6722894c1701) | Card back | AoA | – | – | back: yellow ring |
| 101 | 12/3 | [Crius, Realm Royal Advisor](https://decksofkeyforge.com/decks/520885a2-a5da-4dd0-bfef-fff65aa4054a) | Card back | DM | – | – | back: red ring |
| 102 | 12/4 | [Orcaplumb of the Master's Center](https://decksofkeyforge.com/decks/4c7e8b4f-9b6f-4cc7-80ae-a454ec5b4867) | Card back | CotA | – | – | back: yellow ring |
| 103 | 12/5 | [A. Blaze, Skullchapel’s Solid Mutant](https://decksofkeyforge.com/decks/8714a879-58e9-4eee-9a80-33979de7d70a) | Card back | MM | – | – | back: red ring |
| 104 | 12/6 | [Umbertally, Paradise Vassal](https://decksofkeyforge.com/decks/91e04576-df34-4dc9-8a8f-336b9e830a24) | Card back | DM | – | – | back: blue ring |
| 105 | 12/7 | [Warden Wynona Whisperhook](https://decksofkeyforge.com/decks/c60bdfc5-31d0-4722-8855-686ac020d758) | Card back | AoA | – | – | back: red ring |
| 106 | 12/8 | [The Playwright of Clowns and Horticulture](https://decksofkeyforge.com/decks/c6b304a2-1bdc-4dd0-a04c-fc40a0253d54) | Card back | DT | – | – | back: blue ring |
| 107 | 12/9 | [Arnvid, the Lord of Canggrave](https://decksofkeyforge.com/decks/ad662afe-642e-47cc-b6f5-ebd5d6176915) | Card back | PV | – | – | back: yellow ring |
| 108 | 12/10 | [Gornium, the Green Underworld Musician](https://decksofkeyforge.com/decks/3dcd7fd8-b4cd-4475-bf23-78e76ee37f04) | Card back | MM | – | – | back: blue ring |
| 109 | 13/1 | – | CD1 | CD | – | – | – |
| 110 | 13/2 | – | CD2 | CD | – | – | – |
| 111 | 13/3 | – | CD3 | CD | – | – | – |
| 112 | 13/4 | – | CD4 | CD | – | – | – |
| 113 | 13/5 | – | CD5 | CD | – | – | – |
| 114 | 13/6 | – | CD6 | CD | – | – | – |
| 115 | 13/7 | – | CD7 | CD | – | – | – |
| 116 | 13/8 | – | CD8 | CD | – | – | – |
| 117 | 13/9 | – | CD9 | CD | – | – | – |
| 118 | 13/10 | – | CD10 | CD | – | – | – |
| 119 | 14/1 | [Intelos, Spawn of Devaname](https://decksofkeyforge.com/decks/d9f72efe-b5fe-425f-a6e9-f1196a68c278) | Ignitus | DM | 0 | capture, capture, capture | Ouboros, icons |
| 120 | 14/2 | [Warlord "Elevator" de Braose](https://decksofkeyforge.com/decks/a1f502e3-59f5-435a-8faf-0ae92f9b79f5) | Hoarding the Goods | DM | 1 | capture | Ouboros, icons |
| 121 | 14/3 | [Intelos, Spawn of Devaname](https://decksofkeyforge.com/decks/d9f72efe-b5fe-425f-a6e9-f1196a68c278) | Cosmicrux | DM | 0 | power, power | Ouboros, icons |
| 122 | 14/4 | [Warlord "Elevator" de Braose](https://decksofkeyforge.com/decks/a1f502e3-59f5-435a-8faf-0ae92f9b79f5) | Pip the Pilferer | DM | 0 | damage, power | Ouboros, icons |
| 123 | 14/5 | [Intelos, Spawn of Devaname](https://decksofkeyforge.com/decks/d9f72efe-b5fe-425f-a6e9-f1196a68c278) | Daring Delt | DM | 0 | discard, power | Ouboros, icons |
| 124 | 14/6 | [Warlord "Elevator" de Braose](https://decksofkeyforge.com/decks/a1f502e3-59f5-435a-8faf-0ae92f9b79f5) | Clawcloak Swipe | DM | 1 | none | Ouboros, clean ribbon |
| 125 | 15/2 | [Agent “Harlequin” Gates](https://decksofkeyforge.com/decks/3b59aaa6-c424-422c-8877-2a670ac1ce2d) | Braindart | AS | 1 | discard, discard | Mars, maverick, icons |
| 126 | 15/3 | [The Father of Bastionply](https://decksofkeyforge.com/decks/d39d8fe8-cbe0-4292-bfac-55bbaceb716c) | Deusillus (top half) | MM | 0 | damage | Saurian, gigantic, icons |
| 127 | 15/4 | [Sheppard the Inconspicuous](https://decksofkeyforge.com/decks/122ba638-c51a-4544-a4cb-21f74b581a36) | Future Booster | UC22 | 1 | capture | Star Alliance, legacy, icons |
| 128 | 15/5 | [Warlady Rattleley, the Grateful Padwar](https://decksofkeyforge.com/decks/9a964184-766d-47e2-8aa8-34c7cdc32a27) | Sleep with the Fishes | Men | 1 | amber, capture, discard | Unfathomable, icons |
| 129 | 15/6 | [Uvstomper, Master of the Slum](https://decksofkeyforge.com/decks/c8aa2c7a-bbf3-4db2-a73a-d4a0f541b922) | Pax Sauriana | VM25 | 2 | capture, discard | Saurian, icons |
| 130 | 15/7 | [Hermundr “Mlle. Paramour” Theroulde](https://decksofkeyforge.com/decks/e6a3f1f3-deb2-40e2-95c8-f7137a324aae) | Watney’s Calculation | AS | 1 | dis, amber | Mars, push-down, icons |
| 131 | 15/8 | [Selanlar who Speaks of Vaults](https://decksofkeyforge.com/decks/3b052422-c4ec-4865-b7a5-075bdc82c9f9) | Recklessness | VM24 | 1 | amber, damage | Brobnar, icons |
| 132 | 15/9 | [The Voidlord of Duffnook](https://decksofkeyforge.com/decks/f95216d5-424e-41f5-99f3-639a208d90d4) | The Grim Reaper | UC22 | 0 | damage | Geistoid, anomaly, maverick, icons |
| 133 | 15/10 | [Evil Twin of Creeptoro Cyricallus, Rhetor](https://decksofkeyforge.com/decks/169f7bbb-3ce3-4311-a695-de9c6bcdedd2) | Loot or Pillage | DT | 0 | capture | Shadows, Evil Twin, icons |
| 134 | 16/2 | [Logically Electric Anton](https://decksofkeyforge.com/decks/851c9fe2-569a-4f00-a605-f9acadffb12f) | Eye of Judgment | ToC | 1 | amber, amber, damage | Redemption, icons |
| 135 | 16/3 | [The Anguished Lieutenant](https://decksofkeyforge.com/decks/11dbbd77-a5c4-4ab3-b4ef-e7cffa97c321) | Fertility Chant | Men | 4 | amber | Untamed, place 5, icons |
| 136 | 16/4 | [The Selfishly Inventive Thane of Accwalk](https://decksofkeyforge.com/decks/be4b89b3-670a-4274-8817-8cc18ce5fb6e) | Security Detail | AS | 1 | dis, amber, damage | Ekwidon, push-down, icons |
| 137 | 16/5 | [The Excellent Pickpocket of Hopingfleur](https://decksofkeyforge.com/decks/30dd6e3c-3c47-4c62-ae4e-103bfe61f154) | Fertility Chant | MM | 4 | damage | Untamed, place 5, icons |
| 138 | 16/6 | [Wilder, the Elder of Sauridet](https://decksofkeyforge.com/decks/3b269a63-74f3-473e-90e0-e115b7e262b3) | Junk Restoration | AS | 1 | capture, discard, discard | Geistoid, icons |
| 139 | 16/7 | [Overlord C. Gingerkiss](https://decksofkeyforge.com/decks/a3be70e7-6309-4ab4-8894-52ce48c6312d) | Regrowth | GR | 1 | amber, amber, damage, damage | Untamed, place 5, icons |
| 140 | 16/8 | [Crius, Realm Royal Advisor](https://decksofkeyforge.com/decks/520885a2-a5da-4dd0-bfef-fff65aa4054a) | Monster Zero (top half) | DM | 0 | damage, draw | Mars, gigantic, icons |
| 141 | 16/9 | [Boneth the Beastlike Vault Master](https://decksofkeyforge.com/decks/82bf5431-1115-480d-b762-9d092aa7915c) | Yxlyx Stimrager | VM25 | 0 | amber, amber, capture, discard | Mars, icons |
| 142 | 16/10 | [Sheppard the Inconspicuous](https://decksofkeyforge.com/decks/122ba638-c51a-4544-a4cb-21f74b581a36) | Æmber Imp | UC22 | 0 | damage | Sanctum, maverick, icons |

Total: 124 rows on 14 beds.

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

The print-and-play images, the full scan list and the open decisions are in
[adventures-cards.md](adventures-cards.md). This section is the first
research, before we had the PDFs.

### Status

- **Our dataset:** no. It has only the Master Vault sets.
- **Our bucket:** the public `images/cards/` has only the Master Vault sets
  and the `de` and `fr` folders. The PnP images are in the private
  `reference/pnp/` path.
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
  - Adventures: `kfa001-bed-01.png` (The Keyraken) and `kfa002-bed-01.png`
    to `kfa002-bed-02.png` (18 cards). Put the cards in card number order, 9
    for each bed after the check card. See
    [adventures-cards.md](adventures-cards.md#scan-list).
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

### Results of beds 1 to 14

Results of all 14 beds (2026-12-04). The table in [Scan list](#scan-list)
shows the bed and the slot of each card.

- **Cards:** the pipeline found 136 cards on 14 beds. It identified all
  80 card fronts, the 12 check cards and all 34 card backs.
  - Beds 1 to 12 have the check card in slot 1. Beds 13 and 14 have no
    check card. The pipeline does not need it: it fits the color of each
    card to its Master Vault image.
  - Bed 13 holds 10 Certain Darkness cards. Master Vault does not have
    this set, so the pipeline reads their text with OCR and marks them
    "not identified". Slots 6 (PURGED) and 8 (VOID) are reference cards.
    Slot 10 is the box card.
  - Bed 14 holds 6 cards in 3 rows. 3 cards are from Intelos, Spawn of
    Devaname and 3 cards from Warlord "Elevator" de Braose. All 6 are
    Ouboros cards.
- **Extras:** the beds hold 12 cards that are not in the first scan list.
  The pipeline identified each of them from the decks on the bed. The table
  has a row for each of them.
- **Card backs:** OCR reads the deck name on the back banner. All 34 names
  match a deck on the list.
  - Ring colors: white, blue, yellow, green, orange, purple and red. Each
    color has 3 or more backs.
  - A deck with a token creature has a 4th circle on its back. The 3 house
    circles move to the left and the token circle is at the right.
  - A Martian Civil War deck shows 1 house circle.
  - Special backs: the Evil Twin back (dark frame, red ring), the Menagerie
    back (Marino, orange), and 2 special borders (Gordon, Dragonscale, and
    Arnkatla).
- **Push-down:** Ritual of Tognath (3 printed Æmber), Word of Returning,
  Hamstrung, Lifeward, Sedimentary Nap and Radix of Suffering show the same
  rule.
  - The house icon sits on a short lightning plate at place 1.
  - The printed Æmber keeps its ribbon in the house color, 1 place lower.
  - The other bonus icons are on a new lightning plate under the ribbon.
  - Wind Shield shows the same rule. Sandwyrm is the only exception: its 2
    printed Æmber sit on the lightning plate.
- **Fertility Chant (4 printed Æmber, 1 capture):** the capture plate
  starts under the ribbon. The ribbon ends in a point on the plate.
- **Power icon:** a red badge with a white "+1". 2 power icons make a
  stack of 2 badges. The automatic column check reads it with the white
  share of the badge.
- **House circles:** each house has its own circle color. The colors are
  the same on the card fronts and the card backs. Elders has no Master
  Vault badge (Master Vault shows the Mars badge), so the page uses the
  circle from the scanned backs.
- **Ouboros:** the printed Æmber ribbon of Ouboros is dark red. Bed 14
  gives `#76362b` on the scans and `#8c2621` on the Master Vault image.
  No scan shows an Ouboros house bonus icon (only Telemyth and The Judge
  have one).
- **Ley Lines (row 39):** this card is Ouboros. The match score is 0.96,
  and the house badge on the scan reads Ouboros (0.91). So the Ouboros
  printed Æmber cut-out from bed 5 is correct.
- **Certain Darkness:** the cards have a new Darkness house badge (a black
  shape with a white star). The printed Æmber sits on a blue lightning
  plate, as an enhancement does.
- **Plate measures for the composer:** see [Composer v1](#composer-v1).

### Scan quality

We checked each bed by eye at low size, and with the numbers in the
manifest.

| Check | Result |
| --- | --- |
| Clipping | No card touches the bed edge. |
| Skew | Up to 4.7°: CPO Zytar (bed 3) and Break of Dawn (bed 8). The pipeline turns each card straight. Bed 14 is up to 3.3°. |
| Alignment | The fit score of each card front is 0.89 or more. |
| Color | The color fit error is 0.13 or less on each card. |
| Focus, glare, dust | We saw no blur, glare or dust on the beds. The pipeline does not measure them. |

- The automatic column check fails on 3 cards. The scans are good. The
  check reads the icon kind wrong:
  - Agent Buuff (bed 5): it reads the plate end under place 4 as draw.
  - Sacro-Alien (bed 7): it reads the second capture as "other".
  - Pip the Pilferer (bed 14): it reads damage as "other" and power as
    capture.
- Rescans: none.

### Beds 15 and 16

Scanned on 2026-12-07 as `Scan 14.png` (bed 15) and `Scan 15.png` (bed 16).
The [Scan list](#scan-list) rows 125 to 142 give the bed and the slot of
each card. The scans differ from the plan below:

- The beds are swapped: `Scan 14.png` holds the cards of the planned bed
  16, and `Scan 15.png` holds the cards of the planned bed 15. The slot
  order also differs.
- Æmber Imp of Sheppard the Inconspicuous (a maverick with damage) replaces
  Grammy Taps of Telemyth, because Telemyth is lost. No scan has an Ouboros
  house bonus icon. The composer makes all house bonus circles from the
  Master Vault house badges in `assets/icons/house-circle/`, so it does not
  need one.
- Without rows in the scan list, `kfdata scan-cards` gave 7 cards the wrong
  deck. It takes the first deck that has the card. With the rows, the bonus
  icons that the column check reads match the deck on all 18 cards.
- All fit scores are 0.87 or more. The anomaly frame of The Grim Reaper
  gives the lowest score (0.877).

The plan was:

Planned on 2026-12-07 for [Composer v3](#composer-v3). These 2 beds replace
the earlier list of 4 cards. Put Virtuous Works in slot 1 of each bed. The
"Note" column is the box code in the Decks of KeyForge deck notes. The
picks prefer sorted decks. An unsorted deck is in the list only if no
sorted deck has the variation.

Bed 15 (`enhanced-bed-15.png`):

| Slot | Deck | Note | Card | Gives |
| --- | --- | --- | --- | --- |
| 1 | [Damlip, Spawn of Hurvhowh](https://decksofkeyforge.com/decks/a2adaedc-e645-4b5b-a652-34a2275d5412) | E536 | Virtuous Works | Check card |
| 2 | [The Anguished Lieutenant](https://decksofkeyforge.com/decks/11dbbd77-a5c4-4ab3-b4ef-e7cffa97c321) | B489 | Fertility Chant | The Æmber gem and the plate at place 5 |
| 3 | [The Excellent Pickpocket of Hopingfleur](https://decksofkeyforge.com/decks/30dd6e3c-3c47-4c62-ae4e-103bfe61f154) | A127 | Fertility Chant | Damage at place 5 |
| 4 | [Overlord C. Gingerkiss](https://decksofkeyforge.com/decks/a3be70e7-6309-4ab4-8894-52ce48c6312d) | E243 | Regrowth | Places 2 to 5: 2 Æmber and 2 damage |
| 5 | [Boneth the Beastlike Vault Master](https://decksofkeyforge.com/decks/82bf5431-1115-480d-b762-9d092aa7915c) | C132 | Yxlyx Stimrager | Places 1 to 4 without printed Æmber |
| 6 | [Logically Electric Anton](https://decksofkeyforge.com/decks/851c9fe2-569a-4f00-a605-f9acadffb12f) | E577 | Eye of Judgment | A Redemption ribbon, then 2 Æmber |
| 7 | [The Selfishly Inventive Thane of Accwalk](https://decksofkeyforge.com/decks/be4b89b3-670a-4274-8817-8cc18ce5fb6e) | B338 | Security Detail | A Dis house bonus over an Ekwidon ribbon, then Æmber and damage |
| 8 | [Wilder, the Elder of Sauridet](https://decksofkeyforge.com/decks/3b269a63-74f3-473e-90e0-e115b7e262b3) | E418 | Junk Restoration | Discard at places 3 and 4 |
| 9 | [Crius, Realm Royal Advisor](https://decksofkeyforge.com/decks/520885a2-a5da-4dd0-bfef-fff65aa4054a) | unsorted | Monster Zero, half 1 of 2 | The only gigantic copy with 2 icons |
| 10 | [Telemyth, the Jarl of The Void](https://decksofkeyforge.com/decks/d6036413-77a5-4c55-8b9d-6ab2718eff05) | unsorted | Grammy Taps | The Ouboros house circle. Only Telemyth and The Judge have it. |

Bed 16 (`enhanced-bed-16.png`):

| Slot | Deck | Note | Card | Gives |
| --- | --- | --- | --- | --- |
| 1 | [Damlip, Spawn of Hurvhowh](https://decksofkeyforge.com/decks/a2adaedc-e645-4b5b-a652-34a2275d5412) | E536 | Virtuous Works | Check card |
| 2 | [The Father of Bastionply](https://decksofkeyforge.com/decks/d39d8fe8-cbe0-4292-bfac-55bbaceb716c) | C320 | Deusillus, half 1 of 2 | A gigantic card with the Mass Mutation frame |
| 3 | [Warlady Rattleley, the Grateful Padwar](https://decksofkeyforge.com/decks/9a964184-766d-47e2-8aa8-34c7cdc32a27) | E499 | Sleep with the Fishes | An Unfathomable ribbon, then Æmber, capture and discard |
| 4 | [Hermundr "Mlle. Paramour" Theroulde](https://decksofkeyforge.com/decks/e6a3f1f3-deb2-40e2-95c8-f7137a324aae) | C519 | Watney's Calculation | A Dis house bonus over a Mars ribbon, then Æmber |
| 5 | [The Voidlord of Duffnook](https://decksofkeyforge.com/decks/f95216d5-424e-41f5-99f3-639a208d90d4) | B499 | The Grim Reaper | An anomaly and maverick card with damage |
| 6 | [Agent "Harlequin" Gates](https://decksofkeyforge.com/decks/3b59aaa6-c424-422c-8877-2a670ac1ce2d) | E417 | Braindart | A maverick ribbon, then 2 discard |
| 7 | [Sheppard the Inconspicuous](https://decksofkeyforge.com/decks/122ba638-c51a-4544-a4cb-21f74b581a36) | B186 | Future Booster | A legacy card with a ribbon, then capture |
| 8 | [Uvstomper, Master of the Slum](https://decksofkeyforge.com/decks/c8aa2c7a-bbf3-4db2-a73a-d4a0f541b922) | E102 | Pax Sauriana | The Vault Masters 2025 frame, a ribbon of 2, then capture and discard |
| 9 | [Selanlar who Speaks of Vaults](https://decksofkeyforge.com/decks/3b052422-c4ec-4865-b7a5-075bdc82c9f9) | E156 | Recklessness | The Vault Masters 2024 frame, then Æmber and damage |
| 10 | [Evil Twin of Creeptoro Cyricallus, Rhetor](https://decksofkeyforge.com/decks/169f7bbb-3ce3-4311-a695-de9c6bcdedd2) | C335 | Loot or Pillage | An Evil Twin action |

- No deck of yours has an Elders, Keyraken or Ironyx Rebels house bonus
  icon. The composer uses the house circles of the card backs for them.
- The card list came from the Decks of KeyForge owner filter (1687 decks,
  7166 enhanced copies) and the deck notes. 5 copies have 5 icons in their
  column, and 30 copies have 4.

### Composer v1

Superseded by [Composer v3](#composer-v3).

The lab page `https://decks.keyforge.cards/lab/enhance` draws enhanced
cards in the browser. It has a noindex, and robots.txt disallows `/lab/`.

- The page draws the Master Vault card image. Then it draws a generated
  plate, our bonus icon SVGs (`assets/icons/bonus`) and the Master Vault
  house badges (`assets/icons/house-circle`). It uses no scan pixels.
- `kfdata scan-sprites` writes the layout to
  `gs://mklv-keyforge-cards-public/images/enhance/v2/layout.json`. Only the
  layout and the house circles of the backs (`circle/`) are public. The
  scan cut-outs stay in `tmp/scans/sprites` as reference.
- Measures:

| Measure | Value | Source |
| --- | --- | --- |
| Place 1 center | x 39, y 81.5 | Master Vault images, cards with 1 to 4 printed Æmber |
| Step between places | 31.2 | Same |
| Plate left edge | x 14.2 | Print-and-play cards (scans: x 15) |
| Plate fill, outline, lightning | `#243b67`, `#07070b`, `#fafdfb` | Print-and-play cards (scans: `#424059`, `#111422`, `#e1f2f0`) |
| Bonus icon size | 27 | Scans |
| House circle radius | 13.5 | Scans |
| Ribbon color | Read from the base card at place 1 | Master Vault image of the card |

- The print-and-play decks (Mass Mutation) are raster images, not vector
  art. We used them for the plate colors and the shapes only. They stay
  private.
- The scans make the colors grayer than the print-and-play images, so the
  composer uses the print-and-play colors.
- Measures that the sources do not give:
  - The plate under an Ouboros, Elders, Keyraken or Ironyx Rebels house
    bonus icon. No scan has one. The page uses the same plate as the
    other houses.
  - The exact shape of the plate ends and of the lightning. The page
    draws an approximate shape.

## Raster parts

Superseded by [Composer v3](#composer-v3). The proofs of this section did not
look like the print. The causes are in [Why the proofs failed](#why-the-proofs-failed).

The drawn plate of Composer v1 looks dull. The next composer uses raster parts. A raster part is
a PNG master at 4 x the card size (1200 x 1680). The first proof has 2 parts: the plate of 3
bonus icons without printed Æmber (`plate-0-3`) and the ribbon of 1 printed Æmber (`ribbon-1`).

1. Run `kfdata raster-parts`. The command cuts the box of each part from the clean scan crops
   and scales it to 4 x.
   - Plate: the median of all scans of the combination (0 printed Æmber and 3 bonus icons).
     The alpha is where the scan differs from the Master Vault image. The command fills the
     icon discs with the plate color, because the composer draws the icons over them.
   - Ribbon: the command turns each scan into gray shades of its own house color (the
     inverse of overlay). The median of the shades is the gray master. The mask is the part
     where the shades of the scans agree.
2. The command writes a Gemini pack for each part in `tmp/gemini/<part>/`: the outline mask
   (`mask.png`), the master, 3 scan crops, the print-and-play crops, the clean icon assets
   and `prompt.md`.
3. Paste the prompt into Gemini with the files. Gemini paints the part on magenta (#FF00FF).
4. Run `kfdata raster-import -part <part> -in <result.png>`. The command checks the size,
   keys out the magenta, applies the mask and writes `tmp/raster/painted/<part>.png`. Use
   `-fit` if the result has another size with the same aspect ratio.
5. The command also writes a proof: `tmp/raster/proof/sheet.png` and `index.html`. The proof
   shows the masters and the composed cards at 1 x and 2 x next to the scans.
6. Run `kfdata raster-parts -painted tmp/raster/painted` to compose the painted masters in
   the proof. A row shows the plate on each scanned plate card next to its scan.

- The composer tints the gray ribbon with overlay. It reads the house color from the Master
  Vault image. This fails if the Master Vault image has a gray ribbon, for example Digging Up
  the Monster (Mars, DM).
- `assets/icons/stat/aember.png` has the same art as the scanned bonus Æmber. Its gem is about
  30 reference pixels wide.
- The scans, the print-and-play crops, the packs and the proofs stay in `tmp/` and in the
  private bucket. Keyteki is AGPL-3.0: the proof can show its plate from a local copy, but
  the repo does not keep it.

### Composed proof

`kfdata raster-compose` composes each scanned enhanced card on its Master Vault image and
writes comparison sheets next to the scans. It is a proof, not the composer.

- The plate outline comes from the scans. A plate has 3 windows: the top cap above the
  first place, a middle window between 2 places, and the bottom cap below the last place.
  The command takes the median of each window over all scanned plates. A pixel is plate
  where the scan differs from the Master Vault image after a color match. The house badge
  and the ribbon are the same on both, so the top cap angles in under them, as on the
  print.
- There are 2 top caps: under the house badge (0 printed Æmber) and under the ribbon (1 or
  more printed Æmber).
- The fill is the painted plate (`tmp/raster/painted/plate-0-3-surface.png`, the Gemini
  paint without the dark rim). The command adds the dark rim and a bevel: light on the
  edges that face the top left, dark on the edges that face the bottom right.
- The icons are the clean assets. The bonus Æmber uses the gem art of
  `assets/icons/stat/aember.png`. The capture icon is that gem under the gray bar of
  `assets/icons/bonus/capture.png`. The command fits each icon on the scanned icon.
- Proof A draws the full plate, then the scan-built ribbon end and the printed Æmber art
  over it. The printed Æmber art has a dark outline and covers the printed pip of the
  Master Vault images (the median silhouette at the Master Vault places).
- Proof B draws only the visible part of the plate and keeps the ribbon and the pip of the
  Master Vault image.

## Composer v3

Plan of 2026-12-07. It replaces Composer v1 and the raster parts.

### Why the proofs failed

We compared the proofs with the scans and with the Mass Mutation
print-and-play decks.

1. **Plate shape.** The proofs draw a straight bar with a dark disc behind
   each icon. The print has no bar and no disc. It is a stack of cells.
2. **Lightning.** The Gemini paint is royal blue with thick bolts. The print
   is near-black navy with a few thin bolts.
3. **Icons.** The proofs use our inline SVG icons: flat fills with a thick
   black stroke. The print icons have shading and a thin outline.
4. **Color.** The scans have print colors and a halftone. The Master Vault
   images are digital, as the print-and-play decks are.

### Print anatomy

The units are pixels of a 300 x 420 card image.

#### Column

1. The column has 1 to 5 places. Place 1 is at x 39, y 81.5. The step is
   31.2.
2. The order is: the house bonus icon (place 1), then the printed Æmber,
   then the other bonus icons in the Master Vault order.

#### Cells

1. Each place is a cell. All cells have the same outline: a flat left
   edge, cut corners at the top left and the bottom left, and a dark
   outline.
2. There are 2 kinds of cell fill:
   - The ribbon: the house color. It holds the printed Æmber.
   - The plate: near-black navy with white-blue lightning. It holds the
     bonus icons and the house bonus icon.
3. Each cell is on top of the cell below it. The overlap makes the notches
   in the left edge. Draw the cells from the bottom up, so that place 1 is
   on top.
4. The house badge is on top of the cell at place 1.
5. The last cell ends with its own bottom point. The card frame continues
   below it.
6. Each cell has an inner bevel in the shape of its icon. The "chevron" in
   a ribbon is the bevel of the Æmber gem.
7. The cells have a bevel and emboss highlight, as in Photoshop.
8. The lightning of a plate cell is one fixed image for each place. It is
    the same on all cards and for all icons. At place 2 it is the same for
    the first and the second plate cell.
9. The ribbon color follows the house, not the card type.
10. A house bonus is a plate cell at place 1 with a house circle. The
    circle has a dark outline and a color for each house.
11. With a house bonus, the printed Æmber ribbon moves down 1 place and
    keeps the house color. Sandwyrm shows its printed Æmber on a plain dark
    plate. This is a print error. The composer uses the ribbon.
12. The first plate cell under a ribbon starts under the point of the last
    ribbon cell.

#### Icons

1. The Æmber gem has a fixed art for each place, 1 to 5. A printed gem
    and a bonus gem at the same place have the same art. A gem that moves
    down takes the art of its new place. We checked places 1 and 2 on the
    print-and-play decks and places 2 to 4 on Ritual of Tognath.
2. The draw icon is the same at places 1 to 3. Check capture and damage
    when we build them.
3. The icons:
    - Capture: a gem with a diagonal gray metal bar.
    - Damage: a red burst with shading.
    - Draw: a cyan card with a "+" and a darker edge.
    - Discard: the draw card in purple with a "−".
    - Power: a red badge with a white rim and a white "+1".
4. All icons except power have a thin dark outline. Power has a white rim.
5. The icons go past the right edge of the cell, over the art.

#### Variants

1. Gigantic: the icons are on half 1 of 2. The plate turns 90 degrees and
    runs along the top edge from the house badge. Scans: Bawretchadontius
    (draw) and Zomok (Geistoid).
2. Maverick, anomaly, legacy and Evil Twin cards: the scans of beds 15 and
    16 show them.

### Sources

| Source | Resolution | Gives |
| --- | --- | --- |
| Mass Mutation print-and-play decks (`~/Downloads/KeyForge PnP/deck1` to `deck4`) | About 2.46 x, digital colors | Places 1 to 3; the Æmber, capture, damage and draw icons; 7 houses |
| Scans, beds 1 to 16 | 600 dpi, print colors, halftone | Places 4 and 5, discard, power, the house circles, the variants |
| Master Vault and gallery images | 1 x, digital colors | The base card, the ribbon color, the badge, the palette |

- Render the print-and-play PDFs with `mutool draw -r 300`. The pages stay
  private.
- Do not use the scan colors for the parts. Fit the scan parts to the
  print-and-play colors.

### Layer model

- A sprite is one flat image for each place and kind: the cell outline,
  the fill, the bevel of the icon, and the icon.
- The composer builds each sprite from layers:
  1. The cell outline (one vector shape for all cells).
  2. The fill: the ribbon of the house, or the lightning of the place.
  3. The inner bevel in the shape of the icon.
  4. The bevel and emboss of the cell.
  5. The icon. The Æmber gem has 5 arts, one for each place.
- The ribbon of each house comes from the Master Vault images.
- The composer draws the cells from the last place to place 1. Then it
  draws the house badge again from the base image with a mask for each
  house.
- The masters have the print-and-play size (about 2.5 x). `enhance.js`
  composes at 2 x, so no part needs an upscale.

### Pipeline

- **Go layer composer** in keyforge-data. Anti-aliased vector outlines
  and bevel shapes, traced at 4 x. A coded bevel and emboss, tuned to the
  print-and-play cells. Fills and icons cut from the print-and-play pages.
- **Cleanup on den** for the parts that only the scans give: places 4 and
  5, power, discard and the house circles. ComfyUI runs as a GPU quadlet
  in the den repo, as ollama does. The Mac calls its API.
  - Real-ESRGAN removes the halftone.
  - SDXL with ControlNet Tile, FLUX.1 schnell and FLUX.1 dev make a light
    repaint with a mask and a fixed seed. Compare the 3 results. The
    products are not commercial, so the FLUX.1 dev license is acceptable.
- Use Gemini or Antigravity only as a fallback for a part that den cannot
  match.

#### Cutting the print-and-play sprites

Found on 2026-12-07. The prototype tools are in `tmp/raster/_proto/`.

- **Alignment:** a print-and-play page pixel (x, y) is the Master Vault
  pixel (u, v) at x = 2.505u − 6 and y = 2.5v.
- **Color:** the Master Vault images are flatter than the print-and-play
  pages. The tone map is v' = 16 + 0.857v for each channel. The user chose
  this Master Vault tone for the composed cards.
- **The cells are opaque.** Triangulation matting with the twin pages (the
  same card without the cell) gives alpha 1 inside the gem. A low alpha
  inside a cell is noise between samples, not translucency.
- **Box:** x 4 to 64 ref, y from the place center −30 to +34 ref. Cell 1
  has a top point and a bottom point that a smaller box cuts off.
- **Steps for each (place, kind):**
  1. Take the per-pixel median of 3 or more samples with different art.
  2. Keep the pixels where the samples agree. With 3 or more samples, one
     odd sample does not count.
  3. Remove the plain card frame. Remove the content of the cell above:
     any layer of place k − 1 covers it.
  4. Close the mask, keep the largest part and fill its holes.
  5. Get the alpha of the outline band by matting. The foreground is the
     nearest inner pixel. The background is the plain frame where the frame
     pages agree, else the nearest outside pixel of each sample.
- **Ribbons:** cut one ribbon for each house from the printed Æmber cells,
  and clip it to the plate cells of the same place. This removes the house
  badge and the frame bar. The print-and-play pages give place 1 only, for
  the 7 Mass Mutation houses.
- **Draw order:** the bonus cells from the last place up, then the printed
  Æmber ribbons from the last printed place up to place 1. Each upper cell
  covers the one below.

### Review

- A static HTML page in `tmp/raster/review/`. Open it with `open`. The page
  shows each sprite at 1 x, 2 x and 4 x, and each composed card next to its
  scan and its print-and-play crop.
- The page shows private pixels, so it stays local. Publish only the final
  sprites to `images/enhance/v3`.

### Milestones

1. The layer composer and the print-and-play layers for places 1 to 3.
   Review.
2. The den cleanup for places 4 and 5, power, discard and the house
   circles, from the scans of beds 1 to 16. Review.
3. The gigantic, maverick, anomaly, legacy and Evil Twin variants. Review.
4. Publish `images/enhance/v3`. Switch `enhance.js` to it. Show enhanced
   images in the deck card view. Add the service worker route for
   `/enhanced/...`. Do this step only after the user approves the reviews.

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
4. **Adventures:** the PnP images are in the private bucket. The user scans
   the cards that the PnP does not have. We add an `adventures` set to our
   bucket only (not the Master Vault dataset). See
   [adventures-cards.md](adventures-cards.md).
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

Decided on 2026-12-07:

1. **Parts source:** the print-and-play decks are the baseline. Use the
   scans only for the parts that the print-and-play decks do not have, and
   clean them to the print-and-play look. Drop Gemini as the main source.
2. **Layer composer:** one generic composer for each layer. It makes one
    flat sprite for each place and kind. See [Layer model](#layer-model).
3. **Cleanup:** the Go composer and the den GPU, both. Compare SDXL,
    FLUX.1 schnell and FLUX.1 dev on den.
4. **Discard:** make it from the print-and-play draw icon, with our SVG as
    a reference. **Power:** clean it from the scans. It has a white rim.
5. **Sandwyrm:** a print error. Use the standard ribbon.
6. **Scope:** all variants, including gigantic and Evil Twin cards.
7. **Review:** a local static page, opened in the browser.
8. **Scans:** beds 15 and 16. See [Beds 15 and 16](#beds-15-and-16).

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
