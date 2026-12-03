package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/dmikalova/keyforge-data/deckindex"
)

// TestCatalogKnown checks the known decks of the tail: the snapshot IDs by
// binary search, and the decks added after it.
func TestCatalogKnown(t *testing.T) {
	const a, b, c = "00000000-0000-4000-8000-000000000003", "00000000-0000-4000-8000-000000000001",
		"00000000-0000-4000-8000-000000000002"
	ka, _ := deckindex.ParseID(a)
	kb, _ := deckindex.ParseID(b)
	k := &catalogKnown{}
	k.reset("v1", 7, [][16]byte{ka, kb})
	if !k.Has(a) || !k.Has(b) || k.Has(c) || k.Has("not an id") {
		t.Errorf("Has: a %v b %v c %v", k.Has(a), k.Has(b), k.Has(c))
	}
	k.Add(c)
	if !k.Has(c) || k.len() != 3 {
		t.Errorf("after Add: has c %v, len %d", k.Has(c), k.len())
	}
}

// TestLoadSecrets checks that the config secret fills the environment
// without replacing a set variable.
func TestLoadSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(
		path,
		[]byte(`{"KFDATA_TEST_A":"from-file","KFDATA_TEST_B":"from-file"}`),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KFDATA_TEST_B", "set")
	if err := loadSecrets(path); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("KFDATA_TEST_A") != "from-file" || os.Getenv("KFDATA_TEST_B") != "set" {
		t.Errorf("A %q B %q", os.Getenv("KFDATA_TEST_A"), os.Getenv("KFDATA_TEST_B"))
	}
	_ = os.Unsetenv("KFDATA_TEST_A")
	if err := loadSecrets(filepath.Join(t.TempDir(), "none.json")); err != nil {
		t.Errorf("a missing file: %v", err)
	}
}

// TestAuthorizeDenies checks that /run needs a Google ID token.
func TestAuthorizeDenies(t *testing.T) {
	s := &dataService{callers: []string{"scheduler@example.iam.gserviceaccount.com"}}
	for _, h := range []string{"", "Bearer not-a-token", "Basic abc"} {
		r := httptest.NewRequest("POST", "/run", nil)
		if h != "" {
			r.Header.Set("Authorization", h)
		}
		if err := s.authorize(r); err == nil {
			t.Errorf("authorization %q was accepted", h)
		}
	}
	if got := splitList(" a@x , ,b@y"); len(got) != 2 || got[1] != "b@y" {
		t.Errorf("splitList = %q", got)
	}
}
