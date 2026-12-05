package packets

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/dmikalova/keyforge-data/overlay"
)

// Seed is one labelled deck of one packet.
type Seed struct {
	// Packet is the canonical packet name (Canonical).
	Packet string
	// Deck is the Master Vault deck ID.
	Deck string
	// Description is the text of the packet's reference card, or "".
	Description string
	// Guess is the free text of the cards that the source thinks are in the
	// packet.
	Guess string
	// Source is the seed file name.
	Source string
}

// aliases maps a folded packet name to its canonical name. The seed files
// spell some packets in more than one way.
var aliases = map[string]string{
	"dark aember vault":   "Dark Æmber Vault",
	"sark aember vault":   "Dark Æmber Vault",
	"pennys for aember":   "Pennys for Æmber",
	"thing from the deep": "Thing from the Deep",
	"mars abduction":      "Mars Abduction",
}

// corrections maps a deck ID of a seed file to the ID of the deck that the
// source meant. The friend's sheet has one deck link with a typo: the
// Treachery deck b0160d50-...-8553 is the Keyraken deck ...-8443 of the row
// before it (docs/research/menagerie-packets.md).
var corrections = map[string]string{
	"b0160d50-46ac-4b2c-aea0-207323be8553": "b0160d50-46ac-4b2c-aea0-207323be8443",
}

var uuidRE = regexp.MustCompile(
	`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`,
)

// Fold makes a name comparable: lower case, "æ" as "ae", no accents, and
// one space between words.
func Fold(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, "æ", "ae")
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		switch {
		case r >= 0x300 && r <= 0x36f:
			continue
		case r == '\'' || r == '’' || r == '"' || r == '“' || r == '”':
			continue
		case r == '.' || r == '…':
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// Canonical returns the canonical name of a packet name of a seed file.
func Canonical(name string) string {
	name = strings.TrimSpace(name)
	if c, ok := aliases[Fold(name)]; ok {
		return c
	}
	return name
}

// ReadSeeds reads one seed file: a TSV file with the columns packet,
// deck_id, description and cards_guess. A packet cell can name more than one
// packet, separated by commas.
func ReadSeeds(r io.Reader, source string) ([]Seed, error) {
	sc := bufio.NewScanner(r)
	var out []Seed
	line := 0
	for sc.Scan() {
		line++
		if line == 1 || strings.TrimSpace(sc.Text()) == "" {
			continue
		}
		cols := strings.Split(sc.Text(), "\t")
		if len(cols) < 2 {
			return nil, fmt.Errorf("%s:%d: want 4 columns, got %d", source, line, len(cols))
		}
		cols = append(cols, "", "", "")
		id := strings.ToLower(uuidRE.FindString(cols[1]))
		if id == "" {
			return nil, fmt.Errorf("%s:%d: no deck ID in %q", source, line, cols[1])
		}
		if c, ok := corrections[id]; ok {
			id = c
		}
		for name := range strings.SplitSeq(cols[0], ",") {
			if strings.TrimSpace(name) == "" {
				continue
			}
			out = append(out, Seed{
				Packet:      Canonical(name),
				Deck:        id,
				Description: strings.TrimSpace(cols[2]),
				Guess:       strings.TrimSpace(cols[3]),
				Source:      source,
			})
		}
	}
	return out, sc.Err()
}

// ReadSeedDir reads every *.tsv seed file of a directory, but not the
// curation file and the titular file.
func ReadSeedDir(dir string) ([]Seed, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.tsv"))
	if err != nil {
		return nil, err
	}
	var out []Seed
	for _, path := range files {
		if b := filepath.Base(path); b == CurationFile || b == TitularFile {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		s, err := ReadSeeds(f, filepath.Base(path))
		_ = f.Close()
		if err != nil {
			return nil, err
		}
		out = append(out, s...)
	}
	return out, nil
}

// CurationFile is the file of the thematic check in the seed directory:
// the columns packet, card, and note. Each row takes a card out of the
// packet, because the card text does not fit the packet theme.
const CurationFile = "curation.tsv"

// ReadCuration reads the curation file: the excluded cards by packet. A
// missing file has no rows.
func ReadCuration(dir string) (map[string][]string, error) {
	f, err := os.Open(filepath.Join(dir, CurationFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	out := map[string][]string{}
	sc := bufio.NewScanner(f)
	line := 0
	for sc.Scan() {
		line++
		cols := strings.Split(sc.Text(), "\t")
		if line == 1 || len(cols) < 2 {
			continue
		}
		p := Canonical(cols[0])
		out[p] = append(out[p], strings.TrimSpace(cols[1]))
	}
	return out, sc.Err()
}

// AddRules adds the deck rules of the override file _threads.json to rules,
// so that the analysis uses the rules of the file before the dataset has
// them. Only a rule with a label that starts with "Always" puts cards in the
// same deck:
//   - A rule with Cards maps each of the Cards to the With cards.
//   - A rule without Cards is a group: it maps each of the With cards to
//     the others.
func AddRules(rs []overlay.Rule, rules map[string][]string) {
	add := func(a, b string) {
		if a != b && !slices.Contains(rules[a], b) {
			rules[a] = append(rules[a], b)
		}
	}
	for _, r := range rs {
		if !strings.HasPrefix(r.Label, "Always") {
			continue
		}
		from := r.Cards
		if len(from) == 0 {
			from = r.With
		}
		for _, a := range from {
			for _, b := range r.With {
				add(a, b)
			}
		}
	}
}

// TitularFile is the file of the titular packets in the seed directory:
// the columns packet and note (card.Packet.Titular).
const TitularFile = "titular.tsv"

// ReadTitular reads the titular file: the names of the titular packets. A
// missing file has no rows.
func ReadTitular(dir string) (map[string]bool, error) {
	f, err := os.Open(filepath.Join(dir, TitularFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	out := map[string]bool{}
	sc := bufio.NewScanner(f)
	line := 0
	for sc.Scan() {
		line++
		cols := strings.Split(sc.Text(), "\t")
		if line == 1 || strings.TrimSpace(cols[0]) == "" {
			continue
		}
		out[Canonical(cols[0])] = true
	}
	return out, sc.Err()
}
