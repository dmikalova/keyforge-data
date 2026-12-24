// Package card is the card model of the dataset: a Card has Printings, and a
// Printing has Localizations. The vocabulary is in CONTEXT.md.
//
// Distillation makes these values from the raw store. The rules that decide
// gigantic halves, houseless kinds, evil twins, and token creatures come from
// the data report of package inspect.
package card

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/sets"
)

// Card is one playable card identity: a name and a house. An evil twin is a
// separate card.
type Card struct {
	// ID is the stable key: the folded name, the house, and a suffix for an
	// evil twin, as a slug.
	ID string `json:"id"`
	// Title is the English title as printed, with Æ.
	Title string `json:"title"`
	// Folded is the title in lowercase ASCII.
	Folded string `json:"folded"`
	// Aliases are extra folded names that name search matches.
	Aliases []string `json:"aliases,omitempty"`
	// House is the house slug, or empty for a card without a house.
	House string `json:"house,omitempty"`
	// Type is the card type as Master Vault gives it, in lowercase.
	Type string `json:"type"`
	// Traits are the traits in lowercase.
	Traits []string `json:"traits,omitempty"`
	// Text is the English card text with icons spelled as words ("Gain 1 Æmber").
	Text string `json:"text,omitempty"`
	// Power is the power of a creature.
	Power *Power `json:"power,omitempty"`
	// Armor is the armor of a creature. The dataset writes it for every
	// creature, also when it is 0, and never for a card of another type
	// (MarshalJSONTo).
	Armor int `json:"armor,omitzero"`
	// Aember is the printed bonus aember.
	Aember int `json:"aember,omitzero"`
	// Keywords are the rules keywords of the card: the keyword sentences
	// that start the text, with their numbers ("assault": 3), and the
	// keyword actions of the ability text, with 0 ("capture", "steal",
	// "haunted"). See derive.Keywords.
	Keywords map[string]int `json:"keywords,omitempty"`
	// Abilities are the ability triggers of the card text, for example "play"
	// and "reap". "After Fight" counts as "fight".
	Abilities []string `json:"abilities,omitempty"`
	// Enhance counts the icons that the card's Enhance keywords give.
	Enhance map[string]int `json:"enhance,omitempty"`
	// Counters are the counter types that the card text names, such as
	// "doom": the counters without an official component. See
	// derive.Counters.
	Counters []string `json:"counters,omitempty"`
	// Flags are the "is:" flags: reference, tokencreature, gigantic,
	// eviltwin, the houseless kind labels, and the copies flags of the deck
	// rules (copies2 for "Always 2+ copies", copies3 for "Always 3+ copies").
	Flags []string `json:"flags,omitempty"`
	// Notes are short facts about how the card appears in decks, for example
	// "Always a Maverick" or "Always in a deck with Dis". They come from the deck
	// rules (override data), not from Master Vault.
	Notes []Note `json:"notes,omitempty"`
	// Overrides names the fields of this card that an override sets in place
	// of the Master Vault value, for example "power" for a creature that
	// Master Vault gives no power. The fields that are always override data
	// are in the Dataset comment.
	Overrides []string `json:"overlay,omitempty"`
	// Mentions are the other cards that the text or the flavor text of a
	// printing names. The site links each title in the text to the card.
	Mentions []Mention `json:"mentions,omitempty"`
	// Related are the threads of related cards that the card is in: an evil
	// twin pair, a named family such as the Four Horsemen, or the cards that
	// mention this card.
	Related []Related `json:"related,omitempty"`
	// Group is the sort group of a card without a house, for example
	// "anomaly" or "skybeast". The default sort puts the cards without a
	// house in the order of HouselessGroups.
	Group string `json:"group,omitempty"`
	// VariantGroup links the members of one variant family.
	VariantGroup string `json:"variant_group,omitempty"`
	// Printings are the card's printings, oldest set first.
	Printings []Printing `json:"printings"`
}

