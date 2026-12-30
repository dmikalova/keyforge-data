package main

import (
	"bufio"
	"cmp"
	"context"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/overrides"
	"github.com/dmikalova/keyforge-data/packets"
)

// spreadFolds is the number of test folds of -spread.
const spreadFolds = 5

// menagerieQuery is the deck query of the Menagerie decks.
const menagerieQuery = "set:men"

// packetsCmd finds the packets of the Menagerie decks (package packets).
// The rule files of the -seeds directory decide the packets. The command
// tests the packets of the rules against confirmed.tsv, writes the review
// and suggestion files to -out, the published models to _packets.json in
// -overrides, and the rules page (packets.DocFile). It reads the decks from
// the -decks file. If the file does not exist, it reads them from the
// -index snapshot and writes the file first.
func packetsCmd(ctx context.Context, log *slog.Logger, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("packets", flag.ContinueOnError)
	index := fs.String("index", "tmp/packets/index.kfdi.zst", "deck index snapshot file")
	decksFile := fs.String("decks", "tmp/packets/decks.jsonl", "Menagerie deck cache file")
	seedDir := fs.String(
		"seeds",
		"sources/packets",
		"directory with the rule files and confirmed.tsv",
	)
	out := fs.String("out", "tmp/packets", "output directory")
	review := fs.String(
		"review",
		"tmp/packets",
		"directory for the review pages of the decks with other than 2 packets",
	)
	overrideDir := fs.String("overrides", "overrides", "override directory for _packets.json")
	ask := fs.String(
		"ask",
		"",
		"Decks of KeyForge CSV export: list its decks with an unknown packet",
	)
	enrich := fs.String(
		"enrich",
		"",
		"print the enrichment table of this packet (packets.Detection.Enrich) and write no files",
	)
	enrichHouse := fs.String(
		"enrich-house",
		"",
		"house of the -enrich table: empty for the house of the packet, or \"any\"",
	)
	enrichMin := fs.Int("enrich-min", 3, "least count of a card in the -enrich table")
	enrichCopies := fs.Int(
		"enrich-copies",
		1,
		"least copies of a card in a deck for the -enrich table",
	)
	enrichTop := fs.Int("enrich-top", 60, "most rows of the -enrich table (0: all)")
	spread := fs.Bool(
		"spread",
		false,
		"compare the packets of the rules with the spread from the seeds (packets.Detection.Spread) and write no files",
	)
	if err := fs.Parse(args); err != nil {
		return err
	}
	decks, err := loadMenagerie(ctx, log, *index, *decksFile)
	if err != nil {
		return err
	}
	log.Info("decks", "n", len(decks))
	seeds, err := packets.ReadConfirmed(*seedDir)
	if err != nil {
		return err
	}
	pr, err := packets.ReadRules(*seedDir)
	if err != nil {
		return err
	}
	checkTitles(log, decks, pr)
	seeds, unresolved := packets.ResolveGroups(seeds, decks, pr)
	for _, s := range unresolved {
		log.Warn(
			"a group confirmation fits no single member packet",
			"packet",
			s.Packet,
			"deck",
			s.Deck,
		)
	}
	det := packets.Detect(decks, pr)
	if *spread {
		return det.CompareSpread(seeds, packets.DefaultSpread, spreadFolds).Write(stdout, det)
	}
	if *enrich != "" {
		e, err := det.Enrich(*enrich, seeds, packets.EnrichOptions{
			House: *enrichHouse, Min: *enrichMin, Copies: *enrichCopies,
		})
		if err != nil {
			return err
		}
		return e.Write(stdout, *enrichTop)
	}
	eval := det.Evaluate(seeds)
	if err := os.MkdirAll(*out, 0o750); err != nil {
		return err
	}
	if err := writeReview(*out, *review, det); err != nil {
		return err
	}
	files := map[string]func(io.Writer) error{
		"deck-packets.tsv": det.WriteDeckTSV,
		"packets.tsv":      func(w io.Writer) error { return det.WritePacketsTSV(w, eval) },
		"rows.tsv":         func(w io.Writer) error { return det.WriteRowsTSV(w, seeds) },
		"test.txt":         eval.Write,
		"test.md":          func(w io.Writer) error { return det.WriteTestMarkdown(w, eval, seeds) },
		"suggestions.txt":  func(w io.Writer) error { return det.WriteSuggestions(w, seeds) },
	}
	if *ask != "" {
		files["ask.tsv"] = func(w io.Writer) error { return writeAsk(w, det, seeds, *ask) }
	}
	for name, fn := range files {
		if err := writeWith(filepath.Join(*out, name), fn); err != nil {
			return err
		}
	}
	pub := det.Published()
	if err := overrides.Save(
		*overrideDir,
		overrides.PacketsFile,
		overrides.File{Packets: pub, Confirmed: confirmedPackets(seeds)},
	); err != nil {
		return err
	}
	if err := writePacketsDoc(packets.DocFile, pr, pub); err != nil {
		return err
	}
	t := eval.Total
	_, err = fmt.Fprintf(stdout,
		"%d decks, %d packets; confirmed decks: precision %.3f recall %.3f "+
			"(found %d, missed %d, extra %d, unconfirmed %d)\n",
		len(decks), len(pr.Packets), t.Precision(), t.Recall(), t.TP, t.FN, t.FP, t.Unconfirmed)
	return err
}

