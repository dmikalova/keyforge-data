# Card scan checks

`kfdata scan-cards` writes this file. Do not edit it by hand.
The manifest is `sources/scans/manifest.json`.

## Summary

- Beds: 16. Cards found: 156. Cards identified and aligned: 146.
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
| Scan.png | 2 | 1 | Fortune Reverser | Extavour, the Borrower of Earthkenny | 90 | 0.974 | 0.697 | 0.957 | 5, 3 | pass |
| Scan.png | 3 | 2 | Sandwyrm | Extavour, the Borrower of Earthkenny | 90 | 0.976 | 0.801 | 0.969 | 5, 3 | pass |
| Scan.png | 4 | 3 | Sabotage Mission | Lifesculptor David Mikalova | 90 | 0.963 | 0.826 | 0.976 | 5, 7 | pass |
| Scan.png | 5 | 4 | Wind Shield | Extavour, the Borrower of Earthkenny | 90 | 0.972 | 0.750 | 0.963 | -2, 7 | pass |
| Scan.png | 6 | 5 | Mating Season | Lifesculptor David Mikalova | 90 | 0.980 | 0.865 | 0.970 | 1, -5 | pass |
| Scan.png | 7 | 6 | Dreadstarr the Lone | Extavour, the Borrower of Earthkenny | 90 | 0.925 | 0.747 | 0.973 | 12, -12 | pass |
| Scan.png | 8 | 7 | Survey | Lifesculptor David Mikalova | 90 | 0.977 | 0.848 | 0.975 | 2, -7 | pass |
| Scan.png | 9 | 8 | Cacophonous Riot | Extavour, the Borrower of Earthkenny | 90 | 0.987 | 0.844 | 0.977 | 2, -2 | pass |
| Scan.png | 10 | 9 | Lieutenant Halasta | Lifesculptor David Mikalova | 90 | 0.948 | 0.767 | 0.972 | 12, -3 | pass |
| Scan 1.png | 1 | – | Virtuous Works | Damlip, Spawn of Hurvhowh | 90 | 0.960 | 0.789 | 0.976 | 3, 9 | pass |
| Scan 1.png | 2 | 10 | Seeker Missiles | Björk of Noctistore Aqueduct | 90 | 0.962 | 0.873 | 0.975 | -8, 17 | pass |
| Scan 1.png | 3 | 11 | Weigh the Anchor | Björk of Noctistore Aqueduct | 90 | 0.952 | 0.882 | 0.973 | -7, 12 | pass |
| Scan 1.png | 4 | 12 | Placeholder | Björk of Noctistore Aqueduct | 90 | 0.973 | 0.821 | 0.971 | -4, 20 | pass |
| Scan 1.png | 5 | 13 | A Gift of Æmber | Björk of Noctistore Aqueduct | 90 | 0.956 | 0.905 | 0.974 | -1, 11 | pass |
| Scan 1.png | 6 | 14 | Library of the Damned | Björk of Noctistore Aqueduct | 90 | 0.952 | 0.889 | 0.967 | -0, 12 | pass |
| Scan 1.png | 7 | 15 | Clipped Wings | Björk of Noctistore Aqueduct | 90 | 0.941 | 0.794 | 0.969 | -6, 13 | pass |
| Scan 1.png | 8 | 16 | Quantum Fingertrap | Björk of Noctistore Aqueduct | 90 | 0.959 | 0.877 | 0.976 | 4, 14 | pass |
| Scan 1.png | 9 | 17 | Connectome Transfer | Björk of Noctistore Aqueduct | 90 | 0.972 | 0.875 | 0.973 | 1, 16 | pass |
| Scan 1.png | 10 | 18 | Quantum Compass | Björk of Noctistore Aqueduct | 90 | 0.949 | 0.800 | 0.976 | 4, 11 | pass |
| Scan 2.png | 1 | – | Virtuous Works | Damlip, Spawn of Hurvhowh | 90 | 0.960 | 0.788 | 0.974 | 4, 9 | pass |
| Scan 2.png | 2 | 19 | Absolve | Papon of Wickermoor Steeple | 90 | 0.956 | 0.800 | 0.968 | 2, 9 | pass |
| Scan 2.png | 3 | 20 | Efficient Æmber Burner | Björk of Noctistore Aqueduct | 90 | 0.960 | 0.857 | 0.972 | -10, 19 | pass |
| Scan 2.png | 4 | 21 | CPO Zytar | Papon of Wickermoor Steeple | 90 | 0.922 | 0.757 | 0.940 | -2, 13 | pass |
| Scan 2.png | 5 | 22 | Ornate Talking Tray | Papon of Wickermoor Steeple | 90 | 0.927 | 0.852 | 0.919 | 12, 13 | pass |
| Scan 2.png | 6 | 23 | Photon Blast | Papon of Wickermoor Steeple | 90 | 0.959 | 0.822 | 0.949 | -0, 7 | pass |
| Scan 2.png | 7 | 24 | Stronger Together | Papon of Wickermoor Steeple | 90 | 0.964 | 0.878 | 0.958 | 16, -1 | pass |
| Scan 2.png | 8 | 25 | Timequake | Papon of Wickermoor Steeple | 90 | 0.919 | 0.750 | 0.947 | 14, 6 | pass |
| Scan 2.png | 9 | 26 | Scout Chief Korijir | Papon of Wickermoor Steeple | 90 | 0.936 | 0.724 | 0.946 | 19, 18 | pass |
| Scan 2.png | 10 | 27 | Request Donations | Papon of Wickermoor Steeple | 90 | 0.910 | 0.779 | 0.929 | 15, 10 | pass |
| Scan 3.png | 1 | – | Virtuous Works | Damlip, Spawn of Hurvhowh | 90 | 0.960 | 0.788 | 0.975 | 3, 9 | pass |
| Scan 3.png | 2 | 28 | Fertility Chant | A. Blaze, Skullchapel’s Solid Mutant | 90 | 0.954 | 0.830 | 0.974 | 4, 7 | pass |
| Scan 3.png | 3 | 29 | Redhand Registry | Lilod, the Only Accountant | 90 | 0.955 | 0.809 | 0.972 | 9, 4 | pass |
| Scan 3.png | 4 | 30 | Exile | A. Blaze, Skullchapel’s Solid Mutant | 90 | 0.938 | 0.786 | 0.959 | 4, 3 | pass |
| Scan 3.png | 5 | 31 | Deepwater Gruen | Lilod, the Only Accountant | 90 | 0.951 | 0.805 | 0.969 | 8, 6 | pass |
| Scan 3.png | 6 | 32 | Bawretchadontius | The Spirit who Angrily Fumes at Freedom | 90 | 0.963 | 0.577 | 0.972 | 0, 10 | pass |
| Scan 3.png | 7 | 33 | Strange Ordination | Lilod, the Only Accountant | 90 | 0.965 | 0.865 | 0.974 | 8, 4 | pass |
| Scan 3.png | 8 | 34 | Bawretchadontius | The Spirit who Angrily Fumes at Freedom | 90 | 0.976 | 0.890 | 0.975 | 1, 8 | pass |
| Scan 3.png | 9 | 35 | Fertility Chant | Lilod, the Only Accountant | 90 | 0.952 | 0.816 | 0.975 | 8, 5 | pass |
| Scan 3.png | 10 | 36 | Pax Sauriana | Arturo the Microscopic | 90 | 0.943 | 0.844 | 0.934 | 7, 4 | pass |
| Scan 4.png | 1 | – | Virtuous Works | Damlip, Spawn of Hurvhowh | 90 | 0.959 | 0.787 | 0.976 | 5, 9 | pass |
| Scan 4.png | 2 | 37 | Digging Up the Monster | Crius, Realm Royal Advisor | 90 | 0.918 | 0.848 | 0.933 | 4, 9 | pass |
| Scan 4.png | 3 | 38 | Agent Buuff | Crius, Realm Royal Advisor | 90 | 0.899 | 0.788 | 0.956 | 11, 11 | check |
| Scan 4.png | 4 | 39 | Ley Lines | Wintery Bell of the River | 90 | 0.960 | 0.827 | 0.968 | 17, -4 | pass |
| Scan 4.png | 5 | 40 | Brine Reckoning | Crius, Realm Royal Advisor | 90 | 0.958 | 0.857 | 0.965 | -3, 8 | pass |
| Scan 4.png | 6 | 41 | Subtle Chain | Wintery Bell of the River | 90 | 0.973 | 0.877 | 0.971 | 9, -2 | pass |
| Scan 4.png | 7 | 42 | Flash Freeze | Crius, Realm Royal Advisor | 90 | 0.934 | 0.820 | 0.959 | 6, 10 | pass |
| Scan 4.png | 8 | 43 | Memette | Gordon, the Mercenary of Unusual | 90 | 0.924 | 0.818 | 0.918 | 4, 17 | pass |
| Scan 4.png | 9 | 44 | Ecto-Charge | Crius, Realm Royal Advisor | 90 | 0.931 | 0.821 | 0.965 | 13, 10 | pass |
| Scan 4.png | 10 | 45 | Ritual of Tognath | Bookworm Xo Jeckeax | 90 | 0.973 | 0.906 | 0.967 | 4, 17 | pass |
| Scan 5.png | 1 | – | Virtuous Works | Damlip, Spawn of Hurvhowh | 90 | 0.960 | 0.790 | 0.977 | 4, 9 | pass |
| Scan 5.png | 2 | 46 | Hamstrung | Shyxh “Bully” Gutveakh | 90 | 0.961 | 0.915 | 0.979 | 13, 7 | pass |
| Scan 5.png | 3 | 47 | Lifeward | Arnkatla “Hornnose” Xieen | 90 | 0.925 | 0.873 | 0.911 | 8, 8 | pass |
| Scan 5.png | 4 | 48 | Strategic Feint | “Ninja” Fridgerdr, Canal Warleader | 90 | 0.975 | 0.828 | 0.968 | -3, 28 | pass |
| Scan 5.png | 5 | 49 | Into the Warp | Arnkatla “Hornnose” Xieen | 90 | 0.904 | 0.707 | 0.898 | -8, -3 | pass |
| Scan 5.png | 6 | 50 | Vial of Mutation | “Ninja” Fridgerdr, Canal Warleader | 90 | 0.972 | 0.806 | 0.964 | 0, 22 | pass |
| Scan 5.png | 7 | 51 | Sedimentary Nap | Arnvid, the Lord of Canggrave | 90 | 0.945 | 0.807 | 0.961 | 14, 3 | pass |
| Scan 5.png | 8 | 52 | Radix of Suffering | The Advanced Seneschal of Inneruk | 90 | 0.973 | 0.935 | 0.975 | 5, 14 | pass |
| Scan 5.png | 9 | 53 | Word of Returning | Bastcrypt of the Merchant’s Heath | 90 | 0.983 | 0.796 | 0.968 | 0, 25 | pass |
| Scan 5.png | 10 | 54 | Offering to Invidius | The Advanced Seneschal of Inneruk | 90 | 0.961 | 0.895 | 0.977 | 1, 12 | pass |
| Scan 6.png | 1 | – | Virtuous Works | Damlip, Spawn of Hurvhowh | 90 | 0.959 | 0.788 | 0.977 | 5, 9 | pass |
| Scan 6.png | 2 | 55 | Ironyx Propaganda | The Ironyx Rookie of Capital | 90 | 0.962 | 0.668 | 0.970 | 10, 1 | pass |
| Scan 6.png | 3 | 56 | Vĕsted Harŏld | Stroehmbum, Laboratory Guardian | 90 | 0.945 | 0.822 | 0.967 | 2, 13 | pass |
| Scan 6.png | 4 | 57 | Defend the Keyraken! | Marino R. Hammerglare, Junior | 90 | 0.959 | 0.806 | 0.973 | 2, 9 | pass |
| Scan 6.png | 5 | 58 | The Grim Reaper | The Bandit that Interests Commitment | 90 | 0.919 | 0.782 | 0.964 | -20, -12 | pass |
| Scan 6.png | 6 | 59 | Hock | Hagfhy Mora-Garcia, Harrier | 90 | 0.903 | 0.785 | 0.925 | 8, 8 | pass |
| Scan 6.png | 7 | 60 | Sacro-Alien | Kiki, Firefighter of the Evolved Domicile | 90 | 0.957 | 0.892 | 0.975 | 3, -7 | check |
| Scan 6.png | 8 | 61 | Life for a Life | V. Mowbray, the Deep Mutant | 90 | 0.922 | 0.767 | 0.918 | 4, -6 | pass |
| Scan 6.png | 9 | 62 | Deep Probe | Greasy Elder Logician | 90 | 0.968 | 0.860 | 0.979 | 12, -3 | pass |
| Scan 6.png | 10 | 63 | Hobnobber | Evil Twin of Creeptoro Cyricallus, Rhetor | 90 | 0.913 | 0.449 | 0.928 | 26, 2 | pass |
| Scan 7.png | 1 | – | Virtuous Works | Damlip, Spawn of Hurvhowh | 90 | 0.959 | 0.789 | 0.978 | 5, 9 | pass |
| Scan 7.png | 2 | 64 | Æmberfly | Bastcrypt of the Merchant’s Heath | 90 | 0.972 | 0.752 | 0.959 | -2, 24 | pass |
| Scan 7.png | 3 | 65 | Hoist Operations | Extavour, the Borrower of Earthkenny | 90 | 0.981 | 0.789 | 0.968 | -1, 2 | pass |
| Scan 7.png | 4 | 66 | Break of Dawn | Bastcrypt of the Merchant’s Heath | 90 | 0.980 | 0.829 | 0.966 | -2, 26 | pass |
| Scan 7.png | 5 | 67 | Echofly | Stroehmbum, Laboratory Guardian | 90 | 0.927 | 0.745 | 0.955 | -3, 8 | pass |
| Scan 7.png | 6 | 68 | Sedimentary Nap | Bastcrypt of the Merchant’s Heath | 90 | 0.971 | 0.813 | 0.963 | 1, 26 | pass |
| Scan 7.png | 7 | 69 | Odd Clawde | “Ninja” Fridgerdr, Canal Warleader | 90 | 0.962 | 0.792 | 0.965 | -3, 19 | pass |
| Scan 7.png | 8 | 70 | Zomok | Umbertally, Paradise Vassal | 90 | 0.929 | 0.416 | 0.961 | -8, 14 | pass |
| Scan 7.png | 9 | 71 | Ruthless Avenger | “Ninja” Fridgerdr, Canal Warleader | 90 | 0.947 | 0.875 | 0.963 | -10, 17 | pass |
| Scan 7.png | 10 | 72 | Recyclops | Umbertally, Paradise Vassal | 90 | 0.968 | 0.876 | 0.970 | -3, 18 | pass |
| Scan 8.png | 1 | – | Virtuous Works | Damlip, Spawn of Hurvhowh | 90 | 0.959 | 0.788 | 0.977 | 4, 9 | pass |
| Scan 8.png | 2 | 73 | Card back | Papon of Wickermoor Steeple | 90 | 0.702 | 0.698 | 0.000 | 0, 0 | – |
| Scan 8.png | 3 | 74 | Dammater | Crius, Realm Royal Advisor | 90 | 0.905 | 0.750 | 0.955 | 15, 14 | pass |
| Scan 8.png | 4 | 75 | Card back | Hagfhy Mora-Garcia, Harrier | 90 | 0.718 | 0.714 | 0.000 | 0, 0 | – |
| Scan 8.png | 5 | 76 | Dreamcall | Crius, Realm Royal Advisor | 90 | 0.937 | 0.799 | 0.952 | 2, 8 | pass |
| Scan 8.png | 6 | 77 | Card back | Arturo the Microscopic | 90 | 0.731 | 0.729 | 0.000 | 0, 0 | – |
| Scan 8.png | 7 | 78 | Card back | The Ironyx Rookie of Capital | 90 | 0.640 | 0.634 | 0.000 | 0, 0 | – |
| Scan 8.png | 8 | 79 | Card back | Marino R. Hammerglare, Junior | 90 | 0.416 | 0.411 | 0.000 | 0, 0 | – |
| Scan 8.png | 9 | 80 | Card back | Greasy Elder Logician | 90 | 0.612 | 0.608 | 0.000 | 0, 0 | – |
| Scan 8.png | 10 | 81 | Card back | V. Mowbray, the Deep Mutant | 90 | 0.605 | 0.599 | 0.000 | 0, 0 | – |
| Scan 9.png | 1 | – | Virtuous Works | Damlip, Spawn of Hurvhowh | 90 | 0.959 | 0.788 | 0.978 | 4, 9 | pass |
| Scan 9.png | 2 | 82 | Card back | Lifesculptor David Mikalova | 90 | 0.735 | 0.727 | 0.000 | 0, 0 | – |
| Scan 9.png | 3 | 83 | Card back | Evil Twin of Creeptoro Cyricallus, Rhetor | 90 | 0.522 | 0.520 | 0.000 | 0, 0 | – |
| Scan 9.png | 4 | 84 | Card back | Lilod, the Only Accountant | 90 | 0.757 | 0.752 | 0.000 | 0, 0 | – |
| Scan 9.png | 5 | 85 | Card back | Gordon, the Mercenary of Unusual | 90 | 0.732 | 0.722 | 0.000 | 0, 0 | – |
| Scan 9.png | 6 | 86 | Card back | “Ninja” Fridgerdr, Canal Warleader | 90 | 0.761 | 0.755 | 0.000 | 0, 0 | – |
| Scan 9.png | 7 | 87 | Card back | Arnkatla “Hornnose” Xieen | 90 | 0.576 | 0.569 | 0.000 | 0, 0 | – |
| Scan 9.png | 8 | 88 | Card back | Bastcrypt of the Merchant’s Heath | 90 | 0.707 | 0.704 | 0.000 | 0, 0 | – |
| Scan 9.png | 9 | 89 | Card back | The Bandit that Interests Commitment | 90 | 0.743 | 0.734 | 0.000 | 0, 0 | – |
| Scan 9.png | 10 | 90 | Card back | Damlip, Spawn of Hurvhowh | 90 | 0.748 | 0.741 | 0.000 | 0, 0 | – |
| Scan 10.png | 1 | – | Virtuous Works | Damlip, Spawn of Hurvhowh | 90 | 0.960 | 0.788 | 0.977 | 3, 9 | pass |
| Scan 10.png | 2 | 91 | Card back | Wintery Bell of the River | 90 | 0.714 | 0.713 | 0.000 | 0, 0 | – |
| Scan 10.png | 3 | 92 | Card back | Stroehmbum, Laboratory Guardian | 90 | 0.745 | 0.740 | 0.000 | 0, 0 | – |
| Scan 10.png | 4 | 93 | Card back | The Spirit who Angrily Fumes at Freedom | 90 | 0.662 | 0.662 | 0.000 | 0, 0 | – |
| Scan 10.png | 5 | 94 | Card back | Ricardo, Temple Admiral | 90 | 0.741 | 0.738 | 0.000 | 0, 0 | – |
| Scan 10.png | 6 | 95 | Card back | Shyxh “Bully” Gutveakh | 90 | 0.726 | 0.719 | 0.000 | 0, 0 | – |
| Scan 10.png | 7 | 96 | Card back | Extavour, the Borrower of Earthkenny | 90 | 0.751 | 0.744 | 0.000 | 0, 0 | – |
| Scan 10.png | 8 | 97 | Card back | Björk of Noctistore Aqueduct | 90 | 0.657 | 0.648 | 0.000 | 0, 0 | – |
| Scan 10.png | 9 | 98 | Card back | Bookworm Xo Jeckeax | 90 | 0.746 | 0.741 | 0.000 | 0, 0 | – |
| Scan 10.png | 10 | 99 | Card back | Kiki, Firefighter of the Evolved Domicile | 90 | 0.646 | 0.642 | 0.000 | 0, 0 | – |
| Scan 11.png | 1 | – | Virtuous Works | Damlip, Spawn of Hurvhowh | 90 | 0.961 | 0.788 | 0.975 | 3, 9 | pass |
| Scan 11.png | 2 | 100 | Card back | Osiris “Gulch” Boltgon | 90 | 0.741 | 0.736 | 0.000 | 0, 0 | – |
| Scan 11.png | 3 | 101 | Card back | Crius, Realm Royal Advisor | 90 | 0.664 | 0.662 | 0.000 | 0, 0 | – |
| Scan 11.png | 4 | 102 | Card back | Orcaplumb of the Master's Center | 90 | 0.731 | 0.722 | 0.000 | 0, 0 | – |
| Scan 11.png | 5 | 103 | Card back | A. Blaze, Skullchapel’s Solid Mutant | 90 | 0.699 | 0.691 | 0.000 | 0, 0 | – |
| Scan 11.png | 6 | 104 | Card back | Umbertally, Paradise Vassal | 90 | 0.749 | 0.739 | 0.000 | 0, 0 | – |
| Scan 11.png | 7 | 105 | Card back | Warden Wynona Whisperhook | 90 | 0.676 | 0.669 | 0.000 | 0, 0 | – |
| Scan 11.png | 8 | 106 | Card back | The Playwright of Clowns and Horticulture | 90 | 0.748 | 0.744 | 0.000 | 0, 0 | – |
| Scan 11.png | 9 | 107 | Card back | Arnvid, the Lord of Canggrave | 90 | 0.756 | 0.750 | 0.000 | 0, 0 | – |
| Scan 11.png | 10 | 108 | Card back | Gornium, the Green Underworld Musician | 90 | 0.744 | 0.738 | 0.000 | 0, 0 | – |
| Scan 12.png | 1 | – | not identified: no Master Vault image matches | – | 90 | 0.849 | 0.845 | 0.000 | 0, 0 | – |
| Scan 12.png | 2 | – | not identified: no Master Vault image matches | – | 90 | 0.740 | 0.707 | 0.000 | 0, 0 | – |
| Scan 12.png | 3 | – | not identified: no Master Vault image matches | – | 90 | 0.858 | 0.849 | 0.000 | 0, 0 | – |
| Scan 12.png | 4 | – | not identified: no Master Vault image matches | – | 90 | 0.881 | 0.880 | 0.000 | 0, 0 | – |
| Scan 12.png | 5 | – | not identified: no Master Vault image matches | – | 90 | 0.900 | 0.882 | 0.000 | 0, 0 | – |
| Scan 12.png | 6 | – | not identified: no Master Vault image matches | – | 90 | 0.407 | 0.405 | 0.000 | 0, 0 | – |
| Scan 12.png | 7 | – | not identified: no Master Vault image matches | – | 270 | 0.881 | 0.868 | 0.000 | 0, 0 | – |
| Scan 12.png | 8 | – | not identified: no Master Vault image matches | – | 90 | 0.454 | 0.452 | 0.000 | 0, 0 | – |
| Scan 12.png | 9 | – | not identified: no Master Vault image matches | – | 90 | 0.903 | 0.899 | 0.000 | 0, 0 | – |
| Scan 12.png | 10 | – | not identified: no Master Vault image matches | – | 270 | 0.445 | 0.440 | 0.000 | 0, 0 | – |
| Scan 13.png | 1 | 119 | Ignitus | Intelos, Spawn of Devaname | 90 | 0.960 | 0.792 | 0.961 | 5, 18 | pass |
| Scan 13.png | 2 | 120 | Hoarding the Goods | Warlord “Elevator” de Braose | 90 | 0.970 | 0.883 | 0.970 | 8, 17 | pass |
| Scan 13.png | 3 | 121 | Cosmicrux | Intelos, Spawn of Devaname | 90 | 0.960 | 0.897 | 0.967 | -0, 13 | pass |
| Scan 13.png | 4 | 122 | Pip the Pilferer | Warlord “Elevator” de Braose | 90 | 0.954 | 0.796 | 0.971 | 8, 17 | check |
| Scan 13.png | 5 | 123 | Daring Delt | Intelos, Spawn of Devaname | 90 | 0.960 | 0.788 | 0.966 | 2, 15 | pass |
| Scan 13.png | 6 | 124 | Clawcloak Swipe | Warlord “Elevator” de Braose | 90 | 0.957 | 0.871 | 0.964 | 10, 20 | pass |
| Scan 14.png | 1 | – | Virtuous Works | Damlip, Spawn of Hurvhowh | 90 | 0.960 | 0.788 | 0.976 | 4, 9 | pass |
| Scan 14.png | 2 | 125 | Braindart | Agent “Harlequin” Gates | 90 | 0.946 | 0.865 | 0.935 | -1, 0 | pass |
| Scan 14.png | 3 | 126 | Deusillus | The Father of Bastionply | 90 | 0.923 | 0.235 | 0.946 | -2, 1 | pass |
| Scan 14.png | 4 | 127 | Future Booster | Sheppard the Inconspicuous | 90 | 0.954 | 0.891 | 0.976 | 16, -12 | pass |
| Scan 14.png | 5 | 128 | Sleep with the Fishes | Warlady Rattleley, the Grateful Padwar | 90 | 0.957 | 0.887 | 0.975 | 4, 10 | pass |
| Scan 14.png | 6 | 129 | Pax Sauriana | Uvstomper, Master of the Slum | 90 | 0.952 | 0.841 | 0.969 | 9, 16 | pass |
| Scan 14.png | 7 | 130 | Watney’s Calculation | Hermundr “Mlle. Paramour” Theroulde | 90 | 0.925 | 0.767 | 0.965 | -10, 15 | pass |
| Scan 14.png | 8 | 131 | Recklessness | Selanlar who Speaks of Vaults | 90 | 0.970 | 0.823 | 0.975 | 2, 7 | pass |
| Scan 14.png | 9 | 132 | The Grim Reaper | The Voidlord of Duffnook | 90 | 0.906 | 0.753 | 0.877 | 14, -7 | pass |
| Scan 14.png | 10 | 133 | Loot or Pillage | Evil Twin of Creeptoro Cyricallus, Rhetor | 90 | 0.957 | 0.758 | 0.965 | 24, 2 | pass |
| Scan 15.png | 1 | – | Virtuous Works | Damlip, Spawn of Hurvhowh | 90 | 0.959 | 0.789 | 0.976 | 4, 9 | pass |
| Scan 15.png | 2 | 134 | Eye of Judgment | Logically Electric Anton | 90 | 0.944 | 0.852 | 0.975 | 14, 14 | pass |
| Scan 15.png | 3 | 135 | Fertility Chant | The Anguished Lieutenant | 90 | 0.947 | 0.814 | 0.976 | 11, 8 | pass |
| Scan 15.png | 4 | 136 | Security Detail | The Selfishly Inventive Thane of Accwalk | 90 | 0.973 | 0.835 | 0.972 | 8, -4 | pass |
| Scan 15.png | 5 | 137 | Fertility Chant | The Excellent Pickpocket of Hopingfleur | 90 | 0.954 | 0.820 | 0.974 | -4, -6 | pass |
| Scan 15.png | 6 | 138 | Junk Restoration | Wilder, the Elder of Sauridet | 90 | 0.940 | 0.770 | 0.957 | 4, 7 | pass |
| Scan 15.png | 7 | 139 | Regrowth | Overlord C. Gingerkiss | 90 | 0.978 | 0.867 | 0.976 | 4, 4 | pass |
| Scan 15.png | 8 | 140 | Monster Zero | Crius, Realm Royal Advisor | 90 | 0.923 | 0.251 | 0.914 | -1, 8 | pass |
| Scan 15.png | 9 | 141 | Yxlyx Stimrager | Boneth the Beastlike Vault Master | 90 | 0.970 | 0.747 | 0.960 | 3, 20 | pass |
| Scan 15.png | 10 | 142 | Æmber Imp | Sheppard the Inconspicuous | 90 | 0.930 | 0.811 | 0.913 | 18, 2 | pass |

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
| Virtuous Works | none | printed, printed, printed | none, none, none | same |
| Fertility Chant | capture | printed, printed, printed, printed, capture | none, none, none, none, capture | same |
| Redhand Registry | none | printed | none | same |
| Exile | none | printed | none | same |
| Deepwater Gruen | none | printed, printed | none, none | same |
| Bawretchadontius | none | – | – | same |
| Strange Ordination | none | printed, printed, printed | none, none, none | same |
| Bawretchadontius | none | – | – | same |
| Fertility Chant | none | printed, printed, printed, printed | none, none, none, none | same |
| Pax Sauriana | damage | printed, printed, damage | none, none, damage | same |
| Virtuous Works | none | printed, printed, printed | none, none, none | same |
| Digging Up the Monster | none | printed | amber | same |
| Agent Buuff | damage, draw, power, power | damage, draw, power, power, none | damage, draw, power, power, **draw** | same |
| Ley Lines | none | printed | none | same |
| Brine Reckoning | power | printed, power | none, other | same |
| Subtle Chain | none | printed | none | same |
| Flash Freeze | none | printed | none | same |
| Memette | unfathomable | house:unfathomable | discard | same |
| Ecto-Charge | none | printed | none | same |
| Ritual of Tognath | untamed | house:untamed, printed, printed, printed | other, none, none, amber | same |
| Virtuous Works | none | printed, printed, printed | none, none, none | same |
| Hamstrung | untamed, draw | house:untamed, printed, draw | other, amber, draw | same |
| Lifeward | star alliance, damage | house:star alliance, printed, damage | other, amber, damage | same |
| Strategic Feint | shadows | house:shadows, printed | amber, amber | same |
| Into the Warp | sanctum | house:sanctum | draw | same |
| Vial of Mutation | none | printed | none | same |
| Sedimentary Nap | redemption, discard | house:redemption, printed, discard | damage, amber, discard | same |
| Radix of Suffering | skyborn, amber | house:skyborn, printed, amber | other, amber, amber | same |
| Word of Returning | saurian, draw | house:saurian, printed, draw | capture, amber, draw | same |
| Offering to Invidius | untamed | house:untamed, printed | other, amber | same |
| Virtuous Works | none | printed, printed, printed | none, none, none | same |
| Ironyx Propaganda | none | printed | none | same |
| Vĕsted Harŏld | geistoid, capture | house:geistoid, capture | discard, capture | same |
| Defend the Keyraken! | none | printed | none | same |
| The Grim Reaper | capture, damage, damage, discard | capture, damage, damage, discard | capture, damage, damage, discard | same |
| Hock | none | printed | none | same |
| Sacro-Alien | capture, capture, draw | capture, capture, draw | capture, **other**, draw | same |
| Life for a Life | discard | printed, discard | none, discard | same |
| Deep Probe | none | printed | none | same |
| Hobnobber | capture | capture | capture | same |
| Virtuous Works | none | printed, printed, printed | none, none, none | same |
| Æmberfly | star alliance | house:star alliance | other | same |
| Hoist Operations | none | printed | none | same |
| Break of Dawn | saurian | house:saurian, printed | amber, amber | same |
| Echofly | logos, capture | house:logos, capture | capture, capture | same |
| Sedimentary Nap | star alliance | house:star alliance, printed | other, amber | same |
| Odd Clawde | star alliance, damage | house:star alliance, damage | other, damage | same |
| Zomok | none | – | – | same |
| Ruthless Avenger | damage, damage | damage, damage | damage, damage | same |
| Recyclops | capture, discard, power | capture, discard, power | capture, discard, power | same |
| Virtuous Works | none | printed, printed, printed | none, none, none | same |
| Dammater | capture, power | capture, power | capture, power | same |
| Dreamcall | capture, capture | printed, capture, capture | none, capture, capture | same |
| Virtuous Works | none | printed, printed, printed | none, none, none | same |
| Virtuous Works | none | printed, printed, printed | none, none, none | same |
| Virtuous Works | none | printed, printed, printed | none, none, none | same |
| Ignitus | capture, capture, capture | capture, capture, capture | capture, capture, capture | same |
| Hoarding the Goods | capture | printed, capture | none, capture | same |
| Cosmicrux | power, power | power, power | other, other | same |
| Pip the Pilferer | damage, power | damage, power | **other**, **capture** | same |
| Daring Delt | discard, power | discard, power | discard, power | same |
| Clawcloak Swipe | none | printed | none | same |
| Virtuous Works | none | printed, printed, printed | none, none, none | same |
| Braindart | discard, discard | printed, discard, discard | amber, discard, discard | same |
| Deusillus | none | – | – | same |
| Future Booster | capture | printed, capture | none, capture | same |
| Sleep with the Fishes | amber, capture, discard | printed, amber, capture, discard | none, amber, capture, discard | same |
| Pax Sauriana | capture, discard | printed, printed, capture, discard | none, none, capture, discard | same |
| Watney’s Calculation | dis, amber | house:dis, printed, amber | other, amber, amber | same |
| Recklessness | amber, damage | printed, amber, damage | none, amber, damage | same |
| The Grim Reaper | damage | damage | damage | same |
| Loot or Pillage | capture | capture | capture | same |
| Virtuous Works | none | printed, printed, printed | none, none, none | same |
| Eye of Judgment | amber, amber, damage | printed, amber, amber, damage | none, amber, amber, damage | same |
| Fertility Chant | amber | printed, printed, printed, printed, amber | none, none, none, none, amber | same |
| Security Detail | dis, amber, damage | house:dis, printed, amber, damage | other, amber, amber, damage | same |
| Fertility Chant | damage | printed, printed, printed, printed, damage | none, none, none, none, damage | same |
| Junk Restoration | capture, discard, discard | printed, capture, discard, discard | none, capture, discard, discard | same |
| Regrowth | amber, amber, damage, damage | printed, amber, amber, damage, damage | none, amber, amber, damage, damage | same |
| Monster Zero | none | – | – | same |
| Yxlyx Stimrager | amber, amber, capture, discard | amber, amber, capture, discard | amber, amber, capture, discard | same |
| Æmber Imp | damage | damage | damage | same |