// Printing is one appearance of a card in one set.
type Printing struct {
	// Set is the set slug.
	Set string `json:"set"`
	// Number is the collector number as printed, for example "001" or "S01".
	Number string `json:"number"`
	// Rarity is the printed rarity as Master Vault gives it.
	Rarity string `json:"rarity"`
	// Anomaly is true for a printing with the anomaly frame.
	Anomaly bool `json:"anomaly,omitzero"`
	// House is the house of this printing when it is not the card's house:
	// "redemption" for a card that Tokens of Change prints in Redemption,
	// or "elders" for a Mars card that Martian Civil War prints in Elders.
	// It is HouseNone for a printing in the house of the deck, such as
	// Clone Home in Martian Civil War.
	House string `json:"house,omitempty"`
	// Maverick is true for a printing that Master Vault has only as
	// mavericks, or whose Master Vault image has the grey frame of a maverick
	// render (overrides greyFrame). Such an image shows no house, so the printing
	// uses the image of the card's newest printing that is not a maverick,
	// when the card has one. Show another printing by default.
	Maverick bool `json:"maverick,omitzero"`
	// Image is the image path under the public bucket's images/cards/.
	Image string `json:"image,omitempty"`
	// MVIDs are the Master Vault card object IDs of the printing.
	MVIDs []string `json:"mv_ids"`
	// Localizations are the printing's texts by language. English is in the
	// card and is not repeated here. The dataset file does not have them:
	// each language has its own file (Localized).
	Localizations map[string]Localization `json:"localizations,omitempty"`
	// Text is the card text of this printing when it differs from the card
	// text, which is the text of the newest printing. Master Vault changes
	// the text of a reprint for errata and new wording.
	Text string `json:"text,omitempty"`
	// Wording is the card text of this printing when it differs from the
	// card text only in wording that does not change the rules: "Fight:"
	// for "After Fight:", or keyword reminder text. Text is then empty, so
	// the printing does not count as changed.
	Wording string `json:"wording,omitempty"`
	// Flavor is the English flavor text.
	Flavor string `json:"flavor,omitempty"`
	// Artist is the artist as printed on the card. It comes from
	// the "artists" section of overrides/<set>.json, not from Master Vault.
	Artist string `json:"artist,omitempty"`
	// Errors are the errors of the Master Vault data of this printing, for a
	// report to Ghost Galaxy: a blank art box, a grey maverick frame, or art
	// that differs from the other printings (overrides blankArt, greyFrame,
	// artDiffers). The search flag is:mverror finds them.
	Errors []string `json:"mv_errors,omitempty"`
	// Architect is the backer of Architects of the Crucible behind the
	// card, from the "architects" section of overrides/<set>.json. All the
	// printings of an architect card have it.
	Architect *Architect `json:"architect,omitempty"`
}

// Architect is the backer of Architects of the Crucible behind a printing.
type Architect struct {
	// Kind is ArchitectPublic, ArchitectAnonymous or ArchitectUnknown.
	Kind string `json:"kind"`
	// Name is the name that a public architect chose to show. The other
	// kinds have none: the data is public, so an anonymous name is never
	// in it.
	Name string `json:"name,omitempty"`
}

// The kinds of an architect.
const (
	// ArchitectPublic is a known architect who shows a name.
	ArchitectPublic = "public"
	// ArchitectAnonymous is a known architect who shows no name.
	ArchitectAnonymous = "anonymous"
	// ArchitectUnknown is an architect printing whose architect is not known.
	ArchitectUnknown = "unknown"
)

// The errors of the Master Vault data of a printing (Printing.Errors). An
// art difference adds the note of the override after ErrArtDiffers.
const (
	ErrBlankArt   = "blank art box"
	ErrGreyFrame  = "grey maverick frame"
	ErrArtDiffers = "art differs"
)

// Localization is the text of a printing in one language. Each field is
// set only when Master Vault has a real translation of it (see
// distill.Localize). An empty field means the English value.
type Localization struct {
	Title string `json:"title,omitempty"`
	// Traits are the printed traits in the language, such as "Mensch".
	Traits []string `json:"traits,omitempty"`
	Text   string   `json:"text,omitempty"`
	Flavor string   `json:"flavor,omitempty"`
	// Image is the image path under the public bucket's images/cards/:
	// <locale>/<set>/<number>.webp.
	Image string `json:"image,omitempty"`
}

