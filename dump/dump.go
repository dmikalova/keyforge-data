// Package dump reads the deck database of another Master Vault crawler (a
// SQLite file) and makes raw records from it.
//
// The dump keeps most of a deck object: the name, the expansion, the
// houses, the card IDs, the bonus icons, and the counters. It does not keep
// set_era_cards (the legacy cards), the accolades, the print languages, or
// the fetch time of a deck. Its card table has every field of a Master
// Vault card object, with house_variant as a string.
//
// A record from a dump has the source raw.SourceDump. Its deck object has
// only the fields that the dump kept, in the Master Vault form, so the
// readers of raw records read it unchanged. Distillation infers the legacy
// cards and prefers a Master Vault response of the same deck.
package dump

import (
	"context"
	"database/sql"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // the database/sql driver "sqlite"

	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
)

// Dump is an open dump file.
type Dump struct {
	db *sql.DB
	// fetched is the newest time of each crawl slice, by expansion and
	// houses.
	fetched map[string]time.Time
	// latest is the newest time of the whole crawl.
	latest time.Time
	// cards are the Master Vault card IDs by the dump's card row ID.
	cards map[int64]string
}

// Open opens a dump file read-only and reads its card IDs and crawl times.
func Open(ctx context.Context, path string) (*Dump, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return nil, err
	}
	d := &Dump{db: db, fetched: map[string]time.Time{}, cards: map[int64]string{}}
	if err := d.readCursors(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := d.readCardIDs(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return d, nil
}

// Close closes the file.
func (d *Dump) Close() error { return d.db.Close() }

// Latest returns the time that the dump's crawl ended.
func (d *Dump) Latest() time.Time { return d.latest }

// cursorTime is the time format of the crawl cursors.
const cursorTime = "2006-01-02 15:04:05.999999"

func (d *Dump) readCursors(ctx context.Context) error {
	rows, err := d.db.QueryContext(ctx,
		`SELECT expansion, houses, max(updated_at) FROM scrape_cursors GROUP BY 1, 2`)
	if err != nil {
		return fmt.Errorf("dump: read the crawl cursors: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var exp int
		var houses, at string
		if err := rows.Scan(&exp, &houses, &at); err != nil {
			return err
		}
		t, err := time.Parse(cursorTime, at)
		if err != nil {
			return fmt.Errorf("dump: cursor time %q: %w", at, err)
		}
		t = t.UTC()
		d.fetched[sliceKey(exp, houses)] = t
		if t.After(d.latest) {
			d.latest = t
		}
	}
	return rows.Err()
}

func sliceKey(exp int, houses string) string { return strconv.Itoa(exp) + "/" + houses }

func (d *Dump) readCardIDs(ctx context.Context) error {
	rows, err := d.db.QueryContext(ctx, `SELECT id, uuid FROM cards`)
	if err != nil {
		return fmt.Errorf("dump: read the card IDs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		var uuid string
		if err := rows.Scan(&id, &uuid); err != nil {
			return err
		}
		d.cards[id] = uuid
	}
	return rows.Err()
}

// mvBonus is one entry of the bonus_icons of a Master Vault deck object.
type mvBonus struct {
	CardID string   `json:"card_id"`
	Icons  []string `json:"bonus_icons"`
}

// mvDeck is a deck object in the Master Vault form, with the fields that
// the dump kept, in the order of Master Vault.
type mvDeck struct {
	Name       string    `json:"name"`
	Expansion  int       `json:"expansion"`
	PowerLevel int       `json:"power_level"`
	Chains     int       `json:"chains"`
	Wins       int       `json:"wins"`
	Losses     int       `json:"losses"`
	ID         string    `json:"id"`
	BonusIcons []mvBonus `json:"bonus_icons"`
	FlavorText *string   `json:"flavor_text"`
	Links      struct {
		Houses []string `json:"houses"`
		Cards  []string `json:"cards"`
	} `json:"_links"`
}

// dumpBonus is one entry of the bonus_icons_json column.
type dumpBonus struct {
	CardID int64  `json:"card_id"`
	Icons  string `json:"icons"`
}

// Decks calls fn with the record of each deck, in the order of the dump.
func (d *Dump) Decks(ctx context.Context, fn func(raw.Record) error) error {
	return d.DecksWhere(ctx, nil, fn)
}

// DecksWhere calls fn with the record of each deck whose ID keep accepts,
// in the order of the dump. A nil keep accepts every deck.
func (d *Dump) DecksWhere(
	ctx context.Context,
	keep func(id string) bool,
	fn func(raw.Record) error,
) error {
	rows, err := d.db.QueryContext(ctx, `SELECT uuid, name, expansion, power_level,
		chains, wins, losses, flavor_text, houses, cards_json, bonus_icons_json FROM decks`)
	if err != nil {
		return fmt.Errorf("dump: read the decks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var deck mvDeck
		var exp sql.NullInt64
		var flavor, bonus sql.NullString
		var houses, cards string
		if err := rows.Scan(&deck.ID, &deck.Name, &exp, &deck.PowerLevel, &deck.Chains,
			&deck.Wins, &deck.Losses, &flavor, &houses, &cards, &bonus); err != nil {
			return err
		}
		if keep != nil && !keep(deck.ID) {
			continue
		}
		deck.Expansion = int(exp.Int64)
		if flavor.Valid {
			deck.FlavorText = &flavor.String
		}
		rec, err := d.record(&deck, houses, cards, bonus)
		if err != nil {
			return fmt.Errorf("dump: deck %s: %w", deck.ID, err)
		}
		if err := fn(rec); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (d *Dump) record(
	deck *mvDeck,
	houses, cards string,
	bonus sql.NullString,
) (raw.Record, error) {
	if houses != "" {
		deck.Links.Houses = strings.Split(houses, ",")
	}
	var ids []int64
	if err := json.Unmarshal([]byte(cards), &ids); err != nil {
		return raw.Record{}, fmt.Errorf("cards_json: %w", err)
	}
	deck.Links.Cards = make([]string, 0, len(ids))
	for _, id := range ids {
		uuid, ok := d.cards[id]
		if !ok {
			return raw.Record{}, fmt.Errorf("card row %d is not in the card table", id)
		}
		deck.Links.Cards = append(deck.Links.Cards, uuid)
	}
	deck.BonusIcons = []mvBonus{}
	if bonus.Valid && bonus.String != "" {
		var bs []dumpBonus
		if err := json.Unmarshal([]byte(bonus.String), &bs); err != nil {
			return raw.Record{}, fmt.Errorf("bonus_icons_json: %w", err)
		}
		for _, b := range bs {
			uuid, ok := d.cards[b.CardID]
			if !ok {
				return raw.Record{}, fmt.Errorf(
					"bonus card row %d is not in the card table",
					b.CardID,
				)
			}
			deck.BonusIcons = append(deck.BonusIcons, mvBonus{
				CardID: uuid, Icons: strings.Split(b.Icons, ","),
			})
		}
	}
	b, err := json.Marshal(deck)
	if err != nil {
		return raw.Record{}, err
	}
	fetched, ok := d.fetched[sliceKey(deck.Expansion, houses)]
	if !ok {
		fetched = d.latest
	}
	return raw.Record{
		Fetched: fetched,
		Locale:  "en",
		Source:  raw.SourceDump,
		Deck:    jsontext.Value(b),
	}, nil
}

// mvCard is a card object in the Master Vault form and field order.
type mvCard struct {
	ID           string  `json:"id"`
	CardTitle    string  `json:"card_title"`
	CardTitleEN  string  `json:"card_title_en"`
	House        string  `json:"house"`
	CardType     string  `json:"card_type"`
	FrontImage   *string `json:"front_image"`
	CardText     *string `json:"card_text"`
	Traits       *string `json:"traits"`
	Amber        int     `json:"amber"`
	Power        *string `json:"power"`
	Armor        *string `json:"armor"`
	Rarity       string  `json:"rarity"`
	HouseVariant *int    `json:"house_variant"`
	FlavorText   *string `json:"flavor_text"`
	CardNumber   *string `json:"card_number"`
	Expansion    *int    `json:"expansion"`
	IsMaverick   bool    `json:"is_maverick"`
	IsAnomaly    bool    `json:"is_anomaly"`
	IsEnhanced   bool    `json:"is_enhanced"`
	IsNonDeck    bool    `json:"is_non_deck"`
	SortOverride *int    `json:"sort_override"`
}

// Cards returns the card objects of the dump in the Master Vault form.
// house_variant becomes a number again, as Master Vault sends it.
func (d *Dump) Cards(ctx context.Context) ([]mv.Object, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT uuid, card_title, card_title_en, house,
		card_type, front_image, card_text, traits, amber, power, armor, rarity,
		house_variant, flavor_text, card_number, expansion, is_maverick, is_anomaly,
		is_enhanced, is_non_deck, sort_override FROM cards`)
	if err != nil {
		return nil, fmt.Errorf("dump: read the cards: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []mv.Object
	for rows.Next() {
		var c mvCard
		var front, text, traits, power, armor, variant, flavor, number sql.NullString
		var exp, sortOverride sql.NullInt64
		if err := rows.Scan(&c.ID, &c.CardTitle, &c.CardTitleEN, &c.House, &c.CardType,
			&front, &text, &traits, &c.Amber, &power, &armor, &c.Rarity, &variant, &flavor,
			&number, &exp, &c.IsMaverick, &c.IsAnomaly, &c.IsEnhanced, &c.IsNonDeck,
			&sortOverride); err != nil {
			return nil, err
		}
		c.FrontImage, c.CardText, c.Traits = str(front), str(text), str(traits)
		c.Power, c.Armor, c.FlavorText, c.CardNumber = str(
			power,
		), str(
			armor,
		), str(
			flavor,
		), str(
			number,
		)
		c.Expansion, c.SortOverride = num(exp), num(sortOverride)
		if variant.Valid {
			n, err := strconv.Atoi(variant.String)
			if err != nil {
				return nil, fmt.Errorf("dump: card %s: house_variant %q", c.ID, variant.String)
			}
			c.HouseVariant = &n
		}
		b, err := json.Marshal(c)
		if err != nil {
			return nil, err
		}
		out = append(out, mv.Object{ID: c.ID, Raw: jsontext.Value(b)})
	}
	return out, rows.Err()
}

func str(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	return &s.String
}

func num(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}
