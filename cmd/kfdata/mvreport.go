package main

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/deckstore"
	"github.com/dmikalova/keyforge-data/distill"
	"github.com/dmikalova/keyforge-data/overrides"
	"github.com/dmikalova/keyforge-data/sets"
)

// The image errors that only the override files keep.
const (
	oddBlankArt    = "blank art box"
	oddGreyFrame   = "grey maverick frame"
	oddArtDiffers  = "art differs"
	oddBrokenImage = "image link does not work"
)

const deckURL = "https://www.keyforgegame.com/deck-details/"

// mvReport writes the report of Master Vault data errors for Ghost Galaxy:
// the errors that the deck index finds in all decks, and the image errors
// of the override files.
func mvReport(ctx context.Context, log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("mv-report", flag.ContinueOnError)
	index := fs.String(
		"index",
		"gs://mklv-keyforge-data/decks/index",
		"deck index: a bucket prefix or a file",
	)
	dataset := fs.String(
		"dataset",
		defaultDataset,
		"card dataset: a latest.json URL, or a local file",
	)
	dir := fs.String("overrides", "overrides", "overrides directory")
	out := fs.String("out", "docs/master-vault-errors.md", "report file")
	sample := fs.Int("sample", 3, "example decks of each error")
	problems := fs.String(
		"problems",
		"tmp/problems.json",
		"problems of mage dataset:distill, if the file is there",
	)
	if err := fs.Parse(args); err != nil {
		return err
	}
	x, err := openIndex(ctx, *index)
	if err != nil {
		return err
	}
	ds, err := loadDataset(ctx, *dataset)
	if err != nil {
		return err
	}
	files, err := overrides.LoadAll(*dir)
	if err != nil {
		return err
	}
	odd := x.Oddities(*sample)
	odd = append(odd, imageOddities(x, ds, files, *sample)...)
	text, err := distillOddities(x, ds, *problems, *sample)
	if err != nil {
		return err
	}
	odd = append(odd, text...)
	f, err := os.Create(*out)
	if err != nil {
		return err
	}
	writeMVReport(f, x.Header(), odd)
	log.Info("report", "out", *out, "errors", len(odd))
	return f.Close()
}

// openIndex loads a deck index from a bucket prefix or a file.
func openIndex(ctx context.Context, src string) (*deckindex.Index, error) {
	if strings.HasPrefix(src, "gs://") {
		s, err := deckstore.Open(ctx, src)
		if err != nil {
			return nil, err
		}
		x, _, err := s.Load(ctx)
		return x, err
	}
	f, err := os.Open(src)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return deckindex.Load(f)
}

// imageOddities returns the image errors of the override files (blankArt,
// greyFrame, artDiffers, brokenImage) with the decks of their card objects.
func imageOddities(
	x *deckindex.Index,
	ds *card.Dataset,
	files map[string]overrides.File,
	sample int,
) []deckindex.Oddity {
	var out []deckindex.Oddity
	for name, f := range files {
		if !overrides.IsSet(name) {
			continue
		}
		set := strings.TrimSuffix(name, ".json")
		for kind, numbers := range map[string][]string{
			oddBlankArt: f.BlankArt, oddGreyFrame: f.GreyFrame,
		} {
			for _, n := range numbers {
				out = append(out, printingOddity(x, ds, kind, set, n, sample))
			}
		}
		for n, note := range f.ArtDiffers {
			o := printingOddity(x, ds, oddArtDiffers, set, n, sample)
			o.Detail = note
			out = append(out, o)
		}
		for loc, urls := range f.BrokenImage {
			for n, u := range urls {
				o := printingOddity(x, ds, oddBrokenImage, set, n, sample)
				o.Detail = loc + ": [image](" + u + ")"
				// The error is in the image of one language, not in the decks:
				// the deck count of the printing would mislead.
				o.Decks, o.Sample = 0, nil
				out = append(out, o)
			}
		}
	}
	// The files are a map: sort the rows, so a report run again is the same.
	slices.SortFunc(out, func(a, b deckindex.Oddity) int {
		return cmp.Or(
			cmp.Compare(a.Kind, b.Kind),
			cmp.Compare(b.Decks, a.Decks),
			cmp.Compare(
				a.Set,
				b.Set,
			),
			cmp.Compare(a.Number, b.Number),
			cmp.Compare(a.Detail, b.Detail),
		)
	})
	return out
}

