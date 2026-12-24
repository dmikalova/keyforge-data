package overrides

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/editdist"
	"github.com/dmikalova/keyforge-data/query"
	"github.com/dmikalova/keyforge-data/sets"
)

// Finding is one problem that Lint finds in the override files.
type Finding struct {
	File string
	// Error is true for a mistake. A warning is for an entry that can be
	// correct, for example an artist of a printing that the crawl does not
	// have yet.
	Error bool
	Msg   string
}

func (f Finding) String() string {
	level := "warning"
	if f.Error {
		level = "error"
	}
	return fmt.Sprintf("%s: %s.json: %s", level, f.File, f.Msg)
}

// linter holds the dataset facts that the checks use.
type linter struct {
	titles  map[string]bool
	numbers map[string]bool // "<set>/<number>"
	out     []Finding
}

func (l *linter) add(file string, isErr bool, format string, args ...any) {
	l.out = append(l.out, Finding{File: file, Error: isErr, Msg: fmt.Sprintf(format, args...)})
}

// Lint checks the override files against a dataset: unknown sets, titles,
// and collector numbers, duplicates, and entries that do nothing, and
// creature-like cards without power.
func Lint(files map[string]File, cards []card.Card) []Finding {
	l := &linter{titles: map[string]bool{}, numbers: map[string]bool{}}
	for _, c := range cards {
		l.titles[c.Title] = true
		for _, p := range c.Printings {
			l.numbers[p.Set+"/"+p.Number] = true
		}
	}
	known := map[string]bool{}
	for _, n := range files[ArtistsFile].KnownArtists {
		if known[n] {
			l.add(ArtistsFile, true, "known artist %q is listed twice", n)
		}
		known[n] = true
	}
	l.power(cards)
	l.artistNames(files)
	l.artistAliases(files[ArtistsFile].ArtistAliases, known)
	l.community(files[CommunityFile].Community)
	l.vaultAssault(files[VaultAssaultFile].VaultAssault)
	l.certainDarkness(files[CertainDarknessFile].CertainDarkness)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		f := files[name]
		if IsSet(name) {
			l.set(name, f, known, files[ArtistsFile].ArtistAliases)
		}
		if name != CommunityFile && len(f.Community) > 0 {
			l.add(name, true, "the community cards belong in %s.json", CommunityFile)
		}
		if name != VaultAssaultFile && len(f.VaultAssault) > 0 {
			l.add(name, true, "the Vault Assault cards belong in %s.json", VaultAssaultFile)
		}
		if name != CertainDarknessFile && len(f.CertainDarkness) > 0 {
			l.add(name, true, "the Certain Darkness cards belong in %s.json", CertainDarknessFile)
		}
		l.threads(name, f.Threads)
		l.rules(name, f.Rules)
		l.notes(name, f.Notes)
	}
	return l.out
}

func (l *linter) artistAliases(aliases map[string]string, known map[string]bool) {
	for _, alias := range slices.Sorted(maps.Keys(aliases)) {
		name := aliases[alias]
		if !known[name] {
			l.add(ArtistsFile, true, "alias %q names %q, which is not a known artist", alias, name)
		}
		if _, ok := aliases[name]; ok {
			l.add(ArtistsFile, true, "alias %q names %q, which is an alias too", alias, name)
		}
	}
}

func (l *linter) set(name string, f File, known map[string]bool, aliases map[string]string) {
	if _, ok := sets.BySlug(name); !ok {
		l.add(name, true, "%q is not a set slug", name)
		return
	}
	for _, num := range slices.Sorted(maps.Keys(f.Cards)) {
		if !l.numbers[name+"/"+num] {
			l.add(name, true, "card fix %s: no printing has this number", num)
		}
		if fix := f.Cards[num]; fix.Power == nil && fix.Armor == nil {
			l.add(name, true, "card fix %s changes nothing", num)
		}
	}
	for _, num := range slices.Sorted(maps.Keys(f.Artists)) {
		a := f.Artists[num]
		if !l.numbers[name+"/"+num] {
			l.add(name, false, "artist of %s: no printing has this number", num)
		}
		if !known[a] {
			if c, ok := aliases[a]; ok {
				l.add(name, true, "artist of %s is %q, an alias of %q", num, a, c)
			} else {
				l.add(name, true, "artist of %s is %q, which is not a known artist", num, a)
			}
		}
	}
	l.architects(name, f.Architects)
	for _, num := range f.GreyFrame {
		if !l.numbers[name+"/"+num] {
			l.add(name, false, "grey frame %s: no printing has this number", num)
		}
	}
	for _, t := range slices.Sorted(maps.Keys(f.Aliases)) {
		if !l.titles[t] {
			l.add(name, true, "aliases of %q: no card has this title", t)
		}
	}
}

// title reports whether a rule or note title names a card: the title, or
// the title with " (Evil Twin)", " (Anomaly)", or a house in parentheses.
func (l *linter) title(t string) bool {
	if l.titles[t] {
		return true
	}
	base, _, ok := strings.Cut(t, " (")
	return ok && l.titles[base]
}

