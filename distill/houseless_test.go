package distill

import (
	"maps"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/card"
)

// TestReprintKeepsKindGroup checks that a skybeast keeps the group
// skybeast when a later set reprints it with a plain number in the house
// of the deck (Crucible Clash 328).
func TestReprintKeepsKindGroup(t *testing.T) {
	d, _ := Run(Input{
		Cards: [][]byte{
			obj(
				"s1",
				`"card_title":"Akugyo","house":"Brobnar","card_type":"Creature","power":"5","rarity":"Special","card_number":"S01","expansion":800`,
			),
			obj(
				"c1",
				`"card_title":"Akugyo","house":"Brobnar","card_type":"Creature","power":"5","rarity":"Special","card_number":"328","expansion":918`,
			),
			obj(
				"c2",
				`"card_title":"Akugyo","house":"Mars","card_type":"Creature","power":"5","rarity":"Special","card_number":"328","expansion":918`,
			),
		},
		Overrides: map[string]Override{
			"aemberskies": {KindPrefixes: map[string]string{"S": "Skybeast"}},
		},
		Now: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
	})
	c := find(t, d, "akugyo-none")
	if c.Group != "skybeast" || len(c.Printings) != 2 {
		t.Errorf("akugyo: group %q, %d printings", c.Group, len(c.Printings))
	}
}

// TestHouselessPrintingJoinsHouseCard checks that a card that one set prints
// in the house of the deck and other sets print in a house is one card:
// Clone Home is Mars in Winds of Exchange and houseless in Martian Civil
// War.
func TestHouselessPrintingJoinsHouseCard(t *testing.T) {
	d, _ := Run(Input{
		Cards: [][]byte{
			obj(
				"w1",
				`"card_title":"Clone Home","house":"Mars","card_type":"Action","rarity":"Rare","card_number":"153","expansion":600`,
			),
			obj(
				"m1",
				`"card_title":"Clone Home","house":"Mars","card_type":"Action","rarity":"Rare","card_number":"001","expansion":892`,
			),
			obj(
				"m2",
				`"card_title":"Clone Home","house":"Elders","card_type":"Action","rarity":"Rare","card_number":"001","expansion":892`,
			),
		},
		Now: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
	})
	if len(d.Cards) != 1 {
		t.Fatalf("cards: %+v", d.Cards)
	}
	c := find(t, d, "clonehome-mars")
	if c.House != "mars" || c.Group != "" || c.HasFlag(FlagHouseless) || len(c.Printings) != 2 ||
		c.Printings[0].House != "" || c.Printings[1].Set != "martiancivilwar" ||
		c.Printings[1].House != card.HouseNone {
		t.Errorf("clone home: %+v", c)
	}
}

// TestMissingImageUsesOtherPrinting checks that a printing without an image
// shows the image of the card's newest printing with one. Master Vault has
// no image of Tachyon Manifold in Menagerie.
func TestMissingImageUsesOtherPrinting(t *testing.T) {
	d, problems := Run(Input{
		Cards: [][]byte{
			obj(
				"g1",
				`"card_title":"Tachyon Manifold","house":"Ekwidon","card_type":"Artifact","rarity":"Rare","card_number":"068","expansion":700`,
			),
			obj(
				"m1",
				`"card_title":"Tachyon Manifold","house":"Ekwidon","card_type":"Artifact","rarity":"Rare","card_number":"146","expansion":722`,
			),
		},
		Images: []string{"grimreminders/068.webp?v=1"},
		Now:    time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
	})
	c := find(t, d, "tachyonmanifold-ekwidon")
	if p := c.Printings[1]; p.Set != "menagerie" || p.Image != "grimreminders/068.webp?v=1" ||
		p.Maverick {
		t.Errorf("menagerie printing: %+v", p)
	}
	// The problem stays, so that a later image fill can replace the image.
	if len(problems) != 1 || problems[0].Kind != ProblemMissingImage {
		t.Errorf("problems: %+v", problems)
	}
}

