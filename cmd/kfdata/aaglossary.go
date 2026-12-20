package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

// aaGlossaryExtra are the Archon Arcana pages of rulebook glossary entries
// that are not in the glossary category.
var aaGlossaryExtra = []string{"Golden Rule", "Ready and Exhausted", "Timing Chart"}

// aaBatch is the most titles that one MediaWiki query reads.
const aaBatch = 50

// aaPage is one wiki page and its source.
type aaPage struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	// Section is the labeled section that the page shows with {{#lst}},
	// such as the forge section of the Rules page.
	Section *aaSection `json:"section,omitempty"`
}

// aaSection is a labeled section of another page: <section begin=x />.
type aaSection struct {
	Page string `json:"page"`
	Name string `json:"name"`
	Text string `json:"text"`
}

// lstCall is a labeled section transclusion: {{#lst:Page|section}}.
var lstCall = regexp.MustCompile(`\{\{#lst:([^|}]+)\|([^}]+)\}\}`)

// sectionText returns the text of a labeled section of a page source. A
// label may have quotes or not.
func sectionText(source, name string) (string, bool) {
	q := regexp.QuoteMeta(strings.TrimSpace(name))
	re := regexp.MustCompile(
		`(?s)<section\s+begin\s*=\s*"?` + q + `"?\s*/>(.*?)<section\s+end\s*=\s*"?` + q + `"?\s*/>`,
	)
	m := re.FindStringSubmatch(source)
	if m == nil {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}

// withSections fills the Section of each page that shows a section of
// another page.
func (w aaWiki) withSections(ctx context.Context, pages []aaPage) error {
	sources := map[string]string{}
	for i := range pages {
		m := lstCall.FindStringSubmatch(pages[i].Text)
		if m == nil {
			continue
		}
		page, name := strings.TrimSpace(m[1]), strings.TrimSpace(m[2])
		if _, ok := sources[page]; !ok {
			ps, err := w.pages(ctx, []string{page})
			if err != nil {
				return err
			}
			sources[page] = ps[0].Text
		}
		text, ok := sectionText(sources[page], name)
		if !ok {
			return fmt.Errorf(
				"aa-glossary: %s has no section %q for %s",
				page,
				name,
				pages[i].Title,
			)
		}
		pages[i].Section = &aaSection{Page: page, Name: name, Text: text}
	}
	return nil
}

// aaWiki reads pages from the MediaWiki API of Archon Arcana.
type aaWiki struct {
	client *http.Client
	api    string
}

// aaGlossary writes the Archon Arcana glossary pages and aaGlossaryExtra to
// a JSON file, for the rulings import of keyforge-learn.
func aaGlossary(ctx context.Context, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("aa-glossary", flag.ContinueOnError)
	out := fs.String("out", "sources/rulings/archon-arcana-glossary.json", "the output file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	w := aaWiki{client: &http.Client{Timeout: time.Minute}, api: aaAPI}
	pages, err := w.glossary(ctx)
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(pages, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, append(b, '\n'), 0o600); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "wrote %d pages to %s\n", len(pages), *out)
	return err
}

// glossary reads the pages of Category:Glossary and aaGlossaryExtra, in
// title order.
func (w aaWiki) glossary(ctx context.Context) ([]aaPage, error) {
	titles, err := w.members(ctx, "Category:Glossary")
	if err != nil {
		return nil, err
	}
	for _, t := range aaGlossaryExtra {
		if !slices.Contains(titles, t) {
			titles = append(titles, t)
		}
	}
	var out []aaPage
	for batch := range slices.Chunk(titles, aaBatch) {
		ps, err := w.pages(ctx, batch)
		if err != nil {
			return nil, err
		}
		out = append(out, ps...)
	}
	if len(out) != len(titles) {
		return nil, fmt.Errorf("aa-glossary: read %d of %d pages", len(out), len(titles))
	}
	if err := w.withSections(ctx, out); err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b aaPage) int { return cmp.Compare(a.Title, b.Title) })
	return out, nil
}

// members returns the titles of the pages in a category.
func (w aaWiki) members(ctx context.Context, category string) ([]string, error) {
	var titles []string
	cont := ""
	for {
		q := url.Values{
			"action": {"query"}, "list": {"categorymembers"}, "cmtitle": {category},
			"cmlimit": {"500"}, "cmnamespace": {"0"}, "format": {"json"}, "formatversion": {"2"},
		}
		if cont != "" {
			q.Set("cmcontinue", cont)
		}
		var r struct {
			Continue struct {
				CM string `json:"cmcontinue"`
			} `json:"continue"`
			Query struct {
				Members []struct {
					Title string `json:"title"`
				} `json:"categorymembers"`
			} `json:"query"`
		}
		if err := w.getJSON(ctx, q, &r); err != nil {
			return nil, fmt.Errorf("aa-glossary: list %s: %w", category, err)
		}
		for _, m := range r.Query.Members {
			titles = append(titles, m.Title)
		}
		if cont = r.Continue.CM; cont == "" {
			return titles, nil
		}
	}
}

// pages returns the source of each page in titles.
func (w aaWiki) pages(ctx context.Context, titles []string) ([]aaPage, error) {
	q := url.Values{
		"action": {"query"}, "prop": {"revisions"}, "rvprop": {"content"}, "rvslots": {"main"},
		"titles": {strings.Join(titles, "|")}, "format": {"json"}, "formatversion": {"2"},
	}
	var r struct {
		Query struct {
			Pages []struct {
				Title     string `json:"title"`
				Missing   bool   `json:"missing"`
				Revisions []struct {
					Slots struct {
						Main struct {
							Content string `json:"content"`
						} `json:"main"`
					} `json:"slots"`
				} `json:"revisions"`
			} `json:"pages"`
		} `json:"query"`
	}
	if err := w.getJSON(ctx, q, &r); err != nil {
		return nil, fmt.Errorf("aa-glossary: read pages: %w", err)
	}
	out := make([]aaPage, 0, len(r.Query.Pages))
	for _, p := range r.Query.Pages {
		if p.Missing || len(p.Revisions) == 0 {
			return nil, fmt.Errorf("aa-glossary: no page %q", p.Title)
		}
		out = append(out, aaPage{Title: p.Title, Text: p.Revisions[0].Slots.Main.Content})
	}
	return out, nil
}

func (w aaWiki) getJSON(ctx context.Context, q url.Values, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.api+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", aaUserAgent)
	resp, err := w.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}
	// A broken wiki answers 200 with a PHP error page, so check the type before decoding.
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		return fmt.Errorf("archon arcana sent %q, not JSON: the wiki may be down", ct)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}