// PrintedText returns the English text of the printing p of the card: its
// changed text, its own wording, or the card text.
func (c *Card) PrintedText(p *Printing) string {
	switch {
	case p.Text != "":
		return p.Text
	case p.Wording != "":
		return p.Wording
	}
	return c.Text
}

// Key returns the key of a printing in its card: the set and the number,
// and the house of a printing with an image for each house
// ("menagerie/001/dis").
func (p Printing) Key() string {
	k := p.Set + "/" + p.Number
	if p.House != "" {
		k += "/" + p.House
	}
	return k
}

// Localized is the published file of one language. It holds only the
// translations, so the English dataset keeps its size.
type Localized struct {
	// Version changes each time the content changes. It is a hash of the
	// translations.
	Version string `json:"version"`
	// Locale is the Master Vault language code, such as "de".
	Locale string `json:"locale"`
	// Dataset is the version of the English dataset that the card IDs and
	// the printing keys come from.
	Dataset   string    `json:"dataset"`
	Generated time.Time `json:"generated"`
	// Cards is the number of cards in the English dataset. Translated is
	// the number of cards with at least one translated printing.
	Cards      int `json:"cards"`
	Translated int `json:"translated"`
	// Printings are the translations by card ID and printing key
	// (Printing.Key).
	Printings map[string]map[string]Localization `json:"printings"`
}

// LocalesPath is the object path of the list of the published languages.
// Each entry names the current file of one language.
const LocalesPath = "data/locales.json"

// LocalizedPath returns the object path of a language file. The file never
// changes.
func LocalizedPath(locale, version string) string {
	return "data/cards/" + version + "." + locale + ".json"
}

// LocaleEntry is one language in the file at LocalesPath.
type LocaleEntry struct {
	Version string `json:"version"`
	// URL is the public URL of the language file.
	URL        string    `json:"url"`
	Generated  time.Time `json:"generated"`
	Cards      int       `json:"cards"`
	Translated int       `json:"translated"`
}

// Power is a number or X.
type Power struct {
	N int
	X bool
}

// String returns the power as printed.
func (p Power) String() string {
	if p.X {
		return "X"
	}
	return strconv.Itoa(p.N)
}

// MarshalText writes the power as a number or "X".
func (p Power) MarshalText() ([]byte, error) {
	return []byte(p.String()), nil
}

// UnmarshalText reads a number or "X".
func (p *Power) UnmarshalText(b []byte) error {
	s := string(bytes.TrimSpace(b))
	if strings.EqualFold(s, "x") {
		*p = Power{X: true}
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return err
	}
	*p = Power{N: n}
	return nil
}

// HouseNone is the printing house of a printing without a house: a card
// with a house that one set prints in the house of the deck.
const HouseNone = "none"

// HasFlag reports whether the card has the flag.
func (c *Card) HasFlag(flag string) bool {
	return slices.Contains(c.Flags, flag)
}

