# Card art overlay

The inputs of the card art overlay pipeline (package `cardartoverlay`). The
pipeline makes the layers that the deck page draws on a Master Vault card
image: the bonus icons, the maverick markers and the house logo swaps.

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
  roles column marks the `gem` card, the ribbon `shape` card, and a
  `misprint` card whose scan prints a wrong ribbon (Sandwyrm).
- `mv.tsv`: the Master Vault image of each card, for the composites.
- `cuts/`: the gem and plate cut paths, in page px (738 x 1048) at their
  place.
- `plates.tsv`: the houseless cards and the print-and-play pages of the
  corner plate variants.
- `plate-refs.tsv`: the real cards of each corner plate variant and house,
  for the Gemini recolor.
- `maverick.png`: the maverick plate of the top right corner, a Gemini
  restoration of the plate on maverick card scans, with its background keyed
  out. It covers the top right 96 x 96 Master Vault px.
- `maverick-artifact.png`: the maverick marker of an artifact, under the right
  end of the title banner. Gemini redrew it from a maverick artifact scan, in
  rounds: the shape of one draft, the look of another, finished tips, and the
  gold icon as an inlay like the other markers. It covers the 106 x 106 Master
  Vault px at (194, 24), so its tail and its bottom tip fit.
- `maverick-upgrade.png`: the maverick marker of an upgrade, where the text
  box meets the art window on the right. A Gemini restoration of the marker
  on a maverick upgrade scan, at 0.9 of the reply, moved onto the frame
  line and 0.6 Master Vault px down to match the print. It covers the 76 x
  76 Master Vault px at (224, 164).
- `gemini/`: the accepted Gemini output, as lossless WebP. A publish reads
  only these files and makes no Gemini call:
  - `layers/`: the layers of the accepted run.
  - `plates/`: the accepted plate cuts (`cut/`, `cut.json`, `pick.json`)
    and the recolors (`recolor/cut/`).

The other images are not in git. They are in `tmp/cardart-overlay`:

- `refs/`: the page-aligned scans that `refs.tsv` names.
- `mv/`: the Master Vault images that `mv.tsv` names.
- `runs/<tag>/`: one pass: `in/` (the sheets and briefs), `out/` (the
  Gemini replies), `layers/`, and `stacks/` (the scan crops for the review).
- `runs/v3/`: all the layers of the published set, in one run with no
  earlier run. Start a new pass from it: `mage cardartoverlay:redo <tag> v3 ...`.
- `publish/<tag>/`: the published layers of a run: `layers/*.webp` and
  `layout.json`, as the deck site reads them.
- `review.html`: the review page of the last run.
- `cardart-overlay.js`: the copy of the deck site code that the review page runs.
- `pnp/`: the page renders of the four Mass Mutation print-and-play decks,
  from `deck1` to `deck4` in the KeyForge PnP download. `strips.png` shows
  their icon strips side by side.
- `dok/`: the Decks of KeyForge lists of the enhanced decks.
- `tools/scanfit`: the fit of a scan to the gem cuts.

## Run a pass

1. Run `mage cardartoverlay:run <tag> all`. It decrypts the Gemini key, then
   prepares, generates (one batch), cuts, crops the scans, publishes to
   `publish/<tag>/`, and writes the review page. The review page draws the
   card stacks with `cardart-overlay.js` of the deck site. It copies the file from
   the `keyforge-decks` checkout next to this repo.
2. Run `mage cardartoverlay:serve` and open <http://127.0.0.1:8765/review.html>.
3. After a change to the cuts or the code, run `mage cardartoverlay:rebuild <tag>`.
   It makes no Gemini call.

Use a new tag for each pass. `generate` refuses a run that already has
replies.

To make only some sheets again, run
`mage cardartoverlay:redo <tag> <from> <houses> <sheet,sheet>`. The new run sends
only those sheets and takes every other layer from run `<from>`. The sheet
names are the file names in `runs/<from>/in/`.

The ribbon sheets are one a house: `ribbons-<house>`, with its 5 places.
Image 1 is a flat layout of each ribbon in the house color with the gem.
Image 2 is the printed ribbon of the house on real cards: a print-and-play
page, else the Master Vault image, else a scan.

Each reference crop snaps to the gem, icon or badge layer of `<from>`
before it goes to Gemini. Magenta in an input marks where the place above
covers the part.

## Accept a run

Accept only a run that the user approved on the review page. Only the
`accept` stages write to `gemini/`.

1. Run `go run ./cmd/kfdata cardart-overlay -run <tag> accept`. It writes the layers
   of the run, with the layers it reuses, to `gemini/layers/`.
2. For a plate run, run `go run ./cmd/kfdata cardart-overlay -run <tag>
   accept-plates`. It writes the picked cuts and the recolors to
   `gemini/plates/`.
3. Commit `gemini/`.

## Publish the accepted set

Run `go run ./cmd/kfdata cardart-overlay -logos -dest
gs://mklv-keyforge-cards-public/images/cardart-overlay/v3 publish`. It builds the
layers, the swap layers and `layout.json` from `gemini/` and the cuts, and
uploads them. Without `-dest`, it writes to `tmp/cardart-overlay/publish/accepted/`.

## Publish a run

1. Run `mage cardartoverlay:publish <tag>`. It writes the layers of the run with
   their fit, the gem position and size of each place, and the Master Vault
   tone, then uploads them to
   `images/cardart-overlay/v3/` in the public card bucket.
2. The deck site (`cardart-overlay.js`) reads `images/cardart-overlay/v3/layout.json`. The
   build in the layout makes the browsers load the new layers.

## Add a new house

1. Add the house to `houses.tsv` with its ribbon color.
2. Add its badge as `assets/icons/house-circle/<slug>.png`.
3. Optional: add page-aligned scans of its cards to `refs.tsv` and
   `tmp/cardart-overlay/refs/`. Without scans, the ribbons come from the `shape`
   card recolored.
4. Run `mage cardartoverlay:run <tag> <slug>`.
