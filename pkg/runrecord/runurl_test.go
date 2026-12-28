package runrecord

import "testing"

// TestCleanRunURL: the one run-URL rule keeps an http or https URL with a
// host and no credentials, without query or fragment.
func TestCleanRunURL(t *testing.T) {
	for raw, want := range map[string]string{"": "", "https://ci/r/1?x=1#f": "https://ci/r/1", "http://ci/r": "http://ci/r"} {
		if got, err := CleanRunURL(raw); err != nil || got != want {
			t.Errorf("%q = %q %v", raw, got, err)
		}
	}
	for _, raw := range []string{"search-ms:x", "https://", "https://u:p@ci/r", "::"} {
		if got, err := CleanRunURL(raw); err == nil || got != "" {
			t.Errorf("%q kept as %q", raw, got)
		}
	}
}
