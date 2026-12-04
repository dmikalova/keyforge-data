package groups

import (
	"bytes"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// The import reads a wiki page of groups that a person saved in the
// browser: the page HTML, or the wikitext ("Edit source" or ?action=raw).
// It does not fetch the page. The page structure is not fixed, so the
// import reads three common forms:
//
//   - Headings give the place: the first heading level that is not a
//     continent is the country, the next is the region, the next is the city.
//     A heading "Online" marks online groups.
//   - A list item is one group: the first link or bold text is the name.
//   - A table row is one group: the header cells name the columns.
//
// Check the result in git before you commit it.

// Import is the input of one import.
type Import struct {
	Source  Source
	Checked string
}

// block is one part of a page: a heading, a list item, or a table row.
type block struct {
	heading int // the heading level, or 0
	// bold is the first bold text of a list item: often the name.
	bold  string
	text  string
	links []link
	// cells is a table row. header is set when the row has header cells.
	cells  []cell
	header bool
}

type cell struct {
	text  string
	links []link
}

type link struct{ url, text string }

// Parse reads a saved page and returns the groups and a line for each part
// that it skipped. A page that starts with "<" is HTML; any other page is
// wikitext.
func (im Import) Parse(page []byte) ([]Group, []string, error) {
	var (
		blocks []block
		err    error
	)

	if t := bytes.TrimSpace(page); len(t) > 0 && t[0] == '<' {
		blocks, err = htmlBlocks(page)
		if err != nil {
			return nil, nil, err
		}
	} else {
		blocks = wikiBlocks(string(page))
	}

	return im.groups(blocks)
}

// continents are words of the headings that are not a country, for
// example "North America, Central America, and The Caribbean".
var continents = []string{
	"africa", "asia", "europe", "america", "oceania", "middle east", "carib",
}

// continent reports whether a folded heading names a continent.
func continent(low string) bool { return containsAny(low, continents...) }

// kindWords are heading words that set the kind and are not a place.
var kindWords = map[string]Kind{
	"online":            KindOnline,
	"online groups":     KindOnline,
	"discord":           KindOnline,
	"stores":            KindStore,
	"shops":             KindStore,
	"game stores":       KindStore,
	"local game stores": KindStore,
	"groups":            KindClub,
	"local groups":      KindClub,
	"clubs":             KindClub,
	"playgroups":        KindClub,
}

// skipHeadings are headings of a wiki page that hold no groups.
var skipHeadings = []string{"see also", "references", "external links", "notes", "contents"}

// groups maps the blocks to groups.
func (im Import) groups(blocks []block) ([]Group, []string, error) {
	var (
		out     []Group
		skipped []string
		// place holds the country, the region and the city of the
		// headings. levels holds the heading level of each part.
		place  []string
		levels []int
		kind   Kind
		kindAt int
		skip   bool
		cols   map[string]int
	)

	for _, b := range blocks {
		if b.heading > 0 {
			name := strings.TrimSpace(b.text)
			low := Fold(name)

			for len(levels) > 0 && levels[len(levels)-1] >= b.heading {
				levels, place = levels[:len(levels)-1], place[:len(place)-1]
			}

			if kindAt >= b.heading {
				kind, kindAt = "", 0
			}

			skip = slices.Contains(skipHeadings, low)
			cols = nil

			switch k, ok := kindWords[low]; {
			case ok:
				kind, kindAt = k, b.heading
			case continent(low), skip:
			default:
				levels, place = append(levels, b.heading), append(place, name)
			}

			continue
		}

		if skip {
			continue
		}

		var g Group

		switch {
		case b.cells != nil && b.header:
			cols = columns(b.cells)

			continue
		case b.cells != nil:
			g = rowGroup(b.cells, cols)
		case classify(b.links).Empty():
			// A list item without a web link is a menu or a note of the
			// wiki, not a group.
			continue
		default:
			g = itemGroup(b.text, b.bold, b.links)
		}

		if g.Name == "" {
			if t := strings.TrimSpace(b.text + cellsText(b.cells)); t != "" {
				skipped = append(skipped, "no name: "+clip(t, 80))
			}

			continue
		}

		im.complete(&g, place, kind)

		if err := g.Validate(); err != nil {
			skipped = append(
				skipped,
				fmt.Sprintf("%s: %v", g.Name, strings.ReplaceAll(err.Error(), "\n", "; ")),
			)

			continue
		}

		out = append(out, g)
	}

	return out, skipped, nil
}

// complete fills the place, the kind, the ID and the source of g.
func (im Import) complete(g *Group, place []string, kind Kind) {
	for i, p := range place {
		switch i {
		case 0:
			setEmpty(&g.Country, p)
		case 1:
			setEmpty(&g.Region, p)
		case 2:
			setEmpty(&g.City, p)
		}
	}

	switch {
	case g.Kind != "":
	case kind != "":
		g.Kind = kind
	case g.Country == "" && !g.Links.Empty() && g.Links.Website == "":
		g.Kind = KindOnline
	case storeName(g.Name):
		g.Kind = KindStore
	default:
		g.Kind = KindClub
	}

	g.ID = NewID(g.Name, g.City)
	g.Source = im.Source
	g.Checked = im.Checked
	g.Notes = clip(g.Notes, maxNotes)
	g.Schedule = clip(g.Schedule, maxSchedule)
}

func setEmpty(dst *string, v string) {
	if *dst == "" {
		*dst = v
	}
}

// storeName reports whether a name looks like a store.
func storeName(name string) bool {
	low := Fold(name)
	for _, w := range []string{"store", "shop", "games", "comics", "hobbies", "hobby", "cafe", "lair", "emporium"} {
		if strings.Contains(low, w) {
			return true
		}
	}

	return false
}

// columns maps the header cells of a table to the fields.
func columns(cells []cell) map[string]int {
	m := map[string]int{}

	for i, c := range cells {
		h := Fold(c.text)

		var field string

		switch {
		case containsAny(h, "name", "group", "store", "shop", "club"):
			field = "name"
		case containsAny(h, "country"):
			field = "country"
		case containsAny(h, "state", "region", "province", "county"):
			field = "region"
		case containsAny(h, "city", "town", "location", "where", "area"):
			field = "city"
		case containsAny(h, "schedule", "when", "meet", "day", "time", "event"):
			field = "schedule"
		case containsAny(h, "type", "kind"):
			field = "kind"
		case containsAny(h, "link", "website", "contact", "discord", "facebook", "social"):
			field = "links"
		case containsAny(h, "note", "info", "description", "comment"):
			field = "notes"
		default:
			continue
		}

		if _, ok := m[field]; !ok {
			m[field] = i
		}
	}

	return m
}

func containsAny(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}

	return false
}

