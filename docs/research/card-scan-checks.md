# Card scan checks

`kfdata scan-cards` writes this file. Do not edit it by hand.
The manifest is `sources/scans/manifest.json`.

## Summary

- Beds: 3. Cards found: 30. Cards identified and aligned: 30.
- Cards with a special border (fit score below 0.85): 0.
- A card with a special border is usable for the icon sprites if its column check passes. We expect
  the same pips and plates. No card with a special border is scanned yet.
- Do not use a card with a special border for the ribbon or frame sprites. The frame around the
  column is different.

## Cards

"Match" is the thumbnail score, and "2nd" the best score of another card. "Fit" is the alignment
score. "Offset" is the offset of the print from the cut of the card, in pixels at 600 dpi.

| Bed | Slot | # | Card | Deck | Turn | Match | 2nd | Fit | Offset | Column |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Scan.png | 1 | – | Virtuous Works | Damlip, Spawn of Hurvhowh | 90 | 0.960 | 0.788 | 0.975 | 3, 9 | pass |
| Scan.png | 2 | 5 | Fortune Reverser | Extavour, the Borrower of Earthkenny | 90 | 0.974 | 0.674 | 0.957 | 5, 3 | pass |
| Scan.png | 3 | 1 | Sandwyrm | Extavour, the Borrower of Earthkenny | 90 | 0.976 | 0.799 | 0.969 | 5, 3 | pass |
| Scan.png | 4 | 16 | Sabotage Mission | Lifesculptor David Mikalova | 90 | 0.963 | 0.826 | 0.976 | 5, 7 | pass |
| Scan.png | 5 | 2 | Wind Shield | Extavour, the Borrower of Earthkenny | 90 | 0.972 | 0.750 | 0.963 | -2, 7 | pass |
| Scan.png | 6 | 17 | Mating Season | Lifesculptor David Mikalova | 90 | 0.980 | 0.864 | 0.970 | 1, -5 | pass |
| Scan.png | 7 | 3 | Dreadstarr the Lone | Extavour, the Borrower of Earthkenny | 90 | 0.925 | 0.705 | 0.973 | 12, -12 | pass |
| Scan.png | 8 | 19 | Survey | Lifesculptor David Mikalova | 90 | 0.977 | 0.848 | 0.975 | 2, -7 | pass |
| Scan.png | 9 | 4 | Cacophonous Riot | Extavour, the Borrower of Earthkenny | 90 | 0.987 | 0.844 | 0.977 | 2, -2 | pass |
| Scan.png | 10 | 18 | Lieutenant Halasta | Lifesculptor David Mikalova | 90 | 0.948 | 0.757 | 0.972 | 12, -3 | pass |
| Scan 1.png | 1 | – | Virtuous Works | Damlip, Spawn of Hurvhowh | 90 | 0.960 | 0.789 | 0.976 | 3, 9 | pass |
| Scan 1.png | 2 | 15 | Seeker Missiles | Björk of Noctistore Aqueduct | 90 | 0.962 | 0.840 | 0.975 | -8, 17 | pass |
| Scan 1.png | 3 | 6 | Weigh the Anchor | Björk of Noctistore Aqueduct | 90 | 0.952 | 0.882 | 0.973 | -7, 12 | pass |
| Scan 1.png | 4 | 8 | Placeholder | Björk of Noctistore Aqueduct | 90 | 0.973 | 0.815 | 0.971 | -4, 20 | pass |
| Scan 1.png | 5 | 7 | A Gift of Æmber | Björk of Noctistore Aqueduct | 90 | 0.956 | 0.882 | 0.974 | -1, 11 | pass |
| Scan 1.png | 6 | 9 | Library of the Damned | Björk of Noctistore Aqueduct | 90 | 0.952 | 0.889 | 0.967 | -0, 12 | pass |
| Scan 1.png | 7 | 13 | Clipped Wings | Björk of Noctistore Aqueduct | 90 | 0.941 | 0.790 | 0.969 | -6, 13 | pass |
| Scan 1.png | 8 | 10 | Quantum Fingertrap | Björk of Noctistore Aqueduct | 90 | 0.959 | 0.877 | 0.976 | 4, 14 | pass |
| Scan 1.png | 9 | 14 | Connectome Transfer | Björk of Noctistore Aqueduct | 90 | 0.972 | 0.872 | 0.973 | 1, 16 | pass |
| Scan 1.png | 10 | 11 | Quantum Compass | Björk of Noctistore Aqueduct | 90 | 0.949 | 0.800 | 0.976 | 4, 11 | pass |
| Scan 2.png | 1 | – | Virtuous Works | Damlip, Spawn of Hurvhowh | 90 | 0.960 | 0.788 | 0.974 | 4, 9 | pass |
| Scan 2.png | 2 | 25 | Absolve | Papon of Wickermoor Steeple | 90 | 0.956 | 0.800 | 0.968 | 2, 9 | pass |
| Scan 2.png | 3 | 12 | Efficient Æmber Burner | Björk of Noctistore Aqueduct | 90 | 0.960 | 0.857 | 0.972 | -10, 19 | pass |
| Scan 2.png | 4 | 20 | CPO Zytar | Papon of Wickermoor Steeple | 90 | 0.922 | 0.757 | 0.940 | -2, 13 | pass |
| Scan 2.png | 5 | 24 | Ornate Talking Tray | Papon of Wickermoor Steeple | 90 | 0.927 | 0.847 | 0.919 | 12, 13 | pass |
| Scan 2.png | 6 | 21 | Photon Blast | Papon of Wickermoor Steeple | 90 | 0.959 | 0.812 | 0.949 | -0, 7 | pass |
| Scan 2.png | 7 | 26 | Stronger Together | Papon of Wickermoor Steeple | 90 | 0.964 | 0.878 | 0.958 | 16, -1 | pass |
| Scan 2.png | 8 | 27 | Timequake | Papon of Wickermoor Steeple | 90 | 0.919 | 0.750 | 0.947 | 14, 6 | pass |
| Scan 2.png | 9 | 22 | Scout Chief Korijir | Papon of Wickermoor Steeple | 90 | 0.936 | 0.724 | 0.946 | 19, 18 | pass |
| Scan 2.png | 10 | 23 | Request Donations | Papon of Wickermoor Steeple | 90 | 0.910 | 0.767 | 0.929 | 15, 10 | pass |

