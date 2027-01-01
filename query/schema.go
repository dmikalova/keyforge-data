package query

import "strings"

// Kind is the value type of a field.
type Kind int

// The field kinds.
const (
	// KindText matches a substring of the folded text.
	KindText Kind = iota
	// KindName matches a substring of the normalized name, and ranks by
	// match quality (see NameScore).
	KindName
	// KindEnum matches one of a fixed set of values exactly.
	KindEnum
	// KindNumber compares a number. A number can be X.
	KindNumber
	// KindKeyed matches a key, and can compare the key's number:
	// "keyword:assault>=2".
	KindKeyed
	// KindFlag is the "is:" field. Its values are flag names.
	KindFlag
	// KindDirective changes the display and does not filter.
	KindDirective
	// KindDate compares a UTC date or hour: "2019", "2019-06", "2019-06-15",
	// or "2019-06-15T08". A single value is a period, and a range
	// "2019-06..2019-08" runs from the start of the first period to the end
	// of the last. The value has the start of the period in Num and the
	// start of the next period in Hi, both in Unix seconds (DateMatch).
	KindDate
)

// FieldInfo describes a field to the parser.
type FieldInfo struct {
	// Name is the full name.
	Name string
	// Alias is the one short name. It can be empty.
	Alias string
	// Kind is the value type.
	Kind Kind
	// Values are the allowed values of an enum, flag, or directive field,
	// and the keys of a keyed field. Empty means any value.
	Values []string
	// Canon maps the Normalize form of a value spelling to the spelling
	// that the canonical form writes. One value can have more than one
	// spelling, for example the set code "Men" and the set slug
	// "menagerie". Make it with CanonOf. A value without an entry keeps
	// its own spelling, in lowercase.
	Canon map[string]string
	// Bare is true for a text field that a bare word searches.
	Bare bool
	// Counted is true for a list field that also compares a count: a text
	// field takes "accolade>=2", and a flag field takes "is:maverick>=2".
	// A counted flag term has the flag in Key and the count in Value.
	Counted bool
	// Hidden is true for an old field that the parser still reads, but
	// that the canonical form rewrites. Completions and guides skip it.
	Hidden bool
	// AtLeast is true for a number field that counts something, such as
	// bonus æmber: ":" before a number means that number or more, so
	// "amber:2" is "amber>=2". A keyed field always counts this way.
	AtLeast bool
	// Parts are the keys of a number field that read a part of its number:
	// amber:printed>=8 compares the printed æmber, and amber>=8 all of it.
	// The term has the part in Key. A part alone means 1 or more.
	Parts []string
	// Ordered is a key of a keyed field that takes a list of the other keys
	// in order: bonus:order:capture,draw. The term has Ordered in Key and
	// the keys in Value.Text, split by commas.
	Ordered string
	// AnyValue is true for a field where a term with ":" and no value
	// matches an item with any value: "amber:" finds the cards with bonus
	// æmber, and "enhance:" finds the cards with an enhance icon.
	AnyValue bool
	// Sub is the schema of the query inside the parentheses of a KindSub
	// field.
	Sub Schema
	// Signed is true for a directive whose value can start with a minus,
	// such as sort:-power.
	Signed bool
	// Args are the directive values that take one word in parentheses
	// right after the value, such as sort:random(7).
	Args []string
	// Groups are the directive values that take a group in parentheses and
	// a key after a dot, such as sort:pod(card(trait:giant)).power. Each
	// value maps to the schema of its group.
	Groups map[string]Schema
}

// Schema names the fields of a query language.
type Schema interface {
	// Field returns the field with the name or alias.
	Field(name string) (FieldInfo, bool)
	// Fields returns every field.
	Fields() []FieldInfo
}

// CanonOf returns a Canon map: each spelling of a group maps to the first
// spelling of the group, in lowercase. CanonOf([]string{"menagerie", "Men",
// "Menagerie"}) writes "set:men" as "set:menagerie".
func CanonOf(groups ...[]string) map[string]string {
	out := map[string]string{}
	for _, g := range groups {
		if len(g) == 0 {
			continue
		}
		for _, s := range g {
			out[Normalize(s)] = strings.ToLower(g[0])
		}
	}
	return out
}
