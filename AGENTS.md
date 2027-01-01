# keyforge-data

Conventions for this repository. The vocabulary is in
[CONTEXT.md](CONTEXT.md). The decisions are in [docs/adr](docs/adr).

## Validation

- `mage ci:fix && mage ci:check` must print `ALL GREEN`.
- Tool configs are generated from `mklv.config.json`. Do not edit
  `.golangci.yaml`, `.gitignore`, or the other generated files by hand.
- Put scratch files in `./tmp`.

## Package layout

| Path                      | Role                                                        |
| ------------------------- | ----------------------------------------------------------- |
| `sets`                    | The set table with the Master Vault expansion IDs           |
| `mv`                      | The paced Master Vault client and the response parser       |
| `raw`                     | The raw store: shards, objects, manifests, places log       |
| `crawl`                   | The crawl modes (feed scan, refresh) and the greedy cover   |
| `cmd/kfdata`              | The CLI that the `raw:*` mage targets run                   |
| `sources/mv`              | Committed crawl outputs, for example the cover deck lists   |
| `artists`                 | The match of OCR readings to the known artists              |
| `tools/artistocr`         | The Swift OCR tool (macOS Vision) for the artist line       |
| `overrides`               | The override files, their format and their lint             |
| `query`                   | The query language that the gallery and the decks share     |
| `cardquery`               | The card fields of one Master Vault card object             |
| `deckindex`               | The in-memory deck catalog: slot bitmaps, build, search     |
| `deckstore`               | The deck index snapshots in the derived-data bucket         |
| `deckdb`                  | The deck_delta rows, their segments, the deck_refresh queue |
| `dump`                    | The import of a friend's deck dump (SQLite) as raw records  |
| `dok`                     | The deck order and dates of the Decks of KeyForge export    |
| `dates`                   | The registration dates model, its file, and the checks      |
| `groups`                  | The local groups file: checks, wiki import, geocode         |
| `groups/qr`               | The QR reader of the Community card images                  |
| `rulingsfeed`             | The reader of the published rulings that learn writes       |
| `scan`                    | The card scan pipeline: find, align, clean, read the icons  |
| `sources/scans`           | The scan manifest; the scans are in the private bucket      |
| `cardartoverlay`          | The card art overlay: bonus icons, mavericks, logo swaps    |
| `icondraft`               | New icon drafts in our style: Gemini ideas, trace, review   |
| `sources/cardart-overlay` | The card art overlay inputs: houses, references, cuts       |
| `packets`                 | The Menagerie packets: rules, models, test, suggestions     |
| `sources/packets`         | The packet rules, the card sources, and the confirmed decks |

## Rules

- **Keep raw data raw.** The crawler stores each deck and each linked object
  as Master Vault sent it. Do not decode and re-encode raw objects. The
  compaction of ADR 0002 can remove a repeat of a deck object and can change
  the other fields of a record, and nothing else can. Rules
  that interpret cards belong in distillation, not in the crawler.
- **Use one Master Vault client for a run.** The pacer learns the throttle
  limits, and a second client would start over and get throttled again.
- **A crawl continues.** Every crawl mode saves its state after each page or
  deck, and a run with the same crawl ID continues from that state. Keep it
  this way for a new mode.
- **The raw store is not in git.** It is in `./raw` and in
  `gs://mklv-keyforge-cards/raw/mv`. Use `mage raw:push` and `mage raw:pull`.
