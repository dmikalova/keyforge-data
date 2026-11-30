package sets

import (
	"testing"
	"time"
)

// TestReleased checks that every set that players see has a release date
// as YYYY-MM-DD, or YYYY-MM when only the month is known.
func TestReleased(t *testing.T) {
	for _, s := range All {
		if s.Slug == "anomalyexpansion" {
			if s.Released != "" {
				t.Errorf("%s: players do not see this set, released %q", s.Slug, s.Released)
			}
			continue
		}
		_, errDay := time.Parse(time.DateOnly, s.Released)
		_, errMonth := time.Parse("2006-01", s.Released)
		if errDay != nil && errMonth != nil {
			t.Errorf("%s: released %q is not YYYY-MM-DD or YYYY-MM", s.Slug, s.Released)
		}
	}
}