The plate lightning is the share of pale blue streak pixels at the left of each icon.

| Place | Count | Lightning min | Lightning max |
| --- | --- | --- | --- |
| house bonus icon | 23 | 0.011 | 0.055 |
| other bonus icon | 101 | 0.000 | 0.098 |
| printed Æmber, not pushed down | 108 | 0.000 | 0.138 |
| printed Æmber, pushed down by a house icon | 18 | 0.000 | 0.178 |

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
| Virtuous Works | Sanctum | Action | #414052 |
| Fertility Chant | Untamed | Action | #815239 |
| Redhand Registry | Sanctum | Artifact | #474853 |
| Exile | Saurian | Action | #505e56 |
| Deepwater Gruen | Untamed | Creature | #7f373b |
| Strange Ordination | Sanctum | Action | #394254 |
| Fertility Chant | Untamed | Action | #815431 |
| Pax Sauriana | Saurian | Action | #4c5f4c |
| Virtuous Works | Sanctum | Action | #403f53 |
| Digging Up the Monster | Mars | Action | #536146 |
| Ley Lines | Ouboros | Action | #57473a |
| Brine Reckoning | Unfathomable | Action | #343f44 |
| Subtle Chain | Shadows | Action | #493f43 |
| Flash Freeze | Unfathomable | Action | #444449 |
| Ecto-Charge | Geistoid | Action | #4f4057 |
| Ritual of Tognath | Dis | Action | #6c423c |
| Virtuous Works | Sanctum | Action | #403e50 |
| Hamstrung | Dis | Action | #724e50 |
| Lifeward | Dis | Artifact | #89737d |
| Strategic Feint | Star Alliance | Action | #695942 |
| Vial of Mutation | Redemption | Action | #7d7066 |
| Sedimentary Nap | Saurian | Action | #5d5e4f |
| Radix of Suffering | Dis | Artifact | #6e4e4b |
| Word of Returning | Untamed | Action | #774642 |
| Offering to Invidius | Dis | Action | #704947 |
| Virtuous Works | Sanctum | Action | #403e51 |
| Ironyx Propaganda | Ironyx Rebels | Upgrade | #4c5f42 |
| Defend the Keyraken! | Keyraken | Action | #672c2d |
| Hock | Untamed | Action | #713f2e |
| Life for a Life | Skyborn | Action | #33383c |
| Deep Probe | Elders | Action | #525b3c |
| Virtuous Works | Sanctum | Action | #403e51 |
| Hoist Operations | Ekwidon | Action | #614630 |
| Break of Dawn | Untamed | Action | #67493c |
| Sedimentary Nap | Saurian | Action | #5f6053 |
| Virtuous Works | Sanctum | Action | #403e51 |
| Dreamcall | Unfathomable | Action | #3c4048 |
| Virtuous Works | Sanctum | Action | #403e50 |
| Virtuous Works | Sanctum | Action | #413f50 |
| Virtuous Works | Sanctum | Action | #403e50 |
| Hoarding the Goods | Ouboros | Action | #563f3b |
| Clawcloak Swipe | Ouboros | Action | #5f453c |
| Virtuous Works | Sanctum | Action | #413f52 |
| Braindart | Dis | Action | #82424c |
| Future Booster | Star Alliance | Artifact | #705633 |
| Sleep with the Fishes | Unfathomable | Action | #413843 |
| Pax Sauriana | Saurian | Action | #4b5d4e |
| Watney’s Calculation | Mars | Action | #505b47 |
| Recklessness | Brobnar | Action | #794139 |
| Virtuous Works | Sanctum | Action | #403f51 |
| Eye of Judgment | Redemption | Artifact | #867e69 |
| Fertility Chant | Untamed | Action | #754730 |
| Security Detail | Ekwidon | Action | #5c4838 |
| Fertility Chant | Untamed | Action | #7f4f34 |
| Junk Restoration | Geistoid | Action | #50414d |
| Regrowth | Untamed | Action | #7b4135 |

