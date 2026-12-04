package groups

import (
	"bytes"
	"encoding/json/v2"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// validGroup is a good group. A test copies it and changes a field.
var validGroup = Group{
	ID:      "seattle-keyforge",
	Name:    "Seattle KeyForge",
	Kind:    KindClub,
	Country: "United States",
	Region:  "Washington",
	City:    "Seattle",
	Lat:     new(47.6),
	Lng:     new(-122.3),
	Links:   Links{Discord: "https://discord.gg/abc"},
	Source:  Source{Name: "Group submission"},
	Checked: "2026-12-04",
}

func TestValidate(t *testing.T) {
	good := validGroup
	if err := good.Validate(); err != nil {
		t.Fatalf("valid group: %v", err)
	}

	online := Group{
		ID: "crucible", Name: "Crucible", Kind: KindOnline,
		Source: Source{Name: "x"}, Checked: "2026-12-04",
	}
	if err := online.Validate(); err != nil {
		t.Fatalf("an online group needs no country: %v", err)
	}

	for name, change := range map[string]func(*Group){
		"no name":        func(g *Group) { g.Name = "" },
		"bad id":         func(g *Group) { g.ID = "Seattle KF" },
		"bad kind":       func(g *Group) { g.Kind = "pub" },
		"no country":     func(g *Group) { g.Country = "" },
		"lat alone":      func(g *Group) { g.Lng = nil },
		"lat range":      func(g *Group) { g.Lat = new(float64(91)) },
		"http link":      func(g *Group) { g.Links.Website = "http://example.com" },
		"relative link":  func(g *Group) { g.Links.Meetup = "/groups/x" },
		"no source":      func(g *Group) { g.Source.Name = "" },
		"bad date":       func(g *Group) { g.Checked = "12/04/2026" },
		"long schedule":  func(g *Group) { g.Schedule = strings.Repeat("x", maxSchedule+1) },
		"spaces in city": func(g *Group) { g.City = " Seattle" },
	} {
		g := validGroup
		change(&g)

		if g.Validate() == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestFileValidateDuplicateID(t *testing.T) {
	f := &File{Updated: "2026-12-04", Groups: []Group{validGroup, validGroup}}
	if err := f.Validate(); err == nil || !strings.Contains(err.Error(), "duplicate id") {
		t.Fatalf("got %v, want a duplicate id error", err)
	}
}

func TestSlugAndID(t *testing.T) {
	for in, want := range map[string]string{
		"Æmber Club, Köln":        "aember-club-koln",
		"  Dragon's Lair  ":       "dragon-s-lair",
		"r/KeyforgeGame":          "r-keyforgegame",
		"Gul-ti Zōl’s Scientific": "gul-ti-zol-s-scientific",
	} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}

	if got := NewID("Seattle KeyForge", "Seattle"); got != "seattle-keyforge" {
		t.Errorf("a city in the name is not repeated: %q", got)
	}

	if got := NewID("Game Chest", "Sioux Falls"); got != "game-chest-sioux-falls" {
		t.Errorf("NewID = %q", got)
	}
}

func TestMerge(t *testing.T) {
	f := &File{Updated: "2026-12-04", Groups: []Group{validGroup}}
	f.Groups[0].Links = Links{}
	f.Groups[0].Lat, f.Groups[0].Lng = nil, nil

	same := validGroup
	same.Name = "seattle keyforge" // the same group in another spelling
	same.Schedule = "Thursdays"

	other := validGroup
	other.Name, other.City, other.Region = "Seattle KeyForge", "Spokane", "Washington"
	other.Country = "Canada" // another country: another group, same ID
	other.Links = Links{Discord: "https://discord.gg/other"}

	// Another name, but the same invite as the first group, in another
	// form: the same group.
	sameLink := validGroup
	sameLink.Name = "Seattle Keyforge Discord"
	sameLink.Links = Links{Discord: "http://www.discord.gg/ABC/"}
	sameLink.Notes = "Weekly events"

	added, changed := f.Merge([]Group{same, other, sameLink})
	if added != 1 || changed != 2 {
		t.Fatalf("added %d, changed %d, want 1 and 2", added, changed)
	}

	g := f.Groups[0]
	if g.Name != "Seattle KeyForge" || g.Schedule != "Thursdays" || g.Notes != "Weekly events" ||
		g.Links.Discord == "" || g.Lat == nil {
		t.Errorf("merge did not fill the empty fields and keep the rest: %+v", g)
	}

	if f.Groups[1].ID != "seattle-keyforge-2" {
		t.Errorf("new group id %q, want a unique id", f.Groups[1].ID)
	}

	if err := f.Validate(); err != nil {
		t.Errorf("merged file: %v", err)
	}
}

func TestSortOnlineLast(t *testing.T) {
	online := Group{ID: "a", Name: "A", Kind: KindOnline}
	b := validGroup
	f := &File{Groups: []Group{online, b}}
	f.Sort()

	if f.Groups[0].ID != b.ID {
		t.Errorf("an online group without a country must sort last: %v", f.Groups)
	}
}

func TestEncodeRoundTrip(t *testing.T) {
	f := &File{Updated: "2026-12-04", Groups: []Group{validGroup}}

	b, err := f.Encode()
	if err != nil {
		t.Fatal(err)
	}

	if bytes.Contains(b, []byte(`"meetup"`)) || bytes.Contains(b, []byte(`"notes"`)) {
		t.Errorf("empty fields must be left out:\n%s", b)
	}

	back, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}

	if back.Groups[0].Name != "Seattle KeyForge" || math.Abs(*back.Groups[0].Lat-47.6) > 1e-9 {
		t.Errorf("round trip: %+v", back.Groups[0])
	}

	if _, err := Parse([]byte(`{"updated":"2026-12-04","groups":[],"extra":1}`)); err == nil {
		t.Error("an unknown field must fail")
	}
}

// TestSourceFile checks the curated file.
func TestSourceFile(t *testing.T) {
	f, err := Load(filepath.Join("..", "sources", "groups", "groups.json"))
	if err != nil {
		t.Fatal(err)
	}

	if err := f.Validate(); err != nil {
		t.Fatalf("sources/groups/groups.json: %v", err)
	}
}

// TestSchema checks that schema.json names every field of Group.
func TestSchema(t *testing.T) {
	b, err := os.ReadFile("schema.json")
	if err != nil {
		t.Fatal(err)
	}

	var s struct {
		Defs struct {
			Group struct {
				Properties map[string]any `json:"properties"`
				Required   []string       `json:"required"`
			} `json:"group"`
		} `json:"$defs"`
	}

	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}

	g := validGroup
	g.Schedule, g.Notes, g.Links.Website, g.Links.Facebook, g.Links.Meetup = "x", "x", "x", "x", "x"
	g.Source.URL = "x"

	enc, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}

	var fields map[string]any
	if err := json.Unmarshal(enc, &fields); err != nil {
		t.Fatal(err)
	}

	for k := range fields {
		if _, ok := s.Defs.Group.Properties[k]; !ok {
			t.Errorf("schema.json has no property %q", k)
		}
	}

	for k := range s.Defs.Group.Properties {
		if _, ok := fields[k]; !ok {
			t.Errorf("schema.json has property %q that Group does not have", k)
		}
	}
}

func TestReadQR(t *testing.T) {
	const want = "https://discord.gg/example"

	m, err := qrcode.NewQRCodeWriter().Encode(want, gozxing.BarcodeFormat_QR_CODE, 120, 120, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Put the code in a corner of a larger card-like image.
	card := image.NewRGBA(image.Rect(0, 0, 400, 560))
	draw.Draw(
		card,
		card.Bounds(),
		&image.Uniform{color.RGBA{200, 180, 150, 255}},
		image.Point{},
		draw.Src,
	)
	draw.Draw(card, image.Rect(260, 420, 380, 540), m, image.Point{}, draw.Src)

	got, err := ReadQR(card)
	if err != nil || got != want {
		t.Fatalf("ReadQR = %q, %v, want %q", got, err, want)
	}

	if _, err := ReadQR(image.NewGray(image.Rect(0, 0, 50, 50))); err == nil {
		t.Error("a blank image must give an error")
	}
}
