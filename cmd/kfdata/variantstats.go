package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/variants"
)

// variantStats loads a snapshot file and prints the card variant counts
// of the decks (package variants).
func variantStats(_ context.Context, log *slog.Logger, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("variant-stats", flag.ContinueOnError)
	in := fs.String("in", "", "snapshot file")
	sample := fs.Int("sample", 3000, "deck count of the rarefied variant count")
	top := fs.Int("top", 25, "length of the ranked lists")
	out := fs.String("json", "", "also write the report as JSON to this file")
	anySet := fs.Bool(
		"any-set",
		false,
		"count a variant without its sets: the card, the printed house and the bonus icons",
	)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" {
		return errors.New("variant-stats needs -in")
	}
	start := time.Now()
	f, err := os.Open(*in)
	if err != nil {
		return err
	}
	x, err := deckindex.Load(f)
	_ = f.Close()
	if err != nil {
		return err
	}
	log.Info("loaded", "decks", x.Header().Decks, "took", time.Since(start).Round(time.Millisecond))
	start = time.Now()
	each := x.EachDeckVariants
	if *anySet {
		each = func(fn func(string, []variants.Key)) int {
			return x.EachDeckVariants(func(set string, keys []variants.Key) {
				for i := range keys {
					keys[i] = keys[i].AnySet()
				}
				fn(set, keys)
			})
		}
	}
	t := variants.New()
	skipped := each(t.Add)
	log.Info("tallied", "variants", t.Len(), "skipped", skipped,
		"took", time.Since(start).Round(time.Millisecond))
	var order []string
	codes := map[string]string{}
	for _, s := range x.Sets() {
		order = append(order, s.Slug)
		codes[s.Slug] = s.Code
	}
	rep := t.Report(variants.Options{Sample: *sample, Top: *top, SetOrder: order})
	withOne := map[string]int{}
	each(func(set string, keys []variants.Key) {
		if t.OneOfAKind(keys) > 0 {
			withOne[set]++
		}
	})
	for i := range rep.Sets {
		rep.Sets[i].DecksWithOneOfAKind = withOne[rep.Sets[i].Set]
		rep.All.DecksWithOneOfAKind += rep.Sets[i].DecksWithOneOfAKind
	}
	if *out != "" {
		b, err := json.Marshal(rep)
		if err != nil {
			return err
		}
		if err := os.WriteFile(*out, b, 0o600); err != nil {
			return err
		}
	}
	h := x.Header()
	_, _ = fmt.Fprintf(stdout, "Snapshot %s, built %s, %d decks.\n", h.Version,
		h.Built.Format(time.DateTime), h.Decks)
	_, _ = fmt.Fprintf(stdout, "Unique copies (the only copy of their variant): %d.\n\n",
		t.Unique())
	return printVariantReport(stdout, rep, codes, x.CardTitles())
}

func printVariantReport(w io.Writer, rep variants.Report, codes, titles map[string]string) error {
	title := func(id string) string {
		if t := titles[id]; t != "" {
			return t
		}
		return id
	}
	code := func(slug string) string {
		if c := codes[slug]; c != "" {
			return c
		}
		return slug
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
	_, _ = fmt.Fprintf(tw, "set\tdecks\tcards\tbase\tvariants\tmaverick\tlegacy\tbonus\t"+
		"one-deck\tvar/deck\tnew/deck\tdecks with 1-of-1 %%\tper %d decks\testimated\tseen %%\t\n", rep.Sample)
	row := func(r variants.SetReport, name string) {
		rare := "-"
		if r.Rarefied > 0 {
			rare = fmt.Sprintf("%.0f", r.Rarefied)
		}
		seen := 0.0
		if r.Estimated > 0 {
			seen = 100 * float64(r.Variants) / r.Estimated
		}
		withOne := 0.0
		if r.Decks > 0 {
			withOne = 100 * float64(r.DecksWithOneOfAKind) / float64(r.Decks)
		}
		_, _ = fmt.Fprintf(
			tw,
			"%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%.3f\t%.3f\t%.1f\t%s\t%.0f\t%.1f\t\n",
			name,
			r.Decks,
			r.Cards,
			r.Base,
			r.Variants,
			r.Maverick,
			r.Legacy,
			r.Bonus,
			r.Singletons,
			r.VariantsPerDeck,
			r.NewPerDeck,
			withOne,
			rare,
			r.Estimated,
			seen,
		)
	}
	for _, r := range rep.Sets {
		row(r, code(r.Set))
	}
	row(rep.All, "all")
	if err := tw.Flush(); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(
		w,
		"\nbase: variants without the bonus icons. one-deck: variants in exactly one deck.",
	)
	_, _ = fmt.Fprintln(
		w,
		"new/deck: one-deck variants per deck, about the new variants of the next deck.",
	)
	_, _ = fmt.Fprintln(w, "decks with 1-of-1: decks with a copy that no other deck has.")
	_, _ = fmt.Fprintf(
		w,
		"per %d decks: expected variants in that many random decks of the set.\n",
		rep.Sample,
	)
	_, _ = fmt.Fprintln(w, "estimated: Chao2 estimate of all variants of the set, opened or not.")

	_, _ = fmt.Fprintln(w, "\nCards with the most variants")
	tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "card\tvariants\tsets\thouses\ticon orders\tdecks")
	for _, c := range rep.Cards {
		_, _ = fmt.Fprintf(
			tw,
			"%s\t%d\t%d\t%d\t%d\t%d\n",
			title(c.Card),
			c.Variants,
			c.Sets,
			c.Houses,
			c.Icons,
			c.Decks,
		)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	variantList := func(heading string, vs []variants.VariantReport) error {
		_, _ = fmt.Fprintf(w, "\n%s\n", heading)
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "card\tset\thouse\ticons\tdecks\tcopies")
		for _, v := range vs {
			set := code(v.Key.Set)
			if v.Key.Legacy {
				set += " in " + code(v.Key.DeckSet)
			}
			house := v.Key.House
			if v.Key.Maverick {
				house += " (maverick)"
			}
			_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t%d\n", title(v.Key.Card), set, house,
				v.Key.Icons, v.Count.Decks, v.Count.Copies)
		}
		return tw.Flush()
	}
	if err := variantList("Most common variants", rep.Common); err != nil {
		return err
	}
	if err := variantList("Variants with the most bonus icons", rep.MostIcons); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(w, "\nCopies by number of bonus icons")
	tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
	_, _ = fmt.Fprintln(tw, "icons\tcopies\t")
	for n, c := range rep.IconCopies {
		_, _ = fmt.Fprintf(tw, "%d\t%d\t\n", n, c)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(w, "\nBonus icon orders with the most variants")
	tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "icons\tvariants\tcopies")
	for _, ir := range rep.IconOrders {
		_, _ = fmt.Fprintf(tw, "%s\t%d\t%d\n", strings.ReplaceAll(ir.Icons, ",", " "),
			ir.Variants, ir.Copies)
	}
	return tw.Flush()
}
