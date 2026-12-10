# Community cards and local groups

Research of 2026-12-04 for two requests:

1. Show the Community cards in the card gallery.
2. Start a local groups page, from the Archon Arcana list, the QR codes of
   the Community cards, and the Playstile venue map.

The short result: no source gives us permission to fetch its data with a
script today. Do not build a fetcher before a source owner says yes. The
[next steps](#next-steps) list the requests to send.

## Summary

| Source | Data | Script access | Reuse of content | Status |
| --- | --- | --- | --- | --- |
| Archon Arcana, `Community` page | 83 card images (79 numbers) with number and name | Blocked. `robots.txt` disallows the API. The wiki pages send scripts to a human check. | Not known. The license page is behind the human check. The images belong to Bad Penny Press and the groups. | Ask first |
| Archon Arcana, `Local_Groups_and_Shops` page | Groups and shops | Blocked, as above | Not known | Ask first |
| Community card QR codes | One URL for each group | Needs the images, see above | The URLs are facts, but we need the images to read them | Ask first |
| Playstile venues map | Stores, clubs, conventions, with lat and lng | Not allowed. The Terms of Use forbid automated collection. | Not allowed without written permission | Link only |

## Archon Arcana

### Access

- `https://www.archonarcana.com/robots.txt` (read 2026-12-04) has these rules
  for all user agents:
  - `Crawl-delay: 120`.
  - `Disallow: /w/`, `Disallow: /w139/` and `Disallow: /api/`. The MediaWiki
    API is at `/w139/api.php`. So the API is not open to bots.
  - `Allow: /w/api.php?action=mobileview&`. This action returns HTTP 500. The
    MediaWiki version of the wiki does not have it.
  - `/wiki/` pages are allowed, except `Special:` pages.
- A plain request to a `/wiki/` page (for example `/wiki/Community`) gets a
  302 to `abcp.mywikis.com/challenge.php`, a "Human verification" page of the
  MyWikis host. This also applies to `robots.txt` on the bare domain.
- Do not get past the human check with a headless browser. The check is the
  site's statement that it does not want scripts on its pages.
- One API request (`action=parse&page=Community&prop=wikitext`) was sent
  before we read `robots.txt`. It returned the wikitext. We sent no more API
  requests. Use that response only for this research.

The result: there is no allowed scripted path to Archon Arcana now. The
archonarcanabots repository (see [../sources.md](../sources.md)) shows that the
wiki team runs its own bots. Ask the team for access (see
[next steps](#next-steps)).

### The Community page

Update of 2026-12-09: the user downloaded the card images from the page and
added them to `assets/art/community/`. The card data is in
`overrides/_community.json`.

`Community` is an unofficial variant by Bad Penny Press, from KeyForge
Celebration 2025. Each turn, a player reveals a Community card that changes
the turn. A player can pay the skip cost of a card to skip it.

- 79 card numbers: the 2025 set (001 to 042) and the 2026 set (043 to 079).
  Card 061 has 5 images (KeyForge Bingo B, I, N, G, O), so the page has 83
  images.
- The data is a `<gallery>` block. Each line is a file name and a caption,
  for example `File:Community 045 Playstile.png|045 '''Playstile'''`.
- The page has no other card fields. The text, the skip cost and the QR code
  are only in the images. A data file needs OCR or hand entry for the text.
- Each card shows the logo of a community project as its art. Most cards
  name a project: a site (Decks of KeyForge, Archon Arcana, The Crucible
  Online), a store (Cozy Dragon Games, d20 Board Game Cafe), or a local group
  (Seattle KeyForge, Houston KeyForgers, Connecticut KeyForge, Michigan
  KeyForge Den).
- Two keyforge.cards projects have cards: 060 KeyForge Amasser and 061
  KeyForge Bingo.
- The page links the rules (a Google Doc), the print-and-play sheets (a
  Google Drive folder) and the Community card Discord server.

### Image and content rights

- We could not read the Archon Arcana license page, because of the human
  check. Many game wikis use a Creative Commons license. Do not assume that.
  Confirm the license with the wiki team.
- A wiki license does not cover the card images. Bad Penny Press made the
  cards. Each card shows the logo of the group that applied for it. The
  KeyForge name and the frame style belong to Ghost Galaxy.
- Bad Penny Press gives the print-and-play sheets free to players, to print
  for play. That is not a permission to publish the images on another site.
- So: do not copy the images to our bucket, and do not hotlink them, before
  Bad Penny Press says yes. A hotlink also sends the IP address of each
  visitor to a third party, and it adds load to a site that asks for a
  120-second crawl delay.

### QR codes

- The 2024 Creator Cards of Bad Penny Press had a QR code on the back that
  goes to the creator's main page. Readers report a QR code on some
  Community cards (for example NEKO).
- We did not read the QR codes, because we did not get the images.
- When we get the images, use `github.com/makiuchi-d/gozxing` (MIT license,
  pure Go) to read them. A probe build with `qrcode.NewQRCodeReader` and the
  `TRY_HARDER` hint works. `zbarimg` is not installed here.

### The Local Groups and Shops page

We did not read this page, because the API is disallowed and the page is
behind the human check. Get its structure from the wiki team when they give
access. If it is a wikitext table, the parse needs only the table rows.

## Playstile venues

Playstile (Twilight Dimension, Inc.) is the organized play platform of
KeyForge. The venues page is
<https://www.playstile.com/games/keyforge/venues>.

### How the map gets its data

We loaded the page one time in headless Chrome to see the data source.

- The site is a Phoenix LiveView app. It has no JSON API for the map.
- The page opens a WebSocket to `wss://www.playstile.com/live/websocket` with
  a CSRF token and a signed session.
- The map hook `VenuesMap` sends a `map_bounds` event with the north, south,
  east and west edges of the map.
- The server replies with a `venues-in-view` event. Each venue has these
  fields: `id` (UUID), `name`, `type` and `venue_type` (for example `Store`),
  `lat`, `lng`, `locality` (for example `Austin, TX`), `directions_url` (a
  Google Maps link), and `detail_url` (`/games/keyforge/venues/<id>`).
- The detail page has the address, the website and the events. We did not
  open it.

### Terms

- `robots.txt` returns 404, so it sets no rules.
- `info.playstile.com` returns 403 to curl.
- The Terms of Use (PDF, updated 2026-06-17), section 16.3 "Prohibited Use",
  says that a user agrees not to:
  - "Access or attempt to access the SERVICES by any means other than the
    interface or APIs that TD provides or authorizes".
  - "Collect content from the SERVICES using automated means (such as any
    robot, spider, 'data scrape,' or similar)".
  - "Engage any automated script, code, 'bot', or mechanical device to enter,
    upload, or transmit data to, or through, the SERVICES".
- The same section allows other use "as otherwise expressly permitted in
  writing by TD on a case-by-case basis".

The result: a script that sends `map_bounds` for the whole world would work
technically, but the Terms of Use forbid it. Do not build it. A plain link to
the venues page is allowed. Ask Playstile for a feed (see
[next steps](#next-steps)).

## What we can build without permission

- A plain link to the Playstile venues page, with the text "Find a store that
  runs KeyForge events".
- A first-party list of groups that the groups send to us (a form or a pull
  request to a data file). Each group agrees to the listing when it sends the
  data. This is the most reliable source, and it has no license question.
- The page design and the end-of-guide prompt, with the data file format, so
  that a new source plugs in later.

## Next steps

1. Ask the Archon Arcana team (Discord link on their About page) for these
   items:
   - Permission to read the `Community` and `Local_Groups_and_Shops` pages
     with a bot, one time each week, and the user agent or access method
     they want.
   - The content license, and if it covers reuse of the group list.
2. Ask Bad Penny Press (Substack or the Community card Discord) for these
   items:
   - Permission to show the Community card images in the gallery, with
     attribution and a link to the rules.
   - The images at full size, and the list of QR code targets. Both
     keyforge.cards projects have cards (060 and 061), so we are already a
     participant.
3. Ask Playstile for a venue feed or an export of the KeyForge venues, with
   terms that allow a weekly copy. Until then, link to the venues page.
4. After a yes, build `kfdata community`. It writes
   `data/community/cards.json` and `data/community/local-groups.json` to the
   public bucket. A weekly GitHub Actions workflow runs it. Give each record the
   source name, the source URL and the fetch time. The infrastructure change
   (a service account for the workflow, with write access to only
   `data/community/` and `images/community/`) is in the
   [infrastructure plan](#infrastructure-plan).

## Infrastructure plan

The deploy service account `github-actions-deploy` has only
`roles/run.developer` (infrastructure ADR 0008). Do not give it bucket
access. Make a new account for the data job:

- A service account `kfdata-publish` in the `gcp/apps/keyforge-data` stack.
- `roles/iam.workloadIdentityUser` for the principal set
  `attribute.repository/dmikalova/keyforge-data` only.
- `roles/storage.objectUser` on `mklv-keyforge-cards-public`, with an IAM
  condition on the object name prefixes `data/community/` and
  `images/community/`.
- The job writes each object by name. It does not list the bucket, because
  a list call is a bucket-level permission that the condition does not
  allow.

Run `tofu plan` only. CI applies the change.

## Design options for the local groups page

All options read one first-party JSON file (`data/community/local-groups.json`)
in the browser. The file is small (about 100 groups), so the page loads all
of it and filters on the client. No option sets a cookie or sends the
location to a server, so no option needs a cookie banner
(project-standards `docs/standards/cookies-and-privacy.md`).

| Option | How the page finds the closest group | Privacy | Cost | Weak point |
| --- | --- | --- | --- | --- |
| A. Region list | The visitor picks a country, then a state or region. The page lists the groups there, and the online groups. | Sends nothing | Smallest | No distance. A group across a border does not show. |
| B. "Use my location" button | On a click, the browser asks for consent (Geolocation API). The page sorts the groups by distance on the client. | The location stays in the browser | Small | Some visitors say no. Groups need lat and lng. |
| C. Typed city or postcode | The page matches the text against a small city list (for example GeoNames `cities15000`, CC BY 4.0, about 300 KB gzip) on the client, then sorts by distance. | Sends nothing | Medium (the city list) | Postcodes need a larger list. Names repeat across countries. |
| D. IP-based country | The server finds the country from the IP address, and the page opens on that country. | The server reads the IP address. Cloud Run has no geo header, so we need a GeoIP database with its own license. | Largest | Wrong for VPN users. A new data dependency. |

### Recommendation

Use A with B on top. Show the region list first, because it works for every
visitor and for sparse data. Put a "Use my location" button above it. Add C
later if visitors ask for it. Do not use D.

### Where it lives

Put the page at `learn.keyforge.cards/local`. The learn site has the guide
that ends with the prompt, and the planned "Start a local scene" section.
One site keeps the guide, the finder and the start-a-group help together. A
new site is not necessary for one page.

### The end-of-guide prompt

At the end of the last chapter, show one card:

> **Play with people near you.** KeyForge groups meet in stores, cafes and
> online. Find a group near you, or start one.
>
> [Find a group] [Start a group]

- "Find a group" opens `/local`.
- "Start a group" opens the planned local scene section.
- Under the buttons, link to the Playstile venues page: "Find a store that
  runs KeyForge events on Playstile".
