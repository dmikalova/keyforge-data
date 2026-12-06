package deckindex

import (
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/cardquery"
)

// legacyOldHouse are the cards whose legacy copies Master Vault keeps in the
// house of their old printing. The printed deck has the copy in another of
// its houses: the house with 11 cards. The Master Vault report lists these
// copies (OddOutsideHouses, OddWrongHouse). The index moves the copies
// (correctHouses), so house:, deckhouse:, pod() and the deck pages use the house of the printed
// deck.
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

// houseCopy is one copy of a deck for correctHouses.
type houseCopy struct {
	card    *card.Card
	house   string
	legacy  bool
	nonDeck bool
}

// inDeck reports whether a copy is one of the 36 cards of a deck: not the
// token creature and not a reference card.
func (c houseCopy) inDeck() bool {
	return !c.nonDeck && !c.card.HasFlag(cardquery.FlagReference) &&
		!c.card.HasFlag(cardquery.FlagTokenCreature)
}

// movable reports whether correctHouses can move a copy: a legacy copy of a
// legacyOldHouse card, or a card object without data (OddMissingData).
func (c houseCopy) movable() bool {
	return c.legacy && legacyOldHouse[c.card.Title] ||
		c.card.Title == unknownTitle && strings.HasPrefix(c.card.ID, synthPrefix)
}

// correctHouses moves each movable copy to the house of the deck that has
// fewer than 12 cards, if the copy is outside the deck's houses or in a
// house with more than 12 cards. It moves nothing if no house or more than
// one house has fewer than 12 cards. It returns the number of moved copies.
func correctHouses(houses []string, cards []houseCopy) int {
	count := map[string]int{}
	for _, c := range cards {
		if c.inDeck() {
			count[c.house]++
		}
	}
	moved := 0
	for i := range cards {
		c := &cards[i]
		if !c.inDeck() || !c.movable() {
			continue
		}
		if slices.Contains(houses, c.house) && count[c.house] <= deckCards {
			continue
		}
		short := ""
		for _, h := range houses {
			if count[h] < deckCards {
				if short != "" {
					return moved
				}
				short = h
			}
		}
		if short == "" {
			return moved
		}
		count[c.house]--
		count[short]++
		c.house = short
		moved++
	}
	return moved
}
