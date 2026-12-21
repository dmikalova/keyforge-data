// Package cardquery is the card query language for one Master Vault card
// object: one card in one printing, with the Master Vault facts of the
// object (maverick, anomaly, enhanced, and the house that the copy is in).
//
// A deck has 36 card objects. The deck query language of decks.keyforge.cards
// uses this language inside a card subquery: "card(h:dis t:creature)>=8"
// (ADR 0009). The fields are the gallery fields, and each printing field
// tests the one printing of the object.
package cardquery

import (
	"slices"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/derive"
	"github.com/dmikalova/keyforge-data/query"
)

// Item is one Master Vault card object.
type Item struct {
	// Card is the card of the object.
	Card *card.Card
	// Printing is the printing of the object. It can be nil for an object
	// that the dataset does not have yet.
	Printing *card.Printing
	// FirstSet is the set slug of the card's oldest printing.
	FirstSet string
	// DeckHouse is the house slug that the copy is in. A maverick is in a
	// house that is not the card's house.
	DeckHouse string
	// House is the house of the printed copy, if it is not the house of
	// Printing: the deck index sets it for a copy that Master Vault links
	// to an old printing in another house (deckindex.correctHouses).
	House string
	// Maverick is true for a maverick copy. A copy that shows no house is
	// never a maverick (HouselessPrint).
	Maverick bool
	// MVMaverick is the maverick flag of Master Vault, which it also sets on
	// some houseless cards. MVError finds those.
	MVMaverick bool
	// Anomaly is true for an anomaly copy.
	Anomaly bool
	// Enhanced is true for a copy with bonus icons.
	Enhanced bool
	// NonDeck is true for an object that is not one of the deck's 36 cards,
	// for example the token creature of the deck.
	NonDeck bool
	// Printings are the printings that the object stands for when Printing
	// is nil, such as every printing of a card on the gallery. A printing
	// field then matches if any of them matches.
	Printings []*card.Printing
}

// Prints returns the printings of the object: Printing, or Printings.
func (it *Item) Prints() []*card.Printing {
	if it.Printing != nil {
		return []*card.Printing{it.Printing}
	}
	return it.Printings
}

// The flags of an Item. The other flags are the card flags of the dataset
// (card.Card.Flags).
const (
	FlagAnomaly = "anomaly"
	FlagReprint = "reprint"
	FlagErrata  = "errata"
	// FlagChanged is the old name of FlagErrata, which a query can still use.
	FlagChanged       = "changed"
	FlagHouseless     = "houseless"
	FlagReference     = "reference"
	FlagTokenCreature = "tokencreature"
	FlagGigantic      = "gigantic"
	FlagEvilTwin      = "eviltwin"
	FlagMaverick      = "maverick"
	FlagEnhanced      = "enhanced"
	FlagToken         = "token"
	// FlagMVError is a copy with an error of the Master Vault data: an error of
	// its printing (card.Printing.Errors), a maverick without a house, or a
	// maverick in the house of its own printing.
	FlagMVError = "mverror"
	// FlagArchitect is a copy of an Architects of the Crucible printing
	// (card.Printing.Architect): a card featuring a community member.
	FlagArchitect = "architect"
)

// FieldDeckHouse is the field of the house that a copy is in.
const FieldDeckHouse = "deckhouse"

// FieldCounter is the field of the counter types of a card (card.Card.Counters).
const FieldCounter = "counter"

// HouseNone is the house value of a card without a house.
const HouseNone = "none"

// FieldAmber is the field of the bonus æmber of a card. OldAmber is its old
// name, which a query can still use.
const (
	FieldAmber = "amber"
	OldAmber   = "aember"
)