func (l *linter) threads(file string, ths []Thread) {
	labels := map[string]bool{}
	members := map[string]string{}
	for _, th := range ths {
		if labels[th.Label] {
			l.add(file, true, "thread %q is in the file twice", th.Label)
		}
		labels[th.Label] = true
		seen := map[string]bool{}
		n := 0
		for _, t := range th.Titles {
			if seen[t] {
				l.add(file, true, "thread %q has %q twice", th.Label, t)
			}
			seen[t] = true
			if l.title(t) {
				n++
			} else {
				l.add(file, true, "thread %q: no card has the title %q", th.Label, t)
			}
		}
		if n < 2 {
			l.add(file, true, "thread %q links fewer than 2 cards", th.Label)
		}
		key := strings.Join(slices.Sorted(maps.Keys(seen)), "|")
		if other, ok := members[key]; ok {
			l.add(file, true, "threads %q and %q have the same cards", other, th.Label)
		}
		members[key] = th.Label
	}
}

func (l *linter) rules(file string, rs []Rule) {
	missing := map[string]bool{}
	for _, r := range rs {
		for _, t := range append(slices.Clone(r.Cards), r.With...) {
			if !l.title(t) {
				missing[t] = true
			}
		}
	}
	for _, t := range slices.Sorted(maps.Keys(missing)) {
		l.add(file, true, "rule: no card has the title %q", t)
	}
}

func (l *linter) notes(file string, ns []NoteRule) {
	seen := map[NoteRule]bool{}
	for _, n := range ns {
		if seen[n] {
			l.add(file, true, "note %q of %q is in the file twice", n.Text, n.Title)
		}
		seen[n] = true
		if !l.title(n.Title) {
			l.add(file, true, "note: no card has the title %q", n.Title)
		}
		if strings.TrimSpace(n.Text) == "" {
			l.add(file, true, "note of %q has no text", n.Title)
		}
	}
}

// artistNames checks the spelling of the artist names. A name must be in
// Unicode NFC form: the decomposed form of a name looks the same but is
// another string. Two known artists must not have the same normalized name,
// and two known artists that are very similar are a warning, because they
// are often one artist with a typo.
func (l *linter) artistNames(files map[string]File) {
	for _, name := range slices.Sorted(maps.Keys(files)) {
		f := files[name]
		names := slices.Concat(f.KnownArtists, slices.Collect(maps.Keys(f.ArtistAliases)),
			slices.Collect(maps.Values(f.ArtistAliases)), slices.Collect(maps.Values(f.Artists)))
		slices.Sort(names)
		for _, n := range slices.Compact(names) {
			if !norm.NFC.IsNormalString(n) {
				l.add(name, true, "artist %q is not in Unicode NFC form", n)
			}
		}
	}
	known := files[ArtistsFile].KnownArtists
	for i, a := range known {
		for _, b := range known[i+1:] {
			na, nb := query.Normalize(a), query.Normalize(b)
			switch d := editdist.Levenshtein(na, nb); {
			case a == b:
				// Lint reports a name that is listed twice.
			case d == 0:
				l.add(ArtistsFile, true, "known artists %q and %q are the same name", a, b)
			case d*8 <= min(len(na), len(nb)):
				l.add(
					ArtistsFile,
					false,
					"known artists %q and %q are very similar: if they are one artist, make one an alias",
					a,
					b,
				)
			}
		}
	}
}

// power checks that every creature-like card has power: a number or X.
// Token creatures, gigantic creatures, and evil twins have the type
// creature in the dataset. The card's newest printing gives the power, so
// the fix goes in the file of its set.
func (l *linter) power(cards []card.Card) {
	for _, c := range cards {
		if c.Type != "creature" || c.Power != nil || len(c.Printings) == 0 {
			continue
		}
		p := c.Printings[len(c.Printings)-1]
		l.add(p.Set, true, "creature %q (%s) has no power: add a card fix with the power",
			c.Title, p.Number)
	}
}

// architects checks the kind of each architect, and that only a public
// architect has a name.
func (l *linter) architects(name string, as map[string]card.Architect) {
	for _, num := range slices.Sorted(maps.Keys(as)) {
		a := as[num]
		if !l.numbers[name+"/"+num] {
			l.add(name, true, "architect of %s: no printing has this number", num)
		}
		switch a.Kind {
		case card.ArchitectPublic:
			if strings.TrimSpace(a.Name) == "" {
				l.add(name, true, "architect of %s is public but has no name", num)
			}
		case card.ArchitectAnonymous, card.ArchitectUnknown:
			if a.Name != "" {
				l.add(name, true, "architect of %s is %s but has a name", num, a.Kind)
			}
		default:
			l.add(name, true, "architect of %s has the kind %q", num, a.Kind)
		}
	}
}
