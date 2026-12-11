# Enhancement sprites

The inputs of the enhancement sprite pipeline (package `enhance`). The
pipeline makes the bonus icon sprites that the deck page draws on a Master
Vault card image.

## How it works

The column of bonus icons has five places. A sprite is a stack of layers:

| Layer            | Count               | Cut            | Reference                                            |
| ---------------- | ------------------- | -------------- | ---------------------------------------------------- |
| `gem-<k>`        | 1 a place           | `gem<k>.txt`   | The `gem` card (Primordial Vault)                    |
| `lightning-<k>`  | 1 a place           | `plate<k>.txt` | Scans with a lightning icon at place k               |
| `ribbon-<h>-<k>` | 1 a house and place | `plate<k>.txt` | Scans of the house, else the `shape` card recolored  |
| `icon-<kind>`    | 1 a kind            | The key color  | Scans of the icon                                    |
| `badge-<h>`      | 1 a house           | The bonus disc | `assets/icons/house-circle/<h>.png`                  |

A sprite at place k uses only the plate and gem layers of place k. Icon and
badge layers are the same art at every place.

Gemini restores each group of layers from the scans on one 3 x 2 sheet. Each
request is stateless: it gets only the reference sheet, never an earlier
output. The code then registers each cell, cuts it, and stacks the layers.

## Files

- `houses.tsv`: the houses with a ribbon, and the ribbon color. Elders uses
  the Mars ribbon and badge.
- `refs.tsv`: the page-aligned card scans and what each place holds. The
  roles column marks the `gem` card and the ribbon `shape` card.
- `mv.tsv`: the Master Vault image of each card, for the composites.
- `cuts/`: the gem and plate cut paths, in page px (738 x 1048) at their
  place.

The images are not in git. They are in `tmp/enhance`:

- `refs/`: the page-aligned scans that `refs.tsv` names.
- `mv/`: the Master Vault images that `mv.tsv` names.
- `runs/<tag>/`: one pass: `in/` (the sheets and briefs), `out/` (the
  Gemini replies), `layers/`, `stacks/`.
- `review.html`: the review page of the last run.
- `pnp/`: the page renders of the four Mass Mutation print-and-play decks,
  from `deck1` to `deck4` in the KeyForge PnP download. `strips.png` shows
  their icon strips side by side.
- `dok/`: the Decks of KeyForge lists of the enhanced decks.
- `tools/scanfit`: the fit of a scan to the gem cuts.

## Run a pass

1. Run `mage enhance:run <tag> all`. It decrypts the Gemini key, then
   prepares, generates (one batch), cuts, composes, and writes the review
   page.
2. Run `mage enhance:serve` and open <http://127.0.0.1:8765/review.html>.
3. After a change to the cuts or the code, run `mage enhance:rebuild <tag>`.
   It makes no Gemini call.

Use a new tag for each pass. `generate` refuses a run that already has
replies.

To make only some sheets again, run
`mage enhance:redo <tag> <from> <houses> <sheet,sheet>`. The new run sends
only those sheets and takes every other layer from run `<from>`. The sheet
names are the file names in `runs/<from>/in/`.

The ribbon sheets are one a place, for up to 6 houses: `ribbons-<place>`.
Image 1 is a flat layout of each ribbon in the house color with the gem.
Image 2 is the printed ribbon of each house on real cards: a print-and-play
page, else the Master Vault image, else a scan.

Each reference crop snaps to the gem, icon or badge layer of `<from>`
before it goes to Gemini. Magenta in an input marks where the place above
covers the part.

## Add a new house

1. Add the house to `houses.tsv` with its ribbon color.
2. Add its badge as `assets/icons/house-circle/<slug>.png`.
3. Optional: add page-aligned scans of its cards to `refs.tsv` and
   `tmp/enhance/refs/`. Without scans, the ribbons come from the `shape`
   card recolored.
4. Run `mage enhance:run <tag> <slug>`.
