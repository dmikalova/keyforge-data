// Package groups holds the list of local KeyForge groups: stores, clubs and
// online groups where people play. The list is curated: each group comes
// from a source that allows the use, or from the group itself. The file is
// sources/groups/groups.json, and learn.keyforge.cards reads the published
// copy at URL. schema.json is the JSON Schema of the file.
package groups

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Path is the object name of the published file in the public bucket.
const Path = "data/community/local-groups.json"

// URL is the public URL of the published file.
const URL = "https://storage.googleapis.com/mklv-keyforge-cards-public/" + Path

// DateLayout is the layout of the dates in the file.
const DateLayout = "2006-01-02"

// Kind is the kind of a group.
type Kind string

// The kinds of a group.
const (
	// KindStore is a game store that runs KeyForge play.
	KindStore Kind = "store"
	// KindClub is a group of players that meets in person, for example in
	// a cafe, a library or a home.
	KindClub Kind = "club"
	// KindOnline is a group that plays online.
	KindOnline Kind = "online"
)

// Kinds are the valid kinds, in the order that a page shows them.
var Kinds = []Kind{KindStore, KindClub, KindOnline}

// Links are the web addresses of a group. Each one is an https URL.
type Links struct {
	Website  string `json:"website,omitzero"`
	Discord  string `json:"discord,omitzero"`
	Facebook string `json:"facebook,omitzero"`
	Meetup   string `json:"meetup,omitzero"`
}

// Source is where a record came from.
type Source struct {
	// Name is the name of the source, for example "Archon Arcana" or
	// "Group submission".
	Name string `json:"name"`
	// URL is the page of the source, if it has one.
	URL string `json:"url,omitzero"`
}

// Group is one group.
type Group struct {
	// ID is the slug of the name and the city, for example
	// "seattle-keyforge-seattle". It does not change when a field changes.
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind Kind   `json:"kind"`
	// Country is the English name of the country, for example "United
	// States". An online group can have no country.
	Country string `json:"country,omitzero"`
	// Region is the state, province or region, for example "Washington".
	Region string `json:"region,omitzero"`
	City   string `json:"city,omitzero"`
	// Lat and Lng are the place of the group, if the source gives it. The
	// page sorts by distance only the groups that have it.
	Lat *float64 `json:"lat,omitzero"`
	Lng *float64 `json:"lng,omitzero"`
	// Links are the web addresses of the group.
	Links Links `json:"links,omitzero"`
	// Schedule is when the group meets, as text: "Thursdays at 6 pm".
	Schedule string `json:"schedule,omitzero"`
	// Notes is other text of the source about the group.
	Notes  string `json:"notes,omitzero"`
	Source Source `json:"source"`
	// Checked is the day that a person or the import last checked the
	// record, in DateLayout.
	Checked string `json:"checked"`
}

// File is the groups file.
type File struct {
	// Updated is the day of the last change, in DateLayout.
	Updated string  `json:"updated"`
	Groups  []Group `json:"groups"`
}

// Load reads a groups file.
func Load(path string) (*File, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return Parse(b)
}

// Parse decodes a groups file. It does not validate it.
func Parse(b []byte) (*File, error) {
	var f File
	if err := json.Unmarshal(b, &f, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("groups: decode: %w", err)
	}

	if f.Groups == nil {
		f.Groups = []Group{}
	}

	return &f, nil
}

// Encode returns the file as indented JSON with a final newline.
func (f *File) Encode() ([]byte, error) {
	b, err := json.Marshal(f, jsontext.WithIndent("  "))
	if err != nil {
		return nil, err
	}

	return append(b, '\n'), nil
}

// Save sorts the groups and writes the file.
func (f *File) Save(path string) error {
	f.Sort()

	b, err := f.Encode()
	if err != nil {
		return err
	}

	return os.WriteFile(path, b, 0o600)
}

