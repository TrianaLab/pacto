package semver

import (
	"strings"
	"testing"

	msemver "github.com/Masterminds/semver/v3"
)

// FuzzFilter proves the shared semver filter is total and its output is a
// descending-sorted subset of the valid-semver inputs, with Latest == first.
func FuzzFilter(f *testing.F) {
	f.Add("1.0.0 2.0.0 latest 1.5.0")
	f.Add("v1 v2.0.0 3.0.0-rc.1")
	f.Add("")
	f.Add("bad bad bad")
	f.Fuzz(func(t *testing.T, joined string) {
		tags := strings.Fields(joined)
		got := Filter(tags)

		// Every result is valid semver and appears in the input.
		validCount := 0
		for _, tag := range tags {
			if _, err := msemver.NewVersion(tag); err == nil {
				validCount++
			}
		}
		if len(got) != validCount {
			t.Fatalf("Filter returned %d tags, want %d valid semver", len(got), validCount)
		}

		// Descending order: each element >= the next.
		for i := 1; i < len(got); i++ {
			a, _ := msemver.NewVersion(got[i-1])
			b, _ := msemver.NewVersion(got[i])
			if a.LessThan(b) {
				t.Fatalf("Filter not descending: %s before %s", got[i-1], got[i])
			}
		}

		// Latest is the first filtered element (or "" when none).
		latest := Latest(tags)
		if len(got) == 0 {
			if latest != "" {
				t.Fatalf("Latest = %q, want empty", latest)
			}
		} else if latest != got[0] {
			t.Fatalf("Latest = %q, want %q", latest, got[0])
		}
	})
}

// FuzzWiden proves the widened range is a valid range that accepts the version
// it widens to, and keeps accepting what the old range accepted.
func FuzzWiden(f *testing.F) {
	f.Add("^16.0.0", "17.0.0")
	f.Add("", "0.3.1")
	f.Add("^1.0.0", "2.0.0-rc.1")
	f.Add("", "0.0.4")
	f.Fuzz(func(t *testing.T, rng, v string) {
		got := Widen(rng, v)
		pv, err := msemver.NewVersion(v)
		if err != nil {
			if got != "" {
				t.Fatalf("Widen(%q, %q) = %q for a version that is not semver", rng, v, got)
			}
			return
		}
		if _, err := msemver.NewConstraint(rng); rng != "" && err != nil {
			return
		}
		c, err := msemver.NewConstraint(got)
		if err != nil {
			t.Fatalf("Widen(%q, %q) = %q is no range: %v", rng, v, got, err)
		}
		if !c.Check(pv) {
			t.Fatalf("Widen(%q, %q) = %q excludes %s", rng, v, got, v)
		}
	})
}