// rowGroup reads one table row. Without a header, the first cell is the
// name.
func rowGroup(cells []cell, cols map[string]int) Group {
	get := func(field string) (cell, bool) {
		i, ok := cols[field]
		if !ok || i >= len(cells) {
			return cell{}, false
		}

		return cells[i], true
	}

	var (
		g     Group
		links []link
	)

	if c, ok := get("name"); ok {
		g.Name = c.text
	} else if len(cells) > 0 {
		g.Name = cells[0].text
	}

	for field, dst := range map[string]*string{
		"country": &g.Country, "region": &g.Region, "city": &g.City,
		"schedule": &g.Schedule, "notes": &g.Notes,
	} {
		if c, ok := get(field); ok {
			*dst = withoutLinkTexts(c)
		}
	}

	if c, ok := get("kind"); ok {
		g.Kind = kindOf(c.text)
	}

	for _, c := range cells {
		links = append(links, c.links...)
	}

	g.Links = classify(links)
	g.Name = clip(cleanName(g.Name), maxName)

	return g
}

// linkWords are link texts that only name the kind of the link. The page
// shows the links as buttons, so the import removes these words from the
// text: "Chainbound on Mondays. Discord, Facebook" is "Chainbound on
// Mondays.".
var linkWords = regexp.MustCompile(
	`(?i)\b(discord|facebook|instagram|website|meetup|twitter|web site)\b`,
)

