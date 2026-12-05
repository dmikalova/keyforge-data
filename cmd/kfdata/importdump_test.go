package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestReadIDs checks that readIDs takes the first field of each line, in
// lower case, and skips comments and empty lines.
func TestReadIDs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ids.tsv")
	body := "# deck_id\tcase\n\nABC-1\tlong name\tX\nabc-2\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	ids, err := readIDs(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || !ids["abc-1"] || !ids["abc-2"] {
		t.Errorf("ids = %v", ids)
	}

	empty := filepath.Join(t.TempDir(), "empty.tsv")
	if err := os.WriteFile(empty, []byte("# none\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readIDs(empty); err == nil {
		t.Error("a file without IDs gave no error")
	}
}
