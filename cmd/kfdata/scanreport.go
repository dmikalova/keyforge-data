package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-data/scan"
)

// scanReport writes the Markdown report of the checks. The text follows the
// style of docs/research: short sentences in Simplified Technical English.
func scanReport(m scanManifest, j *scanJob) string {
	var b strings.Builder
	p := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	p("# Card scan checks\n\n")
	p("`kfdata scan-cards` writes this file. Do not edit it by hand.\n")
	p("The manifest is `sources/scans/manifest.json`.\n\n")
	reportSummary(&b, m)
	reportCards(&b, m)
	reportColumns(&b, m)
	reportPlates(&b, m, j)
	reportBadges(&b, m)
	reportSizes(&b, m)
	return wrapText(b.String(), 100)
}

func reportSummary(b *strings.Builder, m scanManifest) {
	found, ident, special := 0, 0, 0
	for _, bed := range m.Beds {
		found += bed.Cards
	}
	for i := range m.Cards {
		c := &m.Cards[i]
		if c.Problem == "" {
			ident++
		}
		if c.SpecialBorder {
			special++
		}
	}
	fmt.Fprintf(b, "## Summary\n\n")
	fmt.Fprintf(b, "- Beds: %d. Cards found: %d. Cards identified and aligned: %d.\n",
		len(m.Beds), found, ident)
	fmt.Fprintf(b, "- Cards with a special border (fit score below %.2f): %d.\n",
		scan.BorderScore, special)
	fmt.Fprintf(
		b,
		"- A card with a special border is usable for the icon sprites if its column check passes. ",
	)
	fmt.Fprintf(
		b,
		"We expect the same pips and plates. No card with a special border is scanned yet.\n",
	)
	fmt.Fprintf(b, "- Do not use a card with a special border for the ribbon or frame sprites. ")
	fmt.Fprintf(b, "The frame around the column is different.\n\n")
}

func reportCards(b *strings.Builder, m scanManifest) {
	fmt.Fprintf(b, "## Cards\n\n")
	fmt.Fprintf(b, "\"Match\" is the thumbnail score, and \"2nd\" the best score of another card. ")
	fmt.Fprintf(b, "\"Fit\" is the alignment score. \"Offset\" is the offset of the print from ")
	fmt.Fprintf(b, "the cut of the card, in pixels at 600 dpi.\n\n")
	fmt.Fprintf(
		b,
		"| Bed | Slot | # | Card | Deck | Turn | Match | 2nd | Fit | Offset | Column |\n",
	)
	fmt.Fprintf(b, "| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for i := range m.Cards {
		c := &m.Cards[i]
		row := "–"
		if c.Row > 0 {
			row = strconv.Itoa(c.Row)
		}
		col := "–"
		if c.Column != nil {
			col = "pass"
			if !c.Column.OK {
				col = "check"
			}
		}
		fit := fmt.Sprintf("%.3f", c.Fit.Score)
		if c.SpecialBorder {
			fit += " special border"
		}
		name := c.Card
		if c.Problem != "" {
			name = c.Problem
		}
		fmt.Fprintf(b, "| %s | %d | %s | %s | %s | %d | %.3f | %.3f | %s | %.0f, %.0f | %s |\n",
			c.Bed, c.Slot, row, name, orDash(c.Deck), c.Rotation, c.Match, c.Second, fit,
			c.Fit.OX, c.Fit.OY, col)
	}
	b.WriteString("\n")
}

