package mv

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
)

// Page is one Master Vault response, split into its decks and its linked
// objects. Each deck and each linked object keeps its bytes as received.
type Page struct {
	// Count is the total number of decks that the feed query matches. It is
	// zero for a single-deck response.
	Count int
	// Decks are the decks in the response.
	Decks []Deck
	// Linked holds the linked objects by kind ("cards", "houses" …).
	Linked map[string][]Object
}

// Deck is one deck as received, without the linked objects.
type Deck struct {
	// ID is the Master Vault deck ID.
	ID string
	// Expansion is the deck's expansion ID.
	Expansion int
	// CardIDs are the IDs of the deck's cards, with repeats.
	CardIDs []string
	// Accolades are the IDs of the linked accolade objects of the deck, when
	// the response shows which they are: a single-deck response, or a feed
	// page with one deck that has accolades. The deck links its accolades by
	// other IDs, so the linked objects are the only names.
	Accolades []string
	// Prophecies are the IDs of the prophecy card objects of the deck in the
	// Master Vault order (ProphecyOrder), for a single-deck response. A feed
	// page shares its card objects between its decks, so it cannot show the
	// order of one deck.
	Prophecies []string
	// ProphecySorts are the sort_override values of Prophecies, in the same
	// order. Master Vault gives each prophecy of each deck its own number.
	ProphecySorts []int
	// Raw is the deck object as received.
	Raw jsontext.Value
}

// Object is one linked object as received.
type Object struct {
	// ID is the object's Master Vault ID.
	ID string
	// Raw is the object as received.
	Raw jsontext.Value
}

// CardHead is the part of a card object that the crawler reads.
type CardHead struct {
	ID         string `json:"id"`
	Expansion  int    `json:"expansion"`
	CardNumber string `json:"card_number"`
	Title      string `json:"card_title"`
	House      string `json:"house"`
	IsMaverick bool   `json:"is_maverick"`
}

type rawPage struct {
	Count  int                         `json:"count"`
	Data   []jsontext.Value            `json:"data"`
	Linked map[string][]jsontext.Value `json:"_linked"`
}

type rawDeckResponse struct {
	Data   jsontext.Value              `json:"data"`
	Linked map[string][]jsontext.Value `json:"_linked"`
}

type deckHead struct {
	ID        string `json:"id"`
	Expansion int    `json:"expansion"`
	Links     struct {
		Cards     []string `json:"cards"`
		Accolades []string `json:"accolades"`
	} `json:"_links"`
}

type objectHead struct {
	ID string `json:"id"`
}

// ParsePage splits a feed response.
func ParsePage(body []byte) (*Page, error) {
	var rp rawPage
	if err := json.Unmarshal(body, &rp); err != nil {
		return nil, fmt.Errorf("mv: decode feed page: %w", err)
	}
	p := &Page{Count: rp.Count}
	for _, d := range rp.Data {
		deck, err := parseDeck(d)
		if err != nil {
			return nil, err
		}
		p.Decks = append(p.Decks, deck)
	}
	linked, err := parseLinked(rp.Linked)
	if err != nil {
		return nil, err
	}
	p.Linked = linked
	if i, ok := onlyAccoladed(rp.Data); ok {
		p.Decks[i].Accolades = objectIDs(linked["accolades"])
	}
	return p, nil
}

// ParseDeck splits a single-deck response.
func ParseDeck(body []byte) (*Page, error) {
	var rd rawDeckResponse
	if err := json.Unmarshal(body, &rd); err != nil {
		return nil, fmt.Errorf("mv: decode deck: %w", err)
	}
	deck, err := parseDeck(rd.Data)
	if err != nil {
		return nil, err
	}
	linked, err := parseLinked(rd.Linked)
	if err != nil {
		return nil, err
	}
	if _, ok := onlyAccoladed([]jsontext.Value{rd.Data}); ok {
		deck.Accolades = objectIDs(linked["accolades"])
	}
	deck.Prophecies, deck.ProphecySorts, err = ProphecyOrder(deck.CardIDs, linked["cards"])
	if err != nil {
		return nil, err
	}
	return &Page{Decks: []Deck{deck}, Linked: linked}, nil
}

