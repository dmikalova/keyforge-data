# Icon sources

This file lists the source of each icon file.

- "Copied" means the file is the source file, byte for byte.
- "Traced" means our tool traced the reference into a single-color SVG. The SVG uses `fill="currentColor"`.
- "Drawn" means we drew the SVG by hand. The SVG uses `currentColor`.
- The `_refs/` folder holds the reference images. The user decides later if the repo keeps them.
- The tracer is `icondraft.Trace`. It uses github.com/dennwc/gotrace (a Go port of potrace). The
  icons before 2026-12-13 came from a scratch copy of the same steps.

## Make a new icon

Our own icons (keywords, abilities, conditions) share one style: flat, solid black shapes, bold and
chunky, with a few cut-out details, no outlines and no text. They must read at 16 px. Make each new
icon in the same way, so that the style stays the same.

1. Write a brief: what the term means in the game, and 2 or 3 ideas for a shape.
2. Get the Gemini key at run time. Do not print it:
   `export GEMINI_API_KEY=$(sops -d --extract '["GEMINI_API_KEY"]' ../infrastructure/secrets/gcp.sops.json)`.
3. Run `go run ./cmd/kfdata icon-draft -compare keyword/taunt,keyword/elusive <name> "<brief>"`.
   Gemini (gemini-nano-banana-3) draws 4 ideas on one sheet, with `sources/icons/style-ref.png` as
   the style reference. The tool traces each idea into `tmp/icons/<name>-1.svg` to `-4.svg`.
   To redraw a current icon, add `-current <png>`: a PNG of the current icon, black on white. Gemini
   then keeps its idea. The review page shows the current icon as "now" beside the ideas.
4. Open `tmp/icons/review.html`. It shows each idea at 64, 32 and 16 px, on light and dark, beside
   the `-compare` icons.
5. Let the user pick. Do not pick for the user. If the user asks for changes, write a new brief and
   draw a new round.
6. Copy the pick to `assets/icons/<group>/<name>.svg`, add a row to this file, and run
   `mage icons:publish`.

Make `sources/icons/style-ref.png` again when the style set changes: a sheet of our current icons,
black on white.

## Houses

| File | Source | Method | Notes |
| --- | --- | --- | --- |
| `house/brobnar.png` | keyteki/keyteki `client/assets/img/house/brobnar.png` at commit 361c085bcd401c20976ee9bcc4e4e5b8c061d56c | Copied | Official house icon. |
| `house/dis.png` | keyteki/keyteki `client/assets/img/house/dis.png` at commit 361c085bcd401c20976ee9bcc4e4e5b8c061d56c | Copied | Official house icon. |
| `house/ekwidon.png` | keyteki/keyteki `client/assets/img/house/ekwidon.png` at commit 361c085bcd401c20976ee9bcc4e4e5b8c061d56c | Copied | Official house icon. |
| `house/geistoid.png` | keyteki/keyteki `client/assets/img/house/geistoid.png` at commit 361c085bcd401c20976ee9bcc4e4e5b8c061d56c | Copied | Official house icon. |
| `house/logos.png` | keyteki/keyteki `client/assets/img/house/logos.png` at commit 361c085bcd401c20976ee9bcc4e4e5b8c061d56c | Copied | Official house icon. |
| `house/mars.png` | keyteki/keyteki `client/assets/img/house/mars.png` at commit 361c085bcd401c20976ee9bcc4e4e5b8c061d56c | Copied | Official house icon. |
| `house/ouboros.png` | keyteki/keyteki `client/assets/img/house/ouboros.png` at commit 361c085bcd401c20976ee9bcc4e4e5b8c061d56c | Copied | Official house icon. |
| `house/redemption.png` | keyteki/keyteki `client/assets/img/house/redemption.png` at commit 361c085bcd401c20976ee9bcc4e4e5b8c061d56c | Copied | Official house icon. |
| `house/sanctum.png` | keyteki/keyteki `client/assets/img/house/sanctum.png` at commit 361c085bcd401c20976ee9bcc4e4e5b8c061d56c | Copied | Official house icon. |
| `house/saurian.png` | keyteki/keyteki `client/assets/img/house/saurian.png` at commit 361c085bcd401c20976ee9bcc4e4e5b8c061d56c | Copied | Official house icon. |
| `house/shadows.png` | keyteki/keyteki `client/assets/img/house/shadows.png` at commit 361c085bcd401c20976ee9bcc4e4e5b8c061d56c | Copied | Official house icon. |
| `house/skyborn.png` | keyteki/keyteki `client/assets/img/house/skyborn.png` at commit 361c085bcd401c20976ee9bcc4e4e5b8c061d56c | Copied | Official house icon. |
| `house/staralliance.png` | keyteki/keyteki `client/assets/img/house/staralliance.png` at commit 361c085bcd401c20976ee9bcc4e4e5b8c061d56c | Copied | Official house icon. |
| `house/unfathomable.png` | keyteki/keyteki `client/assets/img/house/unfathomable.png` at commit 361c085bcd401c20976ee9bcc4e4e5b8c061d56c | Copied | Official house icon. |
| `house/untamed.png` | keyteki/keyteki `client/assets/img/house/untamed.png` at commit 361c085bcd401c20976ee9bcc4e4e5b8c061d56c | Copied | Official house icon. |
| `house/keyraken.png` | dmikalova/keyteki branch `pack/mg`, `client/assets/img/house/keyraken.png` at commit fce75b22d5bed918e97c2b97becea49e8c208767 | Copied | The user made this icon. |
| `house/ironyxrebels.png` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/Rebels.png> | Copied | Archon Arcana image. It is 100 x 100 px and has a dark ring around the icon. Replace it if a larger copy is found. |
| `house/elders.png` | None | Missing | No reference found. keyforging.com news posts and the Master Rulebook v18.4 do not show it. The Archon Arcana wiki pages are behind a bot check, and no media file name that we tried exists. |
| `house/reference.svg` | None | Drawn | Our own icon for reference cards: a card outline with an "i". It uses currentColor. |
| `house/other.svg` | None | Drawn | Our own icon for cards without a house: a dashed circle. It uses currentColor. |
| `house/darkness.svg` | The store marker of the Certain Darkness map on <https://keyforging.com/keyforge-special-event-certain-darkness/> (Google My Maps KML `mid=1YsBxxmf-lUG_Aw7MeIPx5OiPZcIcyvU`, `images/icon-1.png`) | Traced from the 32 px marker, upscaled 24x, blurred and traced | The marker is the only copy of this mark. The blur smooths the low-resolution edges. It uses currentColor. |

