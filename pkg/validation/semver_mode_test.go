package validation

import "testing"

// TestValidateSemverLenient pins D1: validation parses versions leniently, so
// "1.2" and "v1" stay accepted.
func TestValidateSemverLenient(t *testing.T) {
	for in, ok := range map[string]bool{"1.2": true, "v1": true, "1.0.0-rc.1": true, "latest": false} {
		var r ValidationResult
		validateSemver(in, "service.version", "INVALID_SEMVER", &r)
		if r.IsValid() != ok {
			t.Errorf("validateSemver(%q) valid=%v, want %v", in, r.IsValid(), ok)
		}
	}
}