The same strip on the Master Vault images of the cards of the scan decks, without mavericks and
anomalies:

| House | Type | Cards | Plate colors (up to 6) |
| --- | --- | --- | --- |
| Brobnar | Action | 20 | #784339 #784339 #784339 #784339 #784339 #784339 |
| Brobnar | Artifact | 1 | #784339 |
| Brobnar | Upgrade | 1 | #784339 |
| Dis | Action | 29 | #73494c #73494c #73494c #73494c #73494c #73494c |
| Dis | Artifact | 4 | #73494c #73494c #73494c #73494c |
| Dis | Creature | 1 | #73494c |
| Dis | Upgrade | 2 | #73494c #754f50 |
| Ekwidon | Action | 20 | #695236 #695236 #695236 #695236 #695236 #695236 |
| Ekwidon | Artifact | 3 | #695236 #695236 #695236 |
| Ekwidon | Creature | 5 | #695236 #695236 #695236 #695236 #695236 |
| Ekwidon | Upgrade | 1 | #695236 |
| Elders | Action | 2 | #566445 #566445 |
| Geistoid | Action | 22 | #5a475a #5a475a #5a475a #5a475a #5a475a #5a475a |
| Geistoid | Artifact | 1 | #5b485b |
| Geistoid | Upgrade | 2 | #5a475a #5b485b |
| Ironyx Rebels | Action | 2 | #566445 #566445 |
| Ironyx Rebels | Upgrade | 1 | #566445 |
| Keyraken | Action | 1 | #69392f |
| Keyraken | Artifact | 2 | #69392f #69392f |
| Logos | Action | 21 | #4d676a #4d676a #4d676a #4d676a #4d676a #4d676a |
| Logos | Artifact | 10 | #4d676a #4d676a #4d676a #4d676a #4d676a #4d676a |
| Logos | Upgrade | 2 | #4d676a #4e676a |
| Mars | Action | 26 | #566445 #566445 #566445 #566445 #566445 #566445 |
| Mars | Artifact | 1 | #5c684b |
| Mars | Upgrade | 2 | #566445 #566445 |
| Ouboros | Action | 10 | #603f36 #603f36 #603f36 #603f36 #603f36 #603f36 |
| Ouboros | Upgrade | 1 | #603f36 |
| Redemption | Action | 7 | #868069 #868069 #868069 #868069 #868069 #868069 |
| Redemption | Artifact | 1 | #868069 |
| Sanctum | Action | 21 | #434b5a #434b5a #434b5a #434b5a #434b5a #434b5a |
| Sanctum | Artifact | 4 | #434b5a #434b5a #434c5b #434c5b |
| Sanctum | Upgrade | 4 | #434b5a #434c5b #484f5d #484f5d |
| Saurian | Action | 27 | #41665b #41665b #41665b #41665b #41665b #41665b |
| Saurian | Artifact | 2 | #41665b #41665b |
| Saurian | Upgrade | 1 | #42665b |
| Shadows | Action | 24 | #48464c #48464c #48464c #48464c #48464c #48464c |
| Shadows | Artifact | 8 | #48464c #48464c #48464c #49464c #49464c #49464c |
| Shadows | Upgrade | 6 | #48464c #48464c #49464c #49464c #49464c #49464c |
| Skyborn | Action | 11 | #3a4c54 #3a4c54 #3a4c54 #3a4c54 #3a4c54 #3a4c54 |
| Skyborn | Creature | 2 | #3a4c54 #3a4c54 |
| Skyborn | Upgrade | 6 | #3a4c54 #3a4c54 #3a4c54 #3a4c54 #3a4c54 #3a4c54 |
| Star Alliance | Action | 24 | #79603b #79603b #79603b #79603b #79603b #79603b |
| Star Alliance | Artifact | 4 | #79603b #79603b #79603b #7a603c |
| Star Alliance | Upgrade | 11 | #79603b #79603b #79603b #79603b #79603b #79603b |
| Unfathomable | Action | 25 | #45464f #45464f #45464f #45464f #45464f #45464f |
| Unfathomable | Artifact | 6 | #45464f #45464f #45464f #45464f #45464f #45464f |
| Unfathomable | Upgrade | 1 | #45464f |
| Untamed | Action | 41 | #784c3a #784c3a #784c3a #784c3a #784c3a #784c3a |
| Untamed | Artifact | 1 | #794d3b |
| Untamed | Creature | 1 | #794d3b |
| Untamed | Upgrade | 2 | #784c3a #784c3a |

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
| Dreadstarr the Lone | Brobnar | 0.966 | Brobnar | 0.967 |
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
| Ornate Talking Tray | Ekwidon | 0.937 | Ekwidon | 0.938 |
| Photon Blast | Star Alliance | 0.949 | Star Alliance | 0.949 |
| Stronger Together | Star Alliance | 0.956 | Star Alliance | 0.956 |
| Timequake | Ekwidon | 0.396 | Ekwidon | 0.824 |
| Scout Chief Korijir | Star Alliance | 0.943 | Star Alliance | 0.943 |
| Request Donations | Sanctum | 0.939 | Sanctum | 0.939 |
| Virtuous Works | Sanctum | 0.932 | Sanctum | 0.932 |
| Fertility Chant | Untamed | 0.951 | Untamed | 0.951 |
| Redhand Registry | Sanctum | 0.967 | Sanctum | 0.967 |
| Exile | Saurian | 0.955 | Saurian | 0.955 |
| Deepwater Gruen | Untamed | 0.900 | Untamed | 0.900 |
| Bawretchadontius | Saurian | 0.853 | Saurian | 0.853 |
| Strange Ordination | Sanctum | 0.971 | Sanctum | 0.971 |
| Bawretchadontius | Saurian | 0.944 | Saurian | 0.944 |
| Fertility Chant | Untamed | 0.954 | Untamed | 0.954 |
| Pax Sauriana | Saurian | 0.918 | Saurian | 0.918 |
| Virtuous Works | Sanctum | 0.924 | Sanctum | 0.924 |
| Digging Up the Monster | Mars | 0.234 | **Elders** | 0.945 |
| Agent Buuff | Mars | 0.952 | Mars | 0.952 |
| Ley Lines | Ouboros | 0.914 | Ouboros | 0.914 |
| Brine Reckoning | Unfathomable | 0.912 | Unfathomable | 0.912 |
| Subtle Chain | Shadows | 0.932 | Shadows | 0.932 |
| Flash Freeze | Unfathomable | 0.918 | Unfathomable | 0.918 |
| Memette | Geistoid | 0.871 | Geistoid | 0.871 |
| Ecto-Charge | Geistoid | 0.941 | Geistoid | 0.941 |
| Ritual of Tognath | Dis | 0.952 | Dis | 0.952 |
| Virtuous Works | Sanctum | 0.956 | Sanctum | 0.956 |
| Hamstrung | Dis | 0.959 | Dis | 0.959 |
| Lifeward | Dis | 0.707 | Dis | 0.707 |
| Strategic Feint | Star Alliance | 0.960 | Star Alliance | 0.960 |
| Into the Warp | Star Alliance | 0.736 | Star Alliance | 0.740 |
| Vial of Mutation | Redemption | 0.919 | Redemption | 0.919 |
| Sedimentary Nap | Saurian | 0.935 | Saurian | 0.935 |
| Radix of Suffering | Dis | 0.960 | Dis | 0.960 |
| Word of Returning | Untamed | 0.923 | Untamed | 0.923 |
| Offering to Invidius | Dis | 0.953 | Dis | 0.953 |
| Virtuous Works | Sanctum | 0.950 | Sanctum | 0.950 |
| Ironyx Propaganda | Ironyx Rebels | 0.941 | Ironyx Rebels | 0.941 |
| Vĕsted Harŏld | Ekwidon | 0.948 | Ekwidon | 0.948 |
| Defend the Keyraken! | Keyraken | 0.924 | Keyraken | 0.924 |
| The Grim Reaper | Geistoid | 0.921 | Geistoid | 0.921 |
| Hock | Untamed | 0.120 | Untamed | 0.945 |
| Sacro-Alien | Star Alliance | 0.931 | Star Alliance | 0.931 |
| Life for a Life | Skyborn | 0.207 | Skyborn | 0.873 |
| Deep Probe | Elders | 0.956 | Elders | 0.956 |
| Hobnobber | Shadows | 0.961 | Shadows | 0.961 |
| Virtuous Works | Sanctum | 0.959 | Sanctum | 0.959 |
| Æmberfly | Untamed | 0.942 | Untamed | 0.945 |
| Hoist Operations | Ekwidon | 0.937 | Ekwidon | 0.937 |
| Break of Dawn | Untamed | 0.946 | Untamed | 0.946 |
| Echofly | Geistoid | 0.945 | Geistoid | 0.945 |
| Sedimentary Nap | Saurian | 0.940 | Saurian | 0.940 |
| Odd Clawde | Redemption | 0.931 | Redemption | 0.931 |
| Zomok | Skyborn | 0.902 | Skyborn | 0.902 |
| Ruthless Avenger | Redemption | 0.934 | Redemption | 0.934 |
| Recyclops | Geistoid | 0.925 | Geistoid | 0.925 |
| Virtuous Works | Sanctum | 0.961 | Sanctum | 0.961 |
| Dammater | Geistoid | 0.932 | Geistoid | 0.932 |
| Dreamcall | Unfathomable | 0.925 | Unfathomable | 0.925 |
| Virtuous Works | Sanctum | 0.956 | Sanctum | 0.956 |
| Virtuous Works | Sanctum | 0.959 | Sanctum | 0.959 |
| Virtuous Works | Sanctum | 0.951 | Sanctum | 0.951 |
| Ignitus | Ouboros | 0.926 | Ouboros | 0.926 |
| Hoarding the Goods | Ouboros | 0.950 | Ouboros | 0.950 |
| Cosmicrux | Ouboros | 0.927 | Ouboros | 0.927 |
| Pip the Pilferer | Ouboros | 0.929 | Ouboros | 0.929 |
| Daring Delt | Ouboros | 0.887 | Ouboros | 0.887 |
| Clawcloak Swipe | Ouboros | 0.954 | Ouboros | 0.954 |
| Virtuous Works | Sanctum | 0.936 | Sanctum | 0.936 |
| Braindart | Dis | 0.091 | Dis | 0.936 |
| Deusillus | Saurian | 0.954 | Saurian | 0.954 |
| Future Booster | Star Alliance | 0.966 | Star Alliance | 0.966 |
| Sleep with the Fishes | Unfathomable | 0.936 | Unfathomable | 0.936 |
| Pax Sauriana | Saurian | 0.952 | Saurian | 0.952 |
| Watney’s Calculation | Mars | 0.950 | Mars | 0.950 |
| Recklessness | Brobnar | 0.971 | Brobnar | 0.971 |
| The Grim Reaper | Sanctum | 0.246 | Sanctum | 0.827 |
| Loot or Pillage | Shadows | 0.964 | Shadows | 0.964 |
| Virtuous Works | Sanctum | 0.939 | Sanctum | 0.939 |
| Eye of Judgment | Redemption | 0.956 | Redemption | 0.956 |
| Fertility Chant | Untamed | 0.957 | Untamed | 0.957 |
| Security Detail | Ekwidon | 0.911 | Ekwidon | 0.911 |
| Fertility Chant | Untamed | 0.941 | Untamed | 0.941 |
| Junk Restoration | Geistoid | 0.940 | Geistoid | 0.940 |
| Regrowth | Untamed | 0.951 | Untamed | 0.951 |
| Monster Zero | Mars | 0.928 | Mars | 0.928 |
| Yxlyx Stimrager | Mars | 0.941 | Mars | 0.942 |
| Æmber Imp | Sanctum | 0.120 | Sanctum | 0.948 |

