package main

import (
	"bufio"
	"cmp"
	"context"
	"encoding/csv"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/overlay"
	"github.com/dmikalova/keyforge-data/packets"
)

// menagerieQuery is the deck query of the Menagerie decks.
const menagerieQuery = "set:men"

// packetsCmd finds the packets of the Menagerie decks (package packets).
// The rule files of the -seeds directory decide the packets. The
// statistical analysis only writes suggestions. The command tests the
// packets of the rules against confirmed.tsv. It reads the decks from the
// -decks file. If the file does not exist, it reads them from the -index
// snapshot and writes the file first.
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
	overrides := fs.String("overrides", "overrides", "override directory for _packets.json")
	ask := fs.String(
		"ask",
		"",
		"Decks of KeyForge CSV export: list its decks with an unknown packet",
	)
	if err := fs.Parse(args); err != nil {
		return err
	}
	decks, rules, err := loadMenagerie(ctx, log, *index, *decksFile)
	if err != nil {
		return err
	}
	log.Info("decks", "n", len(decks))
	threads, err := overlay.Load(*overrides, overlay.ThreadsFile)
	if err != nil {
		return err
	}
	packets.AddRules(threads.Rules, rules)
	seeds, err := packets.ReadConfirmed(*seedDir)
	if err != nil {
		return err
	}
	pr, err := packets.ReadRules(*seedDir)
	if err != nil {
		return err
	}
	checkTitles(log, decks, pr)
	det := packets.Detect(decks, pr)
	eval := det.Evaluate(seeds)
	opts := packets.DefaultOptions()
	opts.Exclude, opts.Titular = pr.Ignored(), pr.Titular()
	res := packets.Analyze(decks, rules, seeds, opts)
	if err := os.MkdirAll(*out, 0o750); err != nil {
		return err
	}
	if err := writeReview(*out, det); err != nil {
		return err
	}
	for name, fn := range map[string]func(io.Writer) error{
		"deck-packets.tsv": det.WriteDeckTSV,
		"packets.tsv":      func(w io.Writer) error { return det.WritePacketsTSV(w, eval) },
		"test.txt":         eval.Write,
		"test.md":          func(w io.Writer) error { return det.WriteTestMarkdown(w, eval, seeds) },
		"suggestions.txt":  func(w io.Writer) error { return det.WriteSuggestions(w, res, seeds) },
		"report.txt":       res.WriteReport,
		"analysis.json":    res.WriteJSON,
	} {
		if err := writeWith(filepath.Join(*out, name), fn); err != nil {
			return err
		}
	}
	pub := det.Published()
	checkPublished(log, det, pub)
	if err := overlay.Save(
		*overrides,
		overlay.PacketsFile,
		overlay.File{Packets: pub},
	); err != nil {
		return err
	}
	if err := writePacketsDoc(packets.DocFile, pr, pub); err != nil {
		return err
	}
	if *ask != "" {
		if err := writeWith(filepath.Join(*out, "ask.tsv"), func(w io.Writer) error {
			return writeAsk(w, det, res, seeds, *ask)
		}); err != nil {
			return err
		}
	}
	t := eval.Total
	_, err = fmt.Fprintf(stdout,
		"%d decks, %d packets; confirmed decks: precision %.3f recall %.3f "+
			"(found %d, missed %d, extra %d)\n",
		len(decks), len(pr.Packets), t.Precision(), t.Recall(), t.TP, t.FN, t.FP)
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