// TestHouseImagePrintings checks that a printing with its own image in each
// house becomes one printing per house. Mass Mutation prints Dark Æmber
// Vault with the frame of each house. More Mutation has one image for
// all houses, so it stays one printing.
func TestHouseImagePrintings(t *testing.T) {
	mm := func(id, house, img string, enhanced bool) []byte {
		e := ""
		if enhanced {
			e = `,"is_enhanced":true`
		}
		return obj(
			id,
			`"card_title":"Dark Æmber Vault","house":"`+house+`","card_type":"Artifact","rarity":"Special","card_number":"001","expansion":479,"front_image":"`+img+`"`+e,
		)
	}
	d, problems := Run(Input{
		Cards: [][]byte{
			mm("d1", "Dis", "https://mv/479_001_D.png", false),
			mm("d2", "Dis", "https://mv/479_001_D.png", true),
			mm("s1", "Star Alliance", "https://mv/479_001_S.png", false),
			obj(
				"m1",
				`"card_title":"Dark Æmber Vault","house":"Dis","card_type":"Artifact","rarity":"Special","card_number":"001","expansion":874,"front_image":"https://mv/874_001.png"`,
			),
			obj(
				"m2",
				`"card_title":"Dark Æmber Vault","house":"Logos","card_type":"Artifact","rarity":"Special","card_number":"001","expansion":874,"front_image":"https://mv/874_001.png"`,
			),
		},
		Images: []string{
			"massmutation/001.webp?v=1", "massmutation/001-dark-aember-vault-dis.webp?v=2",
			"moremutation/001.webp?v=3",
		},
		Now: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
	})
	if len(d.Cards) != 1 {
		t.Fatalf("cards: %+v", d.Cards)
	}
	c := find(t, d, "darkaembervault-none")
	type pr struct{ set, house, image string }
	var got []pr
	for _, p := range c.Printings {
		got = append(got, pr{p.Set, p.House, p.Image})
	}
	want := []pr{
		{"massmutation", "dis", "massmutation/001-dark-aember-vault-dis.webp?v=2"},
		// No image of the house yet: the set's shared image until the image
		// fill adds it.
		{"massmutation", "staralliance", "massmutation/001.webp?v=1"},
		{"moremutation", "", "moremutation/001.webp?v=3"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("printings = %+v, want %+v", got, want)
	}
	if c.House != "" || c.Group != "houseless" || !c.HasFlag(FlagHouseless) {
		t.Errorf("card: house %q group %q flags %v", c.House, c.Group, c.Flags)
	}
	if len(problems) != 1 || problems[0].Kind != ProblemMissingImage ||
		problems[0].Image != "001-dark-aember-vault-staralliance" ||
		problems[0].Detail != "https://mv/479_001_S.png" {
		t.Errorf("problems: %+v", problems)
	}
}

// TestKeywordActionsAreKeywords checks that the card keywords have the
// keyword sentences with their numbers and the keyword actions of the
// ability text with 0.
func TestKeywordActionsAreKeywords(t *testing.T) {
	d, _ := Run(Input{
		Cards: [][]byte{
			obj(
				"u1",
				`"card_title":"Urchin","house":"Shadows","card_type":"Creature","power":"1","card_text":"Elusive. Assault 2.\u000bPlay: Steal 1<A>. If you are haunted, capture 1<A>.","rarity":"Common","card_number":"320","expansion":341`,
			),
		},
		Images: []string{"callofthearchons/320.webp"},
		Now:    time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
	})
	got := find(t, d, "urchin-shadows").Keywords
	want := map[string]int{"elusive": 0, "assault": 2, "steal": 0, "haunted": 0, "capture": 0}
	if !maps.Equal(got, want) {
		t.Errorf("keywords = %v, want %v", got, want)
	}
}

// TestGrantedKeywordsAreKeywords checks that a keyword that the ability
// text grants is a card keyword, and that a printed keyword keeps its
// number.
func TestGrantedKeywordsAreKeywords(t *testing.T) {
	cases := []struct {
		text string
		want map[string]int
	}{
		{
			"While fighting, Nizak gains invulnerable. (It cannot be destroyed or dealt damage.)",
			map[string]int{"invulnerable": 0},
		},
		{"Play: A friendly creature gains assault 2.", map[string]int{"assault": 2}},
		{
			"Assault 3.\nPlay: This creature gains assault 2 and taunt.",
			map[string]int{"assault": 3, "taunt": 0},
		},
		{"Play: Each creature loses elusive.", nil},
	}
	for i, c := range cases {
		d, _ := Run(Input{
			Cards: [][]byte{
				obj(
					"k1",
					`"card_title":"Keyword Card","house":"Logos","card_type":"Creature","power":"3","card_text":`+strconv.Quote(
						c.text,
					)+`,"rarity":"Common","card_number":"001","expansion":341`,
				),
			},
			Images: []string{"callofthearchons/001.webp"},
			Now:    time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
		})
		if got := find(t, d, "keywordcard-logos").Keywords; !maps.Equal(got, c.want) {
			t.Errorf("case %d: keywords = %v, want %v", i, got, c.want)
		}
	}
}

// TestPrintingErrors checks the Master Vault data errors of a printing from
// the set overrides.
func TestPrintingErrors(t *testing.T) {
	ov := Override{
		BlankArt:   []string{"338"},
		GreyFrame:  []string{"233"},
		ArtDiffers: map[string]string{"338": "a new crop", "586": "wrong art"},
	}
	got := printingErrors(ov, "338")
	if len(got) != 2 || got[0] != card.ErrBlankArt || got[1] != card.ErrArtDiffers+": a new crop" {
		t.Errorf("338: %q", got)
	}
	if got := printingErrors(ov, "233"); len(got) != 1 || got[0] != card.ErrGreyFrame {
		t.Errorf("233: %q", got)
	}
	if got := printingErrors(ov, "001"); got != nil {
		t.Errorf("001: %q", got)
	}
}
