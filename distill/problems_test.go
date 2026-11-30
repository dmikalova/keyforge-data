package distill

import (
	"strings"
	"testing"
)

// TestWriteProblemsLinksURL checks that a URL detail is an autolink, so that
// the Markdown lint does not change the generated file.
func TestWriteProblemsLinksURL(t *testing.T) {
	var b strings.Builder
	problems := []Problem{{
		Kind:   "missing image",
		Set:    "menagerie",
		Number: "146",
		Title:  "Tachyon Manifold",
		Detail: "https://example.com/146.png",
	}}
	if err := WriteProblems(&b, "v1", problems); err != nil {
		t.Fatal(err)
	}
	want := "| menagerie | 146 | Tachyon Manifold | <https://example.com/146.png> | |\n"
	if !strings.Contains(b.String(), want) {
		t.Errorf("WriteProblems() =\n%s\nwant a line\n%s", b.String(), want)
	}
}