## Bonus icon column

The check compares each place of the column with the deck data. "Want" is the deck data. "Read" is
what the colors give. "none" is a place that looks like the Master Vault image. "amber" is any gold
pip. "other" is a changed place without a known color.

| Card | Icons (Master Vault order) | Want | Read | Order |
| --- | --- | --- | --- | --- |
| Virtuous Works | none | printed, printed, printed | none, none, none | same |
| Fortune Reverser | none | printed | none | same |
| Sandwyrm | brobnar, capture | house:brobnar, printed, printed, capture | amber, none, amber, capture | same |
| Sabotage Mission | capture, capture, draw, discard | printed, capture, capture, draw, discard | none, capture, capture, draw, discard | same |
| Wind Shield | ekwidon, damage | house:ekwidon, printed, damage | damage, amber, damage | same |
| Mating Season | capture | printed, capture | none, capture | same |
| Dreadstarr the Lone | mars | house:mars | other | same |
| Survey | none | printed | none | same |
| Cacophonous Riot | none | printed | none | same |
| Lieutenant Halasta | discard | discard | discard | same |
| Virtuous Works | none | printed, printed, printed | none, none, none | same |
| Seeker Missiles | none | printed | none | same |
| Weigh the Anchor | dis, damage, discard | house:dis, printed, damage, discard | other, amber, damage, discard | same |
| Placeholder | draw | printed, draw | none, draw | same |
| A Gift of Æmber | amber, draw, discard | printed, amber, draw, discard | none, amber, draw, discard | same |
| Library of the Damned | logos | house:logos | capture | same |
| Clipped Wings | none | printed | none | same |
| Quantum Fingertrap | capture | printed, capture | none, capture | same |
| Connectome Transfer | none | printed | none | same |
| Quantum Compass | amber | printed, amber | none, amber | same |
| Virtuous Works | none | printed, printed, printed | none, none, none | same |
| Absolve | none | printed | none | same |
| Efficient Æmber Burner | damage, damage | damage, damage | damage, damage | same |
| CPO Zytar | amber, damage, draw, draw | amber, damage, draw, draw | amber, damage, draw, draw | same |
| Ornate Talking Tray | none | printed | none | same |
| Photon Blast | amber, draw | amber, draw | amber, draw | same |
| Stronger Together | none | printed | none | same |
| Timequake | none | printed | amber | same |
| Scout Chief Korijir | damage | damage | damage | same |
| Request Donations | draw | draw | draw | same |

The plate lightning is the share of pale blue streak pixels at the left of each icon.