// withoutLinkTexts returns the text of a cell without the texts of its
// links that are only a link word.
func withoutLinkTexts(c cell) string {
	t := c.text

	for _, l := range c.links {
		if l.text != "" && linkWords.ReplaceAllString(l.text, "") == "" {
			t = strings.Replace(t, l.text, "", 1)
		}
	}

	t = spaces.ReplaceAllString(t, " ")

	return strings.TrimRight(strings.TrimSpace(t), " ,-–—;:")
}

// kindOf reads a kind cell: "Store", "Club", "Online".
func kindOf(s string) Kind {
	s = Fold(s)

	switch {
	case containsAny(s, "online", "discord"):
		return KindOnline
	case containsAny(s, "store", "shop", "lgs", "venue", "cafe", "bar", "lounge"):
		return KindStore
	case s != "":
		return KindClub
	}

	return ""
}

// itemGroup reads one list item: "[link Name] - City, Thursdays". The name
// is the bold text, or the link text at the start of the item, or the text
// before a dash.
func itemGroup(text, bold string, links []link) Group {
	var g Group

	name := bold
	if name == "" && len(links) > 0 && links[0].text != "" &&
		strings.HasPrefix(text, links[0].text) {
		name = links[0].text
	}

	rest := text
	if name != "" {
		rest = strings.Replace(rest, name, "", 1)
	} else {
		name, rest = splitName(text)
	}

	g.Name = clip(cleanName(name), maxName)
	g.Notes = strings.Trim(strings.TrimSpace(rest), "-–—:,;() ")
	g.Links = classify(links)

	return g
}

// splitName splits "Name - rest", "Name: rest" or "Name (rest)".
func splitName(s string) (string, string) {
	for _, sep := range []string{" - ", " – ", " — ", ": ", " ("} {
		if i := strings.Index(s, sep); i > 0 {
			return s[:i], s[i:]
		}
	}

	return s, ""
}

// cleanName removes the bullets, the quotes and the spaces around a name.
func cleanName(s string) string {
	return strings.TrimSpace(strings.Trim(strings.TrimSpace(s), "*•-–—:\"'"))
}

// classify sorts the links by their host.
func classify(links []link) Links {
	var l Links

	for _, k := range links {
		u, err := url.Parse(k.url)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			continue
		}

		u.Scheme = "https"
		s := u.String()
		host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")

		switch host {
		case "archonarcana.com":
			// A saved wiki page makes its own links absolute. They are
			// wiki pages, not links of the group.
		case "discord.gg", "discord.com", "discordapp.com":
			setEmpty(&l.Discord, s)
		case "facebook.com", "fb.com", "m.facebook.com", "fb.me":
			setEmpty(&l.Facebook, s)
		case "meetup.com":
			setEmpty(&l.Meetup, s)
		default:
			setEmpty(&l.Website, s)
		}
	}

	return l
}

func cellsText(cells []cell) string {
	parts := make([]string, 0, len(cells))
	for _, c := range cells {
		parts = append(parts, c.text)
	}

	return strings.Join(parts, " | ")
}

// clip cuts s to n characters.
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}

	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// Wikitext.

var (
	wikiHeading  = regexp.MustCompile(`^(={2,6})\s*(.*?)\s*={2,6}\s*$`)
	wikiItem     = regexp.MustCompile(`^[*#:;]+\s*(.*)$`)
	wikiExternal = regexp.MustCompile(`\[(https?://[^\s\]]+)(?:\s+([^\]]*))?\]`)
	wikiBare     = regexp.MustCompile(`(^|[\s(])(https?://[^\s<>\]|]+)`)
	wikiInternal = regexp.MustCompile(`\[\[(?:[^|\]]*\|)?([^\]]*)\]\]`)
	wikiTemplate = regexp.MustCompile(`\{\{[^{}]*\}\}`)
	wikiRef      = regexp.MustCompile(`(?s)<ref[^>/]*/>|<ref[^>]*>.*?</ref>`)
	wikiBreak    = regexp.MustCompile(`(?i)<br\s*/?>`)
	wikiTag      = regexp.MustCompile(`<[^>]+>`)
	wikiQuotes   = regexp.MustCompile(`'{2,5}`)
	wikiBold     = regexp.MustCompile(`'''(.+?)'''`)
	wikiComment  = regexp.MustCompile(`(?s)<!--.*?-->`)
	spaces       = regexp.MustCompile(`\s+`)
)

