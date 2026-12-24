package distill

import (
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/derive"
	"github.com/dmikalova/keyforge-data/overrides"
)

// TestLabelsFileNamesTheValues checks that overrides/_labels.json names
// every keyword, ability, and enhance key that distillation derives.
func TestLabelsFileNamesTheValues(t *testing.T) {
	f, err := overrides.Load("../overrides", overrides.LabelsFile)
	if err != nil {
		t.Fatal(err)
	}
	for kind, values := range map[string][]string{
		"keywords":  derive.KeywordNames(),
		"abilities": derive.Abilities,
		"enhance":   slices.Concat(derive.EnhanceIcons, []string{derive.EnhanceHouse}),
	} {
		for _, v := range values {
			if f.Labels[kind][v] == "" {
				t.Errorf("_labels.json has no %s label for %q", kind, v)
			}
		}
	}
}
