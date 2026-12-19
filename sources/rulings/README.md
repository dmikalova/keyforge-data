# Rulings

The KeyForge rulings, from the most authoritative source to the least. If two
sources disagree, the higher source wins.

| Rank | File | Content | Overlap |
| --- | --- | --- | --- |
| 1 | `mbr-errata-and-faq.md` | The errata and the FAQ of the master rulebook: 2 errata, 96 general FAQ entries and 127 card FAQ entries | The only official source |
| 2 | `archon-arcana-faqs.wiki` | The Archon Arcana FAQ page: 224 official FAQ rulings as `{{RuleData}}` blocks | Has every MBR FAQ entry. It does not have the 2 MBR errata ("Fight:" and "Reap:" become "After Fight:" and "After Reap:") |
| 2 | `archon-arcana-ffg-rulings.wiki` | The Archon Arcana FFG Rulings page: 6 official rulings by FFG as `{{RuleData}}` blocks, from emails, PDFs and streams | Not in the MBR FAQ. 2 blocks have an empty `RulesType`. The import reads them as `FFGRuling` |
| 2 | `archon-arcana-glossary.json` | The 140 Archon Arcana glossary pages, plus the Golden Rule, Ready and Exhausted, and Timing Chart pages, as title and wikitext. Write it with `kfdata aa-glossary` | One page for each rule of the MBR glossary. Some pages are newer edits than MBR v18.4 |
| 3 | `archon-arcana-card-commentary.wiki` | The Archon Arcana card commentary page: 187 community rulings in the same format | Not official. It has 4 of the rulings from the unofficial rulings sheet |
| 3 | `eoa-comprehensive-timing-chart.md` | The Comprehensive Timing Chart of the KeyForge Event Organizers Association, v0.81: 15 sequences of timing points, such as P1 to P7 | Not official. More detail than the Timing Chart page of Archon Arcana, which follows the MBR appendix |
| 4 | `bad-penny-press-ask-a-judge.md` | The "Ask a Judge" answers of the Bad Penny Press newsletter, by the judge blinkingline, 175 issues | The source of most of the unofficial rulings sheet |
| 5 | `unofficial-rulings.tsv` | A working sheet of 153 rulings, with the judge review, the editor review and the upload status of each ruling | A rewrite of the Bad Penny Press answers (146 rows name a BPP issue) for upload to the card commentary. 9 rows are marked as uploaded |

## Rulebooks

The rulebook PDFs (every master rulebook from 1.0 to v18.4, the Learn to Play
guide, the Adventures and Vault Assault rules) are in the private bucket at
`gs://mklv-keyforge-cards/reference/rulebooks/`. They are too large for git. Get
them with `gcloud storage cp 'gs://mklv-keyforge-cards/reference/rulebooks/*'
sources/rulings/rulebooks/`. Git ignores that folder.

## Reports

These files are derived from the sources above. They are not rulings.

| File | Content |
| --- | --- |
| `keyteki-corner-cases.md` | The card interactions that the keyteki tests and the card code show, sorted from confirmed to possible keyteki bug. Candidates for new FAQ entries |
| `archon-arcana-ruling-siblings.md` | The Archon Arcana rulings that also apply to other cards, with ready-to-paste `{{RuleData}}` blocks, and the cleanup items for the wiki |

## Changes from the original files

- `mbr-errata-and-faq.md`: one level lower for each heading, a title on top,
  and links to the glossary on learn.keyforge.cards for the broken `#destroyed`
  links.
- `archon-arcana-ffg-rulings.wiki`: the page as copied on 2026-12-13, without changes.
- `archon-arcana-glossary.json`: 1 typo fixed in the Keys page
  ("additional"), because the spell check of this repository rewrites it.
  Fix it again after each `kfdata aa-glossary`.
- `archon-arcana-card-commentary.wiki` and `unofficial-rulings.tsv`: 3 typos
  fixed, because the spell check of this repository rewrites them. The typos
  are listed in `archon-arcana-ruling-siblings.md`.
- `eoa-comprehensive-timing-chart.md`: the Google Docs Markdown export of v0.81 as received
  on 2026-12-19, with only format changes: one `#` title and each heading one level lower,
  no bold in headings, no `{#...}` anchors, no table of contents, no version and date line
  (the revision history on learn replaces them), no Google Docs escapes, a blank line before
  each `---`, and `\` line breaks in place of trailing spaces. The text is the same.
  learn.keyforge.cards is the place to edit it now.