func reportColumns(b *strings.Builder, m scanManifest) {
	fmt.Fprintf(b, "## Bonus icon column\n\n")
	fmt.Fprintf(b, "The check compares each place of the column with the deck data. ")
	fmt.Fprintf(b, "\"Want\" is the deck data. \"Read\" is what the colors give. ")
	fmt.Fprintf(b, "\"none\" is a place that looks like the Master Vault image. ")
	fmt.Fprintf(
		b,
		"\"amber\" is any gold pip. \"other\" is a changed place without a known color.\n\n",
	)
	fmt.Fprintf(b, "| Card | Icons (Master Vault order) | Want | Read | Order |\n")
	fmt.Fprintf(b, "| --- | --- | --- | --- | --- |\n")
	for i := range m.Cards {
		c := &m.Cards[i]
		if c.Column == nil {
			continue
		}
		var want, read []string
		for _, s := range c.Column.Slots {
			if s.Want == scan.SlotNone && s.Kind == scan.SlotNone {
				continue
			}
			w, r := s.Want, s.Kind
			if !s.OK {
				r = "**" + r + "**"
			}
			want, read = append(want, w), append(read, r)
		}
		order := "same"
		if !c.Column.Order {
			order = "**other**"
		}
		icons := strings.Join(c.Icons, ", ")
		if icons == "" {
			icons = "none"
		}
		fmt.Fprintf(b, "| %s | %s | %s | %s | %s |\n", c.Card, icons,
			orDash(strings.Join(want, ", ")), orDash(strings.Join(read, ", ")), order)
	}
	b.WriteString("\n")
	reportLightning(b, m)
}

// reportLightning gives the range of the plate lightning feature for the
// printed Æmber places and the bonus icon places.
func reportLightning(b *strings.Builder, m scanManifest) {
	groups := map[string][]float64{}
	for i := range m.Cards {
		c := &m.Cards[i]
		if c.Column == nil {
			continue
		}
		pushed := false
		for _, ic := range c.Icons {
			pushed = pushed || scan.IsHouseIcon(ic)
		}
		for _, s := range c.Column.Slots {
			key := ""
			switch {
			case s.Want == scan.SlotPrinted && !pushed:
				key = "printed Æmber, not pushed down"
			case s.Want == scan.SlotPrinted:
				key = "printed Æmber, pushed down by a house icon"
			case strings.HasPrefix(s.Want, scan.SlotHouse+":"):
				key = "house bonus icon"
			case s.Want != scan.SlotNone:
				key = "other bonus icon"
			}
			if key != "" {
				groups[key] = append(groups[key], s.Lightning)
			}
		}
	}
	fmt.Fprintf(b, "The plate lightning is the share of pale blue streak pixels at the ")
	fmt.Fprintf(b, "left of each icon.\n\n")
	fmt.Fprintf(b, "| Place | Count | Lightning min | Lightning max |\n| --- | --- | --- | --- |\n")
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		v := groups[k]
		fmt.Fprintf(b, "| %s | %d | %.3f | %.3f |\n", k, len(v), slices.Min(v), slices.Max(v))
	}
	b.WriteString("\n")
}

// reportPlates lists the color of the first printed Æmber plate on the
// scans, and on the Master Vault images of the scan decks by house and
// card type.
func reportPlates(b *strings.Builder, m scanManifest, j *scanJob) {
	fmt.Fprintf(b, "## Printed Æmber plate color\n\n")
	fmt.Fprintf(b, "The color is the mean of the plate strip at the left of the first printed ")
	fmt.Fprintf(b, "Æmber, after the color match.\n\n")
	fmt.Fprintf(b, "| Card | House | Type | Plate on the scan |\n| --- | --- | --- | --- |\n")
	for i := range m.Cards {
		c := &m.Cards[i]
		if c.Column == nil || c.Amber == 0 {
			continue
		}
		k := 0
		for _, ic := range c.Icons {
			if scan.IsHouseIcon(ic) {
				k++
			}
		}
		fmt.Fprintf(b, "| %s | %s | %s | %s |\n", c.Card, c.House, c.Type, c.Column.Slots[k].Plate)
	}
	type key struct{ house, typ string }
	plates := map[key][]string{}
	for _, c := range j.cands {
		if c.Plate == "" || c.Card.IsMaverick || c.Card.IsAnomaly {
			continue
		}
		k := key{c.Card.House, c.Card.Type}
		plates[k] = append(plates[k], c.Plate)
	}
	keys := make([]key, 0, len(plates))
	for k := range plates {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b key) int {
		return strings.Compare(a.house+a.typ, b.house+b.typ)
	})
	fmt.Fprintf(b, "\nThe same strip on the Master Vault images of the cards of the scan decks, ")
	fmt.Fprintf(b, "without mavericks and anomalies:\n\n")
	fmt.Fprintf(b, "| House | Type | Cards | Plate colors (up to 6) |\n| --- | --- | --- | --- |\n")
	for _, k := range keys {
		v := plates[k]
		slices.Sort(v)
		fmt.Fprintf(b, "| %s | %s | %d | %s |\n", k.house, k.typ, len(v),
			strings.Join(v[:min(len(v), 6)], " "))
	}
	b.WriteString("\n")
}

