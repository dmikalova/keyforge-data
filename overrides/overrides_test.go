package overrides

import "testing"

func TestBrokenImageURLs(t *testing.T) {
	urls, err := BrokenImageURLs()
	if err != nil {
		t.Fatal(err)
	}
	if len(urls) == 0 {
		t.Fatal("no broken image URLs: the set files have a brokenImage section")
	}
	for u := range urls {
		if u == "" {
			t.Fatal("an empty URL")
		}
	}
}