## Sets

All set references are Archon Arcana images. The files are in `_refs/archonarcana/`.

| File | Source | Method | Notes |
| --- | --- | --- | --- |
| `set/callofthearchons.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/Cota.png> | Traced from Cota.png | The circles and the crescent are holes. |
| `set/ageofascension.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/Aoa.png> | Traced from Aoa.png | |
| `set/worldscollide.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/Wc.png> | Traced from Wc.png | |
| `set/anomalyexpansion.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/Anomaly_icon.png> | Traced from Anomaly_icon.png | The reference is a blue bolt with a black outline. The trace is the full bolt shape. |
| `set/massmutation.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/Mm.png> | Traced from Mm.png | |
| `set/darktidings.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/Dt.png> | Traced from Dt.png | |
| `set/windsofexchange.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/WoE.png> | Traced from WoE.png | |
| `set/unchained2022.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/UC23.png> | Traced from UC23.png | Unchained 2022 and Unchained 2023 use the same symbol. |
| `set/vaultmasters2023.svg` | <https://github.com/keyteki/keyteki/blob/master/client/assets/img/609.png> (visual reference only) | Drawn | Our own drawing: a double triangle with a circle and "23". We drew the shapes as geometry and traced them into one path. We did not copy keyteki path data. |
| `set/grimreminders.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/GR.png> | Traced from GR.png | |
| `set/menagerie.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/M24.png> | Traced from M24.png | Not sure. We think M24 is the Menagerie (2024) symbol. Check it. |
| `set/vaultmasters2024.svg` | <https://github.com/keyteki/keyteki/blob/master/client/assets/img/737.png> (visual reference only) | Drawn | Our own drawing: a double triangle with a circle and "24". We drew the shapes as geometry and traced them into one path. We did not copy keyteki path data. |
| `set/aemberskies.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/AS.png> | Traced from AS.png | |
| `set/tokensofchange.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/ToC.png> | Traced from ToC.png | |
| `set/propheticvisions.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/PV.png> | Traced from PV.png | |
| `set/martiancivilwar.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/MCW.png> | Traced from MCW.png | |
| `set/discovery.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/Disc.png> | Traced from Disc.png | |
| `set/crucibleclash.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/CC.png> | Traced from CC.png | |
| `set/draconianmeasures.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/DM.png> | Traced from DM.png | |
| `set/moremutation.svg` | <https://github.com/keyteki/keyteki/blob/master/client/assets/img/874.png> (visual reference only) | Drawn | Our own drawing: a large circle with three smaller circles, the top one on a short neck. We drew the shapes as geometry. We did not copy keyteki path data. |
| `set/vaultmasters2025.svg` | <https://github.com/keyteki/keyteki/blob/master/client/assets/img/939.png> (visual reference only) | Drawn | Our own drawing: a double triangle with a circle and "25". We drew the shapes as geometry and traced them into one path. We did not copy keyteki path data. |
| `set/vaultmasters2026.svg` | <https://github.com/keyteki/keyteki/blob/master/client/assets/img/964.png> (visual reference only) | Drawn | Our own drawing: a double triangle with a circle and "26". We drew the shapes as geometry and traced them into one path. We did not copy keyteki path data. |
| `set/shatteredreality.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/SR.png> (`_refs/archonarcana/SR.png`, 451 x 500 px) | Traced from SR.png, smoothed | Shattered Reality, set 11, expected in Q4 2026. Traced again on 2026-12-04 from the full image. The old trace of the 29 px thumbnail had the wrong shapes. |
| `set/certaindarkness.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/CD.png> (`_refs/archonarcana/CD.png`, 500 x 500 px) | Traced from CD.png, smoothed | Certain Darkness (September 2025): 7 fixed Darkness cards for the Void side deck. Traced again on 2026-12-04 from the full image. |
| `set/community.svg` | `CC25_PnP.pdf`, the Community print-and-play file of Bad Penny Press (sheet 2, rendered at 600 dpi) | Drawn | The Community set mark: a large C and a small C, open to the right, with radial cuts at plus and minus 45 degrees. We measured the radii and drew the arcs as geometry. One icon serves Community 2025 and Community 2026. |

The Archon Arcana wiki uses one Vault Masters icon for every year (`_refs/archonarcana/VM23.png` and `VM24.png` are the same image): a double triangle that points down, with a thick oval ring.
Our Vault Masters icons keep the double triangle and put the year in a filled circle, so each year has its own icon.
On 2026-12-04 the user saved the Archon Arcana Sets page, and we compared it with our set list.
Archon Arcana lists two sets that we had no icon for: Shattered Reality (SR) and Certain Darkness (CD).
Archon Arcana does not list the Anomaly expansion symbol. Its More Mutation icon (`MORE.png`) is the same shape as our `set/moremutation.svg`.

## House circles

The files in `house-circle/` are the round house badges of the Master Vault deck page: the house icon in a colored circle.
The originals are at `https://mastervault-storage-prod.s3.amazonaws.com/media/houses/<file name>`, and a copy is in `_refs/mastervault/houses/`.
Each file is the original, cut to the circle with the margin of the icon box (see below).
They are 100 px, except Ekwidon, Saurian and Star Alliance (200 px).
Cards and Decks show these badges. Learn and the minigames keep the house icons in `house/`.

