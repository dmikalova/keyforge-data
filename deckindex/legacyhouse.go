package deckindex

import (
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-data/cardquery"
)

// legacyOldHouse are the cards whose legacy copies Master Vault keeps in the
// house of their old printing. The printed deck has the copy in another of
// its houses: the house with 11 cards. The Master Vault report lists these
// copies (OddOutsideHouses, OddWrongHouse).
var legacyOldHouse = map[string]bool{
	// Tokens of Change: Redemption decks.
	"Æmberheart": true,
	// Prophetic Visions.
	"Sacro-Alien":  true,
	"Sacro-Beast":  true,
	"Sacro-Bot":    true,
	"Sacro-Fiend":  true,
	"Sacro-Saurus": true,
	"Sacro-Thief":  true,
	// Draconian Measures: cards of the Martian Civil War houses.
	"Agent Taengoo":           true,
	"Mind Your Elders":        true,
	"Tyyryxn Delv":            true,
	"Xanotys Ploxx":           true,
	"Xarn Trax":               true,
	"Zutrinyx, the Innovator": true,
}

// deckCards is the number of cards in each house of a deck.
const deckCards = 12

// fixLegacyHouses moves each legacy copy of a legacyOldHouse card, and each
// card object without data, to the house of the deck that has fewer than 12
// cards, if the copy is outside the deck's houses or in a house with more
// than 12 cards. It moves nothing if no house or more than one house has
// fewer than 12 cards. It returns the number of moved copies.
func fixLegacyHouses(houses []string, cards []Copy) int {
	count := map[string]int{}
	for _, c := range cards {
		if inDeck(c) {
			count[c.Print.DeckHouse]++
		}
	}
	moved := 0
	for i := range cards {
		c := &cards[i]
		if !inDeck(*c) || !movable(*c) {
			continue
		}
		h := c.Print.DeckHouse
		if slices.Contains(houses, h) && count[h] <= deckCards {
			continue
		}
		short := ""
		for _, sh := range houses {
			if count[sh] < deckCards {
				if short != "" {
					return moved
				}
				short = sh
			}
		}
		if short == "" {
			return moved
		}
		count[h]--
		count[short]++
		c.Print.DeckHouse = short
		moved++
	}
	return moved
}

// movable reports whether fixLegacyHouses can move a copy: a legacy copy of a
// legacyOldHouse card, or a card object without data (OddMissingData).
func movable(c Copy) bool {
	return c.Legacy && legacyOldHouse[c.Card.Title] ||
		c.Card.Title == unknownTitle && strings.HasPrefix(c.Card.ID, synthPrefix)
}

// inDeck reports whether a copy is one of the 36 cards of a deck: not the
// token creature and not a reference card.
func inDeck(c Copy) bool {
	return c.Card != nil && !c.Print.NonDeck && !c.Card.HasFlag(cardquery.FlagReference) &&
		!c.Card.HasFlag(cardquery.FlagTokenCreature)
}