// checkTitles warns about a card of a rule row that no Menagerie deck has:
// likely a typo.
func checkTitles(log *slog.Logger, decks []packets.Deck, pr *packets.Rules) {
	titles := map[string]bool{}
	for _, d := range decks {
		for _, c := range d.Cards {
			titles[c.Title] = true
		}
	}
	for _, p := range pr.Packets {
		for _, row := range p.Rows {
			if row.Role != packets.RoleTrait && !titles[row.Card] {
				log.Warn("rule card is in no deck", "packet", p.Name, "card", row.Card)
			}
		}
	}
}

func writeWith(path string, fn func(io.Writer) error) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := fn(f); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// loadMenagerie reads the deck cache file, or builds it from the index.
func loadMenagerie(
	ctx context.Context,
	log *slog.Logger,
	index, cache string,
) ([]packets.Deck, error) {
	f, err := os.Open(cache)
	if err == nil {
		defer func() { _ = f.Close() }()
		return packets.ReadDecks(f)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if f, err = os.Open(index); err != nil {
		return nil, err
	}
	x, err := deckindex.Load(f)
	_ = f.Close()
	if err != nil {
		return nil, err
	}
	r, err := x.Search(ctx, menagerieQuery, 0, 0)
	if err != nil {
		return nil, err
	}
	if r, err = x.Search(ctx, menagerieQuery, 0, r.Total); err != nil {
		return nil, err
	}
	log.Info("menagerie decks", "n", r.Total)
	decks := make([]packets.Deck, 0, len(r.Decks))
	for _, s := range r.Decks {
		if v, ok := x.Deck(s.ID); ok {
			decks = append(decks, deckOf(v))
		}
	}
	slices.SortFunc(decks, func(a, b packets.Deck) int { return cmp.Compare(a.ID, b.ID) })
	return decks, writeWith(cache, func(w io.Writer) error { return packets.WriteDecks(w, decks) })
}

func deckOf(v *deckindex.View) packets.Deck {
	d := packets.Deck{ID: v.ID, Name: v.Name, Houses: v.Houses}
	for _, c := range v.Cards {
		if c.Card == nil {
			continue
		}
		d.Cards = append(d.Cards, packets.Copy{
			Title:     c.Card.Title,
			House:     c.Print.DeckHouse,
			CardHouse: c.Card.House,
			Type:      c.Card.Type,
			Maverick:  c.Print.Maverick,
			Legacy:    c.Legacy,
			Anomaly:   c.Print.Anomaly,
			Token:     c.Print.NonDeck || c.Card.HasFlag("tokencreature"),
			Traits:    c.Card.Traits,
		})
	}
	return d
}

// writeAsk writes the decks of a Decks of KeyForge CSV export that likely
// have a packet that is not known yet: fewer than 2 packets. It skips the
// confirmed decks. A deck with a token creature comes first, because its
// owner can read the packet descriptions on the reference card; then the
// decks with the fewest packets and the most legacy cards that no packet
// names.
func writeAsk(w io.Writer, det *packets.Detection, seeds []packets.Seed, csvFile string) error {
	confirmed := map[string]bool{}
	for _, s := range seeds {
		confirmed[s.Deck] = true
	}
	rows, err := readCSV(csvFile)
	if err != nil {
		return err
	}
	name, link := slices.Index(rows[0], "Name"), slices.Index(rows[0], "DoK Link")
	if name < 0 || link < 0 {
		return errors.New("the CSV needs the columns Name and DoK Link")
	}
	type row struct {
		name, token string
		known, left []string
		id          string
	}
	var out []row
	for _, r := range rows[1:] {
		id := path.Base(r[link])
		d := det.Index(id)
		if d < 0 || confirmed[id] || len(det.Assigned[d]) >= 2 {
			continue
		}
		out = append(
			out,
			row{r[name], det.Decks[d].TokenCreature(), det.Names(d), det.Unexplained(d), id},
		)
	}
	rank := func(r row) int {
		n := len(r.known)*100 - len(r.left)
		if r.token == "" {
			n += 1000
		}
		return n
	}
	slices.SortStableFunc(out, func(a, b row) int { return cmp.Compare(rank(a), rank(b)) })
	var b strings.Builder
	b.WriteString("name\tlink\ttoken\tknown\tleftover\n")
	for _, r := range out {
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\n", r.name, packets.DeckURL(r.id), r.token,
			strings.Join(r.known, ", "), strings.Join(r.left, ", "))
	}
	_, err = io.WriteString(w, b.String())
	return err
}

