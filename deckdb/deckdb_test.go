package deckdb

import (
	"os"
	"regexp"
	"testing"
)

// TestQueriesNameTheSchema checks that each query names the keyforge_data
// schema. The transaction pooler does not keep the search path of the URL,
// so a table without the schema is in public, which the role cannot use.
// An index takes the schema of its table, so its name has no schema.
func TestQueriesNameTheSchema(t *testing.T) {
	src, err := os.ReadFile("deckdb.go")
	if err != nil {
		t.Fatal(err)
	}
	bare := regexp.MustCompile(`(?i)\b(FROM|INTO|UPDATE|TABLE IF NOT EXISTS|ON)\s+(deck_\w+)`)
	for _, m := range bare.FindAllSubmatch(src, -1) {
		t.Errorf("%s %s has no schema", m[1], m[2])
	}
}