| Place | Count | Lightning min | Lightning max |
| --- | --- | --- | --- |
| house bonus icon | 5 | 0.033 | 0.051 |
| other bonus icon | 26 | 0.004 | 0.073 |
| printed Æmber, not pushed down | 25 | 0.000 | 0.138 |
| printed Æmber, pushed down by a house icon | 4 | 0.000 | 0.178 |

## Printed Æmber plate color

The color is the mean of the plate strip at the left of the first printed Æmber, after the color
match.

| Card | House | Type | Plate on the scan |
| --- | --- | --- | --- |
| Virtuous Works | Sanctum | Action | #403f51 |
| Fortune Reverser | Ekwidon | Upgrade | #644732 |
| Sandwyrm | Ekwidon | Creature | #48414a |
| Sabotage Mission | Star Alliance | Action | #6d4e2f |
| Wind Shield | Mars | Upgrade | #505d4a |
| Mating Season | Mars | Action | #5b5c3d |
| Survey | Star Alliance | Action | #74563d |
| Cacophonous Riot | Brobnar | Action | #763d35 |
| Virtuous Works | Sanctum | Action | #413f4f |
| Seeker Missiles | Skyborn | Action | #38474d |
| Weigh the Anchor | Logos | Action | #566367 |
| Placeholder | Logos | Action | #4f5a61 |
| A Gift of Æmber | Dis | Action | #714649 |
| Clipped Wings | Dis | Action | #78414d |
| Quantum Fingertrap | Logos | Artifact | #4a5d63 |
| Connectome Transfer | Logos | Action | #476067 |
| Quantum Compass | Logos | Artifact | #42626c |
| Virtuous Works | Sanctum | Action | #3f3e52 |
| Absolve | Sanctum | Action | #3d404f |
| Ornate Talking Tray | Ekwidon | Artifact | #5b4429 |
| Stronger Together | Star Alliance | Action | #7b5434 |
| Timequake | Ekwidon | Action | #77644a |

The same strip on the Master Vault images of the cards of the scan decks, without mavericks and
anomalies:

| House | Type | Cards | Plate colors (up to 6) |
| --- | --- | --- | --- |
| Brobnar | Action | 5 | #784339 #784339 #784339 #784339 #784339 |
| Dis | Action | 15 | #73494c #73494c #73494c #73494c #73494c #73494c |
| Dis | Artifact | 4 | #73494c #73494c #73494c #73494c |
| Dis | Upgrade | 1 | #73494c |
| Ekwidon | Action | 5 | #695236 #695236 #695236 #695236 #695236 |
| Ekwidon | Artifact | 1 | #695236 |
| Ekwidon | Creature | 2 | #695236 #695236 |
| Ekwidon | Upgrade | 1 | #695236 |
| Elders | Action | 2 | #566445 #566445 |
| Geistoid | Action | 12 | #5a475a #5a475a #5a475a #5a475a #5b485b #5b485b |
| Geistoid | Upgrade | 1 | #5b485b |
| Ironyx Rebels | Action | 2 | #566445 #566445 |
| Ironyx Rebels | Upgrade | 1 | #566445 |
| Keyraken | Action | 1 | #69392f |
| Keyraken | Artifact | 2 | #69392f #69392f |
| Logos | Action | 12 | #4d676a #4d676a #4d676a #4d676a #4d676a #4d676a |
| Logos | Artifact | 6 | #4d676a #4d676a #4d676a #4d676a #4d676a #4d676a |
| Logos | Upgrade | 2 | #4d676a #4e676a |
| Mars | Action | 16 | #566445 #566445 #566445 #566445 #566445 #566445 |
| Mars | Upgrade | 1 | #566445 |
| Ouboros | Action | 4 | #603f36 #603f36 #603f36 #603f36 |
| Redemption | Action | 4 | #868069 #868069 #868069 #868069 |
| Sanctum | Action | 15 | #434b5a #434b5a #434b5a #434b5a #434b5a #434b5a |
| Sanctum | Artifact | 3 | #434b5a #434b5a #434c5b |
| Saurian | Action | 20 | #41665b #41665b #41665b #41665b #41665b #41665b |
| Saurian | Artifact | 1 | #41665b |
| Saurian | Upgrade | 1 | #42665b |
| Shadows | Action | 13 | #48464c #48464c #48464c #48464c #48464c #48464c |
| Shadows | Artifact | 5 | #48464c #48464c #48464c #49464c #4c4a4f |
| Shadows | Upgrade | 2 | #48464c #48464c |
| Skyborn | Action | 6 | #3a4c54 #3a4c54 #3a4c54 #3a4c54 #3a4c54 #3a4c54 |
| Skyborn | Creature | 1 | #3a4c54 |
| Skyborn | Upgrade | 6 | #3a4c54 #3a4c54 #3a4c54 #3a4c54 #3a4c54 #3a4c54 |
| Star Alliance | Action | 17 | #79603b #79603b #79603b #79603b #79603b #79603b |
| Star Alliance | Artifact | 2 | #79603b #79603b |
| Star Alliance | Upgrade | 5 | #79603b #79603b #79603b #79603b #79603b |
| Unfathomable | Action | 13 | #45464f #45464f #45464f #45464f #45464f #45464f |
| Unfathomable | Artifact | 7 | #45464f #45464f #45464f #45464f #45464f #45464f |
| Unfathomable | Upgrade | 1 | #45464f |
| Untamed | Action | 23 | #784c3a #784c3a #784c3a #784c3a #784c3a #784c3a |
| Untamed | Artifact | 1 | #794d3b |
| Untamed | Creature | 1 | #794d3b |