// readCSV reads a CSV file with a header row, without a byte order mark.
func readCSV(file string) ([][]string, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	br := bufio.NewReader(f)
	if b, _ := br.Peek(3); string(b) == "\ufeff" {
		_, _ = br.Discard(3)
	}
	rows, err := csv.NewReader(br).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errors.New("empty CSV")
	}
	for i, h := range rows[0] {
		rows[0][i] = strings.TrimSpace(h)
	}
	return rows, nil
}

// writeReview writes review-<n>-packets.tsv to dir and review-<n>-packets.md
// to mdDir, for each number n of packets other than 2
// (packets.Detection.WriteReviewTSV and WriteReviewMarkdown). It removes the review files of an earlier run first, so that no old file
// stays.
func writeReview(dir, mdDir string, det *packets.Detection) error {
	if err := os.MkdirAll(mdDir, 0o750); err != nil {
		return err
	}
	old, err := filepath.Glob(filepath.Join(dir, "review-*-packets.*"))
	if err != nil {
		return err
	}
	oldMD, err := filepath.Glob(filepath.Join(mdDir, "review-*-packets.md"))
	if err != nil {
		return err
	}
	// The two directories can be the same, and then both lists have the pages.
	old = append(old, oldMD...)
	slices.Sort(old)
	for _, f := range slices.Compact(old) {
		if err := os.Remove(f); err != nil {
			return err
		}
	}
	for _, n := range det.ReviewCounts() {
		for ext, fn := range map[string]func(io.Writer, int) error{
			"tsv": det.WriteReviewTSV, "md": det.WriteReviewMarkdown,
		} {
			d := dir
			if ext == "md" {
				d = mdDir
			}
			p := filepath.Join(d, fmt.Sprintf("review-%d-packets.%s", n, ext))
			if err := writeWith(p, func(w io.Writer) error { return fn(w, n) }); err != nil {
				return err
			}
		}
	}
	return nil
}

// packetsDocCmd writes the packet rules of the -seeds directory as a
// Markdown page, with the deck counts of the published packets
// (_packets.json in -overrides). It needs no deck index.
func packetsDocCmd(args []string) error {
	fs := flag.NewFlagSet("packets-doc", flag.ContinueOnError)
	seedDir := fs.String("seeds", "sources/packets", "directory with the rule files")
	overrideDir := fs.String("overrides", "overrides", "override directory for _packets.json")
	out := fs.String("out", packets.DocFile, "Markdown file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	pr, err := packets.ReadRules(*seedDir)
	if err != nil {
		return err
	}
	pub, err := overrides.Load(*overrideDir, overrides.PacketsFile)
	if err != nil {
		return err
	}
	return writePacketsDoc(*out, pr, pub.Packets)
}

// writePacketsDoc writes the rules page with the deck counts of the
// published packets.
func writePacketsDoc(path string, pr *packets.Rules, pub []card.Packet) error {
	decks := map[string]int{}
	for _, p := range pub {
		decks[p.Name] = p.Decks
	}
	return writeWith(path, func(w io.Writer) error { return pr.WriteDoc(w, decks) })
}

// confirmedPackets returns the confirmed packet names of each deck, sorted:
// the override of the rules for those decks (card.PacketsOf).
func confirmedPackets(seeds []packets.Seed) map[string][]string {
	out := map[string][]string{}
	for _, s := range seeds {
		out[s.Deck] = append(out[s.Deck], s.Packet)
	}
	for _, names := range out {
		slices.Sort(names)
	}
	return out
}