## Files

| Bed | PNG | Lossless WebP | Object |
| --- | --- | --- | --- |
| Scan.png | 102.5 MB | 82.8 MB | `gs://mklv-keyforge-cards/scans/raw/scan.webp` |
| Scan 1.png | 101.7 MB | 81.4 MB | `gs://mklv-keyforge-cards/scans/raw/scan-1.webp` |
| Scan 2.png | 102.6 MB | 82.8 MB | `gs://mklv-keyforge-cards/scans/raw/scan-2.webp` |
| Scan 3.png | 102.9 MB | 81.3 MB | `gs://mklv-keyforge-cards/scans/raw/scan-3.webp` |
| Scan 4.png | 101.7 MB | 80.6 MB | `gs://mklv-keyforge-cards/scans/raw/scan-4.webp` |
| Scan 5.png | 102.6 MB | 82.7 MB | `gs://mklv-keyforge-cards/scans/raw/scan-5.webp` |
| Scan 6.png | 102.3 MB | 81.9 MB | `gs://mklv-keyforge-cards/scans/raw/scan-6.webp` |
| Scan 7.png | 102.9 MB | 83.2 MB | `gs://mklv-keyforge-cards/scans/raw/scan-7.webp` |
| Scan 8.png | 100.5 MB | 80.8 MB | `gs://mklv-keyforge-cards/scans/raw/scan-8.webp` |
| Scan 9.png | 96.9 MB | 77.8 MB | `gs://mklv-keyforge-cards/scans/raw/scan-9.webp` |
| Scan 10.png | 98.3 MB | 78.2 MB | `gs://mklv-keyforge-cards/scans/raw/scan-10.webp` |
| Scan 11.png | 98.4 MB | 78.2 MB | `gs://mklv-keyforge-cards/scans/raw/scan-11.webp` |
| Scan 12.png | 99.0 MB | 76.3 MB | `gs://mklv-keyforge-cards/scans/raw/scan-12.webp` |
| Scan 13.png | 60.9 MB | 48.2 MB | `gs://mklv-keyforge-cards/scans/raw/scan-13.webp` |
| Scan 14.png | 102.7 MB | 82.0 MB | `gs://mklv-keyforge-cards/scans/raw/scan-14.webp` |
| Scan 15.png | 102.7 MB | 83.1 MB | `gs://mklv-keyforge-cards/scans/raw/scan-15.webp` |

Card crops (1500 x 2100): 7.7 MB raw and 7.2 MB clean for each card on average.
