# Icon sources

This file lists the source of each icon file.

- "Copied" means the file is the source file, byte for byte.
- "Traced" means our tool traced the reference into a single-color SVG. The SVG uses `fill="currentColor"`.
- "Drawn" means we drew the SVG by hand. The SVG uses `currentColor`.
- The `_refs/` folder holds the reference images. The user decides later if the repo keeps them.
- The tracer is a scratch Go program. It uses github.com/dennwc/gotrace (a Go port of potrace). It is not in this repo.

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
| `set/shatteredreality.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/thumb/SR.png/58px-SR.png>, from the Archon Arcana Sets page that the user saved on 2026-12-04 (`_refs/archonarcana/SR-thumb.png`, 29 x 32 px) | Traced from SR-thumb.png, scaled up 12 times | Shattered Reality, set 11, expected in Q4 2026. The reference is a small thumbnail, so the edges are rough. Trace it again from the full `SR.png` (451 x 500 px) when we have it. |
| `set/certaindarkness.svg` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/thumb/CD.png/60px-CD.png>, from the same saved page (`_refs/archonarcana/CD-thumb.png`, 30 x 30 px) | Traced from CD-thumb.png, scaled up 12 times | Certain Darkness (September 2025): 7 fixed Darkness cards for the Void side deck. The same note as for Shattered Reality: trace it again from the full `CD.png` (500 x 500 px). |

The Archon Arcana wiki uses one Vault Masters icon for every year (`_refs/archonarcana/VM23.png` and `VM24.png` are the same image): a double triangle that points down, with a thick oval ring.
Our Vault Masters icons keep the double triangle and put the year in a filled circle, so each year has its own icon.
On 2026-12-04 the user saved the Archon Arcana Sets page, and we compared it with our set list.
Archon Arcana lists two sets that we had no icon for: Shattered Reality (SR) and Certain Darkness (CD).
Archon Arcana does not list the Anomaly expansion symbol. Its More Mutation icon (`MORE.png`) is the same shape as our `set/moremutation.svg`.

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

### Marks

A mark is a badge that Master Vault shows next to the card name in a deck list.
The Master Vault calls them `card_rarity` too.

| File | Original | Method | Notes |
| --- | --- | --- | --- |
| `mark/maverick.svg` | `card_rarity/maverick.svg` | Copied, made single-color | A maverick card. |
| `mark/legacy.svg` | `card_rarity/legacy.svg` | Copied, made single-color | A legacy card. |
| `mark/revenant.svg` | `card_rarity/revenant.svg` | Copied, made single-color | A revenant card. The original is a font glyph. |
| `mark/skybeast.svg` | `card_rarity/skybeast.svg` | Copied, made single-color | A skybeast card. It keeps `fill-rule="evenodd"`. |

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
| `type/tide.svg` | `card_type/tide.svg` | Copied, made single-color | New. The Tide card. `stat/tide.svg` is the same file. |

### Bonus

| File | Source | Method | Notes |
| --- | --- | --- | --- |
| `bonus/power.png` | <https://www.keyforgegame.com/images/126b1993a6979df1132a9527c12e80b1.png> (`~/images/single_deck/card_bonus/power.png`) | Copied | The +1 power bonus icon, 100 x 100 px. New. |

### Master Vault files that we did not adopt

- `card_bonus/{aember,capture,damage,discard,draw}.png`: 109 to 126 px. Our `bonus/*.png` files are the same art at 354 to 502 px.
- `card_bonus/<house>.png` and the house images at `https://mastervault-storage-prod.s3.amazonaws.com/media/houses/`: 100 px copies of the house icons. Our keyteki copies are 103 to 145 px.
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
| `stat/power.svg` | The power badge on printed cards, for example General Xalvador (CC 157), and the Master Vault `card_bonus/power.png` (visual reference only) | Drawn | Our own power shape: a square and the same square turned 45 degrees, as one eight-point outline. The points and the notches are round, as on the card. Redrawn on 2026-12-04. The old shape was a 12-point burst. |
| `stat/armor.svg` | The armor badge on printed cards, for example Bulwark (CotA 238) and General Xalvador (CC 157) (visual reference only) | Drawn | Our own shield: the top edge rises to a low point in the middle, and the sides curve in to the point at the bottom, as on the card. Redrawn on 2026-12-04. |
| `stat/tide.svg` | Master Vault `card_type/tide.svg` | Copied, made single-color | The same file as `type/tide.svg`. It replaced our own wave drawing on 2026-12-04, so the tide icon matches Master Vault. |
| `stat/aember.svg` | `bonus/aember.svg` | Copy | The same file as `bonus/aember.svg`: the Master Vault Æmber bonus icon. It replaced our own gem drawing on 2026-12-04. |
| `stat/capture.svg` | `bonus/capture.svg` | Copy | The same file as `bonus/capture.svg`. It replaced our own drawing on 2026-12-04. |
| `stat/damage.svg` | `bonus/damage.svg` | Copy | The same file as `bonus/damage.svg`. It replaced our own drawing on 2026-12-04. |
| `stat/draw.svg` | `bonus/draw.svg` | Copy | The same file as `bonus/draw.svg`. It replaced our own drawing on 2026-12-04. |
| `stat/discard.svg` | `bonus/discard.svg` | Copy | The same file as `bonus/discard.svg`. It replaced our own drawing on 2026-12-04. |
| `stat/power-badge.svg` | The power badge on printed cards, for example General Xalvador (CC 157) (visual reference only) | Drawn | The power badge of the card frame in full color: the `stat/power.svg` outline, a dark red rim, and a lighter red face with a gradient. A badge shows the number on top of it. Redrawn on 2026-12-04. It was the sharp outline of keyforge-gallery `internal/web/static/img/power.svg` at commit 9c2cd6b. |
| `stat/armor-badge.svg` | The armor badge on printed cards, for example Bulwark (CotA 238) (visual reference only) | Drawn | The armor shield of the card frame in full color: the `stat/armor.svg` outline, a dark grey rim, and a silver face with a gradient. Redrawn on 2026-12-04. It was the flat-top shield of keyforge-gallery `internal/web/static/img/armor.svg` at commit 9c2cd6b. |

## Tokens

The user collected these official token images on 2026-12-01 (ADR 0010). Each file is the original PNG, renamed. `token/aember-6.png` was shrunk from 512 px to 256 px.

| File | Original | Notes |
| --- | --- | --- |
| `token/aember.png` | `kf-token-aember.png` | One Æmber token. |
| `token/aember-6.png` | `kf-token-aember-6.png` | Six Æmber tokens. |
| `token/armor.png` | `kf-token-armor.png` | The armor status card shield. |
| `token/chain-tracker.png` | `kf-token-chain-tracker.png` | The chain tracker dial. |
| `token/damage-1.png` | `kf-token-damage-1.png` | A damage token with the value 1. |
| `token/damage-3.png` | `kf-token-damage-3.png` | A damage token with the value 3. |
| `token/damage-5.png` | `kf-token-damage-5.png` | A damage token with the value 5. |
| `token/enrage.png` | `kf-token-enrage.png` | The enrage status counter. |
| `token/stun.png` | `kf-token-stun.png` | The stun status counter. |
| `token/ward.png` | `kf-token-ward.png` | The ward status counter. |
| `token/generic-green.png` | `kf-token-generic-green.png` | A blank status counter. |
| `token/generic-red.png` | `kf-token-generic-red.png` | A blank status counter. |
| `token/keys-curve.png` | `kf-token-keys-curve.png` | The three keys, forged. |
| `token/keys-line.png` | `kf-token-keys-line.png` | The three keys, forged. |
| `token/key-blue-forged.png` | `kf-token-key-blue-forged.png` | A forged key. |
| `token/key-blue-unforged.png` | `kf-token-key-blue-unforged.png` | An unforged key. |
| `token/key-red-forged.png` | `kf-token-key-red-forged.png` | A forged key. |
| `token/key-red-unforged.png` | `kf-token-key-red-unforged.png` | An unforged key. |
| `token/key-yellow-forged.png` | `kf-token-key-yellow-forged.png` | A forged key. |
| `token/key-yellow-unforged.png` | `kf-token-key-yellow-unforged.png` | An unforged key. |
| `token/power.png` | `kf-token-power-1.png` | The +1 power counter. |

| `token/aember-gem-1.webp` … `token/aember-gem-6.webp` | keyforge-bingo `internal/web/static/img/bg/aember1.webp` … `aember6.webp` at commit 1d059e4 | Six single Æmber gems, each drawn a little differently. Copied as webp, 152 to 166 px. |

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
The tracer is a scratch Go program with github.com/dennwc/gotrace, as for the set icons.
The bonus icons on the Master Vault deck page are the same art at about 110 px, so we traced the larger copies.
Use the SVG files. The PNG files stay for the sites that draw raster icons, for example the decklist image.

| File | Source | Method |
| --- | --- | --- |
| `bonus/aember.svg` | `bonus/aember.png` | Traced, 2 colors |
| `bonus/capture.svg` | `bonus/capture.png` | Traced, 3 colors |
| `bonus/damage.svg` | `bonus/damage.png` | Traced, 2 colors |
| `bonus/discard.svg` | `bonus/discard.png` | Traced, 2 colors |
| `bonus/draw.svg` | `bonus/draw.png` | Traced, 2 colors |
| `bonus/power.svg` | `bonus/power.png` (Master Vault, 100 px), scaled up 4 times | Traced, 3 colors: the dark rim, the red face and the white "+1". The trace leaves out the thin highlights. |

## References

| File | Source |
| --- | --- |
| `_refs/archonarcana/*.png` | <https://mywikis-wiki-media.s3.us-central-1.wasabisys.com/archonarcana/><file name> |
| `_refs/rulebook/aember-mrb-p07.png` | KeyForge Master Rulebook v18.4, page 7. We got the image with `pdfcpu extract -m image`. |
| `_refs/decklist/1.png`, `_refs/decklist/2.png` | Photos of KeyForge deck list cards from the user. |
