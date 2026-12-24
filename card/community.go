package card

// CommunityCard is a card of Community, an unofficial KeyForge variant by
// Bad Penny Press. Each turn, a player reveals a Community card that changes
// the turn. A player can pay the skip cost of a card to skip it. Each card
// shows the logo of a community project (a site, a store, a podcast, or a
// local group) and names it.
//
// The cards are not Master Vault cards. They are curated override data in
// overrides/_community.json (ADR 0008). The text has the icons spelled as
// words, as Card.Text has them ("Gain 1 Æmber"). An icon without a word is
// in square brackets ("[Tide]"). A new line separates two paragraphs or two
// list items. The text keeps the wording and the typos of the card.
type CommunityCard struct {
	// Number is the collector number as printed, for example "001". The 5
	// cards of KeyForge Bingo have one number with a suffix: "061-1" to
	// "061-5".
	Number string `json:"number"`
	// Name is the title as printed.
	Name string `json:"name"`
	// Year is the year of the set: "Community Cards 2025" (001 to 042) or
	// "Community Cards 2026" (043 to 079).
	Year int `json:"year"`
	// Rarity is the symbol after the number: "common" (circle), "uncommon"
	// (diamond), "rare" (star), or "special" (the four-point star of the
	// KeyForge Bingo cards).
	Rarity string `json:"rarity"`
	// Category is the kind of project on the left ribbon, for example
	// "Podcast" or "Game Store". The card prints it in capitals. A lore card
	// has no ribbon.
	Category string `json:"category,omitempty"`
	// Detail is the text on the right ribbon: the year that the project
	// started ("Est. 2019"), the dates of an event, or the town of a store
	// ("Roseville, MN"). The card prints it in capitals.
	Detail string `json:"detail,omitempty"`
	// Text is the rules text of the card.
	Text string `json:"text"`
	// Flavor is the flavor text in italics under the rules text.
	Flavor string `json:"flavor,omitempty"`
	// LoreEntry is the number of a lore card ("Lore Entry #1"), or 0.
	LoreEntry int `json:"loreEntry,omitzero"`
	// Lore is the story text of a lore card, above the rules text.
	Lore string `json:"lore,omitempty"`
	// Skip is the text next to the skip icon: the cost to skip the card.
	Skip string `json:"skip"`
	// Artist is the name next to the brush icon. Some cards have no name.
	Artist string `json:"artist,omitempty"`
	// Writer is the name next to the book icon of a lore card.
	Writer string `json:"writer,omitempty"`
	// Legal is the trademark notice in small print, for example on the Ghost
	// Galaxy card.
	Legal string `json:"legal,omitempty"`
	// Link is the URL of the QR code on the card, or empty if the code does
	// not scan.
	Link string `json:"link,omitempty"`
	// Image is the path of the card image under images/art/ in the public
	// bucket, for example "community/001-keyforge.webp" (ADR 0010).
	Image string `json:"image"`
}

// CommunityRarities are the values of CommunityCard.Rarity.
var CommunityRarities = []string{"common", "uncommon", "rare", "special"}