// loadMenagerie reads the deck cache file and its rules file, or builds them
// from the index. The rules map a card title to the titles of the cards that
// a deck rule ("Always with", "Always together") puts in the same deck.
func loadMenagerie(
	ctx context.Context,
	log *slog.Logger,
	index, cache string,
) ([]packets.Deck, map[string][]string, error) {
	rulesFile := strings.TrimSuffix(cache, ".jsonl") + ".rules.json"
	decks, rules, err := readMenagerie(cache, rulesFile)
	if !errors.Is(err, os.ErrNotExist) {
		return decks, rules, err
	}
	f, err := os.Open(index)
	if err != nil {
		return nil, nil, err
	}
	x, err := deckindex.Load(f)
	_ = f.Close()
	if err != nil {
		return nil, nil, err
	}
	r, err := x.Search(ctx, menagerieQuery, 0, 0)
	if err != nil {
		return nil, nil, err
	}
	r, err = x.Search(ctx, menagerieQuery, 0, r.Total)
	if err != nil {
		return nil, nil, err
	}
	log.Info("menagerie decks", "n", r.Total)
	decks = make([]packets.Deck, 0, len(r.Decks))
	titles := map[string]string{}
	related := map[string][]string{}
	for _, s := range r.Decks {
		v, ok := x.Deck(s.ID)
		if !ok {
			continue
		}
		decks = append(decks, deckOf(v))
		addRules(v, titles, related)
	}
	rules = map[string][]string{}
	for t, ids := range related {
		for _, id := range ids {
			if o, ok := titles[id]; ok && !slices.Contains(rules[t], o) {
				rules[t] = append(rules[t], o)
			}
		}
	}
	slices.SortFunc(decks, func(a, b packets.Deck) int { return cmp.Compare(a.ID, b.ID) })
	if err := writeWith(
		cache,
		func(w io.Writer) error { return packets.WriteDecks(w, decks) },
	); err != nil {
		return nil, nil, err
	}
	b, err := json.Marshal(rules, json.Deterministic(true))
	if err != nil {
		return nil, nil, err
	}
	return decks, rules, os.WriteFile(rulesFile, b, 0o600)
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
// have a packet that is not known yet: fewer than two known packets, and
// cards that no packet explains. It skips the seed decks, which have labels.
// The best candidates come first.
func writeAsk(
	w io.Writer,
	det *packets.Detection,
	res *packets.Result,
	seeds []packets.Seed,
	csvFile string,
) error {
	labelled := map[string]bool{}
	for _, s := range seeds {
		labelled[s.Deck] = true
	}
	f, err := os.Open(csvFile)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	br := bufio.NewReader(f)
	if b, _ := br.Peek(3); string(b) == "\ufeff" {
		_, _ = br.Discard(3)
	}
	rows, err := csv.NewReader(br).ReadAll()
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return errors.New("empty CSV")
	}
	name, link := -1, -1
	for i, h := range rows[0] {
		switch strings.TrimSpace(h) {
		case "Name":
			name = i
		case "DoK Link":
			link = i
		}
	}
	if name < 0 || link < 0 {
		return errors.New("the CSV needs the columns Name and DoK Link")
	}
	type row struct {
		name string
		info packets.DeckInfo
	}
	var out []row
	for _, r := range rows[1:] {
		id := path.Base(r[link])
		info, ok := res.Deck(id)
		if ok {
			info.Known, ok = det.Lookup(id)
		}
		if !ok || len(info.Known) >= 2 || labelled[id] {
			continue
		}
		out = append(out, row{r[name], info})
	}
	// A deck with a token creature comes first: its owner can read the packet
	// descriptions on the reference card.
	rank := func(r row) int {
		n := len(r.info.Known)*100 - len(r.info.Leftover)
		if r.info.Token == "" {
			n += 1000
		}
		return n
	}
	slices.SortStableFunc(out, func(a, b row) int { return cmp.Compare(rank(a), rank(b)) })
	if _, err := fmt.Fprintln(w, "name\tlink\ttoken\tknown\tunknown\tleftover"); err != nil {
		return err
	}
	for _, r := range out {
		if _, err := fmt.Fprintf(
			w,
			"%s\t%s\t%s\t%s\t%s\t%s\n",
			r.name,
			packets.DeckURL(r.info.ID),
			r.info.Token,
			strings.Join(r.info.Known, ", "),
			strings.Join(r.info.Unknown, ", "),
			strings.Join(r.info.Leftover, ", "),
		); err != nil {
			return err
		}
	}
	return nil
}

// readMenagerie reads the deck cache file and its rules file.
func readMenagerie(cache, rulesFile string) ([]packets.Deck, map[string][]string, error) {
	f, err := os.Open(cache)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = f.Close() }()
	decks, err := packets.ReadDecks(f)
	if err != nil {
		return nil, nil, err
	}
	b, err := os.ReadFile(rulesFile)
	if err != nil {
		return nil, nil, err
	}
	var rules map[string][]string
	return decks, rules, json.Unmarshal(b, &rules)
}

// addRules records the card titles by ID and the card IDs of the deck rules
// ("Always with", "Always together") of the cards of a deck.
func addRules(v *deckindex.View, titles map[string]string, related map[string][]string) {
	for _, c := range v.Cards {
		if c.Card == nil {
			continue
		}
		titles[c.Card.ID] = c.Card.Title
		for _, rel := range c.Card.Related {
			if strings.HasPrefix(rel.Label, "Always") {
				related[c.Card.Title] = append(related[c.Card.Title], rel.Cards...)
			}
		}
	}
}

// checkPublished checks that the published models give the packets of the
// rules in every deck (card.DeckPackets), and warns for each packet that
// they do not.
func checkPublished(log *slog.Logger, det *packets.Detection, pub []card.Packet) {
	diff := map[string]int{}
	for d, dk := range det.Decks {
		var got []string
		for _, i := range card.DeckPackets(pub, dk.PacketDeck()) {
			got = append(got, pub[i].Name)
		}
		want := det.Names(d)
		for _, n := range got {
			if !slices.Contains(want, n) {
				diff[n]++
			}
		}
		for _, n := range want {
			if !slices.Contains(got, n) {
				diff[n]++
			}
		}
	}
	for _, n := range slices.Sorted(maps.Keys(diff)) {
		log.Warn("published model differs from the rules", "packet", n, "decks", diff[n])
	}
}

// writeReview writes review-<n>-packets.tsv and review-<n>-packets.md for
// each number n of packets other than 2 (packets.Detection.WriteReviewTSV
// and WriteReviewMarkdown). It removes the review files of an earlier run
// first, so that no old file stays.
func writeReview(dir string, res *packets.Detection) error {
	old, err := filepath.Glob(filepath.Join(dir, "review-*-packets.*"))
	if err != nil {
		return err
	}
	for _, f := range old {
		if err := os.Remove(f); err != nil {
			return err
		}
	}
	for _, n := range res.ReviewCounts() {
		path := filepath.Join(dir, fmt.Sprintf("review-%d-packets.tsv", n))
		if err := writeWith(path, func(w io.Writer) error {
			return res.WriteReviewTSV(w, n)
		}); err != nil {
			return err
		}
		path = filepath.Join(dir, fmt.Sprintf("review-%d-packets.md", n))
		if err := writeWith(path, func(w io.Writer) error {
			return res.WriteReviewMarkdown(w, n)
		}); err != nil {
			return err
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
	overrides := fs.String("overrides", "overrides", "override directory for _packets.json")
	out := fs.String("out", packets.DocFile, "Markdown file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	pr, err := packets.ReadRules(*seedDir)
	if err != nil {
		return err
	}
	pub, err := overlay.Load(*overrides, overlay.PacketsFile)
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
