# 0012: Official Master Vault icons for rarity, type and marks

Status: accepted. It changes the rarity and card type parts of ADR 0005.
ADR 0013 changes the view boxes.

## Context

ADR 0005 drew our own rarity and card type icons from photos of deck list
cards. The Master Vault deck page has the official icons as single-color
SVGs: the rarities, the card types, and the marks next to a card name
(maverick, legacy, revenant, skybeast). It also has the official +1 power
bonus icon. We had no maverick, legacy, evil twin, prophecy, tide or archon
power icon.

## Decision

- Use the Master Vault SVGs for `rarity/` and `type/`. Keep the paths as
  they are. Change the fill to `currentColor`, and remove the clip path and
  the style block.
- Put the card marks in a new group `mark/`: `maverick`, `legacy`,
  `revenant` and `skybeast`. A mark is not a rarity: a card has one rarity
  and can have more than one mark.
- A name is the Master Vault value in lower case, with no spaces or
  hyphens: `rarity/eviltwin`, `type/archonpower`, `type/tokencreature`.
- Keep the file names of ADR 0005, so a site needs no change.
- Draw `stat/power` and `stat/armor` and their badges ourselves from the
  printed card frame. The Master Vault has no armor icon, and its power
  icon is the +1 bonus icon.
- Use the Master Vault look for every icon except the houses and the sets.
  Keep our house icons and our set icons.
- The bonus icons (aember, capture, damage, discard, draw, power) are
  full-color SVG traces of the official bonus art in `bonus/`. The old
  names in `stat/` are copies of them, and `stat/tide` is a copy of
  `type/tide`, so a site needs no change.
- Trace an official icon that is only a small PNG into a clean SVG.

## Consequences

- The rarity and type icons are filled shapes now, not outlines.
- The view boxes are the Master Vault view boxes. They are not all square,
  so a page must fit the icon in its box (`contain`).
- `assets/icons/SOURCES.md` records the original file of each icon.