// HouseSlug returns the house slug of a Master Vault house name: "Star
// Alliance" is "staralliance".
func HouseSlug(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// New returns the registry of the card query language. The enum values
// come from the items, so a new house, type, rarity, or set needs no code
// change. setNames returns the names of a set slug that a set value can
// use: the code, the slug, and the name.
func New(
	items []*Item,
	setValues []string,
	setNames func(string) []string,
) (*query.Registry[*Item], error) {
	return query.NewRegistry(Fields(items, setValues, setNames), Flags(items))
}

// Fields returns the card fields of New. A site can replace a field or add
// its own before it makes a registry. A bare "enhance:" matches any value:
// any æmber bonus, any house.
func Fields(
	items []*Item,
	setValues []string,
	setNames func(string) []string,
) []query.Field[*Item] {
	fs := fields(items, setValues, setNames)
	for i := range fs {
		fs[i].AnyValue = fs[i].Name != query.NumberField
	}
	return fs
}

func fields(
	items []*Item,
	setValues []string,
	setNames func(string) []string,
) []query.Field[*Item] {
	var houses, types, rarities, counters []string
	for _, it := range items {
		houses = appendNew(houses, HouseOf(it.Card))
		for _, c := range it.Card.Counters {
			counters = appendNew(counters, c)
		}
		houses = appendNew(houses, it.DeckHouse)
		for _, t := range Types(it.Card) {
			types = appendNew(types, t)
		}
		for _, p := range it.Prints() {
			if Printed(p.Rarity) {
				rarities = appendNew(rarities, p.Rarity)
			}
			houses = appendNew(houses, p.House)
		}
	}
	slices.Sort(counters)
	setCanon := SetCanon(setValues, setNames)
	printing := func(get func(*card.Printing) []string) func(*Item) []string {
		return func(it *Item) []string {
			var out []string
			for _, p := range it.Prints() {
				out = append(out, get(p)...)
			}
			return out
		}
	}
	return []query.Field[*Item]{
		{
			Name: "name", Alias: "n", Kind: query.KindName, Bare: true,
			Strings: func(it *Item) []string {
				return append([]string{it.Card.Title}, it.Card.Aliases...)
			},
		},
		{
			Name: "text", Alias: "x", Kind: query.KindText, Bare: true,
			Strings: func(it *Item) []string { return []string{searchText(it.Card.Text)} },
		},
		{
			Name: "flavor", Alias: "fl", Kind: query.KindText,
			Strings: printing(func(p *card.Printing) []string { return []string{p.Flavor} }),
		},
		{
			// The house of the printing: a card that Tokens of Change prints
			// in Redemption has the house redemption in that printing.
			// Item.House replaces it for a copy that the deck index moved.
			Name: "house", Alias: "h", Kind: query.KindEnum, Values: houses,
			Strings: func(it *Item) []string {
				if it.House != "" {
					return []string{it.House}
				}
				ps := it.Prints()
				if len(ps) == 0 {
					return []string{HouseOf(it.Card)}
				}
				out := make([]string, len(ps))
				for i, p := range ps {
					out[i] = PrintHouse(it.Card, p)
				}
				return out
			},
		},
		{
			// The house that the copy is in, in the deck. It differs from
			// the house of a maverick.
			Name: FieldDeckHouse, Alias: "dh", Kind: query.KindEnum, Values: houses,
			Strings: func(it *Item) []string { return []string{it.DeckHouse} },
		},
		{
			Name: "set", Alias: "s", Kind: query.KindEnum, Values: setValues, Canon: setCanon,
			Strings: printing(func(p *card.Printing) []string { return setNames(p.Set) }),
		},
		{
			Name: "first", Kind: query.KindEnum, Values: setValues, Canon: setCanon,
			Strings: func(it *Item) []string { return setNames(it.FirstSet) },
		},
		{
			Name: "type", Alias: "t", Kind: query.KindEnum, Values: types,
			Strings: func(it *Item) []string { return Types(it.Card) },
		},
		{
			Name: "rarity", Alias: "r", Kind: query.KindEnum, Values: rarities,
			Strings: printing(func(p *card.Printing) []string {
				if !Printed(p.Rarity) {
					return nil
				}
				return []string{p.Rarity}
			}),
		},
		{
			Name: "keyword", Alias: "k", Kind: query.KindKeyed, Values: derive.KeywordNames(),
			Keyed: func(it *Item) map[string]int { return it.Card.Keywords },
		},
		{
			Name: "ability", Alias: "ab", Kind: query.KindEnum, Values: derive.Abilities,
			Strings: func(it *Item) []string { return it.Card.Abilities },
		},
		{
			Name: "trait", Alias: "tr", Kind: query.KindEnum,
			Strings: func(it *Item) []string { return it.Card.Traits },
		},
		{
			// The counter types of the card text: counter:doom. A bare
			// "counter:" finds every card with one.
			Name: FieldCounter, Kind: query.KindEnum, Values: counters,
			Strings: func(it *Item) []string { return it.Card.Counters },
		},
		{
			Name: query.NumberField, Kind: query.KindNumber,
			Numbers: func(it *Item) []query.Num {
				ps := it.Prints()
				out := make([]query.Num, len(ps))
				for i, p := range ps {
					n, _ := strconv.Atoi(p.Number)
					out[i] = query.Num{N: n, S: p.Number}
				}
				return out
			},
		},
		{
			Name: "power", Alias: "p", Kind: query.KindNumber,
			Numbers: func(it *Item) []query.Num {
				if it.Card.Power == nil {
					return nil
				}
				return []query.Num{{N: it.Card.Power.N, X: it.Card.Power.X}}
			},
		},
		{
			Name: "armor", Alias: "ar", Kind: query.KindNumber,
			Numbers: func(it *Item) []query.Num {
				if it.Card.Power == nil {
					return nil
				}
				return []query.Num{{N: it.Card.Armor}}
			},
		},
		{
			Name: FieldAmber, Alias: "a", Kind: query.KindNumber, AtLeast: true,
			Numbers: func(it *Item) []query.Num { return []query.Num{{N: it.Card.Aember}} },
		},
		{
			// A site renames the old spelling to amber in its canonical form.
			Name: OldAmber, Kind: query.KindNumber, Hidden: true, AtLeast: true,
			Numbers: func(it *Item) []query.Num { return []query.Num{{N: it.Card.Aember}} },
		},
		{
			// The dataset names the æmber icon aember, so the key amber is
			// a group of that one key, and the canonical form writes aember
			// as amber.
			Name: "enhance", Alias: "en", Kind: query.KindKeyed,
			Values:    EnhanceKeys(),
			Canon:     map[string]string{OldAmber: FieldAmber},
			KeyGroups: enhanceGroups(),
			Keyed:     func(it *Item) map[string]int { return it.Card.Enhance },
		},
		{
			Name: "artist", Alias: "art", Kind: query.KindText,
			Strings: printing(func(p *card.Printing) []string { return []string{p.Artist} }),
		},
	}
}

// Flags returns the "is:" flags of New: the fixed flags and every other
// flag in the card data.
func Flags(items []*Item) []query.Flag[*Item] {
	out := []query.Flag[*Item]{
		{Name: FlagAnomaly, Test: func(it *Item) bool {
			return it.Anomaly ||
				slices.ContainsFunc(it.Prints(), func(p *card.Printing) bool { return p.Anomaly })
		}},
		{Name: FlagReprint, Test: func(it *Item) bool {
			return slices.ContainsFunc(it.Prints(), func(p *card.Printing) bool {
				return p.Set != it.FirstSet
			})
		}},
		{Name: FlagErrata, Test: errata},
		{Name: FlagChanged, Test: errata},
		{Name: FlagMaverick, Test: func(it *Item) bool { return it.Maverick }},
		{Name: FlagEnhanced, Test: func(it *Item) bool { return it.Enhanced }},
		{Name: FlagToken, Test: func(it *Item) bool {
			return IsToken(it.Card)
		}},
		{Name: FlagMVError, Test: MVError},
		{Name: FlagArchitect, Test: func(it *Item) bool {
			return slices.ContainsFunc(it.Prints(), func(p *card.Printing) bool {
				return p.Architect != nil
			})
		}},
	}
	known := []string{
		FlagAnomaly, FlagReprint, FlagErrata, FlagChanged, FlagMaverick, FlagEnhanced, FlagToken,
		FlagMVError, FlagArchitect,
	}
	for _, name := range card.HouselessGroups {
		if !slices.Contains(known, name) {
			known = append(known, name)
			out = append(out, groupFlag(name))
		}
	}
	for _, name := range []string{FlagTokenCreature, FlagGigantic, FlagEvilTwin} {
		known = append(known, name)
		out = append(out, cardFlag(name))
	}
	for _, it := range items {
		for _, f := range it.Card.Flags {
			if !slices.Contains(known, f) {
				known = append(known, f)
				out = append(out, cardFlag(f))
			}
		}
	}
	return out
}

func errata(it *Item) bool {
	return slices.ContainsFunc(it.Prints(), func(p *card.Printing) bool { return p.Text != "" })
}

// groupFlag finds the cards of a houseless group: the cards with the flag,
// and the houseless cards that GroupOf puts in the group.
func groupFlag(name string) query.Flag[*Item] {
	return query.Flag[*Item]{
		Name: name,
		Test: func(it *Item) bool {
			return it.Card.HasFlag(name) || inGroup(it.Card) && GroupOf(it.Card) == name
		},
	}
}

// inGroup is true for a card that is in a houseless group: a card without a
// house, or a reference card.
func inGroup(c *card.Card) bool {
	return c.House == "" || c.HasFlag(FlagReference)
}

// GroupOf returns the houseless group of a card: its Group, or reference
// for a reference card, or houseless.
func GroupOf(c *card.Card) string {
	switch {
	case c.Group != "":
		return c.Group
	case c.HasFlag(FlagReference):
		return FlagReference
	default:
		return FlagHouseless
	}
}

func cardFlag(name string) query.Flag[*Item] {
	return query.Flag[*Item]{
		Name: name,
		Test: func(it *Item) bool { return it.Card.HasFlag(name) },
	}
}

// HouseOf returns the card's house, or HouseNone.
func HouseOf(c *card.Card) string {
	if c.House == "" {
		return HouseNone
	}
	return c.House
}

// PrintHouse returns the house of a printing: its own house (Redemption), or
// the card's house, or HouseNone.
func PrintHouse(c *card.Card, p *card.Printing) string {
	if p.House != "" {
		return p.House
	}
	return HouseOf(c)
}

func appendNew(list []string, v string) []string {
	if v == "" ||
		slices.ContainsFunc(list, func(s string) bool { return strings.EqualFold(s, v) }) {
		return list
	}
	return append(list, v)
}

// textTokens are the icon tokens of the card text and the words that text
// search matches for them.
var textTokens = strings.NewReplacer("{tide}", "tide")

func searchText(s string) string {
	if !strings.Contains(s, "{") {
		return s
	}
	return textTokens.Replace(s)
}

// IsToken reports whether a card is a token creature. A deck lists its
// token creature and its reference cards (prophecies, the archon power, the
// tide) outside its 36 cards, but only the token creature is a token.
func IsToken(c *card.Card) bool {
	return c.HasFlag(FlagTokenCreature) || strings.EqualFold(c.Type, "token creature")
}

// Houseless reports whether a card has no house, such as a skybeast or a
// mercenary. Such a card cannot be a maverick.
func Houseless(c *card.Card) bool {
	return c.House == "" || c.HasFlag(FlagHouseless)
}

// HouselessPrint reports whether a copy of printing p shows no house: a
// houseless card, or a printing in the house of the deck, such as an anomaly
// or Clone Home in Martian Civil War. Such a copy is never a maverick. p may
// be nil.
func HouselessPrint(c *card.Card, p *card.Printing) bool {
	return Houseless(c) || p != nil && p.House == card.HouseNone
}

// MVError reports whether a copy has an error of the Master Vault data
// (FlagMVError).
func MVError(it *Item) bool {
	if slices.ContainsFunc(it.Prints(), func(p *card.Printing) bool { return len(p.Errors) > 0 }) {
		return true
	}
	if (it.Maverick || it.MVMaverick) && HouselessPrint(it.Card, it.Printing) {
		return true
	}
	if !it.Maverick {
		return false
	}
	house := HouseOf(it.Card)
	if it.Printing != nil {
		house = PrintHouse(it.Card, it.Printing)
	}
	return it.DeckHouse == house
}

// SetCanon returns the Canon map of a set field: the canonical form writes
// each set by its slug, so "set:men" becomes "set:menagerie". setNames
// returns the spellings of a slug, and only the slug, for another value.
func SetCanon(setValues []string, setNames func(string) []string) map[string]string {
	var groups [][]string
	for _, v := range setValues {
		if names := setNames(v); len(names) > 1 {
			groups = append(groups, append([]string{v}, names...))
		}
	}
	return query.CanonOf(groups...)
}

// referenceTypes are the type values of the reference card groups
// (card.Card.Group). Master Vault gives these cards the type "reference",
// and the group tells their kind.
var referenceTypes = map[string]string{
	"prophecy":    TypeProphecy,
	"archonpower": TypeArchonPower,
	"thetide":     TypeTide,
}

// The types of the cards that a deck lists outside its 36 cards.
const (
	TypeTide          = "tide"
	TypeTokenCreature = "token creature"
	TypeProphecy      = "prophecy"
	TypeArchonPower   = "archon power"
)

// ExtraTypes are the types of the cards outside the 36 cards of a deck, in
// the order of their first set: Dark Tidings, Winds of Exchange, Prophetic
// Visions, Crucible Clash. A list of types shows them after the card types.
var ExtraTypes = []string{TypeTide, TypeTokenCreature, TypeProphecy, TypeArchonPower}

// TypeOf returns the one type of a card: the kind of a reference card,
// "token creature" for a token creature, or the card's type.
func TypeOf(c *card.Card) string {
	if t := referenceTypes[c.Group]; t != "" {
		return t
	}
	if IsToken(c) {
		return TypeTokenCreature
	}
	return c.Type
}

// Types returns the type values of a card: its one type (TypeOf).
func Types(c *card.Card) []string {
	return []string{TypeOf(c)}
}

// EnhanceKeys are the keys of the enhance field: amber in the place of the
// dataset key aember, and aember last, so the parser still takes it.
func EnhanceKeys() []string {
	out := derive.EnhanceKeys()
	for i, k := range out {
		if k == OldAmber {
			out[i] = FieldAmber
		}
	}
	return append(out, OldAmber)
}

// enhanceGroups are the key groups of the enhance field: the houses, and
// amber for the aember key of the dataset.
func enhanceGroups() map[string][]string {
	out := derive.EnhanceGroups()
	out[FieldAmber] = []string{OldAmber}
	return out
}

// PrintedRarities are the rarities that cards print. Anomaly and Token
// Creature are card kinds, which the is: flags find, not rarities.
var PrintedRarities = []string{"common", "uncommon", "rare", "special"}

// Printed reports whether a rarity is one of PrintedRarities.
func Printed(rarity string) bool {
	return slices.ContainsFunc(PrintedRarities, func(r string) bool {
		return strings.EqualFold(r, rarity)
	})
}