func reportBadges(b *strings.Builder, m scanManifest) {
	fmt.Fprintf(b, "## House badge\n\n")
	fmt.Fprintf(b, "\"Own\" is the badge score against the Master Vault image of the card. ")
	fmt.Fprintf(b, "\"Best house\" is the house of the best badge of all reference cards.\n\n")
	fmt.Fprintf(b, "| Card | Master Vault house | Own | Best house | Best |\n")
	fmt.Fprintf(b, "| --- | --- | --- | --- | --- |\n")
	for i := range m.Cards {
		c := &m.Cards[i]
		if c.Column == nil {
			continue
		}
		best := c.BadgeHouse
		if !strings.EqualFold(best, c.House) {
			best = "**" + best + "**"
		}
		fmt.Fprintf(
			b,
			"| %s | %s | %.3f | %s | %.3f |\n",
			c.Card,
			c.House,
			c.Badge,
			best,
			c.BadgeBest,
		)
	}
	b.WriteString("\n")
}

func reportSizes(b *strings.Builder, m scanManifest) {
	fmt.Fprintf(b, "## Files\n\n")
	fmt.Fprintf(b, "| Bed | PNG | Lossless WebP | Object |\n| --- | --- | --- | --- |\n")
	for _, bed := range m.Beds {
		fmt.Fprintf(b, "| %s | %.1f MB | %.1f MB | `%s` |\n", bed.File,
			float64(bed.PNGBytes)/1e6, float64(bed.WebPBytes)/1e6, bed.Object)
	}
	var raw, clean int64
	for i := range m.Cards {
		c := &m.Cards[i]
		raw += c.RawBytes
		clean += c.CleanBytes
	}
	if n := len(m.Cards); n > 0 {
		fmt.Fprintf(
			b,
			"\nCard crops (1500 x 2100): %.1f MB raw and %.1f MB clean for each card on average.\n",
			float64(raw)/float64(n)/1e6,
			float64(clean)/float64(n)/1e6,
		)
	}
}

// rewriteReport writes the report again from a manifest.
func rewriteReport(manifest, report string, j *scanJob) error {
	b, err := os.ReadFile(manifest)
	if err != nil {
		return err
	}
	var m scanManifest
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	return writeFile(report, []byte(scanReport(m, j)))
}

// wrapText wraps the prose lines and the list items of Markdown at a width.
// It keeps the tables and the headings as they are.
func wrapText(s string, width int) string {
	var out strings.Builder
	for line := range strings.SplitSeq(s, "\n") {
		if len(line) <= width || strings.HasPrefix(line, "|") || strings.HasPrefix(line, "#") {
			out.WriteString(line + "\n")
			continue
		}
		indent := ""
		if strings.HasPrefix(line, "- ") {
			indent = "  "
		}
		cur := ""
		for w := range strings.FieldsSeq(line) {
			switch {
			case cur == "":
				cur = w
			case len(cur)+1+len(w) > width:
				out.WriteString(cur + "\n")
				cur = indent + w
			default:
				cur += " " + w
			}
		}
		out.WriteString(cur + "\n")
	}
	return strings.TrimSuffix(out.String(), "\n")
}

// orDash returns "–" for an empty table cell, as the Markdown lint wants.
func orDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}
