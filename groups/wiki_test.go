package groups

import (
	"os"
	"strings"
	"testing"
)

func parseFixture(t *testing.T, name string) ([]Group, []string) {
	t.Helper()

	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}

	im := Import{
		Source: Source{
			Name: "Archon Arcana",
			URL:  "https://archonarcana.com/Local_Groups_and_Shops",
		},
		Checked: "2026-12-04",
	}

	got, skipped, err := im.Parse(b)
	if err != nil {
		t.Fatal(err)
	}

	return got, skipped
}

func byName(gs []Group) map[string]Group {
	m := map[string]Group{}
	for _, g := range gs {
		m[g.Name] = g
	}

	return m
}

func TestImportWikitext(t *testing.T) {
	got, skipped := parseFixture(t, "local-groups.wikitext")
	m := byName(got)

	if len(got) != 6 {
		t.Fatalf("got %d groups, want 6: %v (skipped %v)", len(got), got, skipped)
	}

	want := map[string]Group{
		"Seattle KeyForge": {
			Kind:    KindClub,
			Country: "United States",
			Region:  "Washington",
			Links: Links{
				Discord: "https://discord.gg/seattlekf",
			},
			Notes: "Seattle, Thursdays at 6 pm",
		},
		"Cozy Dragon Games": {
			Kind: KindStore, Country: "United States", Region: "Washington",
			Links: Links{Website: "https://cozydragon.example.com"},
		},
		"Houston KeyForgers": {
			Kind: KindClub, Country: "United States", Region: "Texas", City: "Houston",
			Schedule: "Sundays",
			Links: Links{
				Website:  "https://houstonkf.example.org",
				Facebook: "https://www.facebook.com/groups/houstonkf",
			},
		},
		"Dragon's Lair Comics & Fantasy": {
			Kind:     KindStore,
			Country:  "United States",
			Region:   "Texas",
			City:     "Austin",
			Schedule: "Fridays",
		},
		"KeyForge Köln": {
			Kind: KindClub, Country: "Germany", Notes: "Köln",
			Links: Links{Meetup: "https://www.meetup.com/koeln-keyforge/"},
		},
		"The Crucible Online": {
			Kind: KindOnline, Links: Links{Discord: "https://discord.gg/thecrucible"},
		},
	}

	for name, w := range want {
		g, ok := m[name]
		if !ok {
			t.Errorf("missing %q", name)

			continue
		}

		if g.Kind != w.Kind || g.Country != w.Country || g.Region != w.Region || g.City != w.City ||
			g.Links != w.Links || g.Schedule != w.Schedule || (w.Notes != "" && g.Notes != w.Notes) {
			t.Errorf("%s:\n got %+v\nwant %+v", name, g, w)
		}

		if g.Source.Name != "Archon Arcana" || g.Checked != "2026-12-04" || g.ID == "" {
			t.Errorf("%s: source, date or id not set: %+v", name, g)
		}
	}

	if _, ok := m["Community"]; ok {
		t.Error("the See also section must be skipped")
	}
}

func TestImportHTML(t *testing.T) {
	got, skipped := parseFixture(t, "local-groups.html")
	m := byName(got)

	if len(got) != 2 {
		t.Fatalf("got %d groups, want 2: %v (skipped %v)", len(got), got, skipped)
	}

	if _, ok := m["Menu item"]; ok {
		t.Error("the menus outside the article must be skipped")
	}

	to := m["Toronto KeyForge"]
	if to.Country != "Canada" || to.Region != "Ontario" || to.Notes != "Toronto" ||
		to.Links.Website != "https://torontokf.example.ca" {
		t.Errorf("Toronto: %+v", to)
	}

	gz := m["Gamezenter"]
	if gz.Kind != KindStore || gz.City != "Ottawa" ||
		gz.Links.Website != "https://gamezenter.example.ca/" {
		t.Errorf("Gamezenter: %+v", gz)
	}
}

func TestImportSkipsGroupsWithoutCountry(t *testing.T) {
	im := Import{Source: Source{Name: "x"}, Checked: "2026-12-04"}

	got, skipped, err := im.Parse([]byte("* [https://example.com Lonely Club] - somewhere\n"))
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 0 || len(skipped) != 1 || !strings.Contains(skipped[0], "country") {
		t.Errorf("got %v, skipped %v", got, skipped)
	}
}