// wikiBlocks splits wikitext into blocks.
func wikiBlocks(src string) []block {
	src = wikiComment.ReplaceAllString(src, "")

	var (
		blocks []block
		row    []cell
		header bool
		inRow  bool
	)

	flush := func() {
		if inRow && len(row) > 0 {
			blocks = append(blocks, block{cells: row, header: header})
		}

		row, header, inRow = nil, false, false
	}

	for line := range strings.SplitSeq(src, "\n") {
		line = strings.TrimRight(line, "\r")
		t := strings.TrimSpace(line)

		switch {
		case strings.HasPrefix(t, "{|"):
			flush()
		case strings.HasPrefix(t, "|}"):
			flush()
		case strings.HasPrefix(t, "|-"):
			flush()

			inRow = true
		case strings.HasPrefix(t, "|+"):
		case strings.HasPrefix(t, "!"):
			inRow, header = true, true
			for part := range strings.SplitSeq(strings.ReplaceAll(t[1:], "||", "!!"), "!!") {
				row = append(row, wikiCell(part))
			}
		case strings.HasPrefix(t, "|"):
			inRow = true
			for part := range strings.SplitSeq(t[1:], "||") {
				row = append(row, wikiCell(part))
			}
		default:
			if inRow && t != "" && len(row) > 0 {
				// A cell that goes on to the next line.
				last := &row[len(row)-1]
				more := wikiCell(t)
				last.text = strings.TrimSpace(last.text + " " + more.text)
				last.links = append(last.links, more.links...)

				continue
			}

			if m := wikiHeading.FindStringSubmatch(t); m != nil {
				flush()

				text, _ := wikiInline(m[2])
				blocks = append(blocks, block{heading: len(m[1]), text: text})

				continue
			}

			if m := wikiItem.FindStringSubmatch(t); m != nil {
				text, links := wikiInline(m[1])
				bold := ""

				if b := wikiBold.FindStringSubmatch(m[1]); b != nil {
					bold, _ = wikiInline(b[1])
				}

				blocks = append(blocks, block{text: text, bold: bold, links: links})
			}
		}
	}

	flush()

	return blocks
}

// wikiCell reads one table cell. A cell can start with attributes:
// `style="..." | text`.
func wikiCell(s string) cell {
	if i := strings.Index(s, "|"); i >= 0 && !strings.Contains(s[:i], "[") &&
		strings.Contains(s[:i], "=") {
		s = s[i+1:]
	}

	text, links := wikiInline(s)

	return cell{text: text, links: links}
}

// wikiInline returns the plain text and the external links of wikitext.
func wikiInline(s string) (string, []link) {
	s = wikiRef.ReplaceAllString(s, "")

	for wikiTemplate.MatchString(s) {
		s = wikiTemplate.ReplaceAllString(s, "")
	}

	var links []link

	s = wikiExternal.ReplaceAllStringFunc(s, func(m string) string {
		sub := wikiExternal.FindStringSubmatch(m)
		text := strings.TrimSpace(wikiQuotes.ReplaceAllString(sub[2], ""))
		links = append(links, link{url: sub[1], text: text})

		return text
	})

	for _, m := range wikiBare.FindAllStringSubmatch(s, -1) {
		links = append(links, link{url: strings.TrimRight(m[2], ".,;"), text: ""})
	}

	s = wikiBare.ReplaceAllString(s, "$1")
	s = wikiInternal.ReplaceAllString(s, "$1")
	s = wikiBreak.ReplaceAllString(s, ", ")
	s = wikiTag.ReplaceAllString(s, "")
	s = wikiQuotes.ReplaceAllString(s, "")
	s = html.UnescapeString(s)

	return strings.TrimSpace(spaces.ReplaceAllString(s, " ")), links
}

// HTML.