func parseDeck(raw jsontext.Value) (Deck, error) {
	var h deckHead
	if err := json.Unmarshal(raw, &h); err != nil {
		return Deck{}, fmt.Errorf("mv: decode deck head: %w", err)
	}
	if h.ID == "" {
		return Deck{}, fmt.Errorf("mv: deck without an id: %.200s", raw)
	}
	return Deck{ID: h.ID, Expansion: h.Expansion, CardIDs: h.Links.Cards, Raw: raw}, nil
}

// ParseDeckObject reads one deck object, as a raw record stores it.
func ParseDeckObject(raw jsontext.Value) (Deck, error) {
	return parseDeck(raw)
}

func parseLinked(in map[string][]jsontext.Value) (map[string][]Object, error) {
	out := make(map[string][]Object, len(in))
	for kind, objs := range in {
		for _, raw := range objs {
			var h objectHead
			if err := json.Unmarshal(raw, &h); err != nil {
				return nil, fmt.Errorf("mv: decode linked %s: %w", kind, err)
			}
			out[kind] = append(out[kind], Object{ID: h.ID, Raw: raw})
		}
	}
	return out, nil
}

// Cards returns the head of each linked card object, by ID.
func (p *Page) Cards() (map[string]CardHead, error) {
	out := map[string]CardHead{}
	for _, o := range p.Linked["cards"] {
		var h CardHead
		if err := json.Unmarshal(o.Raw, &h); err != nil {
			return nil, fmt.Errorf("mv: decode card head: %w", err)
		}
		out[h.ID] = h
	}
	return out, nil
}

// onlyAccoladed returns the index of the one deck that links accolades,
// and false when no deck or more than one deck links accolades.
func onlyAccoladed(decks []jsontext.Value) (int, bool) {
	found := -1
	for i, raw := range decks {
		var h deckHead
		if json.Unmarshal(raw, &h) != nil || len(h.Links.Accolades) == 0 {
			continue
		}
		if found >= 0 {
			return 0, false
		}
		found = i
	}
	return found, found >= 0
}

func objectIDs(objs []Object) []string {
	out := make([]string, 0, len(objs))
	for _, o := range objs {
		out = append(out, o.ID)
	}
	return out
}

// prophecySides is the number of prophecies of a Prophetic Visions deck: two
// cards with two sides.
const prophecySides = 4

// WholeOrder returns a prophecy order (Deck.Prophecies) that has every
// prophecy of the deck, or nil. Master Vault can send a deck with a
// sort_override on only some of its prophecies, and a part of the order does
// not show the pairs.
func WholeOrder(order []string) []string {
	if len(order) != prophecySides {
		return nil
	}
	return order
}

// ProphecyOrder returns the IDs and the sort_override values of the deck's
// card objects that have one, from the lowest value to the highest. Only the prophecies
// have one. The first two prophecies are the two sides of one prophecy
// card, and the last two the sides of the other (keyteki DeckService). It
// returns nil when no card object has a sort_override.
func ProphecyOrder(cardIDs []string, cards []Object) (ids []string, sorts []int, err error) {
	type sorted struct {
		id  string
		key int
	}
	inDeck := map[string]bool{}
	for _, id := range cardIDs {
		inDeck[id] = true
	}
	var out []sorted
	for _, o := range cards {
		var c struct {
			ID   string `json:"id"`
			Sort *int   `json:"sort_override"`
		}
		if err := json.Unmarshal(o.Raw, &c); err != nil {
			return nil, nil, fmt.Errorf("mv: decode card sort: %w", err)
		}
		if c.Sort == nil || !inDeck[c.ID] || slices.ContainsFunc(out, func(s sorted) bool {
			return s.id == c.ID
		}) {
			continue
		}
		out = append(out, sorted{id: c.ID, key: *c.Sort})
	}
	slices.SortFunc(out, func(a, b sorted) int {
		return cmp.Or(cmp.Compare(a.key, b.key), cmp.Compare(a.id, b.id))
	})
	for _, s := range out {
		ids = append(ids, s.id)
		sorts = append(sorts, s.key)
	}
	return ids, sorts, nil
}
