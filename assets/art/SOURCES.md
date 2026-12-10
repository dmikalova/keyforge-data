# Art sources

This file lists the source of each art file. All files are official KeyForge
art (Ghost Galaxy, and Fantasy Flight Games for the older sets) that the user
collected on 2026-12-01. Each file is the original converted to webp with
`cwebp`. Files wider than the limit below were resized to it.

| Group     | Width limit | Quality |
| --------- | ----------- | ------- |
| `logo`    | 1200 px     | 82      |
| `bg`      | 1600 px     | 82      |
| `texture` | 1600 px     | 75      |
| `box`     | 800 px      | 82      |
| `set`     | 800 px      | 82      |
| `product` | 1200 px     | 82      |

## Logos

| File                                 | Original                                      | Notes                                      |
| ------------------------------------ | --------------------------------------------- | ------------------------------------------ |
| `logo/keyforge.webp`                 | `kf-logo.png`                                 | The KeyForge logo, transparent background. |
| `logo/keyforge-flat.webp`            | `kf-logo-flat.png`                            | Flat colors.                               |
| `logo/keyforge-bw.webp`              | `kf-logo-bw.png`                              | Silver.                                    |
| `logo/keyforge-gray.webp`            | `kf-logo-gray.webp`                           | On a gray texture.                         |
| `logo/keyforge-bokeh.webp`           | `kf-logo-bokeh.jpg`                           | On a dark background with lights.          |
| `logo/keyforge-ageofascension.webp`  | `kf-logo-aoa.png`                             | With "Age of Ascension".                   |
| `logo/keyforge-worldscollide.webp`   | `kf-logo-wc.png`                              | With "Worlds Collide".                     |
| `logo/keyforge-quick-reference.webp` | `kf-logo-quick-reference.png`                 | With a "Quick Reference" banner.           |
| `logo/quick-reference.webp`          | `kf-quick-reference.png`                      | The "Quick Reference" banner alone.        |
| `logo/keyforge-adventures.webp`      | `FFG-keyforge-adventures_logo_700px-wide.png` | KeyForge Adventures.                       |
| `logo/kf.webp`                       | `kf-logo-kf-flat.png`                         | The "KF" mark.                             |
| `logo/kf-key.webp`                   | `kf-linktree-official.png`                    | The "KF" mark on a key, square.            |
| `logo/key.webp`                      | `kf-linktree-logo.png`                        | A key token, square.                       |

## Backgrounds

| File                    | Original                  |
| ----------------------- | ------------------------- |
| `bg/abyssal.webp`       | `kf-bg-abyssal.png`       |
| `bg/chaosodon.webp`     | `kf-bg-chaosodon.png`     |
| `bg/geneticblast.webp`  | `kf-bg-geneticblast.webp` |
| `bg/swamp.webp`         | `kf-bg-swamp.jpg`         |
| `bg/wildwormhole.webp`  | `kf-bg-wildwormhole.jpg`  |
| `bg/worldscollide.webp` | `kf-bg-worldscollide.jpg` |
| `bg/keyraken.webp`      | `kf-keyraken.jpg`         |
| `bg/flyer.webp`         | `kf-flyer-bg.png`         |
| `bg/header.webp`        | `kf-header.png`           |

## Set textures, boxes and set art

| File                                | Original                                              |
| ----------------------------------- | ----------------------------------------------------- |
| `texture/ageofascension.webp`       | `kf-texture-aoa.png` (blue)                           |
| `texture/callofthearchons.webp`     | `kf-texture-cota.png` (red)                           |
| `texture/worldscollide.webp`        | `kf-texture-wc.png` (purple)                          |
| `texture/windsofexchange.webp`      | `kf-texture-woe.png` (green)                          |
| `box/starter-ageofascension.webp`   | `Starter-aoa.jpg`                                     |
| `box/starter-callofthearchons.webp` | `Starter-cota.jpg`                                    |
| `box/starter-darktidings.webp`      | `Starter-dt.jpg`                                      |
| `box/starter-massmutation.webp`     | `Starter-mm.jpg`                                      |
| `box/starter-worldscollide.webp`    | `Starter-wc.jpg`                                      |
| `box/starter-windsofexchange.webp`  | `Starter-WoE.jpg`                                     |
| `set/ageofascension.webp`           | `Age of Ascension Square Logo - Icon.png`             |
| `set/callofthearchons.webp`         | `Call of the Archons Square Logo - Icon.png`          |
| `set/darktidings.webp`              | `Dark Tidings Square Logo - Icon.png`                 |
| `set/grimreminders.webp`            | `Grim Reminders Square Logo - ARCX - TopLeft.png`     |
| `set/massmutation.webp`             | `Mass Mutation Square Logo - Icon.png`                |
| `set/vaultmasters2023.webp`         | `Vault Masters 2023 Square Logo - ARCX - TopLeft.png` |
| `set/windsofexchange.webp`          | `Winds of Exchange Square Logo - Icon.png`            |
| `set/worldscollide.webp`            | `World_s Collide Square Logo - Icon.png`              |

## Product photos

| File                               | Original          | Notes                                |
| ---------------------------------- | ----------------- | ------------------------------------ |
| `product/tokens.webp`              | `kf-tokens.png`   | Keys, Æmber and damage tokens.       |
| `product/deluxe.webp`              | `kf-deluxe.png`   | The deluxe archon deck box contents. |
| `product/cards-grimreminders.webp` | `kf-cards-gr.png` | Grim Reminders cards on a box.       |

## House symbols

The full-color house symbols at 200 px (Redemption 400 px, Keyraken 58 px),
from keyforge-bingo `internal/web/static/img/bg/<house>.webp` at commit
1d059e4. keyforge-bingo got them from the bingo-generator in
keyforge-scripts. They are the same art as the keyteki house icons in
`assets/icons/house/`, but larger; the mklv-ui house themes take their seed
colors from them. The file name is the house slug of the dataset.

| File                      | Original (keyforge-bingo `img/bg/`) |
| ------------------------- | ----------------------------------- |
| `house/brobnar.webp`      | `brobnar.webp`                      |
| `house/dis.webp`          | `dis.webp`                          |
| `house/ekwidon.webp`      | `ekwidon.webp`                      |
| `house/geistoid.webp`     | `geistoid.webp`                     |
| `house/keyraken.webp`     | `keyraken.webp`                     |
| `house/logos.webp`        | `logos.webp`                        |
| `house/mars.webp`         | `mars.webp`                         |
| `house/redemption.webp`   | `redemption.webp`                   |
| `house/sanctum.webp`      | `sanctum.webp`                      |
| `house/saurian.webp`      | `saurian.webp`                      |
| `house/shadows.webp`      | `shadows.webp`                      |
| `house/skyborn.webp`      | `skyborn.webp`                      |
| `house/staralliance.webp` | `star-alliance.webp`                |
| `house/unfathomable.webp` | `unfathomable.webp`                 |
| `house/untamed.webp`      | `untamed.webp`                      |

## Maps

The user collected `kf-map.png` (4158 x 3046 px) on 2026-12-09. The files are
lossless webp (`cwebp -lossless -z 9`).

| File                   | Original     | Notes                                                               |
| ---------------------- | ------------ | ------------------------------------------------------------------- |
| `map/kf-map.webp`      | `kf-map.png` | Resized to 480 px wide. The landing page Local groups tile uses it. |
| `map/kf-map-full.webp` | `kf-map.png` | Full size, 26 MB. Only in the bucket: too large for the repository. |
