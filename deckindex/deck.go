package deckindex

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/cardquery"
)

// Deck is one deck in the form that the build and the deck_delta rows
// share.
type Deck struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Expansion int      `json:"expansion"`
	Houses    []string `json:"houses"`
	Cards     []string `json:"cards"`
	Legacy    []string `json:"legacy,omitempty"`
	Bonus     []Bonus  `json:"bonus,omitempty"`
	Accolades []string `json:"accolades,omitempty"`
	// AccoladeNames are the IDs of the accolade objects of the deck, which
	// are their names, when the fetch showed them (raw.Record.Accolades).
	AccoladeNames []string `json:"accolade_names,omitempty"`
	// Prophecies are the IDs of the prophecy card objects in the Master
	// Vault order, when the fetch showed it (raw.Record.Prophecies). The
	// first two are the sides of one prophecy card, and the last two the
	// sides of the other.
	Prophecies []string  `json:"prophecies,omitempty"`
	Fetched    time.Time `json:"fetched"`
	// Rebuilt is true for a deck from a dump record (raw.SourceDump). The
	// dump did not keep the legacy cards or the accolades: the build
	// infers the legacy cards, and a Master Vault fetch of the deck replaces
	// it.
	Rebuilt bool `json:"rebuilt,omitempty"`
}

// Bonus is the bonus icons of one card copy.
type Bonus struct {
	CardID string   `json:"card_id"`
	Icons  []string `json:"bonus_icons"`
}

// mvDeck is the part of a Master Vault deck object that the index reads.
type mvDeck struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Expansion   int    `json:"expansion"`
	SetEraCards struct {
		Legacy []string `json:"Legacy"`
	} `json:"set_era_cards"`
	BonusIcons []Bonus `json:"bonus_icons"`
	Links      struct {
		Houses    []string `json:"houses"`
		Cards     []string `json:"cards"`
		Accolades []string `json:"accolades"`
	} `json:"_links"`
}

// ParseDeck reads a Master Vault deck object, as the raw store keeps it.
func ParseDeck(raw jsontext.Value, fetched time.Time) (Deck, error) {
	var d mvDeck
	if err := json.Unmarshal(raw, &d); err != nil {
		return Deck{}, fmt.Errorf("deckindex: decode deck: %w", err)
	}
	if d.ID == "" {
		return Deck{}, fmt.Errorf("deckindex: deck without an id")
	}
	var bonus []Bonus
	for _, b := range d.BonusIcons {
		if len(b.Icons) > 0 {
			bonus = append(bonus, b)
		}
	}
	return Deck{
		ID:        d.ID,
		Name:      d.Name,
		Expansion: d.Expansion,
		Houses:    d.Links.Houses,
		Cards:     d.Links.Cards,
		Legacy:    d.SetEraCards.Legacy,
		Bonus:     bonus,
		Accolades: d.Links.Accolades,
		Fetched:   fetched.UTC(),
	}, nil
}

// MVCard is the part of a Master Vault card object that the index reads.
type MVCard struct {
	ID         string `json:"id"`
	Title      string `json:"card_title"`
	House      string `json:"house"`
	Type       string `json:"card_type"`
	Text       string `json:"card_text"`
	Traits     string `json:"traits"`
	Amber      int    `json:"amber"`
	Power      *int   `json:"-"`
	Armor      *int   `json:"-"`
	Rarity     string `json:"rarity"`
	Number     string `json:"card_number"`
	Expansion  int    `json:"expansion"`
	FrontImage string `json:"front_image"`
	IsMaverick bool   `json:"is_maverick"`
	IsAnomaly  bool   `json:"is_anomaly"`
	IsEnhanced bool   `json:"is_enhanced"`
	IsNonDeck  bool   `json:"is_non_deck"`
}

// ParseMVCard reads a Master Vault card object. Master Vault gives the
// power and the armor as numbers or as strings.
func ParseMVCard(raw []byte) (MVCard, error) {
	var c struct {
		MVCard
		Power jsontext.Value `json:"power"`
		Armor jsontext.Value `json:"armor"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return MVCard{}, fmt.Errorf("deckindex: decode card: %w", err)
	}
	out := c.MVCard
	out.Power = looseInt(c.Power)
	out.Armor = looseInt(c.Armor)
	return out, nil
}

func looseInt(v jsontext.Value) *int {
	s := strings.Trim(strings.TrimSpace(string(v)), `"`)
	if s == "" || s == "null" {
		return nil
	}
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return nil
		}
		n = n*10 + int(r-'0')
	}
	return &n
}

// mvAccolade is the part of a Master Vault accolade object that the index
// reads.
type mvAccolade struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Image string `json:"image"`
}

// ParseAccolade reads a Master Vault accolade object.
func ParseAccolade(raw []byte) (Accolade, error) {
	var a mvAccolade
	if err := json.Unmarshal(raw, &a); err != nil {
		return Accolade{}, fmt.Errorf("deckindex: decode accolade: %w", err)
	}
	if a.Name == "" {
		a.Name = a.ID
	}
	return Accolade(a), nil
}

// houseSlug returns the house slug of a Master Vault house name.
func houseSlug(name string) string { return cardquery.HouseSlug(name) }

// UnknownAccolade is the name of an accolade whose name the index does not
// know. A refresh of the deck fetches the names.
const UnknownAccolade = "Accolade"