## House badge

"Own" is the badge score against the Master Vault image of the card. "Best house" is the house of
the best badge of all reference cards.

| Card | Master Vault house | Own | Best house | Best |
| --- | --- | --- | --- | --- |
| Virtuous Works | Sanctum | 0.933 | Sanctum | 0.933 |
| Fortune Reverser | Ekwidon | 0.931 | Ekwidon | 0.931 |
| Sandwyrm | Ekwidon | 0.945 | Ekwidon | 0.945 |
| Sabotage Mission | Star Alliance | 0.960 | Star Alliance | 0.960 |
| Wind Shield | Mars | 0.960 | Mars | 0.960 |
| Mating Season | Mars | 0.959 | Mars | 0.959 |
| Dreadstarr the Lone | Brobnar | 0.966 | Brobnar | 0.966 |
| Survey | Star Alliance | 0.957 | Star Alliance | 0.957 |
| Cacophonous Riot | Brobnar | 0.958 | Brobnar | 0.958 |
| Lieutenant Halasta | Star Alliance | 0.966 | Star Alliance | 0.966 |
| Virtuous Works | Sanctum | 0.947 | Sanctum | 0.947 |
| Seeker Missiles | Skyborn | 0.950 | Skyborn | 0.950 |
| Weigh the Anchor | Logos | 0.946 | Logos | 0.946 |
| Placeholder | Logos | 0.949 | Logos | 0.949 |
| A Gift of Æmber | Dis | 0.928 | Dis | 0.928 |
| Library of the Damned | Dis | 0.946 | Dis | 0.946 |
| Clipped Wings | Dis | 0.936 | Dis | 0.936 |
| Quantum Fingertrap | Logos | 0.941 | Logos | 0.941 |
| Connectome Transfer | Logos | 0.925 | Logos | 0.925 |
| Quantum Compass | Logos | 0.937 | Logos | 0.937 |
| Virtuous Works | Sanctum | 0.892 | Sanctum | 0.892 |
| Absolve | Sanctum | 0.889 | Sanctum | 0.889 |
| Efficient Æmber Burner | Skyborn | 0.960 | Skyborn | 0.960 |
| CPO Zytar | Star Alliance | 0.950 | Star Alliance | 0.950 |
| Ornate Talking Tray | Ekwidon | 0.937 | Ekwidon | 0.937 |
| Photon Blast | Star Alliance | 0.949 | Star Alliance | 0.949 |
| Stronger Together | Star Alliance | 0.956 | Star Alliance | 0.956 |
| Timequake | Ekwidon | 0.396 | Ekwidon | 0.813 |
| Scout Chief Korijir | Star Alliance | 0.943 | Star Alliance | 0.943 |
| Request Donations | Sanctum | 0.939 | Sanctum | 0.939 |

## Files

| Bed | PNG | Lossless WebP | Object |
| --- | --- | --- | --- |
| Scan.png | 102.5 MB | 82.8 MB | `gs://mklv-keyforge-cards/scans/raw/scan.webp` |
| Scan 1.png | 101.7 MB | 81.4 MB | `gs://mklv-keyforge-cards/scans/raw/scan-1.webp` |
| Scan 2.png | 102.6 MB | 82.8 MB | `gs://mklv-keyforge-cards/scans/raw/scan-2.webp` |

Card crops (1500 x 2100): 7.9 MB raw and 7.3 MB clean for each card on average.
