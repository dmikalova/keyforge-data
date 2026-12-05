# 0013: One icon box, redrawn traces, and round house badges

Status: accepted. It changes the view box part of ADR 0012.

## Context

The icons had different boxes. The Master Vault icons had their own view
boxes, and some traces had a wide empty margin. Other traces touched the edge
of the box, so the browser cut them. At the same size, the icons did not line
up with the text and with each other.

Some traces followed the pixels of a small source: the +1 power bonus icon
(100 px) and the Shattered Reality and Certain Darkness set icons (30 px
thumbnails). The edges had steps, and the shapes were not correct.

The Master Vault deck page shows each house as a round badge: the house icon
in a colored circle. The user wants Cards and Decks to look like Master Vault.

## Decision

- Every SVG icon has a square view box `0 0 s s`. The drawing is in the
  middle, and its longer side is 92 % of `s`. A group moves the drawing. A
  view box origin other than 0 0 is not used, because oksvg (the decklist
  renderer) does not scale it.
- The PNG icons in `bonus/` and `house-circle/` are cut to the same box.
  The house icons in `house/` and the token PNG files do not change.
- A trace of a small source is redrawn or traced again from a larger source.
  The tracer blurs each color mask a little before the trace, so the paths
  have no pixel steps and few nodes.
- The +1 power bonus icon is our own drawing of the Master Vault icon.
- New SVG tokens: `token/ward`, `token/stun`, `token/enrage`,
  `token/key-forged` and `token/key-unforged`. They are our own drawings of
  the rulebook tokens, with flat colors. On 2026-12-04 the two key files
  became one file for each key color and state, `token/key-<color>-<state>`.
- New group `house-circle/`: the Master Vault round house badges. Cards and
  Decks show them for a house. Learn and the minigames keep `house/`.
- `assets/icons/SOURCES.md` records the source of each file.

## Consequences

- A page can show any two icons at the same size, and they line up.
- `mage icons:publish` uploads `house-circle/` as webp.
- The house circles are 100 px (200 px for three houses). They are sharp up
  to about 48 CSS px on a 2x screen. Master Vault has no larger copy.
- Master Vault has no Elders circle. A site shows the Mars circle for it.