// Sort orders the groups by country, region, city and name. The online
// groups without a country come last.
func (f *File) Sort() {
	slices.SortFunc(f.Groups, func(a, b Group) int {
		if (a.Country == "") != (b.Country == "") {
			if a.Country == "" {
				return 1
			}

			return -1
		}

		for _, p := range [][2]string{
			{a.Country, b.Country}, {a.Region, b.Region}, {a.City, b.City}, {a.Name, b.Name},
		} {
			if c := strings.Compare(Fold(p[0]), Fold(p[1])); c != 0 {
				return c
			}
		}

		return strings.Compare(a.ID, b.ID)
	})
}

// The longest text of a field. A form submission or an import can bring
// long text; the page needs short lines.
const (
	maxName     = 100
	maxPlace    = 80
	maxSchedule = 300
	maxNotes    = 500
	maxURL      = 300
)

// Validate returns every problem of the file, joined. A nil result means
// the file is good.
func (f *File) Validate() error {
	var errs []error

	if _, err := time.Parse(DateLayout, f.Updated); err != nil {
		errs = append(errs, fmt.Errorf("updated %q is not a date (%s)", f.Updated, DateLayout))
	}

	seen := map[string]bool{}

	for i := range f.Groups {
		g := &f.Groups[i]
		if err := g.Validate(); err != nil {
			errs = append(errs, fmt.Errorf("group %d (%s): %w", i, g.Name, err))
		}

		if seen[g.ID] {
			errs = append(errs, fmt.Errorf("group %d: duplicate id %q", i, g.ID))
		}

		seen[g.ID] = true
	}

	return errors.Join(errs...)
}

// Validate returns every problem of the group, joined.
func (g *Group) Validate() error {
	var errs []error

	add := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }

	if strings.TrimSpace(g.Name) == "" {
		add("no name")
	}

	if g.ID == "" || g.ID != Slug(g.ID) {
		add("id %q is not a slug", g.ID)
	}

	if !slices.Contains(Kinds, g.Kind) {
		add("kind %q is not one of %v", g.Kind, Kinds)
	}

	if g.Kind != KindOnline && g.Country == "" {
		add("a %s group needs a country", g.Kind)
	}

	for _, t := range []struct {
		name, v string
		max     int
	}{
		{"name", g.Name, maxName},
		{"country", g.Country, maxPlace},
		{"region", g.Region, maxPlace},
		{"city", g.City, maxPlace},
		{"schedule", g.Schedule, maxSchedule},
		{"notes", g.Notes, maxNotes},
	} {
		if len([]rune(t.v)) > t.max {
			add("%s is longer than %d characters", t.name, t.max)
		}

		if t.v != strings.TrimSpace(t.v) {
			add("%s has spaces around it", t.name)
		}
	}

	if (g.Lat == nil) != (g.Lng == nil) {
		add("lat and lng go together")
	}

	if g.Lat != nil && g.Lng != nil &&
		(math.IsNaN(*g.Lat) || math.Abs(*g.Lat) > 90 || math.IsNaN(*g.Lng) || math.Abs(*g.Lng) > 180) {
		add("lat %v, lng %v is not a place", *g.Lat, *g.Lng)
	}

	for name, u := range g.Links.all() {
		if !httpsURL(u) {
			add("link %s %q is not an https URL", name, u)
		}
	}

	if strings.TrimSpace(g.Source.Name) == "" {
		add("no source name")
	}

	if g.Source.URL != "" && !httpsURL(g.Source.URL) {
		add("source URL %q is not an https URL", g.Source.URL)
	}

	if _, err := time.Parse(DateLayout, g.Checked); err != nil {
		add("checked %q is not a date (%s)", g.Checked, DateLayout)
	}

	return errors.Join(errs...)
}

// all returns the links that are set, by name.
func (l Links) all() map[string]string {
	m := map[string]string{}

	for name, v := range map[string]string{
		"website": l.Website, "discord": l.Discord, "facebook": l.Facebook, "meetup": l.Meetup,
	} {
		if v != "" {
			m[name] = v
		}
	}

	return m
}

// Empty reports whether the group has no link.
func (l Links) Empty() bool { return len(l.all()) == 0 }

// httpsURL reports whether s is an absolute https URL with a host.
func httpsURL(s string) bool {
	if len(s) > maxURL {
		return false
	}

	u, err := url.Parse(s)

	return err == nil && u.Scheme == "https" && u.Host != "" && !strings.ContainsAny(s, " \t\n")
}