| File | Original |
| --- | --- |
| `house-circle/brobnar.png` | `Brobnar_RTivg44.png` |
| `house-circle/dis.png` | `Dis_OooSNPO.png` |
| `house-circle/ekwidon.png` | `Ekwidon200.png` |
| `house-circle/geistoid.png` | `KF_Geistoid.png` |
| `house-circle/ironyxrebels.png` | `Rebels.png` |
| `house-circle/keyraken.png` | `KF_Keyraken.png` |
| `house-circle/logos.png` | `Logos_2mOY1dH.png` |
| `house-circle/mars.png` | `Mars_CmAUCXI.png` |
| `house-circle/ouboros.png` | `ouboros.png` |
| `house-circle/redemption.png` | `Redemption.png` |
| `house-circle/sanctum.png` | `Sanctum_lUWPG7x.png` |
| `house-circle/saurian.png` | `Saurian.png` (shrunk from 200 px, 2.4 MB) |
| `house-circle/shadows.png` | `Shadows_z0n69GG.png` |
| `house-circle/skyborn.png` | `Skyborn.png` |
| `house-circle/staralliance.png` | `Star_Alliance.png` |
| `house-circle/unfathomable.png` | `Unfathomable.png` |
| `house-circle/untamed.png` | `Untamed_bXh9SJD.png` |

Master Vault has no Elders circle: `Elders.png` is the Mars circle. A site shows the Mars circle for Elders.

## Icon box

Every icon has the same box (ADR 0013).

- An SVG has a square view box `0 0 s s`. The drawing is in the middle, and its longer side is 92 % of `s`, so the margin is 4 % on each side.
- A group `<g transform="translate(...)">` moves the drawing into the box. A view box origin other than 0 0 is not used, because the decklist renderer (oksvg) does not scale it.
- The margin is measured on the drawn pixels, so a stroke and a transform count.
- The PNG files in `bonus/` and `house-circle/` are cut the same way: a square with a 4 % margin.
- The house icons in `house/` and the token PNG files are not changed.

## Master Vault icons

