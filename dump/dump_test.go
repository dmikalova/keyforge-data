package dump

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"path/filepath"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/raw"
)

const (
	cardTroll = "9b079369-608a-430a-9b08-9f2d6b32435b"
	cardPit   = "9a319f7f-62ac-46d2-9f1b-c8846e02589f"
	deckID    = "00004467-992e-493b-b503-377dbd1a1273"
)

// The schema of the dump, as the other crawler makes it.
const schema = `
CREATE TABLE scrape_cursors (expansion INTEGER NOT NULL, houses VARCHAR NOT NULL,
  ordering VARCHAR NOT NULL, last_page INTEGER NOT NULL, total_pages INTEGER,
  done BOOLEAN NOT NULL, updated_at DATETIME NOT NULL);
CREATE TABLE cards (id INTEGER PRIMARY KEY, uuid TEXT NOT NULL UNIQUE,
  card_title VARCHAR NOT NULL, card_title_en VARCHAR NOT NULL, house VARCHAR NOT NULL,
  card_type VARCHAR NOT NULL, front_image TEXT, card_text TEXT, traits VARCHAR,
  amber INTEGER NOT NULL, power VARCHAR, armor VARCHAR, rarity VARCHAR NOT NULL,
  house_variant VARCHAR, flavor_text TEXT, card_number VARCHAR, expansion INTEGER,
  is_maverick BOOLEAN NOT NULL, is_anomaly BOOLEAN NOT NULL, is_enhanced BOOLEAN NOT NULL,
  is_non_deck BOOLEAN NOT NULL, sort_override INTEGER);
CREATE TABLE decks (id INTEGER PRIMARY KEY, uuid_blob BLOB NOT NULL UNIQUE,
  name TEXT NOT NULL, expansion INTEGER, power_level INTEGER NOT NULL DEFAULT 0,
  chains INTEGER NOT NULL DEFAULT 0, wins INTEGER NOT NULL DEFAULT 0,
  losses INTEGER NOT NULL DEFAULT 0, flavor_text TEXT, houses TEXT NOT NULL,
  cards_json TEXT NOT NULL, bonus_icons_json TEXT,
  uuid TEXT GENERATED ALWAYS AS (lower(substr(hex(uuid_blob), 1, 8) || '-' ||
    substr(hex(uuid_blob), 9, 4) || '-' || substr(hex(uuid_blob), 13, 4) || '-' ||
    substr(hex(uuid_blob), 17, 4) || '-' || substr(hex(uuid_blob), 21, 12))) VIRTUAL);
INSERT INTO scrape_cursors VALUES
  (479, 'Dis,Sanctum,Untamed', 'date', 3, 3, 1, '2026-11-04 04:00:08.709438'),
  (479, 'Dis,Sanctum,Untamed', '-date', 1, 3, 1, '2026-10-17 14:09:05.874320'),
  (341, 'Brobnar,Dis,Logos', 'date', 1, 1, 1, '2026-11-18 18:23:47.653443');
INSERT INTO cards VALUES
  (1, '` + cardTroll + `', 'Troll', 'Troll', 'Brobnar', 'Creature', 'https://x/t.png',
   'Reap: Heal Troll.', 'Giant', 0, '8', '0', 'Rare', NULL, NULL, '050', 435, 0, 0, 0, 0, NULL),
  (2, '` + cardPit + `', 'Pitlord', 'Pitlord', 'Dis', 'Creature', NULL,
   'Taunt.', 'Demon', 0, '9', '1', 'Rare', '4', 'Flavor.', '080', 435, 1, 0, 1, 0, 545445);
INSERT INTO decks (uuid_blob, name, expansion, wins, losses, houses, cards_json,
  bonus_icons_json) VALUES
  (unhex('00004467992e493bb503377dbd1a1273'), 'Homer', 479, 0, 3, 'Dis,Sanctum,Untamed',
   '[2,1,1]', '[{"card_id":2,"icons":"draw,draw"}]');
`

func fixture(t *testing.T) *Dump {
	t.Helper()
	path := filepath.Join(t.TempDir(), "dump.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schema); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	d, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

// TestDecks checks that a deck row becomes a record with a deck object in
// the Master Vault form, the slice time as the fetch time, and the dump
// source.
func TestDecks(t *testing.T) {
	d := fixture(t)
	var recs []raw.Record
	if err := d.Decks(context.Background(), func(r raw.Record) error {
		recs = append(recs, r)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 {
		t.Fatalf("%d records, want 1", len(recs))
	}
	r := recs[0]
	if r.Source != raw.SourceDump || r.Locale != "en" {
		t.Errorf("source %q locale %q", r.Source, r.Locale)
	}
	if want := time.Date(2026, 11, 4, 4, 0, 8, 709438000, time.UTC); !r.Fetched.Equal(want) {
		t.Errorf("fetched %s, want the newest time of the slice %s", r.Fetched, want)
	}
	var deck struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Expansion  int    `json:"expansion"`
		Losses     int    `json:"losses"`
		BonusIcons []struct {
			CardID string   `json:"card_id"`
			Icons  []string `json:"bonus_icons"`
		} `json:"bonus_icons"`
		Links struct {
			Houses []string `json:"houses"`
			Cards  []string `json:"cards"`
		} `json:"_links"`
	}
	if err := json.Unmarshal(r.Deck, &deck); err != nil {
		t.Fatal(err)
	}
	if deck.ID != deckID || deck.Name != "Homer" || deck.Expansion != 479 || deck.Losses != 3 {
		t.Errorf("deck = %+v", deck)
	}
	if got := deck.Links.Cards; len(got) != 3 || got[0] != cardPit || got[1] != cardTroll {
		t.Errorf("cards = %v", got)
	}
	if len(deck.Links.Houses) != 3 || deck.Links.Houses[1] != "Sanctum" {
		t.Errorf("houses = %v", deck.Links.Houses)
	}
	if b := deck.BonusIcons; len(b) != 1 || b[0].CardID != cardPit || len(b[0].Icons) != 2 {
		t.Errorf("bonus icons = %+v", b)
	}
}

// TestDecksWhere checks that DecksWhere gives only the decks that keep
// accepts.
func TestDecksWhere(t *testing.T) {
	d := fixture(t)
	for _, tc := range []struct {
		keep string
		want int
	}{{deckID, 1}, {"00000000-0000-4000-8000-000000000000", 0}} {
		n := 0
		keep := func(id string) bool { return id == tc.keep }
		if err := d.DecksWhere(context.Background(), keep, func(raw.Record) error {
			n++
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if n != tc.want {
			t.Errorf("keep %s: %d records, want %d", tc.keep, n, tc.want)
		}
	}
}

// TestCards checks that a card row becomes a card object in the Master
// Vault form, with house_variant as a number.
func TestCards(t *testing.T) {
	d := fixture(t)
	cards, err := d.Cards(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 2 {
		t.Fatalf("%d cards, want 2", len(cards))
	}
	want := `{"id":"` + cardPit + `","card_title":"Pitlord","card_title_en":"Pitlord",` +
		`"house":"Dis","card_type":"Creature","front_image":null,"card_text":"Taunt.",` +
		`"traits":"Demon","amber":0,"power":"9","armor":"1","rarity":"Rare",` +
		`"house_variant":4,"flavor_text":"Flavor.","card_number":"080","expansion":435,` +
		`"is_maverick":true,"is_anomaly":false,"is_enhanced":true,"is_non_deck":false,` +
		`"sort_override":545445}`
	if cards[1].ID != cardPit || string(cards[1].Raw) != want {
		t.Errorf("card =\n%s\nwant\n%s", cards[1].Raw, want)
	}
}