// Dataset is the published card data. The site reads it from the public
// bucket and reloads it when it changes, so a new card or set needs no
// deploy.
//
// Most fields come from Master Vault. Some fields are override data from
// the override files (ADR 0008), never from Master Vault:
//
//   - Printing.Artist and ArtistAliases.
//   - Card.Notes.
//   - The Related entries other than "Evil twin", "Mega creature", and
//     "Mentioned by", which distillation derives.
//   - The Card.Aliases from the set files.
//   - The fields that Card.Overrides names.
//   - Community: the cards of the unofficial Community variant.
//   - VaultAssault: the cards of the Vault Assault variant.
//   - CertainDarkness: the cards of the Certain Darkness event set.
type Dataset struct {
	// Version changes each time the content changes. It is a hash of the
	// sets, the cards, the labels, the packets, the Community cards, the
	// Vault Assault cards, and the Certain Darkness cards.
	Version string `json:"version"`
	// Generated is when distillation made the dataset.
	Generated time.Time `json:"generated"`
	// Sets are the sets that have cards, oldest first.
	Sets []sets.Set `json:"sets"`
	// Cards are the cards in the default sort order.
	Cards []Card `json:"cards"`
	// ArtistAliases maps another spelling of an artist to the artist name
	// that the printings use, for example "Matthew Mizak" to "Mateusz
	// Mizak". Search can match the other spelling.
	ArtistAliases map[string]string `json:"artistAliases,omitempty"`
	// Labels are the names for people of the data values, by kind and value:
	// "houses" (slug to house name), "groups" (houseless group to label),
	// "types", "abilities", "keywords", "enhance" (the enhance icons and
	// the key "house" of any house; the house keys use the "houses" names),
	// and "traits". The house and type names come from Master Vault.
	// overrides/_labels.json adds the other names. "traits" has only the
	// traits whose name is not the title case of the slug, for example "ai"
	// to "AI". Show a trait that has no label in title case.
	Labels map[string]map[string]string `json:"labels,omitempty"`
	// Packets are the known packets of the Menagerie set, by name. The
	// packet analysis writes them to overrides/_packets.json.
	Packets []Packet `json:"packets,omitempty"`
	// ConfirmedPackets are the packet names of the decks whose packets a
	// person confirmed, by deck ID. They win over the rules (PacketsOf).
	ConfirmedPackets map[string][]string `json:"confirmedPackets,omitempty"`
	// Community are the cards of Community, an unofficial variant, by
	// number. They are not Master Vault cards. People curate them in
	// overrides/_community.json.
	Community []CommunityCard `json:"community,omitempty"`
	// VaultAssault are the cards of Vault Assault, an official variant, by
	// number. They are not Master Vault cards. People curate them in
	// overrides/_vaultassault.json.
	VaultAssault []VaultAssaultCard `json:"vaultAssault,omitempty"`
	// CertainDarkness are the cards of Certain Darkness, an official event
	// set, by number. They are not Master Vault cards. People curate them in
	// overrides/_certaindarkness.json.
	CertainDarkness []CertainDarknessCard `json:"certainDarkness,omitempty"`
}

// ImageBase is the public URL that Printing.Image and Localization.Image are
// relative to.
const ImageBase = "https://storage.googleapis.com/mklv-keyforge-cards-public/images/cards/"

// LatestPath is the object path of the pointer to the current dataset
// version. Read it, then read the version file that it names.
const LatestPath = "data/latest.json"

// VersionPath returns the object path of a dataset version file. The file
// never changes. The publisher deletes a version file that is older than 90
// days, but never the current version.
func VersionPath(version string) string {
	return "data/cards/" + version + ".json"
}

// Latest is the pointer file at LatestPath.
type Latest struct {
	Version string `json:"version"`
	// URL is the public URL of the version file.
	URL       string    `json:"url"`
	Generated time.Time `json:"generated"`
	Cards     int       `json:"cards"`
	Sets      int       `json:"sets"`
}

// Mention is a card that another card names in its text or flavor text.
type Mention struct {
	// ID is the card that is named.
	ID string `json:"id"`
	// Title is the name as it is in the text.
	Title string `json:"title"`
}

// Related is one thread of related cards.
type Related struct {
	// Label names the thread for people, for example "Evil twin" or "The
	// Four Horsemen".
	Label string `json:"label"`
	// Cards are the IDs of the other cards in the thread, without this card.
	Cards []string `json:"cards"`
}

// HouselessGroups is the default sort order of the cards without a house,
// after the cards with a house. Reference cards are last.
var HouselessGroups = []string{
	"anomaly", "skybeast", "revenant", "mercenary", "houseless",
	"archonpower", "prophecy", "thetide", "reference",
}

// Note is a short fact about how a card appears in decks.
type Note struct {
	// Kind is the rule type of the source: copies, house, houseswap,
	// anomaly, or special.
	Kind string `json:"kind"`
	// Text is the note for people, for example "Always a Maverick".
	Text string `json:"text"`
}

// MarshalJSONTo writes the card. A creature (also a token creature, a
// gigantic creature, or an evil twin) always has armor in the output, also
// armor 0, so that a missing armor means a card without the armor stat.
// Distillation gives every creature power (0, a number, or X), and no
// power to a card of another type.
func (c Card) MarshalJSONTo(enc *jsontext.Encoder) error {
	type plain Card
	out := struct {
		plain
		Armor *int `json:"armor,omitempty"`
	}{plain: plain(c)}
	if c.Type == "creature" {
		out.Armor = &c.Armor
	}
	return json.MarshalEncode(enc, out)
}
