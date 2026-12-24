package card

// VaultAssaultCard is a card of Vault Assault, an official KeyForge variant
// for three or more players by Ghost Galaxy (2024). Each round, the players
// bid for the boons. The first player card passes to the player with the
// highest initiative.
//
// The cards are not Master Vault cards. They are curated override data in
// overrides/_vaultassault.json (ADR 0008). The set code is VA. The text has
// the icons spelled as words, as Card.Text has them ("Gain 1 Æmber"). A new
// line separates two paragraphs. The text keeps the wording and the typos
// of the card.
type VaultAssaultCard struct {
	// Number is the collector number as printed, for example "VA01".
	Number string `json:"number"`
	// Name is the title as printed.
	Name string `json:"name"`
	// Type is the card type under the title: "title" or "boon".
	Type string `json:"type"`
	// Initiative is the number in the top right corner of a boon, from 1 to
	// 6. A title has none (0).
	Initiative int `json:"initiative,omitzero"`
	// Text is the rules text of the card.
	Text string `json:"text"`
	// Flavor is the flavor text in italics under the rules text.
	Flavor string `json:"flavor,omitempty"`
	// Artist is the name next to the brush icon.
	Artist string `json:"artist"`
	// Image is the path of the card image under images/art/ in the public
	// bucket, for example "vaultassault/va04-destruction.webp" (ADR 0010).
	Image string `json:"image"`
}

// VaultAssaultSet is the set code of the Vault Assault cards.
const VaultAssaultSet = "VA"

// VaultAssaultTypes are the values of VaultAssaultCard.Type.
var VaultAssaultTypes = []string{"title", "boon"}