func printingOddity(
	x *deckindex.Index,
	ds *card.Dataset,
	kind, set, number string,
	sample int,
) deckindex.Oddity {
	o := deckindex.Oddity{Kind: kind, Set: set, Number: number}
	for _, c := range ds.Cards {
		for _, p := range c.Printings {
			if p.Set != set || p.Number != number {
				continue
			}
			o.Title = c.Title
			for _, id := range p.MVIDs {
				n, ids := x.CardDecks(id, sample)
				o.Decks += n
				o.MVID = cmpOr(o.MVID, id)
				for _, d := range ids {
					if len(o.Sample) < sample {
						o.Sample = append(o.Sample, d)
					}
				}
			}
		}
	}
	return o
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// The sections of the report, in order, with what each error means.
var reportKinds = []struct{ kind, about string }{
	{
		deckindex.OddOutsideHouses,
		"A copy in a house that the deck does not have. Most are legacy cards of Tokens of " +
			"Change decks: the printed deck has them in Redemption, and Master Vault keeps " +
			"them in their old house. The index moves the known cards to the house with 11 " +
			"cards, for house:, deckhouse:, pod() and the deck pages.",
	},
	{
		deckindex.OddWrongHouse,
		"A legacy copy in a house of the deck with 13 cards, while another house has 11. " +
			"Master Vault keeps the copy in the house of its old printing, and that house is " +
			"one of the deck's houses. The index moves the known cards to the house with 11 " +
			"cards.",
	},
	{
		deckindex.OddMissingData,
		"A card object that the deck lists, but that the crawl has no data for: no title " +
			"and no house. This is a gap in the crawl, not in Master Vault: a fetch of the deck " +
			"again can get the card, so each index build puts the deck in the refresh queue. " +
			"The deck pages show an unknown card in the house with 11 " +
			"cards.",
	},
	{
		deckindex.OddHouselessMaverick,
		"A card without a house that Master Vault marks as a maverick. A card without a " +
			"house cannot be a maverick.",
	},
	{
		deckindex.OddMaverickOwnHouse,
		"A copy that Master Vault marks as a maverick in the house of its own printing.",
	},
	{
		oddBlankArt,
		"The Master Vault image has a transparent art box. The card gallery shows a " +
			"composite with the art of another printing.",
	},
	{
		distill.ProblemForeignText,
		"Master Vault's English data has flavor text in another language, which the printed " +
			"card does not have.",
	},
	{
		oddArtDiffers,
		"The Master Vault art differs from the art of the card's other printings: wrong art, " +
			"a new crop, or a lighter render.",
	},
	{
		oddGreyFrame,
		"The Master Vault image has the grey frame of a maverick render, although the card " +
			"has a house.",
	},
	{
		oddBrokenImage,
		"Master Vault lists an image of the card in a language, but the link does not " +
			"answer (403). The card gallery shows the English image in that language. The " +
			"error is in the image, not in the decks, so the report does not count decks.",
	},
}

func writeMVReport(w io.Writer, h deckindex.Header, odd []deckindex.Oddity) {
	p := func(format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }
	p("# Master Vault data errors\n\n")
	p("Index %s, %s decks, built %s. Generated by `kfdata mv-report`.\n\n",
		h.Version, commas(h.Decks), h.Built.Format(time.DateOnly))
	p("These are errors in the Master Vault data, for a report to Ghost Galaxy. ")
	p("Each row is one Master Vault card object, with the number of decks that show ")
	p("the error and some of them.\n\n")
	p("| Error | Card objects | Decks |\n| --- | --- | --- |\n")
	for _, k := range reportKinds {
		n, decks := 0, 0
		for _, o := range odd {
			if o.Kind == k.kind {
				n++
				decks += o.Decks
			}
		}
		p("| %s | %d | %s |\n", k.kind, n, commas(decks))
	}
	for _, k := range reportKinds {
		rows := slices.DeleteFunc(
			slices.Clone(odd),
			func(o deckindex.Oddity) bool { return o.Kind != k.kind },
		)
		p("\n## %s (%d)\n\n%s\n", k.kind, len(rows), k.about)
		if len(rows) == 0 {
			continue
		}
		p(
			"\n| Card | Set | # | House in Master Vault | Card object | Detail | Decks | Examples |\n",
		)
		p("| --- | --- | --- | --- | --- | --- | --- | --- |\n")
		for _, o := range rows {
			p(
				"| %s | %s | %s | %s | `%s` | %s | %s | %s |\n",
				cell(o.Title),
				cell(setName(o.Set)),
				cell(
					o.Number,
				),
				cell(o.House),
				o.MVID,
				cell(o.Detail),
				commas(o.Decks),
				cell(deckLinks(o)),
			)
		}
	}
}

func setName(slug string) string {
	if s, ok := sets.BySlug(slug); ok {
		return s.Code
	}
	return slug
}

func deckLinks(o deckindex.Oddity) string {
	links := make([]string, 0, len(o.Sample)+1)
	for _, id := range o.Sample {
		links = append(links, "[deck]("+deckURL+id+")")
	}
	if more := o.Decks - len(o.Sample); more > 0 {
		links = append(links, "+"+strconv.Itoa(more))
	}
	return strings.Join(links, " ")
}

func commas(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// distillOddities returns the problems of the distillation that are Master
// Vault errors: English data with text in another language. It reads the
// problems file of mage dataset:distill, and returns nothing without it.
func distillOddities(
	x *deckindex.Index,
	ds *card.Dataset,
	path string,
	sample int,
) ([]deckindex.Oddity, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var problems []distill.Problem
	if err := json.Unmarshal(b, &problems); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var out []deckindex.Oddity
	for _, p := range problems {
		if p.Kind != distill.ProblemForeignText {
			continue
		}
		o := printingOddity(x, ds, p.Kind, p.Set, p.Number, sample)
		o.Title = cmpOr(o.Title, p.Title)
		o.Detail = strings.ReplaceAll(p.Detail, "|", "/")
		out = append(out, o)
	}
	return out, nil
}

// cell is the text of a table cell: a dash for an empty value.
func cell(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
