package main

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/scan"
)

// scanDeck is a deck of the scan list, as Master Vault gives it.
type scanDeck struct {
	ID    string      `json:"id"`
	Name  string      `json:"name"`
	Bonus []scanBonus `json:"bonus_icons"`
	Cards []scanCard  `json:"cards"`
}

// scanBonus is the bonus icons of one card copy, in the Master Vault order.
type scanBonus struct {
	CardID string   `json:"card_id"`
	Icons  []string `json:"bonus_icons"`
}

// scanCard is the part of a Master Vault card object that the scan uses.
type scanCard struct {
	ID         string `json:"id"`
	Title      string `json:"card_title"`
	House      string `json:"house"`
	Type       string `json:"card_type"`
	Expansion  int    `json:"expansion"`
	Number     string `json:"card_number"`
	Amber      int    `json:"amber"`
	Image      string `json:"front_image"`
	IsMaverick bool   `json:"is_maverick"`
	IsAnomaly  bool   `json:"is_anomaly"`
}

var uuidRE = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

// deckIDs returns the deck IDs in a file, in the order of their first
// place, without repeats.
func deckIDs(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var ids []string
	for _, id := range uuidRE.FindAllString(string(b), -1) {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// loadScanDecks reads each deck from the cache directory, or fetches it
// from Master Vault with one paced client and keeps it in the cache.
func loadScanDecks(
	ctx context.Context, log *slog.Logger, root, cache string, ids []string,
) ([]scanDeck, error) {
	var client *mv.Client
	var decks []scanDeck
	for _, id := range ids {
		path := filepath.Join(cache, "decks", id+".json")
		b, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			if client == nil {
				client = pacedClient(log, root)
			}
			log.Info("fetch deck", "id", id)
			if b, err = fetchScanDeck(ctx, client, id); err == nil {
				err = writeFile(path, b)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("deck %s: %w", id, err)
		}
		var d scanDeck
		if err := json.Unmarshal(b, &d); err != nil {
			return nil, fmt.Errorf("deck %s: %w", id, err)
		}
		decks = append(decks, d)
	}
	return decks, nil
}

// fetchScanDeck fetches a deck and returns it with its cards as one JSON
// object.
func fetchScanDeck(ctx context.Context, client *mv.Client, id string) ([]byte, error) {
	page, err := client.Deck(ctx, id, "")
	if err != nil {
		return nil, err
	}
	if len(page.Decks) != 1 {
		return nil, fmt.Errorf("got %d decks", len(page.Decks))
	}
	var d scanDeck
	if err := json.Unmarshal(page.Decks[0].Raw, &d); err != nil {
		return nil, err
	}
	for _, o := range page.Linked["cards"] {
		var c scanCard
		if err := json.Unmarshal(o.Raw, &c); err != nil {
			return nil, err
		}
		d.Cards = append(d.Cards, c)
	}
	return json.Marshal(d, jsontext.WithIndent("  "))
}

func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// scanRow is one row of the scan list table.
type scanRow struct {
	Num    int
	Bed    string
	DeckID string
	Card   string
	Icons  string
	Covers string
}

var rowRE = regexp.MustCompile(
	`^\| (\d+) \| ([^|]+) \| ([^|]+) \| ([^|]+) \| [^|]+ \| [^|]+ \| ([^|]+) \| ([^|]+) \|$`,
)

// scanRows reads the scan list table of the research file. A "same deck"
// cell takes the deck of the row above.
func scanRows(path string) ([]scanRow, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rows []scanRow
	deck := ""
	for line := range strings.SplitSeq(string(b), "\n") {
		m := rowRE.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		if id := uuidRE.FindString(m[3]); id != "" {
			deck = id
		}
		var n int
		if _, err := fmt.Sscan(m[1], &n); err != nil {
			continue
		}
		rows = append(rows, scanRow{
			Num: n, Bed: strings.TrimSpace(m[2]), DeckID: deck,
			Card: strings.TrimSpace(m[4]), Icons: strings.TrimSpace(m[5]),
			Covers: strings.TrimSpace(m[6]),
		})
	}
	return rows, nil
}

// foldTitle folds a card title for a loose match: lower case, without a
// note in brackets, and with only letters and digits.
func foldTitle(s string) string {
	if i := strings.Index(s, " ("); i > 0 {
		s = s[:i]
	}
	s = strings.ToLower(s)
	var sb strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			sb.WriteRune(r)
		case r == 'æ':
			sb.WriteString("ae")
		case r == 'ĕ':
			sb.WriteByte('e')
		case r == 'ŏ':
			sb.WriteByte('o')
		}
	}
	return sb.String()
}

// refImage reads the Master Vault image of a card from the cache, or
// fetches it.
func refImage(
	ctx context.Context,
	client *http.Client,
	cache string,
	c scanCard,
) (image.Image, error) {
	path := filepath.Join(cache, "ref", c.ID+filepath.Ext(c.Image))
	if b, err := os.ReadFile(path); err == nil {
		img, _, err := image.Decode(bytes.NewReader(b))
		return img, err
	}
	img, err := fetchImage(ctx, client, c.Image)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.Title, err)
	}
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	if err := encodePNG(f, img); err != nil {
		_ = f.Close()
		return nil, err
	}
	return img, f.Close()
}

// candidate is a card of a scan deck with its reference.
type candidate struct {
	Card  scanCard
	Decks []string
	C     *scan.Candidate
	Img   image.Image
	// Badge is the house badge, and Plate the color of the first printed
	// Æmber plate, of a 300 x 420 image.
	Badge *scan.RGB
	Plate string
}

// scanCandidates makes one candidate for each card image of the decks.
func scanCandidates(ctx context.Context, cache string, decks []scanDeck) ([]*candidate, error) {
	if err := os.MkdirAll(filepath.Join(cache, "ref"), 0o750); err != nil {
		return nil, err
	}
	client := &http.Client{}
	byID := map[string]*candidate{}
	var out []*candidate
	for _, d := range decks {
		for _, c := range d.Cards {
			if c.Image == "" {
				continue
			}
			if have, ok := byID[c.ID]; ok {
				have.Decks = append(have.Decks, d.ID)
				continue
			}
			img, err := refImage(ctx, client, cache, c)
			if err != nil {
				return nil, err
			}
			cand := &candidate{Card: c, Decks: []string{d.ID}, Img: img,
				C: scan.NewCandidate(c.ID, foldTitle(c.Title), scan.NewRef(img))}
			if b := img.Bounds(); b.Dx() == scan.RefW && b.Dy() == scan.RefH {
				rgb := scan.FromImage(img)
				cand.Badge = scan.Badge(rgb)
				if c.Amber > 0 {
					cand.Plate = scan.PlateColor(rgb, 0)
				}
			}
			byID[c.ID] = cand
			out = append(out, cand)
		}
	}
	return out, nil
}