// Slug returns the lowercase ASCII form of s with hyphens between the words:
// "Æmber Club, Köln" is "aember-club-koln".
func Slug(s string) string {
	var b strings.Builder

	dash := false

	for _, r := range Fold(s) {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}

			b.WriteRune(r)

			dash = false

			continue
		}

		dash = true
	}

	return b.String()
}

// Fold returns s in lowercase without accents, with æ as "ae", for
// comparisons.
func Fold(s string) string {
	s = strings.NewReplacer("æ", "ae", "Æ", "ae", "ß", "ss", "ø", "o", "Ø", "o").Replace(s)

	var b strings.Builder

	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}

		b.WriteRune(unicode.ToLower(r))
	}

	return b.String()
}

// NewID returns the ID of a new group: the slug of the name and the city.
func NewID(name, city string) string {
	if city == "" || strings.Contains(Fold(name), Fold(city)) {
		return Slug(name)
	}

	return Slug(name + " " + city)
}

// keys are the identities of a group for the merge: the folded name and
// country, and each link. Two sources that list the same group share a
// key, also when they spell the name in another way ("Seattle KeyForge"
// and "Seattle Keyforge Discord" with the same Discord invite).
func (g *Group) keys() []string {
	keys := []string{"name|" + Slug(g.Name) + "|" + Slug(g.Country)}

	for _, u := range g.Links.all() {
		keys = append(keys, "link|"+normalURL(u))
	}

	return keys
}

// normalURL returns the form of a link for comparisons: no scheme, no
// "www.", no query, no slash at the end, lowercase.
func normalURL(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return strings.ToLower(s)
	}

	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")

	return host + strings.TrimRight(strings.ToLower(u.Path), "/")
}

// Merge adds the incoming groups to the file. A group with the same name
// and country, or with the same link, as a group in the file is the same
// group: Merge fills its empty fields from the incoming record and keeps
// the fields it has. It returns the number of new and changed groups.
func (f *File) Merge(incoming []Group) (added, changed int) {
	byKey := map[string]int{}
	ids := map[string]bool{}

	index := func(i int) {
		for _, k := range f.Groups[i].keys() {
			if _, ok := byKey[k]; !ok {
				byKey[k] = i
			}
		}
	}

	for i := range f.Groups {
		index(i)
		ids[f.Groups[i].ID] = true
	}

	for _, in := range incoming {
		found := -1

		for _, k := range in.keys() {
			if i, ok := byKey[k]; ok {
				found = i

				break
			}
		}

		if found >= 0 {
			if f.Groups[found].fill(&in) {
				changed++
			}

			index(found)

			continue
		}

		in.ID = uniqueID(in.ID, ids)
		ids[in.ID] = true
		f.Groups = append(f.Groups, in)
		index(len(f.Groups) - 1)
		added++
	}

	return added, changed
}

// uniqueID returns id, or id with a number after it if the file has it.
func uniqueID(id string, ids map[string]bool) string {
	if !ids[id] {
		return id
	}

	for n := 2; ; n++ {
		if c := fmt.Sprintf("%s-%d", id, n); !ids[c] {
			return c
		}
	}
}

// fill sets the empty fields of g from in. It reports whether a field
// changed.
func (g *Group) fill(in *Group) bool {
	changed := false

	set := func(dst *string, v string) {
		if *dst == "" && v != "" {
			*dst = v
			changed = true
		}
	}

	set(&g.Region, in.Region)
	set(&g.City, in.City)
	set(&g.Links.Website, in.Links.Website)
	set(&g.Links.Discord, in.Links.Discord)
	set(&g.Links.Facebook, in.Links.Facebook)
	set(&g.Links.Meetup, in.Links.Meetup)
	set(&g.Schedule, in.Schedule)
	set(&g.Notes, in.Notes)

	if g.Lat == nil && in.Lat != nil && in.Lng != nil {
		g.Lat, g.Lng = in.Lat, in.Lng
		changed = true
	}

	return changed
}
