// Package sets is the table of KeyForge sets with their Master Vault expansion
// IDs. Master Vault has no expansions endpoint, so the IDs are pinned here.
package sets

import (
	"fmt"
	"slices"
	"strings"
)

// Set is one KeyForge set.
type Set struct {
	// Slug is the lowercase identifier used in paths and image URLs.
	Slug string `json:"slug"`
	// Code is the short printed code, for example "GR".
	Code string `json:"code"`
	// Name is the full English name.
	Name string `json:"name"`
	// Expansion is the Master Vault expansion ID.
	Expansion int `json:"expansion"`
	// Released is the release date as YYYY-MM-DD, or YYYY-MM when only the
	// month is known. It is the English retail release, or for a set that
	// is not sold in stores, the first day that players could get it. It
	// is empty for the anomaly expansion, which players do not see. The
	// comment above each set in All names the source.
	Released string `json:"released,omitempty"`
}

// All lists every set in Master Vault expansion order.
var All = []Set{
	// FFG news 2018-11-15, "The Archons Arise": the launch in stores.
	{"callofthearchons", "CotA", "Call of the Archons", 341, "2018-11-15"},
	// Wikipedia, KeyForge (no citation). Not sure: no FFG page found.
	{"ageofascension", "AoA", "Age of Ascension", 435, "2019-05-30"},
	// FFG news 2019-11-08, "Available Now – November 8".
	{"worldscollide", "WC", "Worlds Collide", 452, "2019-11-08"},
	// Players do not see this set: the anomalies come in other sets' decks.
	{"anomalyexpansion", "AE", "Anomaly Expansion", 453, ""},
	// FFG news 2020-05-22 ("its wide release on July 10") and 2020-07-10
	// ("Available Now"). China and Taiwan had it on 2020-05-29.
	{"massmutation", "MM", "Mass Mutation", 479, "2020-07-10"},
	// FFG news 2021-05-14, "Available Now – KeyForge May 14". Not sure: FFG
	// news 2021-03-11 delayed the 2021-03-12 date to a staggered launch.
	{"darktidings", "DT", "Dark Tidings", 496, "2021-05-14"},
	// Archon Arcana News via search: North America 2023-08-04 or -05, the
	// rest of the world 2023-09-15. Not sure of the day.
	{"windsofexchange", "WoE", "Winds of Exchange", 600, "2023-08-04"},
	// Archon Arcana, KeyForge Celebration: the decks were first at
	// KeyForge Celebration 2022 (2022-11-11 to 13). Not sold in stores then.
	{"unchained2022", "UC22", "Unchained 2022", 601, "2022-11-11"},
	// Archon Arcana, Vault Masters 2023: "July 7, 2023 (2023 Vault Tour
	// Philadelphia)". Only at Vault Tour events.
	{"vaultmasters2023", "VM23", "Vault Masters 2023", 609, "2023-07-07"},
	// Ghost Galaxy via Archon Arcana: "The English Grim Reminders release
	// will be March 1, 2024".
	{"grimreminders", "GR", "Grim Reminders", 700, "2024-03-01"},
	// ICv2 2024-04-29, "Special KeyForge Sets to Retail": in the U.S. on
	// May 10, in the rest of the world on May 3.
	{"menagerie", "Men", "Menagerie", 722, "2024-05-10"},
	// Archon Arcana, Vault Masters 2024: 2024-04-05 at the Vault Tour in
	// Roseville, MN. Only at Vault Tour events.
	{"vaultmasters2024", "VM24", "Vault Masters 2024", 737, "2024-04-05"},
	// Archon Arcana, Æmber Skies: "will release on October 18, 2024".
	// Not sure: Wikipedia says September 2024, when the backers had it.
	{"aemberskies", "AS", "Æmber Skies", 800, "2024-10-18"},
	// Bad Penny Press and the Asmodee UK listing: English release
	// 2024-12-06. Not sure: Wikipedia says February 2025.
	{"tokensofchange", "ToC", "Tokens of Change", 855, "2024-12-06"},
	// Archon Arcana, More Mutation: October 2024, to the retailers that
	// sell it only. Not sure of the month.
	{"moremutation", "MoMu", "More Mutation", 874, "2024-10"},
	// PHD Games 2025-04-17: the deck display "Releases July 18, 2025".
	// Not sure: ICv2 said June 2025, Wikipedia says July 2025.
	{"propheticvisions", "PV", "Prophetic Visions", 886, "2025-07-18"},
	// Archon Arcana, Martian Civil War: the store event ran from
	// 2024-08-16 to 2024-10-31. Not sold as a set.
	{"martiancivilwar", "MCW", "Martian Civil War", 892, "2024-08-16"},
	// Bad Penny Press issue 100: "January 31: Discovery Release".
	{"discovery", "Disc", "Discovery", 907, "2025-01-31"},
	// PHD Games 2025-07-16: the deck display on 2025-09-05. ICv2 says
	// September 2025. Not sure of the day.
	{"crucibleclash", "CC", "Crucible Clash", 918, "2025-09-05"},
	// keyforging.com, "Draconian Measures Releases May 29": "hits retail
	// shelves May 29, 2026".
	{"draconianmeasures", "DM", "Draconian Measures", 928, "2026-05-29"},
	// Archon Arcana, Vault Masters 2025: 2025-04-24 or -25 at the Vault Tour
	// in Rochester, NY. Not sure of the day. Only at Vault Tour events.
	{"vaultmasters2025", "VM25", "Vault Masters 2025", 939, "2025-04-24"},
	// Archon Arcana, Vault Masters: 2026-05-15 at the Vault Tour in
	// Portland. Bad Penny Press reports that the Portland stop took place.
	// Only at Vault Tour events.
	{"vaultmasters2026", "VM26", "Vault Masters 2026", 964, "2026-05-15"},
}

// BySlug returns the set with the slug.
func BySlug(slug string) (Set, bool) {
	i := slices.IndexFunc(All, func(s Set) bool { return s.Slug == slug })
	if i < 0 {
		return Set{}, false
	}
	return All[i], true
}

// ByExpansion returns the set with the Master Vault expansion ID.
func ByExpansion(id int) (Set, bool) {
	i := slices.IndexFunc(All, func(s Set) bool { return s.Expansion == id })
	if i < 0 {
		return Set{}, false
	}
	return All[i], true
}

// Select returns the sets for the arguments. The argument "all" selects every
// set. An unknown slug is an error.
func Select(args []string) ([]Set, error) {
	if len(args) == 1 && args[0] == "all" {
		return All, nil
	}
	if len(args) == 0 {
		return nil, fmt.Errorf("give one or more set slugs, or all: %s", Slugs())
	}
	out := make([]Set, 0, len(args))
	for _, a := range args {
		s, ok := BySlug(a)
		if !ok {
			return nil, fmt.Errorf("unknown set %q; known sets: %s", a, Slugs())
		}
		out = append(out, s)
	}
	return out, nil
}

// Slugs returns every slug, comma-separated, for error messages.
func Slugs() string {
	out := make([]string, len(All))
	for i, s := range All {
		out[i] = s.Slug
	}
	return strings.Join(out, ", ")
}
