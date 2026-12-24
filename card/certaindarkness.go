package card

// CertainDarknessCard is a card of Certain Darkness, an official KeyForge
// event set by Ghost Galaxy (2025). The event added a side deck of 7 fixed
// Darkness cards, and a void pile that the purged cards feed.
//
// The cards are not Master Vault cards. They are curated override data in
// overrides/_certaindarkness.json (ADR 0008). Every card is in the Darkness
// house (CertainDarknessHouse). The text has the icons spelled as words, as
// Card.Text has them ("Gain 1 Æmber"). A new line separates two paragraphs.
// The text keeps the wording of the card.
type CertainDarknessCard struct {
	// Number is the collector number as printed, for example "001".
	Number string `json:"number"`
	// Name is the title as printed.
	Name string `json:"name"`
	// Type is the card type, one of CertainDarknessTypes.
	Type string `json:"type"`
	// Traits are the traits in lowercase. The cards print "Nothing".
	Traits []string `json:"traits,omitempty"`
	// Power is the power of a creature.
	Power int `json:"power,omitzero"`
	// Armor is the armor of a creature.
	Armor int `json:"armor,omitzero"`
	// Aember is the printed bonus Æmber.
	Aember int `json:"aember,omitzero"`
	// Rarity is the symbol after the number, one of CertainDarknessRarities.
	Rarity string `json:"rarity"`
	// Text is the rules text of the card.
	Text string `json:"text"`
	// Flavor is the flavor text in italics under the rules text.
	Flavor string `json:"flavor,omitempty"`
	// Artist is the name next to the brush icon.
	Artist string `json:"artist"`
	// Image is the path of the card image under images/art/ in the public
	// bucket, for example "certaindarkness/001-seething-corruption.webp"
	// (ADR 0010).
	Image string `json:"image"`
}

// The set of the Certain Darkness cards. Master Vault does not have it, so
// it is not in sets.All. The code is the Archon Arcana code.
const (
	CertainDarknessSlug = "certaindarkness"
	CertainDarknessCode = "CD"
	CertainDarknessName = "Certain Darkness"
	// CertainDarknessHouse is the house slug of every card: the house
	// badge is a white star in a black splash.
	CertainDarknessHouse = "darkness"
)

// CertainDarknessTypes are the values of CertainDarknessCard.Type.
var CertainDarknessTypes = []string{"creature", "action", "artifact", "upgrade"}

// CertainDarknessRarities are the values of CertainDarknessCard.Rarity: a
// circle, a diamond, or a star.
var CertainDarknessRarities = []string{"common", "uncommon", "rare"}