These files are the official icons of the Master Vault deck page
(<https://www.keyforgegame.com/deck-details/a43bbbd5-c5b1-417f-ab7d-aa1df7f5cdbc>), got on 2026-12-04.
The SVG icons are inline data URIs in the chunk `https://www.keyforgegame.com/0.app-bundle.9651f77b3ccff36ad962.js`.
The source map of that chunk (`0.app-bundle.9651f77b3ccff36ad962.js.map`) gives the original file name of each one, for example `~/images/single_deck/card_rarity/maverick.svg`.
A copy of each original is in `_refs/mastervault/<folder>/<original name>`.

"Copied, made single-color" means: the paths are the original paths, byte for byte.
A script removed the empty `<defs>`, the clip path (it is the full view box), the style block and the size attributes, and changed the fill `#5a5145` to `currentColor`.
A group transform stays as it is.

### Rarity

| File | Original | Method | Notes |
| --- | --- | --- | --- |
| `rarity/common.svg` | `card_rarity/common.svg` | Copied, made single-color | Filled circle. |
| `rarity/uncommon.svg` | `card_rarity/uncommon.svg` | Copied, made single-color | Filled diamond. |
| `rarity/rare.svg` | `card_rarity/rare.svg` | Copied, made single-color | Filled five-point star. |
| `rarity/special.svg` | `card_rarity/special.svg` | Copied, made single-color | Four-point star with a ring in the center. |
| `rarity/anomaly.svg` | `card_rarity/anomaly.svg` | Copied, made single-color | Lightning bolt. |
| `rarity/eviltwin.svg` | `card_rarity/evil-twin.svg` | Copied, made single-color | Horned mask. New. |
| `rarity/skybeast.svg` | `card_rarity/skybeast.svg` | Copied, made single-color | The rarity of a skybeast card. It is the same file as `mark/skybeast.svg`. |
| `rarity/revenant.svg` | `card_rarity/revenant.svg` | Copied, made single-color | The rarity of a revenant card. It is the same file as `mark/revenant.svg`. |

### Marks

A mark is a badge that Master Vault shows next to the card name in a deck list.
The Master Vault calls them `card_rarity` too.

| File | Original | Method | Notes |
| --- | --- | --- | --- |
| `mark/maverick.svg` | `card_rarity/maverick.svg` | Copied, made single-color | A maverick card. |
| `mark/legacy.svg` | `card_rarity/legacy.svg` | Copied, made single-color | A legacy card. |
| `mark/revenant.svg` | `card_rarity/revenant.svg` | Copied, made single-color | A revenant card. The original is a font glyph. |
| `mark/skybeast.svg` | `card_rarity/skybeast.svg` | Copied, made single-color | A skybeast card. It keeps `fill-rule="evenodd"`. |
| `mark/unique.svg` | None | Drawn for this repository | A unique card: the only copy of its card, house and bonus icons. A four-point star with a split-off tip, in the style of `rarity/special.svg`. |

### Card types

| File | Original | Method | Notes |
| --- | --- | --- | --- |
| `type/action.svg` | `card_type/action.svg` | Copied, made single-color | |
| `type/artifact.svg` | `card_type/artifact.svg` | Copied, made single-color | |
| `type/creature.svg` | `card_type/creature.svg` | Copied, made single-color | |
| `type/upgrade.svg` | `card_type/upgrade.svg` | Copied, made single-color | |
| `type/tokencreature.svg` | `card_type/token_creature.svg` | Copied, made single-color | |
| `type/archonpower.svg` | `card_type/archon_power.svg` | Copied, made single-color | New. The original is a font glyph. |
| `type/prophecy.svg` | `card_type/prophecy.svg` | Copied, made single-color | New. The original is a font glyph. |
| `type/tide.svg` | `card_type/tide.svg` | Copied, made single-color | New. The Tide card. `stat/tide.svg` is the same shape in color. |

### Bonus

| File | Source | Method | Notes |
| --- | --- | --- | --- |
| `bonus/power.png` | <https://www.keyforgegame.com/images/126b1993a6979df1132a9527c12e80b1.png> (`~/images/single_deck/card_bonus/power.png`) | Copied | The +1 power bonus icon, 100 x 100 px. New. |

### Master Vault files that we did not adopt

- `card_bonus/{aember,capture,damage,discard,draw}.png`: 109 to 126 px. Our `bonus/*.png` files are the same art at 354 to 502 px.
- `card_bonus/<house>.png`: the same round house badges as `media/houses/`. The `house-circle/` files come from `media/houses/`. The house icons in `house/` stay the keyteki copies (103 to 145 px).
- `houses/Elders.png`: it is the Mars icon, byte for byte. Master Vault has no Elders icon. `house/elders` stays missing.
- `common/power-level-icon.png` (32 px) and `common/chains-icon.png`: the deck power level and the chains of a deck. They are too small to use.

| Reference | URL |
| --- | --- |
| `_refs/mastervault/card_bonus/<name>.png` | `https://www.keyforgegame.com/images/<hash>.png`. The hashes are 66f2f00f (aember), 18062375 (capture), 4ef12ff9 (damage), 833fdc87 (discard), 2ccf3cd9 (draw), 126b1993 (power). The source map has the full list. |
| `_refs/mastervault/houses/*.png` | `https://mastervault-storage-prod.s3.amazonaws.com/media/houses/<file name>` |
| `_refs/mastervault/common/chains-icon.png` | `https://www.keyforgegame.com/images/69a8d09df38a7d57f1164b4d9e5f933c.png` |

## Stats

| File | Source | Method | Notes |
| --- | --- | --- | --- |
| `stat/aember.png` | KeyForge Master Rulebook v18.4 (<https://keyforging.com/mrb>, which goes to <https://keyforging.com/wp-content/uploads/2026/06/KeyForge-Master-Rulebook-v18-4.pdf>), page 7 image `Fm3.Im0` | Copied, then the white background made transparent | Official full-color aember gem, 160 x 134 px. The white background was removed with an edge flood fill. A copy is in `_refs/rulebook/aember-mrb-p07.png`. It is not single-color. |
| `stat/power.svg` | `bonus/power.svg` | Drawn | The outer outline of the +1 power bonus icon, scaled, in one color. Redrawn on 2026-12-12 to match that icon. Before, it was a square and the same square turned 45 degrees with small round points (2026-12-04), and first a 12-point burst. |
| `stat/armor.svg` | The armor badge on printed cards, for example Bulwark (CotA 238) and General Xalvador (CC 157) (visual reference only) | Drawn | Our own shield: the top edge rises to a low point in the middle, and the sides curve in to the point at the bottom, as on the card. Redrawn on 2026-12-04. |
| `stat/tide.svg` | Master Vault `card_type/tide.svg`, and the tide icon in the card text of Dark Tidings cards, for example Hydrocataloguer (DT 053) (visual reference only) | Copied, then colored | The path of `type/tide.svg`. Colored on 2026-12-04 as on the cards: a dark teal outline (`#163a38`), a teal outer crescent (`#3d8f88`) and a light teal inner crescent (`#7cc8c2`). A clip circle gives the inner crescent its color. The colors are samples of the card image, because the PnP tide cards show the icon only as a pale mark in the text box. |
| `stat/aember.svg` | `bonus/aember.svg` | Copy | The same file as `bonus/aember.svg`: the Master Vault Æmber bonus icon. It replaced our own gem drawing on 2026-12-04. |
| `stat/capture.svg` | `bonus/capture.svg` | Copy | The same file as `bonus/capture.svg`. It replaced our own drawing on 2026-12-04. |
| `stat/damage.svg` | `bonus/damage.svg` | Copy | The same file as `bonus/damage.svg`. It replaced our own drawing on 2026-12-04. |
| `stat/draw.svg` | `bonus/draw.svg` | Copy | The same file as `bonus/draw.svg`. It replaced our own drawing on 2026-12-04. |
| `stat/discard.svg` | `bonus/discard.svg` | Copy | The same file as `bonus/discard.svg`. It replaced our own drawing on 2026-12-04. |
| `stat/power-badge.svg` | `bonus/power.svg` and the power badge on printed cards, for example General Xalvador (CC 157) (visual reference only) | Drawn | The power badge in full color: the outer and inner outlines of `bonus/power.svg`, a dark red rim, and a lighter red face with a gradient. A badge shows the number on top of it. Redrawn on 2026-12-12 to match the +1 power bonus shape. It was the sharp outline of keyforge-gallery `internal/web/static/img/power.svg` at commit 9c2cd6b. |
| `stat/armor-badge.svg` | The armor badge on printed cards, for example Bulwark (CotA 238) (visual reference only) | Drawn | The armor shield of the card frame in full color: the `stat/armor.svg` outline, a dark grey rim, and a silver face with a gradient. Redrawn on 2026-12-04. It was the flat-top shield of keyforge-gallery `internal/web/static/img/armor.svg` at commit 9c2cd6b. |

## Keywords

Our own icons for the card keywords. For each keyword, Gemini drew 4 ideas from a 3-sentence
explanation of the keyword and a sheet of our current icons. The user picked one. The tracer is
the scratch gotrace program described at the top of this file.

| File | Source | Method | Notes |
| --- | --- | --- | --- |
| `keyword/alpha.svg` | Gemini (gemini-nano-banana-3) sheet `alpha` (redraw round 2), candidate 1 of 4, made 2026-12-13 with our icons as the style reference and the current icon as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/assault.svg` | Gemini (gemini-nano-banana-3) sheet `assault` (redraw round 2), candidate 3 of 4, made 2026-12-13 with our icons as the style reference and the current icon as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/capture.svg` | Gemini (gemini-nano-banana-3) sheet `capture` (redraw round 2), candidate 1 of 4, made 2026-12-13 with our icons as the style reference and the current icon as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/deploy.svg` | Gemini (gemini-nano-banana-3) sheet `deploy` (redraw round 3), candidate 1 of 4, made 2026-12-13 with our icons as the style reference and the draft that the user picked in the round before as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/elusive.svg` | Gemini (gemini-nano-banana-3) sheet `elusive`, candidate 1 of 4, made 2026-12-12 with our type, rarity and mark icons as the style reference | Traced | One of 4 ideas, picked by the user. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/entrench.svg` | Gemini (gemini-nano-banana-3) sheet `entrench`, candidate 4 of 4, made 2026-12-13 with `kfdata icon-draft` and `sources/icons/style-ref.png` | Traced | One of 4 ideas, picked by the user. Traced with `icondraft.Trace` into one even-odd path in `currentColor`. |
| `keyword/exalt.svg` | Gemini (gemini-nano-banana-3) sheet `exalt` (redraw round 2), candidate 3 of 4, made 2026-12-13 with our icons as the style reference and the current icon as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/graft.svg` | Gemini (gemini-nano-banana-3) sheet `graft` (redraw round 3), candidate 3 of 4, made 2026-12-13 with our icons as the style reference and the draft that the user picked in the round before as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/haunted.svg` | Gemini (gemini-nano-banana-3) sheet `haunted` (redraw round 4), candidate 2 of 4, made 2026-12-13 with our icons as the style reference and the draft that the user picked in the round before as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/hazardous.svg` | Gemini (gemini-nano-banana-3) sheet `hazardous` (redraw round 2), candidate 1 of 4, made 2026-12-13 with our icons as the style reference and the current icon as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/heal.svg` | Gemini (gemini-nano-banana-3) sheet `heal` (redraw round 2), candidate 1 of 4, made 2026-12-13 with our icons as the style reference and the current icon as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/invulnerable.svg` | Gemini (gemini-nano-banana-3) sheet `invulnerable` (redraw round 2), candidate 4 of 4, made 2026-12-13 with our icons as the style reference and the current icon as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/omega.svg` | Gemini (gemini-nano-banana-3) sheet `omega` (redraw round 2), candidate 2 of 4, made 2026-12-13 with our icons as the style reference and the current icon as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/overwhelmed.svg` | Gemini (gemini-nano-banana-3) sheet `overwhelmed` (redraw round 3), candidate 2 of 4, made 2026-12-13 with our icons as the style reference and the draft that the user picked in the round before as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/poison.svg` | Gemini (gemini-nano-banana-3) sheet `poison`, candidate 3 of 4, made 2026-12-12 with our type, rarity and mark icons as the style reference | Traced | One of 4 ideas, picked by the user. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/skirmish.svg` | Gemini (gemini-nano-banana-3) sheet `skirmish` (redraw round 4), candidate 4 of 4, made 2026-12-13 with our icons as the style reference and the draft that the user picked in the round before as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/splash-attack.svg` | Gemini (gemini-nano-banana-3) sheet `splash-attack` (redraw round 2), candidate 4 of 4, made 2026-12-13 with our icons as the style reference and the current icon as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/steal.svg` | Gemini (gemini-nano-banana-3) sheet `steal` (redraw round 2), candidate 1 of 4, made 2026-12-13 with our icons as the style reference and the current icon as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/taunt.svg` | Gemini (gemini-nano-banana-3) sheet `taunt` (redraw round 2), candidate 1 of 4, made 2026-12-13 with our icons as the style reference and the current icon as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/treachery.svg` | Gemini (gemini-nano-banana-3) sheet `treachery` (redraw round 3), candidate 3 of 4, made 2026-12-13 with our icons as the style reference and the draft that the user picked in the round before as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. The left half is an outline. Traced with gotrace into one even-odd path in `currentColor`. |
| `keyword/versatile.svg` | Gemini (gemini-nano-banana-3) sheet `versatile` (redraw round 2), candidate 3 of 4, made 2026-12-13 with our icons as the style reference and the current icon as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |

## Tokens

### Punchboard tokens

The official print-and-play punchboard of the KeyForge 1.1 starter set has the token art as raster images.
The files are `kf11_punchboard_sidea_eng.pdf` and `kf11_punchboard_sideb_eng.pdf` (FFG, 2020).
Each token is one image with a soft mask (the cut line).
We got each image with `mutool extract -r -a <pdf> <object>`: the CMYK image goes to RGB with the ICC profile, and the soft mask becomes the alpha channel.
Each image has a print bleed outside the cut line, and the PDF has no cut line.
So a scratch Go program moved the edge of the soft mask in by 9 pt (1/8 inch, the usual bleed).
The program converts 9 pt to pixels with the scale of each image on the sheet: 37.5 to 46.5 px.
The badge sizes then agree with the older official token images (the badge is the same part of the token).
Not sure: 9 pt is an estimate. Each estimate from the older images was between 31 and 48 px.
The new edge has a one-pixel soft step.
Then the program cut each image to the token with a margin of 4 px on each side, and cleared the color of the transparent pixels.
The images are not changed in other ways. These files replaced the small token images of 2026-12-01 on 2026-12-04.
The PDF files are not in the repository.

| File | Size (px) | Source image | Notes |
| --- | --- | --- | --- |
| `token/key-blue-forged.png` | 531 x 532 | Side A, object 750 | A forged key. |
| `token/key-red-forged.png` | 531 x 532 | Side A, object 770 | A forged key. |
| `token/key-yellow-forged.png` | 531 x 532 | Side A, object 774 | A forged key. |
| `token/key-blue-unforged.png` | 531 x 532 | Side B, object 746 | An unforged key: the back of the blue key. |
| `token/key-red-unforged.png` | 531 x 532 | Side B, object 766 | An unforged key: the back of the red key. |
| `token/key-yellow-unforged.png` | 531 x 532 | Side B, object 770 | An unforged key: the back of the yellow key. |
| `token/aember.png` | 252 x 200 | Side A, object 746 | One Æmber token. The same shape as the old file. |
| `token/aember-alt-1.png` | 249 x 208 | Side A, object 754 | One Æmber token, a different shape. |
| `token/aember-alt-2.png` | 250 x 247 | Side A, object 758 | One Æmber token, a different shape. |
| `token/aember-alt-3.png` | 254 x 208 | Side A, object 762 | One Æmber token, a different shape. |
| `token/aember-alt-4.png` | 262 x 200 | Side A, object 766 | One Æmber token, a different shape. |
| `token/damage-1.png` | 203 x 201 | Side A, object 718 | A damage token with the value 1. |
| `token/damage-3.png` | 253 x 253 | Side A, object 738 | A damage token with the value 3. |
| `token/damage-5.png` | 286 x 286 | Side A, object 742 | A damage token with the value 5. |
| `token/power.png` | 217 x 217 | Side A, object 446 | The +1 power counter. The sheet turns it 45 degrees. The file keeps the image as it is, with the "+1" upright. |
| `token/enrage.png` | 273 x 261 | Side A, object 719 | The enrage status counter. |
| `token/stun.png` | 302 x 272 | Side A, object 454 | The stun status counter. |
| `token/ward.png` | 270 x 270 | Side A, object 458 | The ward status counter. Objects 462 (side A) and 456 (side B) are the same art with a different cut. |
| `token/chain-marker.png` | 253 x 253 | Side A, object 734 | The round marker of the chain track. Not sure: the sheet has two, one for each player. |

The sheets also have the chain track board (objects 442 and 450, 1135 x 825 px).
We did not cut it, because its numbers are text in the PDF and not part of the image.
The power counter and the Æmber tokens are on both sides of the sheet. Side B has the same images.

### Other token images

The user collected these official token images on 2026-12-01 (ADR 0010). Each file is the original PNG, renamed. `token/aember-6.png` was shrunk from 512 px to 256 px.

| File | Original | Notes |
| --- | --- | --- |
| `token/aember-6.png` | `kf-token-aember-6.png` | Six Æmber tokens. |
| `token/armor.png` | `kf-token-armor.png` | The armor status card shield. |
| `token/chain-tracker.png` | `kf-token-chain-tracker.png` | The chain tracker dial. |
| `token/keys-curve.png` | `kf-token-keys-curve.png` | The three keys, forged. |
| `token/keys-line.png` | `kf-token-keys-line.png` | The three keys, forged. |
| `token/aember-gem-1.webp` … `token/aember-gem-6.webp` | keyforge-bingo `internal/web/static/img/bg/aember1.webp` … `aember6.webp` at commit 1d059e4 | Six single Æmber gems, each drawn a little differently. Copied as webp, 152 to 166 px. |

### Generic status counters

`token/generic-green.png` and `token/generic-purple.png` are the generic status
counters, 364 x 512 px. They replace two 36 x 51 px images (`kf-token-generic-green.png`
and `kf-token-generic-red.png`).

- Source: the counters on the user's scans of maverick cards, 2026-12-15.
- Gemini (gemini-nano-banana-3) redrew each counter at 2048 px. The redraw has
  only the inner raised shape, without the punchboard rim, the glare and the cut marks.
- The purple redraw was stretched along its long diagonal to the proportions of the
  counter in the rulebook (1.41 to 1). Gemini then removed the highlight along its
  top edge, and made the green copy from it.
- The image is turned 40.2 degrees, so that the long diagonal is vertical, then
  shrunk to 512 px tall.

`token/generic-empty.png` is the same counter with no badge: a base plate for other
counter marks. Gemini removed the badge from the purple counter. The redraw was then
fitted to the outline of the other two counters (an affine fit of the four corners).

### Token SVG files

The token SVG files are our own drawings of the punchboard cut-outs above (visual reference only).
We wrote each path by hand: straight lines, arcs and a few curves, symmetric where the token is symmetric.
We measured the points on the cut-out, and we put the drawing over the cut-out at 50 % to check the outlines.
The units in the group are the pixels of the cut-out, so a drawing lines up with its PNG file.
The drawings keep the shapes of the token: the dark cut shape, the colored badge with its points and its dark lower edge, and the white mark with its dark outline and its shadow.
Only the texture is removed: the facets of the dark area, the shine, the rays, the lightning and the glow.
Each shape has one flat color.
The colored badge is the badge shape in the dark edge color, and on it the same shape a few pixels higher in the face color.
Redrawn on 2026-12-04. The old files were traces with a scratch Go program (github.com/dennwc/gotrace). The traces lost the small points of the badges.

| File | Reference | Notes |
| --- | --- | --- |
| `token/ward.svg` | `token/ward.png` | An octagon badge with a wing point at each corner. The mark is a diamond with four rings. Each ring has a round hole with a chevron that points out. |
| `token/stun.svg` | `token/stun.png` | A round triangle badge with a point on each side and a point at the bottom. The mark is a seven-point burst and a zigzag bolt with a sharp tail. The grey shadow of the bolt stays. |
| `token/enrage.svg` | `token/enrage.png` | A pentagon badge with five small points. The mark is a crown of three spikes on a burst of eight spikes, with an eye and a brow line. |
| `token/generic-green.svg` | `token/generic-green.png` | A rounded rhombus plate. The badge is a burst with ten points, a dark outline and a darker lower edge. The core is a dark burst with eight points. A scratch Go program traced these outlines from the PNG file and simplified them to straight lines. |
| `token/generic-purple.svg` | `token/generic-purple.png` | The same drawing in purple. |
| `token/generic-empty.svg` | `token/generic-empty.png` | The plate only. |
| `token/key-yellow-forged.svg` | `token/key-yellow-forged.png` | A key: a stone rim, the colored energy, three silver bands at the edge, a silver ring, a curved blade under the center and one at the lower right. Six gems in silver mounts: one in the center and five at different sizes around it. |
| `token/key-blue-forged.svg` | `token/key-blue-forged.png` | The same drawing with blue energy. |
| `token/key-red-forged.svg` | `token/key-red-forged.png` | The same drawing with red energy. |
| `token/key-yellow-unforged.svg` | `token/key-yellow-unforged.png` | The same drawing in grey metal with empty sockets and a thin yellow ring at the center. |
| `token/key-blue-unforged.svg` | `token/key-blue-unforged.png` | The unforged key with a thin blue ring. |
| `token/key-red-unforged.svg` | `token/key-red-unforged.png` | The unforged key with a thin red ring. |

The key colors differ only in the energy and the center ring, but an image tag cannot change a fill, so each color has a file.
The gems are orange in all colors, as on the tokens.
The keys replaced `token/key-forged.svg` and `token/key-unforged.svg` (our drawings of the rulebook image, `_refs/rulebook/key-forged-mrb-p17.png` and `_refs/rulebook/key-unforged-mrb-p17.png`).
The rulebook references are the token images in the KeyForge Master Rulebook v18.4, which we got with `pdfcpu extract -m image`.

## Bonus icons

The official full-color bonus icons, which the user collected on 2026-12-01 (ADR 0010). Each file is the original PNG, renamed. The drawn SVGs in `stat/` stay for places that need a vector.

| File | Original |
| --- | --- |
| `bonus/aember.png` | `kf-bonus-aember.png` |
| `bonus/capture.png` | `kf-bonus-capture.png` |
| `bonus/damage.png` | `kf-bonus-damage.png` |
| `bonus/discard.png` | `kf-bonus-discard.png` |
| `bonus/draw.png` | `kf-bonus-draw.png` |

The SVG bonus icons are traces of the official bonus icons, in full color.
The tracer sorts the pixels into a few flat colors, draws the whole shape in the darkest color, and traces each other color on top of it.
Before the trace, it blurs each color mask a little and cuts it at the half value, so the trace has no pixel steps and few nodes.
The tracer is a scratch Go program with github.com/dennwc/gotrace, as for the set icons.
The bonus icons on the Master Vault deck page are the same art at about 110 px, so we traced the larger copies.
Use the SVG files. The PNG files stay for the sites that draw raster icons, for example the decklist image.

| File | Source | Method |
| --- | --- | --- |
| `bonus/aember.svg` | `bonus/aember.png` | Traced, 2 colors, smoothed |
| `bonus/capture.svg` | `bonus/capture.png` | Traced, 3 colors, smoothed |
| `bonus/damage.svg` | `bonus/damage.png` | Traced, 2 colors, smoothed |
| `bonus/discard.svg` | `bonus/discard.png` | Traced, 2 colors, smoothed |
| `bonus/draw.svg` | `bonus/draw.png` | Traced, 2 colors, smoothed |
| `bonus/power.svg` | The +1 power counter of the KeyForge 1.1 punchboard (`token/power.png`, visual reference only) | Drawn on 2026-12-04: the power badge with a dark rim, a red face, and a white "+1" with a dark outline. The badge is a diamond (the straight points) on a square (the diagonal points), as on the counter. We measured the outline of the counter: the straight points are 61 px from the center, the diagonal points 57.8 px, and the notches 49.5 px, 31 degrees from the straight points. So the diagonal points are shorter and narrower than the straight points. The straight points are round, and the diagonal points are almost sharp. The old drawing was a regular eight-point star. |
| `bonus/enhance-power-2.svg` | The +1 power enhance icon in the Enhance text of Draconian Measures cards, for example Colt Sleven (an 850 px image from the user, visual reference only) | Drawn on 2026-12-22: a red outline of a square and a diamond, with round diamond points, and a white face. The outline is thicker than on the card, so that it reads at text size. It replaces `bonus/enhance-power.svg` (thinner, with no face), which stays in the bucket. Use it only for a +1 power enhancement: the Enhance attribute and the Enhance text. Other uses of the +1 power counter keep `bonus/power.svg`. |

## References

| File | Source |
| --- | --- |
| `_refs/archonarcana/*.png` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/><file name> |
| `_refs/rulebook/aember-mrb-p07.png` | KeyForge Master Rulebook v18.4, page 7. We got the image with `pdfcpu extract -m image`. |
| `_refs/decklist/1.png`, `_refs/decklist/2.png` | Photos of KeyForge deck list cards from the user. |

## Sites

| File | Source | Method | Notes |
| --- | --- | --- | --- |
| `site/archonarcana.png` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/Wiki.png>, the logo of the wiki, on 2026-12-09. | Copied | The Archon Arcana logo: a pyramid with an eye over an open book, with the name. 160 x 160 px. The landing page of keyforge.cards links to Archon Arcana with it. |
| `site/decksofkeyforge.png` | The user gave the file on 2026-12-06. | Copied | The Decks of KeyForge app icon: a blue key on yellow. 256 x 256 px. The deck page links to the deck on Decks of KeyForge with it. |
| `site/drazscore.png` | <https://www.drazscore.com/images/drazscore-logo.png>, the logo of the site, on 2026-12-09. | Scaled to 256 px wide, in the middle of a black 256 x 256 px square. The logo has a black background. | The draZscore logo. The site favicon is 32 x 32 px only. The landing page of keyforge.cards links to draZscore with it. |
| `site/gamefound.png` | The 180 x 180 px touch icon of gamefound.com, from the Google favicon service (<https://www.google.com/s2/favicons?domain=gamefound.com&sz=256>), on 2026-12-11. gamefound.com blocks direct automated requests. | Scaled to 216 x 216 px, in the middle of a white 256 x 256 px square. The source has a clear background. | The Gamefound logo: a green "G". 256 x 256 px. The landing page of keyforge.cards links to the Gamefound campaigns with it. |
| `site/keychain.png` | <https://res.cloudinary.com/dig7eguxo/image/upload/v1750266102/KC_SQUARE_DARK_512px_gxfgyp.png>, the 512 px app icon in the web manifest of keychain.sloppylabwork.com, on 2026-12-11. | Scaled to 256 x 256 px. The site favicon is 32 x 32 px only. | The KeyChain logo: a yellow "K" and a white "C" over chain links on black. 256 x 256 px. The landing page of keyforge.cards links to KeyChain with it. |
| `site/keyforging.png` | The red texture of the footer of keyforging.com, <https://keyforging.com/wp-content/uploads/2022/06/Copy-of-Red-Texture.png> (2000 x 1459 px), and the "KF" logo, <https://keyforging.com/wp-content/uploads/2022/06/SQUAREAsset-23.png> (600 x 600 px), on 2026-12-09. | Composed once by hand with ffmpeg. The middle 1459 x 1459 px of the texture, scaled to 512 x 512 px. The logo, cropped to the 450 x 450 px square around the "KF" and scaled to 440 x 440 px, on top in the middle. | The yellow "KF" logo of KeyForge on the red texture of keyforging.com. 512 x 512 px. The landing page of keyforge.cards links to the official KeyForge site with it. The deck page links to the deck on Master Vault with it. |
| `site/kfstats.png` | <https://kfstats.com/favicon.svg>, the favicon of KFStats Hub, on 2026-12-11. | Drawn with headless Chrome at 256 x 256 px on white. | The KFStats logo: an orange Æmber gem. 256 x 256 px. The landing page of keyforge.cards links to KFStats Hub with it. |
| `site/primordialdawn.png` | <https://keyforging.com/wp-content/uploads/2026/12/KF_SE26_Abiogenesis_FinalCMYK-Von-Milano-e1796946900262.jpg>, the art of the Primordial Dawn news post on keyforging.com (825 x 600 px), on 2026-12-11. | The 360 x 360 px square at x 410, y 130, scaled to 256 x 256 px with ffmpeg. | A Primordial in front of the slime tree. 256 x 256 px. The landing page of keyforge.cards links to the Primordial Dawn special event with it. |
| `site/reddit.png` | <https://www.redditstatic.com/desktop2x/img/favicon/apple-icon-180x180.png>, the touch icon of Reddit, on 2026-12-09. | The Snoo head cut from the speech bubble, scaled to 66 % of a 256 x 256 px square of Reddit orange (#FF4500). The bubble is the same orange, so it merges into the square. | The Reddit logo: the white Snoo head on orange, with no bubble, so that it fits a rounded-square frame. 256 x 256 px. The landing page of keyforge.cards links to the KeyForge subreddit with it. |
| `site/netherforgelions.png` | <https://netherforgelions.nl/favicon.ico>, the lion logo of the site (an 850 x 958 px PNG), on 2026-12-10. | Scaled to 210 px high, in the middle of a #141414 256 x 256 px square. The lion face is white, so the logo needs a dark background. | The NetherForge Lions logo: a lion face in red, blue and orange flames. 256 x 256 px. The landing page of keyforge.cards links to NetherForge Lions with it. |
| `site/sloppylabwork.png` | The user gave the file on 2026-12-11 (an 800 x 800 px PNG with a clear background). | Put on white, cropped to the 580 x 660 px box of the logo, and scaled to 216 px high, in the middle of a white 256 x 256 px square. | The Sloppy Labwork logo: a purple flask in a purple downward arrow, with black and white outlines. 256 x 256 px. The landing page of keyforge.cards links to Sloppy Labwork with it. |
| `site/thecrucible.png` | <https://thecrucible.online/apple-touch-icon.png>, the touch icon of The Crucible Online, on 2026-12-09. | Scaled to 256 x 256 px on white, with a 4 % margin, then inverted. The source is black on a clear background. | The "TCO" key logo, the same as the favicon, in white on black. The landing page of keyforge.cards links to The Crucible Online with it. |

## Abilities

Our own icons for the card ability triggers (`derive.Abilities`). For each trigger, Gemini drew 4
ideas from an explanation of the trigger and a sheet of our current icons. The user picked one, and
asked for more rounds for reap, omni and scrap. The tracer is the scratch gotrace program described at
the top of this file. "After Fight" and "After Reap" use the fight and reap icons.

| File | Source | Method | Notes |
| --- | --- | --- | --- |
| `ability/play.svg` | Gemini (gemini-nano-banana-3) sheet `play` (redraw round 2), candidate 1 of 4, made 2026-12-13 with our icons as the style reference and the current icon as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `ability/fight.svg` | Gemini (gemini-nano-banana-3) sheet `fight` (redraw round 4), candidate 3 of 4, made 2026-12-13 with our icons as the style reference and the draft that the user picked in the round before as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `ability/beforefight.svg` | Gemini (gemini-nano-banana-3) sheet `beforefight` (redraw round 4), candidate 3 of 4, made 2026-12-13 with our icons as the style reference and the draft that the user picked in the round before as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `ability/action.svg` | Gemini (gemini-nano-banana-3) sheet `action` (redraw round 4), candidate 1 of 4, made 2026-12-13 with our icons as the style reference and the draft that the user picked in the round before as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `ability/omni.svg` | Gemini (gemini-nano-banana-3) sheet `omni` (redraw round 2), candidate 4 of 4, made 2026-12-13 with our icons as the style reference and the current icon as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `ability/destroyed.svg` | Gemini (gemini-nano-banana-3) sheet `destroyed` (redraw round 2), candidate 4 of 4, made 2026-12-13 with our icons as the style reference and the current icon as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `ability/leavesplay.svg` | Gemini (gemini-nano-banana-3) sheet `leavesplay` (redraw round 2), candidate 1 of 4, made 2026-12-13 with our icons as the style reference and the current icon as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
| `ability/scrap.svg` | Gemini (gemini-nano-banana-3) sheet `scrap` (redraw round 2), candidate 4 of 4, made 2026-12-13 with our icons as the style reference and the current icon as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Mirrored left to right. Traced with gotrace into one even-odd path in `currentColor`. |
| `ability/fate.svg` | Gemini (gemini-nano-banana-3) sheet `fate`, candidate 4 of 4, made 2026-12-13 with our type and keyword icons as the style reference | Traced | One of 4 ideas, picked by the user. Traced with gotrace into one even-odd path in `currentColor`. |
| `ability/reap.svg` | Gemini (gemini-nano-banana-3) sheet `reap` (redraw round 3), candidate 2 of 4, made 2026-12-13 with our icons as the style reference and the draft that the user picked in the round before as the base | Traced | Picked by the user in the 2026-12-13 icon pass for one look and feel. Traced with gotrace into one even-odd path in `currentColor`. |