// htmlBlocks reads the blocks of a saved HTML page. It reads only the
// article (class mw-parser-output) when the page has one, so the menus of
// the wiki skin do not count as groups.
func htmlBlocks(page []byte) ([]block, error) {
	doc, err := html.Parse(bytes.NewReader(page))
	if err != nil {
		return nil, fmt.Errorf("groups: parse HTML: %w", err)
	}

	root := findClass(doc, "mw-parser-output")
	if root == nil {
		root = doc
	}

	var blocks []block

	var walk func(n *html.Node)

	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			b, done := htmlBlock(n)
			if b != nil {
				blocks = append(blocks, *b)
			}

			if done {
				return
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}

	walk(root)

	return blocks, nil
}

// htmlBlock returns the block of one element, or nil. done is true when
// the walk does not go into the element.
func htmlBlock(n *html.Node) (b *block, done bool) {
	switch n.DataAtom {
	case atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		text, _ := htmlText(n)
		text = strings.TrimSuffix(strings.TrimSpace(text), "[edit]")

		return &block{heading: int(n.Data[1] - '0'), text: strings.TrimSpace(text)}, true
	case atom.Li:
		text, links := htmlText(n)
		bold := ""

		if b := findTag(n, atom.B, atom.Strong); b != nil {
			bold, _ = htmlText(b)
		}

		return &block{text: text, bold: bold, links: links}, true
	case atom.Tr:
		var cells []cell

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.DataAtom == atom.Th || c.DataAtom == atom.Td {
				text, links := htmlText(c)
				cells = append(cells, cell{text: text, links: links})
			}
		}

		if len(cells) == 0 {
			return nil, true
		}

		return &block{cells: cells, header: allTh(n)}, true
	case atom.Script, atom.Style, atom.Nav:
		return nil, true
	case atom.Table:
		// The navigation boxes and the footers of the wiki are tables
		// too, without groups.
		return nil, containsAny(strings.ToLower(attr(n, "class")), "navbox", "footer")
	default:
		return nil, false
	}
}

// allTh reports whether every cell of a row is a header cell.
func allTh(tr *html.Node) bool {
	for c := tr.FirstChild; c != nil; c = c.NextSibling {
		if c.DataAtom == atom.Td {
			return false
		}
	}

	return true
}

// findClass returns the first element with the class, or nil.
func findClass(n *html.Node, class string) *html.Node {
	if n.Type == html.ElementNode {
		for _, a := range n.Attr {
			if a.Key == "class" && slices.Contains(strings.Fields(a.Val), class) {
				return n
			}
		}
	}

	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if f := findClass(c, class); f != nil {
			return f
		}
	}

	return nil
}

// htmlText returns the text and the external links of an element. A
// <sup> (a reference mark) and the edit links are left out.
func htmlText(n *html.Node) (string, []link) {
	var (
		b     strings.Builder
		links []link
	)

	var walk func(n *html.Node)

	walk = func(n *html.Node) {
		switch n.Type {
		case html.TextNode:
			b.WriteString(n.Data)

			return
		case html.ElementNode:
			switch n.DataAtom {
			case atom.Sup, atom.Script, atom.Style:
				return
			case atom.Br:
				b.WriteString(", ")
			case atom.A:
				href := attr(n, "href")
				if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
					var t strings.Builder

					collect(n, &t)
					links = append(
						links,
						link{
							url:  href,
							text: strings.TrimSpace(spaces.ReplaceAllString(t.String(), " ")),
						},
					)
				}
			}
		default:
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}

	walk(n)

	return strings.TrimSpace(spaces.ReplaceAllString(b.String(), " ")), links
}

// collect writes the text of n.
func collect(n *html.Node, w io.StringWriter) {
	if n.Type == html.TextNode {
		_, _ = w.WriteString(n.Data)
	}

	for c := n.FirstChild; c != nil; c = c.NextSibling {
		collect(c, w)
	}
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}

	return ""
}

// findTag returns the first element under n with one of the tags, or nil.
func findTag(n *html.Node, tags ...atom.Atom) *html.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && slices.Contains(tags, c.DataAtom) {
			return c
		}

		if f := findTag(c, tags...); f != nil {
			return f
		}
	}

	return nil
}
