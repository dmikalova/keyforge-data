# keyforge-data

Part of [keyforge.cards](https://github.com/dmikalova/keyforge.cards).

The shared KeyForge card data for the keyforge.cards sites, vex, and other
projects.

This module holds:

- The card model: `Card`, `Printing`, and `Localization`.
- The card dataset, embedded in the module.
- The Master Vault crawler and the raw store.
- The distillation step, which makes the dataset from the raw store.
- The overrides for known Master Vault mistakes and labels.
- The query engine (`query`), which the search sites share.
- The icons and the game art (`assets/`), which the sites serve from the
  public bucket at `images/icons/` and `images/art/` (ADR 0005, ADR 0010).
- The self-hosted emoji font (`assets/fonts/`), at `fonts/` in the public
  bucket (ADR 0011).

Read [CONTEXT.md](CONTEXT.md) for the vocabulary. Read [docs/adr](docs/adr) for
the design decisions. Read [docs/operations.md](docs/operations.md) for the
recurring tasks. The open work is in the tracker at tasks.mklv.tech (the project
`keyforge/data`). The older items are in Notion, on the "Projects /
KeyForge" page.

The card text, images, and icons are the property of Ghost Galaxy. This project
is a fan project and is not affiliated with Ghost Galaxy.
