// Package rulings holds the Archon Arcana page sources of the rulings and
// the glossary, for the tests of the sites that convert them.
package rulings

import "embed"

// Pages are the Archon Arcana page sources: the {{RuleData}} pages as .wiki
// files and the glossary pages as archon-arcana-glossary.json.
//
//go:embed *.wiki archon-arcana-glossary.json
var Pages embed.FS
